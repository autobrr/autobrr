// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package irc

import (
	"context"
	"crypto/tls"
	"encoding/json"
	stdErr "errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/autobrr/autobrr/internal/announce"
	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/internal/events"
	"github.com/autobrr/autobrr/pkg/errors"

	"github.com/alphadose/haxmap"
	"github.com/avast/retry-go/v4"
	"github.com/dcarbone/zadapters/zstdlog"
	"github.com/ergochat/irc-go/ircevent"
	"github.com/ergochat/irc-go/ircfmt"
	"github.com/ergochat/irc-go/ircmsg"
	"github.com/r3labs/sse/v2"
	"github.com/rs/zerolog"
	"golang.org/x/net/proxy"
)

var (
	connectionInProgress = errors.New("A connection attempt is already in progress")

	clientDisconnected = errors.New("Message cannot be sent because client is disconnected")

	clientManuallyDisconnected = retry.Unrecoverable(errors.New("IRC client was manually disconnected"))
)

const (
	EventStreamKey = "irc"
)

//type State string
//
//const (
//	StateStopped State = "stopped"
//	//StateConnecting State = "connecting"
//	StateRunning State = "running"
//)

type ircState uint

const (
	ircStopped    ircState = iota // (Handler.client) is nil
	ircConnecting                 // still nil
	ircLive                       // (Handler.client) is non-nil and valid
)

// irc-go invokes disconnect callbacks only for registered sessions, so the
// breaker does not count dial or registration failures handled by Run.
const (
	flappingSessionMinLifetime = 30 * time.Second
	flappingStopThreshold      = 5
	flappingWindow             = 15 * time.Minute
	flappingInitialCooldown    = 15 * time.Minute
	flappingMaxCooldown        = 60 * time.Minute
	flappingReconnectTimeout   = 30 * time.Second
)

// Services move a client that does not identify off a registered nick, and
// irc-go takes it back on every keepalive. Each round sends another IDENTIFY or
// invite request, and networks ban clients that keep doing this.
const (
	nickLossStopThreshold = 3
	nickLossWindow        = time.Hour
)

// restartQuitTimeout bounds how long a restart waits for the server to close the
// old connection after QUIT before connecting again.
const restartQuitTimeout = 3 * time.Second

const (
	connectRetryDelay     = 15 * time.Second
	connectRetryMaxDelay  = 5 * time.Minute
	connectRetryMaxJitter = 10 * time.Second
)

// nickServOfflineError is the network status while IDENTIFY waits for services
// to link. It is not fatal, but without it a network stuck in Authenticating
// shows no reason in the UI or the unhealthy notification.
const nickServOfflineError = "NickServ is not online: retrying identify"

// identifyForm is the argument form of the outstanding NickServ IDENTIFY.
//
// The bare form is the default because its failures are always loud and are
// returned before any password comparison. Services that do not accept an
// account argument (Anope 1.8 and its derivatives, still deployed on Rizon)
// parse only the first token as the password, so an account-qualified IDENTIFY
// there is silently read as a wrong password and burns a bad_password strike.
// See https://github.com/autobrr/autobrr/issues/2528.
type identifyForm int

const (
	identifyFormBare identifyForm = iota
	identifyFormAccount
)

type Handler struct {
	m sync.RWMutex

	log                zerolog.Logger
	eventBus           eventBus
	sse                sseServer
	network            *domain.IrcNetwork
	releaseSvc         releaseService
	indexerSvc         indexerStatus
	announceProcessors map[string]announce.Processor

	// definitionsM serializes channel (re)builds: a reload from the service can
	// race the one a restart in flight runs before reconnecting.
	definitionsM sync.Mutex
	definitions  map[string]*domain.IndexerDefinition

	client           *ircevent.Connection
	clientState      ircState
	connectGen       uint64
	cancelConnect    context.CancelFunc
	connectedSince   time.Time
	haveDisconnected bool
	shortSessionEnds []time.Time
	nickLosses       []time.Time
	// channels whose JOIN got 473 on a fallback nick and that have not joined since:
	// some servers join the client at connect only when it connects on its own nick,
	// and a JOIN never opens the channel
	refusedOnFallback map[string]bool
	requestedNick     string // set by NickChange until the server acknowledges it
	authenticated     bool
	saslauthed        bool

	clock                 clock
	runFn                 func() error
	halfOpenDone          func()
	flappingCooldown       time.Duration
	flappingRetryAt        time.Time
	flappingRetryTimer     timer
	flappingSurvivalTimer  timer
	flappingReconnectTimer timer
	flappingRetryGen       uint64
	flappingSurvivalGen    uint64
	flappingReconnectGen   uint64
	halfOpenAttempt           bool
	handlerRequestedReconnect bool
	reconnectFn               func(client *ircevent.Connection)

	identifyAttempt     identifyForm
	identifyEscalated   bool
	identifyFormLearned identifyForm
	identifyOutstanding bool
	identifySentAt      time.Time
	identifyRetries     int    // IDENTIFYs this connection sent while NickServ was absent
	identifyRetryGen    uint64 // bumped to cancel a scheduled identify retry

	channels *haxmap.Map[string, *Channel]

	connectionErrors       []string
	failedNickServAttempts int

	capabilities map[string]struct{}
	caseMapping  ircCaseMapping
	currentNick  string

	// inviteMu serializes refreshInviteCommands so a refresh that read an older
	// CASEMAPPING cannot finish after one that read the newer mapping.
	inviteMu sync.Mutex

	botModeChar string

	stateMachine *ConnectionStateMachine
}

func NewHandler(log zerolog.Logger, eventBus eventBus, sse sseServer, network domain.IrcNetwork, definitions []*domain.IndexerDefinition, releaseSvc releaseService, indexerSvc indexerStatus) *Handler {
	h := &Handler{
		log:              log.With().Str("network", network.Server).Logger(),
		eventBus:         eventBus,
		sse:              sse,
		client:           nil,
		clientState:      ircStopped,
		network:          &network,
		releaseSvc:       releaseSvc,
		indexerSvc:       indexerSvc,
		definitions:      map[string]*domain.IndexerDefinition{},
		authenticated:    false,
		saslauthed:       false,
		connectionErrors: []string{},
		channels:         haxmap.New[string, *Channel](),
		caseMapping:      ircCaseMappingRFC1459,
		flappingCooldown: flappingInitialCooldown,
	}

	// init state machine
	h.stateMachine = NewConnectionStateMachine(h)

	// init indexer, announceProcessor
	h.InitIndexers(definitions)

	return h
}

func (h *Handler) InitIndexers(definitions []*domain.IndexerDefinition) {
	h.definitionsM.Lock()
	defer h.definitionsM.Unlock()

	added := make([]*domain.IndexerDefinition, 0, len(definitions))
	for _, definition := range definitions {
		if _, ok := h.definitions[definition.Identifier]; ok {
			continue
		}

		h.definitions[definition.Identifier] = definition
		added = append(added, definition)
	}

	h.initChannels(added)
}

// reloadChannels drops every tracked channel and rebuilds the set from the
// current network config and definitions, so channels and invite commands
// changed since the handler was built are picked up. It sends no JOIN or PART,
// so only call it on a stopped handler; the next Run joins the rebuilt set.
func (h *Handler) reloadChannels(definitions []*domain.IndexerDefinition) {
	h.definitionsM.Lock()
	defer h.definitionsM.Unlock()

	for _, channel := range h.channels.Iterator() {
		if sm := channel.StateMachine(); sm != nil {
			sm.Reset()
		}
	}
	h.channels.Clear()

	for _, definition := range definitions {
		h.definitions[definition.Identifier] = definition
	}

	h.initChannels(slices.Collect(maps.Values(h.definitions)))
}

// initChannels creates the channels of definitions that are configured on this
// network, plus any configured channel no definition announces in.
// The caller must hold h.definitionsM.
func (h *Handler) initChannels(definitions []*domain.IndexerDefinition) {
	network := h.GetNetwork()
	defer h.refreshInviteCommands()
	connectCommands := inviteConnectCommands(network.InviteCommand)

	// Indexer definitions are matched to a network by server, not by network ID
	// (see indexerService.GetIndexersByIRCNetwork). Several separate network
	// instances can therefore share one server - e.g. the same tracker with
	// different nicks/usernames - and each instance receives the definitions of
	// *every* indexer on that server. We must only create/join the announce
	// channels that are actually configured on THIS instance, otherwise one
	// instance joins every sibling instance's channels. The channels stored on
	// the network (network.Channels) are that authoritative per-instance set.
	configuredChannels := make(map[string]struct{}, len(network.Channels))
	for _, channel := range network.Channels {
		configuredChannels[channelMapKey(channel.Name)] = struct{}{}
	}

	// Networks can be shared by multiple indexers but channels are unique
	// so let's add a new AnnounceProcessor per channel
	for _, definition := range definitions {
		inviteBot := definitionInviteBot(definition)
		inviteCommand := matchInviteCommand(h.getCaseMapping(), inviteBot, connectCommands)

		// indexers can use multiple channels, but it's not common, but let's handle that anyway.
		for _, channel := range definition.IRC.Channels {
			// some channels are defined in mixed case
			channelName := channelMapKey(channel.Name)

			// skip announce channels not configured on this network instance -
			// they belong to another instance sharing the same server.
			if _, ok := configuredChannels[channelName]; !ok {
				h.log.Trace().Str("channel", channelName).Msg("skipping announce channel: not configured on this network instance")
				continue
			}

			skipCleanMessage := false
			if channel.Parse != nil {
				skipCleanMessage = channel.Parse.SkipCleanMessage
			}

			ircChannel := NewChannel(h.log, network.ID, channelName, true, skipCleanMessage, announce.NewAnnounceProcessor(h.log.With().Str("channel", channelName).Logger(), h.releaseSvc, h.indexerSvc, definition))
			ircChannel.setInviteBot(inviteBot)
			ircChannel.SetStateMachine(NewChannelStateMachine(ircChannel, h, inviteCommand))
			ircChannel.syncInviteCommand(inviteCommand)

			ircChannel.RegisterAnnouncers(channel.Announcers)

			h.channels.Set(channelName, ircChannel)
		}
	}

	// runs outside the definitions loop so a network whose server matches no
	// definition still registers its configured channels
	for _, channel := range network.Channels {
		channelName := channelMapKey(channel.Name)

		if ch, found := h.channels.Get(channelName); found {
			ch.Configure(channel.ID, channel.Enabled, channel.Password)
			continue
		}

		ircChannel := NewChannel(h.log, network.ID, channelName, false, false, nil)
		ircChannel.Configure(channel.ID, channel.Enabled, channel.Password)
		ircChannel.SetStateMachine(NewChannelStateMachine(ircChannel, h, ""))

		h.channels.Set(channelName, ircChannel)
	}
}

func (h *Handler) removeIndexer() {
	// TODO remove validAnnouncers
	// TODO remove validChannels
	// TODO remove definition
	// TODO remove announceProcessor
}

// Run connects the network and blocks until the connection is live, the network
// is stopped, or the attempt fails for good.
func (h *Handler) Run() error {
	if h.runFn != nil {
		return h.runFn()
	}

	connectGen, err := h.claimConnect()
	if err != nil {
		return err
	}

	return h.connect(connectGen)
}

// claimConnect moves a stopped handler to connecting. The service claims
// synchronously and connects in the background, so a Stop that lands after the
// claim cancels the attempt instead of being overtaken by it.
// Passing a retry generation validates that the breaker timer is still current
// and marks the connection as a half-open attempt.
func (h *Handler) claimConnect(retryGen ...uint64) (uint64, error) {
	h.m.Lock()
	if len(retryGen) > 0 {
		if retryGen[0] != h.flappingRetryGen || h.clientState != ircStopped {
			h.m.Unlock()
			return 0, connectionInProgress
		}
		h.halfOpenAttempt = true
		h.flappingRetryTimer = nil
	} else {
		if h.clientState != ircStopped {
			h.m.Unlock()
			return 0, connectionInProgress
		}
		h.halfOpenAttempt = false
		h.cancelFlappingTimersLocked()
		h.flappingCooldown = flappingInitialCooldown
		h.flappingRetryAt = time.Time{}
	}
	h.clientState = ircConnecting
	h.currentNick = ""
	h.connectGen++
	connectGen := h.connectGen
	h.m.Unlock()

	h.stateMachine.OnConnecting()

	return connectGen, nil
}

func (h *Handler) connect(connectGen uint64) (err error) {
	// snapshot the network once so a concurrent SetNetwork/UpdateNetwork cannot
	// tear the config we build the connection from
	network := h.GetNetwork()

	addr := fmt.Sprintf("%s:%d", network.Server, network.Port)

	viaBouncer := network.UseBouncer && network.BouncerAddr != ""
	if viaBouncer {
		addr = network.BouncerAddr
	}

	// this used to be TraceLevel but was changed to DebugLevel during connect to see the info without needing to change loglevel
	// we change back to TraceLevel in the handleJoined method.
	subLogger := zstdlog.NewStdLoggerWithLevel(h.log.With().Logger(), zerolog.TraceLevel)

	h.m.RLock()
	isHalfOpen := h.halfOpenAttempt
	h.m.RUnlock()

	var attempts uint = 0
	if isHalfOpen {
		attempts = 1
	}
	// either we will successfully transition to `StateRunning`, or else
	// we need to reset the state to `ircStopped`. A Stop followed by a new Run can
	// land before this deferred reset, so only touch the state if it is still ours.
	defer func() {
		h.m.Lock()
		failed := h.connectGen == connectGen && h.clientState != ircLive
		if failed && h.clientState == ircConnecting {
			h.clientState = ircStopped
		}
		h.m.Unlock()

		if failed && h.stateMachine.GetState() == StateConnecting {
			h.stateMachine.OnDisconnected()
		}
	}()

	client := &ircevent.Connection{
		Nick:          network.Nick,
		User:          network.Auth.Account,
		RealName:      network.Auth.Account,
		Password:      network.Pass,
		Server:        addr,
		KeepAlive:     4 * time.Minute,
		Timeout:       2 * time.Minute,
		ReconnectFreq: 15 * time.Second,
		Version:       "autobrr",
		QuitMessage:   "bye from autobrr",
		Debug:         true,
		Log:           subLogger,
	}

	if viaBouncer {
		// server-time tags lines the bouncer replays after a restart with the time they were
		// announced, which becomes the release timestamp
		client.RequestCaps = append(client.RequestCaps, "server-time")

		// soju replays the messages a client missed unless it enables draft/chathistory, and
		// those replayed announces would be processed as new releases. ZNC lacks the cap and NAKs it.
		if !network.BouncerReplay {
			client.RequestCaps = append(client.RequestCaps, "draft/chathistory")
		}
	}

	if network.UseProxy && network.ProxyId != 0 {
		// the service attaches the proxy before handing the network over; a missing or disabled
		// one must never quietly turn into a direct connection
		if network.Proxy == nil {
			return h.refuseConnect("configured proxy could not be loaded")
		}

		if !network.Proxy.Enabled {
			return h.refuseConnect(fmt.Sprintf("proxy %s is disabled", network.Proxy.Name))
		}

		if network.Proxy.Addr == "" {
			return errors.New("proxy addr missing")
		}

		proxyUrl, err := url.Parse(network.Proxy.Addr)
		if err != nil {
			return errors.Wrap(err, "could not parse proxy url: %s", network.Proxy.Addr)
		}

		// set user and pass if not empty
		if network.Proxy.User != "" && network.Proxy.Pass != "" {
			proxyUrl.User = url.UserPassword(network.Proxy.User, network.Proxy.Pass)
		}

		var proxyDialer proxy.Dialer

		switch proxyUrl.Scheme {
		case "http", "https":
			h.log.Debug().Str("proxy", proxyUrl.Host).Str("server", network.Server).Int("port", network.Port).Msg("using HTTP CONNECT proxy for IRC server")
			proxyDialer = newHTTPProxyDialer(proxyUrl, proxy.Direct, network.TLSSkipVerify)

		default:
			h.log.Debug().Str("proxy_scheme", proxyUrl.Scheme).Str("proxy", proxyUrl.Host).Msg("using proxy")
			proxyDialer, err = proxy.FromURL(proxyUrl, proxy.Direct)
			if err != nil {
				return errors.Wrap(err, "could not create proxy dialer from url: %s", network.Proxy.Addr)
			}
		}

		proxyContextDialer, ok := proxyDialer.(proxy.ContextDialer)
		if !ok {
			return errors.New("proxy dialer does not expose DialContext(): %v", proxyDialer)
		}

		client.DialContext = proxyContextDialer.DialContext
	}

	// ctx lives until Stop, which cancels it. It ends the backoff between connect
	// attempts and aborts a dial in flight, including the ones irc-go makes when
	// it reconnects on its own: irc-go dials with a context of its own, which
	// Quit cannot cancel.
	ctx, cancel := context.WithCancel(context.Background())
	defer func() {
		if err != nil {
			cancel()
		}
	}()

	dial := client.DialContext
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	client.DialContext = func(dialCtx context.Context, network, addr string) (net.Conn, error) {
		dialCtx, cancelDial := context.WithCancel(dialCtx)
		defer cancelDial()

		stop := context.AfterFunc(ctx, cancelDial)
		defer stop()

		conn, dialErr := dial(dialCtx, network, addr)
		if dialErr != nil {
			h.handleReplacementDialError(client, dialErr)
			return nil, dialErr
		}
		return conn, nil
	}

	if network.Auth.Mechanism == domain.IRCAuthMechanismSASLPlain {
		if network.Auth.Account != "" && network.Auth.Password != "" {
			client.SASLLogin = network.Auth.Account
			client.SASLPassword = network.Auth.Password
			client.SASLOptional = true
			client.UseSASL = true
		}
	}

	if network.TLS {
		// In Go 1.22 old insecure ciphers was removed. A lot of old IRC networks still uses those, so we need to allow those.
		unsafeCipherSuites := make([]uint16, 0, len(tls.InsecureCipherSuites())+len(tls.CipherSuites()))
		for _, suite := range tls.InsecureCipherSuites() {
			unsafeCipherSuites = append(unsafeCipherSuites, suite.ID)
		}
		for _, suite := range tls.CipherSuites() {
			unsafeCipherSuites = append(unsafeCipherSuites, suite.ID)
		}

		client.UseTLS = true
		client.TLSConfig = &tls.Config{
			InsecureSkipVerify: network.TLSSkipVerify,
			MinVersion:         tls.VersionTLS10,
			CipherSuites:       unsafeCipherSuites,
		}
	}

	client.AddConnectCallback(func(msg ircmsg.Message) {
		h.onConnect(client, msg)
	})
	client.AddDisconnectCallback(func(msg ircmsg.Message) {
		h.onClientDisconnect(client, msg)
	})

	client.AddCallback("MODE", h.handleMode)
	if network.BotMode {
		client.AddCallback(ircevent.ERR_UMODEUNKNOWNFLAG, h.handleModeUnknownFlag)
	}
	client.AddCallback("INVITE", h.handleInvite)
	client.AddCallback("PART", h.handlePart)
	client.AddCallback("PRIVMSG", h.onPrivMessage)
	client.AddCallback("NOTICE", h.onNotice)
	client.AddCallback("KICK", h.onKick)
	client.AddCallback("JOIN", h.handleJoin)

	// These update the handler's per-connection identity, so they carry the
	// emitting client: Quit() does not wait for the read loop, and a stopped
	// connection keeps running callbacks until its socket closes. Its late NICK
	// or numerics must not overwrite the state of the connection replacing it.
	client.AddCallback(ircevent.RPL_WELCOME, func(msg ircmsg.Message) { h.handleWelcome(client, msg) })
	client.AddCallback(ircevent.RPL_ISUPPORT, func(msg ircmsg.Message) { h.handleISupport(client, msg) })
	client.AddCallback("NICK", func(msg ircmsg.Message) { h.onNick(client, msg) })

	client.AddCallback("TOPIC", h.handleTopicChange)
	client.AddCallback(ircevent.RPL_TOPIC, h.handleTopic)
	client.AddCallback(ircevent.RPL_ENDOFNAMES, h.handleJoined) // end of names

	client.AddCallback(ircevent.RPL_LOGGEDIN, h.handleLoggedIn)
	client.AddCallback(ircevent.RPL_SASLSUCCESS, h.handleSASLSuccess)
	client.AddCallback(ircevent.ERR_SASLFAIL, h.handleSASLFail)

	// the server has banned us (K-Line/G-Line); stop and surface the reason
	client.AddCallback(ircevent.ERR_YOUREBANNEDCREEP, h.handleBanned) // 465

	// surface failed JOIN attempts on the affected channel
	client.AddCallback(ircevent.ERR_CHANNELISFULL, h.handleJoinError)  // 471
	client.AddCallback(ircevent.ERR_INVITEONLYCHAN, h.handleJoinError) // 473
	client.AddCallback(ircevent.ERR_BANNEDFROMCHAN, h.handleJoinError) // 474
	client.AddCallback(ircevent.ERR_BADCHANNELKEY, h.handleJoinError)  // 475
	client.AddCallback(ircevent.ERR_NEEDREGGEDNICK, h.handleJoinError) // 477
	client.AddCallback(ircevent.ERR_NOSUCHNICK, h.handleErrNoSuchNick)

	h.m.Lock()
	// a Stop, possibly followed by a new Run, landed while we built the client;
	// taking over h.client now would hide the new Run's client from Stop
	if h.connectGen != connectGen || h.clientState == ircStopped {
		h.m.Unlock()
		return clientManuallyDisconnected
	}
	h.client = client
	h.cancelConnect = cancel
	h.resetSessionLocked()
	h.m.Unlock()

	if err := func() error {
		// count connect attempts
		connectAttempts := 0
		disconnectTime := time.Now()

		// keep retrying until the server is back or the network is stopped: a tracker
		// outage can last many hours, and giving up would leave the network down
		// until someone restarts it by hand
		return retry.Do(
			func() error {
				h.log.Debug().Int("attempt", connectAttempts).Msg("connect attempt")

				// #1239: don't retry if the user manually disconnected with Stop()
				h.m.RLock()
				manuallyDisconnected := h.clientState == ircStopped || h.connectGen != connectGen
				h.m.RUnlock()

				if manuallyDisconnected {
					return clientManuallyDisconnected
				}

				if err := client.Connect(); err != nil {
					h.log.Error().Err(err).Msg("client encountered connection error")
					connectAttempts++

					// A fatal in-band failure (a ban/G-Line, or a NickServ auth
					// failure) is detected by its callback DURING registration and
					// calls Stop() (setting ircStopped) before Connect() returns its
					// error. Such a failure is not transient, so abort the reconnect
					// loop immediately instead of waiting out the 15s backoff before
					// the next attempt notices the stop.
					h.m.RLock()
					stopped := h.clientState == ircStopped || h.connectGen != connectGen
					h.m.RUnlock()
					if stopped {
						return retry.Unrecoverable(err)
					}

					// A TLS certificate verification failure (expired or not yet
					// valid cert, unknown CA, hostname mismatch) is not transient:
					// every retry fails identically until the tracker fixes its
					// certificate or the user enables TLSSkipVerify. Surface the
					// reason and stop the network instead of burning the whole
					// backoff schedule on a doomed loop.
					if certErr, ok := stdErr.AsType[*tls.CertificateVerificationError](err); ok {
						errMsg := fmt.Sprintf("TLS certificate verification failed: %v", certErr.Err)
						h.log.Error().Str("reason", errMsg).Msg("stopping network: TLS certificate verification failed")

						h.addConnectError(errMsg)
						h.stateMachine.OnError(errMsg)
						h.Stop()

						return retry.Unrecoverable(err)
					}

					return err
				}

				if connectAttempts > 0 {
					h.log.Debug().Int("attempt", connectAttempts).Dur("offline_duration", time.Since(disconnectTime)).Msg("connected at attempt")
					return nil
				}

				return nil
			},
			retry.OnRetry(func(n uint, err error) {
				if n > 0 {
					h.log.Debug().Uint("attempt", n).Msg("connect attempt")
				}
			}),
			retry.Context(ctx),
			retry.Attempts(attempts),
			retry.Delay(connectRetryDelay),
			retry.MaxDelay(connectRetryMaxDelay),
			retry.MaxJitter(connectRetryMaxJitter),
			retry.DelayType(retry.CombineDelay(retry.BackOffDelay, retry.RandomDelay)),
		)
	}(); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, ircevent.ClientHasQuit) {
			return clientManuallyDisconnected
		}

		return err
	}

	shouldDisconnect := false
	h.m.Lock()
	switch {
	case h.clientState == ircStopped, h.connectGen != connectGen:
		// a Stop, possibly followed by a new Run that owns the state now, landed after
		// Connect returned, so this client registered anyway
		shouldDisconnect = true
	case h.clientState == ircConnecting:
		h.clientState = ircLive
	case h.clientState == ircLive:
		// impossible
		h.log.Error().Stack().Msg("two concurrent connection attempts detected")
		shouldDisconnect = true
	}
	h.m.Unlock()

	if shouldDisconnect {
		client.Quit()
		return clientManuallyDisconnected
	}

	// a successful Connect has started irc-go's reconnect loop; Quit ends it
	return nil
}

func (h *Handler) isOurCurrentNick(nick string) bool {
	h.m.RLock()
	defer h.m.RUnlock()

	return h.isOurCurrentNickLocked(nick)
}

// isOurCurrentNickLocked is isOurCurrentNick for callers that hold h.m.
func (h *Handler) isOurCurrentNickLocked(nick string) bool {
	if nick == "" {
		return false
	}

	if h.currentNick != "" {
		return h.caseMapping.equal(h.currentNick, nick)
	}
	if h.client != nil {
		if clientNick := h.client.CurrentNick(); clientNick != "" {
			return h.caseMapping.equal(clientNick, nick)
		}
	}

	return h.caseMapping.equal(h.network.Nick, nick)
}

func (h *Handler) isOurEndOfNamesTarget(target string) bool {
	return h.isOurCurrentNick(target) || (h.usesBouncer() && target == "*")
}

func (h *Handler) getCaseMapping() ircCaseMapping {
	h.m.RLock()
	defer h.m.RUnlock()
	return h.caseMapping
}

// setCaseMapping applies a CASEMAPPING advertised on client, unless client has
// since been replaced.
func (h *Handler) setCaseMapping(client *ircevent.Connection, caseMapping ircCaseMapping) {
	h.m.Lock()
	if h.client != client {
		h.m.Unlock()
		return
	}
	h.caseMapping = caseMapping
	h.m.Unlock()

	h.refreshInviteCommands()
}

func (h *Handler) identifiersEqual(first, second string) bool {
	return h.getCaseMapping().equal(first, second)
}

// getChannel resolves a channel name sent by the server, which may be any
// variant that is equivalent under the negotiated CASEMAPPING. Config-driven
// paths (AddChannel, UpdateChannel, RemoveChannel, InitIndexers) address
// channels by channelMapKey instead, so each configured channel keeps its own
// runtime entry even when two configured names are equivalent on the server.
func (h *Handler) getChannel(name string) (*Channel, string, bool) {
	key := channelMapKey(name)
	if channel, found := h.channels.Get(key); found {
		return channel, key, true
	}

	for existingKey, channel := range h.channels.Iterator() {
		if h.identifiersEqual(channel.Name, name) {
			return channel, existingKey, true
		}
	}

	return nil, "", false
}

func inviteConnectCommands(raw string) []string {
	commands, _ := parseInviteCommands(raw)
	return commands
}

func definitionInviteBot(definition *domain.IndexerDefinition) string {
	if definition == nil || definition.IRC == nil {
		return ""
	}

	for _, setting := range definition.IRC.Settings {
		if setting.Name == "invite_command" {
			return inviteBotNick(setting.Default)
		}
	}

	return ""
}

func matchInviteCommand(caseMapping ircCaseMapping, defaultBot string, commands []string) string {
	if defaultBot == "" {
		return ""
	}

	for _, command := range commands {
		fields := strings.Fields(command)
		if len(fields) >= 2 && caseMapping.equal(defaultBot, fields[0]) {
			return command
		}
	}

	return ""
}

func (h *Handler) refreshInviteCommands() {
	h.inviteMu.Lock()
	defer h.inviteMu.Unlock()

	caseMapping := h.getCaseMapping()
	commands := inviteConnectCommands(h.GetNetwork().InviteCommand)
	for _, channel := range h.channels.Iterator() {
		defaultBot := channel.getInviteBot()
		if defaultBot == "" {
			continue
		}

		channel.syncInviteCommand(matchInviteCommand(caseMapping, defaultBot, commands))
	}
}

func (h *Handler) GetNetwork() *domain.IrcNetwork {
	h.m.RLock()
	defer h.m.RUnlock()
	return h.network
}

func (h *Handler) UpdateNetwork(network *domain.IrcNetwork) {
	h.m.Lock()
	h.setNetworkLocked(network)
	h.m.Unlock()
}

func (h *Handler) SetNetwork(network *domain.IrcNetwork) {
	h.m.Lock()
	h.setNetworkLocked(network)
	h.m.Unlock()
}

// setNetworkLocked swaps the network config, dropping the learned IDENTIFY form
// if the credentials changed: which form works is a property of the account we
// authenticate as, so it cannot outlive an edit to it.
// The caller must hold h.m.
func (h *Handler) setNetworkLocked(network *domain.IrcNetwork) {
	if h.network == nil || h.network.Auth != network.Auth {
		h.identifyFormLearned = identifyFormBare
		h.identifyOutstanding = false
	}

	h.network = network
}

func (h *Handler) resetChannelState() {
	for key, channel := range h.channels.Iterator() {
		channel.ResetMonitoring()

		// reset the channel state machine so it can rejoin on reconnect.
		if sm := channel.StateMachine(); sm != nil {
			sm.Reset()
		}

		h.channels.Set(key, channel)
	}
}

// Stop the network and quit
func (h *Handler) Stop() {
	h.stop()
}

// StopAndWait stops the network and waits up to timeout for the old connection
// to close, so the next connection does not race it for the nick. Never call it
// from an irc-go callback: the connection waits for its callbacks to return.
func (h *Handler) StopAndWait(timeout time.Duration) {
	client := h.stop()
	if client == nil {
		return
	}

	closed := make(chan struct{})
	go func() {
		client.Wait()
		close(closed)
	}()

	select {
	case <-closed:
	case <-time.After(timeout):
		h.log.Debug().Dur("timeout", timeout).Msg("connection did not close in time")
	}
}

// stop returns the client it quit, if any.
func (h *Handler) stop() *ircevent.Connection {
	h.m.Lock()
	h.connectedSince = time.Time{}
	h.haveDisconnected = false
	h.resetFlappingBreakerLocked()
	h.cancelFlappingTimersLocked()
	h.flappingCooldown = flappingInitialCooldown
	h.flappingRetryAt = time.Time{}
	h.halfOpenAttempt = false
	h.nickLosses = nil
	h.resetSessionLocked()
	h.currentNick = ""
	client := h.client
	h.clientState = ircStopped
	h.client = nil
	cancelConnect := h.cancelConnect
	h.cancelConnect = nil
	h.m.Unlock()

	if cancelConnect != nil {
		cancelConnect()
	}

	// Do not leave this to the old client's disconnect callback: it fires only once
	// the server closes the socket, and a Run straight after this Stop gets there
	// first. The callback then ignores the stale client, and the new connection's
	// Connected transition is rejected from FullyOperational, so channels never join.
	if h.stateMachine.GetState() != StateDisconnected {
		h.stateMachine.OnDisconnected()
	}

	if client != nil {
		h.log.Debug().Msg("Disconnecting...")
		h.resetChannelState()
		client.Quit()
	}

	return client
}

func (h *Handler) Stopped() bool {
	h.m.RLock()
	defer h.m.RUnlock()
	return h.clientState == ircStopped
}

// Restart stops the network, rebuilds its channels from the current config and
// runs it again.
func (h *Handler) Restart(definitions []*domain.IndexerDefinition) error {
	h.StopAndWait(restartQuitTimeout)

	h.reloadChannels(definitions)

	return h.Run()
}

// onConnect handles registration completing on the client that emitted it.
func (h *Handler) onConnect(client *ircevent.Connection, _ ircmsg.Message) {
	h.m.Lock()
	// a client replaced by Stop can still finish registering, and driving the state
	// machine from it would climb past Connected before the new client gets there
	if h.client != client {
		h.m.Unlock()
		h.log.Debug().Msg("ignoring registration of a stopped client")
		return
	}

	// not gated on client.Connected(): irc-go only reports the connection as
	// active once Connect returns, after the connect callbacks have run
	h.connectedSince = h.getClock().Now()

	networkName := h.network.Name

	if h.halfOpenAttempt {
		h.log.Info().Str("network", networkName).Msg("half-open probe connected; arming 30s survival timer")
		h.cancelFlappingReconnectTimerLocked()
		if h.flappingSurvivalTimer != nil {
			h.flappingSurvivalTimer.Stop()
		}
		h.flappingSurvivalGen++
		gen := h.flappingSurvivalGen
		h.flappingSurvivalTimer = h.getClock().AfterFunc(flappingSessionMinLifetime, func() {
			h.onHalfOpenSurvived(gen)
		})
	}
	reconnected := h.haveDisconnected && h.clientState == ircLive
	if reconnected {
		h.haveDisconnected = false
	}
	h.m.Unlock()

	// notify outside the lock so we never hold h.m across the notification I/O
	if reconnected {
		h.log.Info().Msg("network re-connected after unexpected disconnect")

		h.eventBus.EmitIRC(context.Background(), events.IRCEvent{
			Type:    events.IRCReconnected,
			Network: networkName,
			State:   string(events.IRCReconnected),
			Message: fmt.Sprintf("Network: %s", networkName),
		})
	}

	h.log.Info().Msg("network connected")

	time.Sleep(1 * time.Second)

	if h.getClient() != client {
		return
	}

	// Notify state machine of connection - it will handle auth and channel joining
	h.stateMachine.OnConnected()
}

func (h *Handler) onDisconnect(msg ircmsg.Message) {
	h.onClientDisconnect(h.getClient(), msg)
}

// onClientDisconnect handles a disconnect from the client that emitted it.
func (h *Handler) onClientDisconnect(client *ircevent.Connection, _ ircmsg.Message) {
	h.log.Debug().Msg("disconnect")

	h.m.Lock()
	if h.client != client {
		if h.clientState == ircStopped && h.stateMachine.GetState() != StateDisconnected {
			h.stateMachine.OnDisconnected()
		}
		h.m.Unlock()
		return
	}

	endedAt := h.getClock().Now()
	sessionLifetime := time.Duration(0)
	if !h.connectedSince.IsZero() {
		sessionLifetime = endedAt.Sub(h.connectedSince)
	}

	h.connectedSince = time.Time{}
	h.currentNick = ""

	handlerReconnect := h.handlerRequestedReconnect
	h.handlerRequestedReconnect = false

	if h.flappingSurvivalTimer != nil {
		h.flappingSurvivalGen++
		h.flappingSurvivalTimer.Stop()
		h.flappingSurvivalTimer = nil
	}
	h.cancelFlappingReconnectTimerLocked()

	isHalfOpen := h.halfOpenAttempt
	if !handlerReconnect {
		h.halfOpenAttempt = false
	} else if isHalfOpen {
		h.armFlappingReconnectTimerLocked()
	}
	if isHalfOpen && sessionLifetime >= flappingSessionMinLifetime {
		h.flappingCooldown = flappingInitialCooldown
		h.flappingRetryAt = time.Time{}
		h.clearConnectErrorLocked("connection flapping")
	}

	// a reconnect starts the identify ladder over: the nick we get back may
	// differ, and the previous connection's escalation says nothing about this one
	h.resetSessionLocked()

	h.haveDisconnected = true

	manuallyDisconnected := h.clientState == ircStopped
	networkName := h.network.Name
	stopForFlapping := !manuallyDisconnected && !handlerReconnect && (h.recordSessionEndLocked(sessionLifetime, endedAt) || (isHalfOpen && sessionLifetime < flappingSessionMinLifetime))
	var flappingError string
	var cooldown time.Duration
	var retryAt time.Time
	if stopForFlapping {
		flappingError = fmt.Sprintf("connection flapping: %d sessions lasted under %s within %s; network stopped to avoid repeated reconnects", flappingStopThreshold, flappingSessionMinLifetime, flappingWindow)
		if !slices.Contains(h.connectionErrors, flappingError) {
			h.connectionErrors = append(h.connectionErrors, flappingError)
		}
		h.haveDisconnected = false
		h.clientState = ircStopped
		h.client = nil
		if h.cancelConnect != nil {
			h.cancelConnect()
			h.cancelConnect = nil
		}
		h.resetFlappingBreakerLocked()
		h.resetChannelState()
		h.stateMachine.OnError(flappingError)

		nextCooldown := h.flappingCooldown
		if nextCooldown <= 0 {
			nextCooldown = flappingInitialCooldown
		} else if isHalfOpen {
			nextCooldown = min(nextCooldown*2, flappingMaxCooldown)
		}
		h.scheduleFlappingCooldownLocked(nextCooldown, endedAt)
		cooldown = h.flappingCooldown
		retryAt = h.flappingRetryAt
	}

	h.m.Unlock()

	// reset channels monitored status and channel state machines so they
	// rejoin cleanly on reconnect instead of getting stuck in Monitoring
	if !stopForFlapping {
		h.resetChannelState()
	}

	if stopForFlapping {
		h.log.Error().
			Int("sessions", flappingStopThreshold).
			Dur("min_lifetime", flappingSessionMinLifetime).
			Dur("window", flappingWindow).
			Dur("cooldown", cooldown).
			Time("retry_at", retryAt).
			Msg("connection flapping; stopping network and scheduling half-open retry")

		h.eventBus.EmitIRC(context.Background(), events.IRCEvent{
			Type:    events.IRCFlapping,
			Network: networkName,
			State:   string(events.IRCFlapping),
			Message: fmt.Sprintf("Network: %s stopped after repeated short-lived connections; retrying automatically in %s", networkName, cooldown),
		})

		if client != nil {
			client.Quit()
		}

		return
	}

	// check if we are responsible for disconnect
	if !manuallyDisconnected {
		// only send notification if we did not initiate disconnect/restart/stop
		h.eventBus.EmitIRC(context.Background(), events.IRCEvent{
			Type:    events.IRCDisconnected,
			Network: networkName,
			State:   string(events.IRCDisconnected),
			Message: fmt.Sprintf("Network: %s", networkName),
			//Subject: "IRC Disconnected unexpectedly",
		})
	}

	h.stateMachine.OnDisconnected()
}

// recordSessionEndLocked records one registered session and reports whether the
// flapping threshold was reached. The caller must hold h.m.
func (h *Handler) recordSessionEndLocked(lifetime time.Duration, endedAt time.Time) bool {
	if lifetime >= flappingSessionMinLifetime {
		h.resetFlappingBreakerLocked()
		return false
	}

	keepFrom := 0
	for keepFrom < len(h.shortSessionEnds) && endedAt.Sub(h.shortSessionEnds[keepFrom]) >= flappingWindow {
		keepFrom++
	}
	h.shortSessionEnds = append(h.shortSessionEnds[keepFrom:], endedAt)

	if len(h.shortSessionEnds) < flappingStopThreshold {
		return false
	}

	h.resetFlappingBreakerLocked()
	return true
}

// resetFlappingBreakerLocked clears the current short-session streak. The
// caller must hold h.m.
func (h *Handler) resetFlappingBreakerLocked() {
	h.shortSessionEnds = nil
}

func (h *Handler) getClock() clock {
	if h.clock != nil {
		return h.clock
	}
	return realClock{}
}

func (h *Handler) cancelFlappingTimersLocked() {
	h.flappingRetryGen++
	h.flappingSurvivalGen++
	h.flappingReconnectGen++
	if h.flappingRetryTimer != nil {
		h.flappingRetryTimer.Stop()
		h.flappingRetryTimer = nil
	}
	if h.flappingSurvivalTimer != nil {
		h.flappingSurvivalTimer.Stop()
		h.flappingSurvivalTimer = nil
	}
	if h.flappingReconnectTimer != nil {
		h.flappingReconnectTimer.Stop()
		h.flappingReconnectTimer = nil
	}
}

func (h *Handler) cancelFlappingReconnectTimerLocked() {
	h.flappingReconnectGen++
	if h.flappingReconnectTimer != nil {
		h.flappingReconnectTimer.Stop()
		h.flappingReconnectTimer = nil
	}
}

func (h *Handler) armFlappingReconnectTimerLocked() {
	h.cancelFlappingReconnectTimerLocked()

	h.flappingReconnectGen++
	gen := h.flappingReconnectGen
	client := h.client

	h.flappingReconnectTimer = h.getClock().AfterFunc(flappingReconnectTimeout, func() {
		h.m.Lock()
		defer h.m.Unlock()

		if gen != h.flappingReconnectGen || !h.halfOpenAttempt || h.client != client || !h.connectedSince.IsZero() {
			return
		}

		h.log.Info().Str("network", h.network.Name).Msg("probe replacement connection timed out; circuit breaker backing off")
		h.flappingReconnectTimer = nil
		h.halfOpenAttempt = false
		h.clientState = ircStopped

		endedAt := h.getClock().Now()
		nextCooldown := min(h.flappingCooldown*2, flappingMaxCooldown)
		if nextCooldown <= 0 {
			nextCooldown = flappingInitialCooldown
		}
		h.scheduleFlappingCooldownLocked(nextCooldown, endedAt)

		if client != nil {
			go client.Quit()
		}
	})
}

func (h *Handler) handleReplacementDialError(client *ircevent.Connection, dialErr error) {
	h.m.Lock()
	defer h.m.Unlock()

	if h.client != client || !h.halfOpenAttempt || h.clientState != ircLive || !h.connectedSince.IsZero() {
		return
	}

	h.log.Error().Err(dialErr).Msg("probe replacement dial failed; scheduling cooldown")

	h.cancelFlappingReconnectTimerLocked()
	h.halfOpenAttempt = false
	h.clientState = ircStopped

	endedAt := h.getClock().Now()
	nextCooldown := min(h.flappingCooldown*2, flappingMaxCooldown)
	if nextCooldown <= 0 {
		nextCooldown = flappingInitialCooldown
	}
	h.scheduleFlappingCooldownLocked(nextCooldown, endedAt)

	if client != nil {
		go client.Quit()
	}
}

func (h *Handler) scheduleFlappingCooldownLocked(cooldown time.Duration, endedAt time.Time) {
	h.cancelFlappingTimersLocked()
	h.flappingRetryGen++
	gen := h.flappingRetryGen
	h.flappingCooldown = cooldown
	h.flappingRetryAt = endedAt.Add(cooldown)

	h.log.Info().
		Dur("cooldown", cooldown).
		Time("retry_at", h.flappingRetryAt).
		Msg("circuit breaker open; scheduled half-open retry")

	h.flappingRetryTimer = h.getClock().AfterFunc(cooldown, func() {
		h.tryHalfOpenReconnect(gen)
	})
}

func (h *Handler) tryHalfOpenReconnect(gen uint64) {
	connectGen, err := h.claimConnect(gen)
	if err != nil {
		return
	}

	h.log.Info().Str("network", h.GetNetwork().Name).Msg("circuit breaker entering half-open state; attempting reconnect")
	go func() {
		if h.halfOpenDone != nil {
			defer h.halfOpenDone()
		}
		var err error
		if h.runFn != nil {
			err = h.runFn()
		} else {
			err = h.connect(connectGen)
		}
		if err != nil {
			if errors.Is(err, connectionInProgress) || errors.Is(err, clientManuallyDisconnected) {
				return
			}
			h.log.Error().Err(err).Str("network", h.GetNetwork().Name).Msg("half-open reconnect failed to run")
			h.m.Lock()
			if h.connectGen == connectGen && h.halfOpenAttempt && (h.clientState == ircStopped || h.clientState == ircConnecting) {
				h.clientState = ircStopped
				h.halfOpenAttempt = false
				nextCooldown := min(h.flappingCooldown*2, flappingMaxCooldown)
				if nextCooldown <= 0 {
					nextCooldown = flappingInitialCooldown
				}
				h.scheduleFlappingCooldownLocked(nextCooldown, h.getClock().Now())
			}
			h.m.Unlock()
		}
	}()
}

func (h *Handler) onHalfOpenSurvived(gen uint64) {
	h.m.Lock()
	defer h.m.Unlock()

	if gen != h.flappingSurvivalGen || !h.halfOpenAttempt || h.clientState != ircLive {
		return
	}

	h.log.Info().Str("network", h.network.Name).Msg("half-open probe survived >30s; circuit breaker reset to closed")
	h.halfOpenAttempt = false
	h.flappingCooldown = flappingInitialCooldown
	h.flappingRetryAt = time.Time{}
	h.cancelFlappingTimersLocked()
	h.resetFlappingBreakerLocked()
	h.clearConnectErrorLocked("connection flapping")
}

func (h *Handler) clearConnectErrorLocked(substr string) {
	if len(h.connectionErrors) == 0 {
		return
	}
	filtered := make([]string, 0, len(h.connectionErrors))
	for _, err := range h.connectionErrors {
		if !strings.Contains(err, substr) {
			filtered = append(filtered, err)
		}
	}
	h.connectionErrors = filtered
}

// onNotice handles NOTICE events
func (h *Handler) onNotice(msg ircmsg.Message) {
	if h.identifiersEqual(msg.Nick(), "NickServ") {
		h.handleNickServ(msg)
		return
	}

	// a NOTICE from an invite bot while a channel is still awaiting its
	// invite is a rejection, not the invite itself (that arrives as INVITE)
	h.handleInviteResponse(msg)
}

// handleNickServ is called from NOTICE events
func (h *Handler) handleNickServ(msg ircmsg.Message) {
	h.log.Trace().Interface("msg_params", msg.Params).Msg("NOTICE from nickserv")

	if len(msg.Params) < 2 {
		return
	}

	h.m.RLock()
	expectingReply := h.identifyOutstanding && !h.authenticated && !h.saslauthed && h.network.Auth.NickServEnabled()
	h.m.RUnlock()
	if !expectingReply {
		h.retryIdentifyEarly()
		return
	}

	// You're now logged in as test-bot
	// Password accepted - you are now recognized.
	if contains(msg.Params[1], "you're now logged in as", "password accepted", "you are now recognized", "you are now identified", "you are already logged in") {
		h.log.Debug().Interface("msg_params", msg.Params).Msg("NOTICE nickserv logged in")
		h.setAuthenticated()
		return
	}

	// The bare IDENTIFY cannot succeed on this network: either NickServ does not
	// know the nick we are connected as (it is not the account and has not been
	// grouped to it), or it wants the account spelled out. Both are fixed by the
	// account-qualified form, so retry once with it before treating anything as
	// terminal. Evaluated ahead of the failure branches below, which would
	// otherwise stop the network on the very notices that make escalation the
	// right move.
	if h.shouldEscalateIdentify(msg.Params[1]) {
		h.escalateIdentify()

		h.log.Debug().Str("notice", msg.Params[1]).Msg("nickserv rejected bare identify, retrying with account")

		h.NickServIdentify()
		return
	}

	if contains(msg.Params[1],
		"Invalid account credentials",
		"Authentication failed: Invalid account credentials",
		"password incorrect",
		"invalid password for", // atheme
	) {
		h.addConnectError(h.badCredentialsError())
		h.log.Error().Msg("NickServ: authentication failed - bad account credentials")

		h.unlearnIdentifyForm()

		h.stateMachine.OnError("nickserv authentication failed: bad credentials")

		// stop network and notify user
		h.Stop()
		return
	}

	if contains(msg.Params[1],
		"Account does not exist",
		"Authentication failed: Account does not exist",
		"isn't registered.",            // Nick ANICK isn't registered
		"is not a registered nickname", // atheme
	) {
		if h.identifiersEqual(h.CurrentNick(), h.PreferredNick()) {
			h.addConnectError("authentication failed: account does not exist")

			h.unlearnIdentifyForm()

			h.stateMachine.OnError("nickserv authentication failed: account does not exist")

			// stop network and notify user
			h.Stop()
			return
		}
	}

	if contains(msg.Params[1],
		"This nickname is registered and protected",
		"please choose a different nick",
		"choose a different nick",
	) {
		if h.identifyLost() {
			h.log.Debug().Msg("NickServ greeted us long after our IDENTIFY, sending it again")
			h.NickServIdentify()
			return
		}

		h.authenticate()

		h.m.Lock()
		h.failedNickServAttempts++
		attempts := h.failedNickServAttempts
		h.m.Unlock()

		if attempts >= 3 {
			h.log.Warn().Int("attempt", attempts).Msg("NickServ failed login attempts")
			h.addConnectError("authentication failed: nick in use and not authenticated")

			h.stateMachine.OnError("nickserv authentication failed: nick in use")

			// stop network and notify user
			h.Stop()
		}
	}
}

func (h *Handler) getClient() *ircevent.Connection {
	h.m.RLock()
	defer h.m.RUnlock()
	return h.client
}

// usesBouncer reports whether the network is configured to use a bouncer.
func (h *Handler) usesBouncer() bool {
	h.m.RLock()
	defer h.m.RUnlock()
	return h.network.UseBouncer
}

// botModeConfig returns whether bot mode is enabled and the negotiated bot-mode char.
func (h *Handler) botModeConfig() (bool, string) {
	h.m.RLock()
	defer h.m.RUnlock()
	return h.network.BotMode, h.botModeChar
}

func (h *Handler) setBotModeChar(char string) {
	h.m.Lock()
	defer h.m.Unlock()
	h.botModeChar = char
}

func (h *Handler) Send(command string, params ...string) error {
	if client := h.getClient(); client != nil {
		return client.Send(command, params...)
	} else {
		return clientDisconnected
	}
}

// botModeSupported checks if IRCv3 Bot Mode is supported by the server
// See https://ircv3.net/specs/extensions/bot-mode
func (h *Handler) botModeSupported() bool {
	client := h.getClient()
	if client == nil {
		return false
	}

	char := client.ISupport()["BOT"]
	h.setBotModeChar(char)

	return char != ""
}

// setBotMode attempts to set Bot Mode on ourselves
// See https://ircv3.net/specs/extensions/bot-mode
func (h *Handler) setBotMode() {
	client := h.getClient()
	if client == nil {
		return
	}

	_, char := h.botModeConfig()
	client.Send("MODE", h.CurrentNick(), "+"+char)
}

// authenticate sends NickServIdentify if not authenticated
func (h *Handler) authenticate() {
	h.m.RLock()
	authenticated := h.authenticated
	saslauthed := h.saslauthed
	identifyOutstanding := h.identifyOutstanding
	nickServEnabled := h.network.Auth.NickServEnabled()
	h.m.RUnlock()

	switch {
	case authenticated || saslauthed:
		h.setAuthenticated()
	case identifyOutstanding:
		return
	case nickServEnabled:
		h.log.Trace().Msg("sending NickServ identify")
		h.NickServIdentify()
	default:
		h.setAuthenticated()
	}
}

// handleLoggedIn handles RPL_LOGGEDIN (900):
// <nick> <nick>!<user>@<host> <account> :You are now logged in as <account>
//
// The source of a numeric is the server, not a nick, so the target has to be
// read from the parameters.
func (h *Handler) handleLoggedIn(m ircmsg.Message) {
	if len(m.Params) < 3 {
		return
	}

	if !h.isOurCurrentNick(m.Params[0]) {
		return
	}

	h.log.Debug().Str("event", "900").Str("account", m.Params[2]).Msg("logged in")

	h.setAuthenticated()
}

func (h *Handler) handleWelcome(client *ircevent.Connection, msg ircmsg.Message) {
	if len(msg.Params) < 1 {
		return
	}

	h.m.Lock()
	if h.client != client {
		h.m.Unlock()
		return
	}
	h.currentNick = msg.Params[0]
	// CASEMAPPING is per connection and every 005 follows 001, so the welcome is
	// where it resets. A disconnect is not enough: irc-go runs no disconnect
	// callback for a connection that drops before end-of-MOTD, and the retry
	// would otherwise inherit that attempt's 005.
	h.caseMapping = ircCaseMappingRFC1459
	h.m.Unlock()

	h.refreshInviteCommands()
}

func (h *Handler) handleISupport(client *ircevent.Connection, msg ircmsg.Message) {
	if len(msg.Params) < 3 {
		return
	}

	for _, token := range msg.Params[1 : len(msg.Params)-1] {
		if token == "-CASEMAPPING" {
			h.setCaseMapping(client, ircCaseMappingRFC1459)
			return
		}

		name, value, found := strings.Cut(token, "=")
		if name != "CASEMAPPING" {
			continue
		}

		caseMapping, supported := parseIRCCaseMapping(value)
		if !found || !supported {
			h.log.Warn().Str("case_mapping", value).Msg("unsupported IRC CASEMAPPING, using ascii comparisons")
			caseMapping = ircCaseMappingASCII
		}

		h.setCaseMapping(client, caseMapping)
		return
	}
}

// handleSASLSuccess we get here early so set saslauthed before we hit onConnect
func (h *Handler) handleSASLSuccess(_ ircmsg.Message) {
	h.m.Lock()
	h.saslauthed = true
	h.identifyOutstanding = false
	h.m.Unlock()
}

// handleBanned handles ERR_YOUREBANNEDCREEP (465): the server has refused us with
// a K-Line/G-Line ban and will close the link. This is a definitive, network-wide
// rejection, so we surface the ban reason and STOP the network rather than letting
// it reconnect - reconnecting cannot help and typically deepens the ban (the
// example G-Line is literally "reconnect loop").
func (h *Handler) handleBanned(msg ircmsg.Message) {
	// the ban reason is the trailing parameter, e.g.
	//   465 <nick> :You are not welcome on this network. G-Lined: reconnect loop.
	reason := ""
	if n := len(msg.Params); n > 0 {
		reason = strings.TrimSpace(msg.Params[n-1])
	}

	errMsg := "banned from network"
	if reason != "" {
		errMsg = fmt.Sprintf("banned from network: %s", reason)
	}

	h.log.Error().Str("reason", reason).Msg("banned from network (465)")

	h.addConnectError(errMsg)
	h.stateMachine.OnError(errMsg)

	// stop the network: reconnecting is futile and can worsen the ban
	h.Stop()
}

func (h *Handler) handleSASLFail(_ ircmsg.Message) {
	h.addConnectError("authentication failed: SASL negotiation failed")
	h.stateMachine.OnError("sasl authentication failed")

	h.m.Lock()
	h.saslauthed = false
	h.m.Unlock()

	h.Stop()
}

// setAuthenticated sets the states for authenticated, connectionErrors, failedNickServAttempts
// and then notifies the state machine which handles invite commands and joining channels
func (h *Handler) setAuthenticated() {
	h.m.Lock()
	alreadyAuthenticated := h.authenticated
	h.identifyOutstanding = false
	if !alreadyAuthenticated {
		h.authenticated = true
		h.connectionErrors = []string{}
		h.failedNickServAttempts = 0

		// remember the form that worked so the next connect starts on it
		h.identifyFormLearned = h.identifyAttempt
	}
	h.m.Unlock()

	// Notify state machine - it will handle joining channels and invite commands
	h.stateMachine.OnAuthenticated()
}

// send invite commands if not empty
func (h *Handler) inviteCommand() {
	if h.network.InviteCommand != "" {
		h.log.Trace().Msg("on connect invite command not empty: send connect commands")
		if err := h.sendConnectCommands(h.network.InviteCommand); err != nil {
			h.log.Error().Stack().Err(err).Str("command", h.network.InviteCommand).Msg("error sending connect command")
			return
		}
	}
}

func contains(s string, substr ...string) bool {
	s = strings.ToLower(s)
	for _, c := range substr {
		c = strings.ToLower(c)
		if strings.Contains(s, c) {
			return true
		} else if c == s {
			return true
		}
	}
	return false
}

// onNick handles NICK events
func (h *Handler) onNick(client *ircevent.Connection, msg ircmsg.Message) {
	// NICK <newnick>
	if len(msg.Params) < 1 {
		return
	}

	oldNick := msg.Nick()
	newNick := msg.Params[0]
	h.log.Trace().Str("event", "NICK").Str("old_nick", oldNick).Str("new_nick", newNick).Msg("user changed nick")

	// irc-go updates CurrentNick before invoking client callbacks. The handler's
	// shadow still has the old value, so accepting either side makes this robust
	// to callback ordering while excluding unrelated users' nick changes.
	h.m.Lock()
	ours := h.client == client && (h.isOurCurrentNickLocked(oldNick) || h.isOurCurrentNickLocked(newNick))
	regained := false
	nickLoop := false
	if ours {
		h.currentNick = newNick
		// an IDENTIFY sent as the old nick says nothing about this one, and while it
		// stays unanswered authenticate would send no new one
		h.resetIdentifyForm()

		// a nick edited in the config is acknowledged before SetNetwork lands, so
		// it would otherwise look like being moved off the nick
		requested := h.requestedNick != "" && h.caseMapping.equal(newNick, h.requestedNick)
		if requested {
			h.requestedNick = ""
		}

		wasPreferred := h.caseMapping.equal(oldNick, h.network.Nick)
		isPreferred := h.caseMapping.equal(newNick, h.network.Nick)
		regained = !wasPreferred && isPreferred
		if wasPreferred && !isPreferred && !requested {
			nickLoop = h.recordNickLossLocked(time.Now())
		}
	}
	h.m.Unlock()

	if !ours {
		return
	}

	if nickLoop {
		h.stopForNickLoop(oldNick)
		return
	}

	h.authenticate()

	if !regained {
		return
	}

	h.m.Lock()
	authenticated := h.authenticated || h.saslauthed
	refused := h.refusedOnFallback
	h.refusedOnFallback = nil
	h.m.Unlock()

	reconnect := false
	for key := range refused {
		if channel, found := h.channels.Get(key); found && channel.IsEnabled() {
			reconnect = true
		}
	}

	if reconnect {
		h.m.Lock()
		if h.client != client {
			h.m.Unlock()
			return
		}
		h.handlerRequestedReconnect = true
		h.m.Unlock()

		h.log.Info().Str("nick", newNick).Msg("regained nick after an invite-only refusal on a fallback nick, reconnecting")
		if h.reconnectFn != nil {
			h.reconnectFn(client)
		} else {
			client.Reconnect()
		}
		return
	}

	// unauthenticated, the channels have not started yet and join once we are
	if authenticated {
		h.retryRefusedInvites(newNick)
	}
}

// recordNickLossLocked records that we were moved off our nick and reports
// whether that happened often enough to stop the network. The caller must hold h.m.
func (h *Handler) recordNickLossLocked(at time.Time) bool {
	keepFrom := 0
	for keepFrom < len(h.nickLosses) && at.Sub(h.nickLosses[keepFrom]) >= nickLossWindow {
		keepFrom++
	}
	h.nickLosses = append(h.nickLosses[keepFrom:], at)

	return len(h.nickLosses) >= nickLossStopThreshold
}

func (h *Handler) stopForNickLoop(nick string) {
	errMsg := fmt.Sprintf("nick change loop: moved off nick %s %d times within %s; network stopped to avoid a ban. Check that the nick is registered or grouped to the NickServ account and that the password is correct", nick, nickLossStopThreshold, nickLossWindow)

	h.log.Error().Str("nick", nick).Int("losses", nickLossStopThreshold).Dur("window", nickLossWindow).Msg("nick change loop; stopping network")

	h.addConnectError(errMsg)
	h.stateMachine.OnError(errMsg)
	h.Stop()
}

// retryRefusedInvites requests again the invites a bot refused for another nick.
// A reconnect can land on a fallback nick while the server still holds the old
// connection, and bots that check the nick, like one requiring a |bot suffix,
// refuse it. Nothing else retries a refused invite once the nick is back.
func (h *Handler) retryRefusedInvites(nick string) {
	for _, channel := range h.channels.Iterator() {
		if sm := channel.StateMachine(); sm != nil {
			sm.RetryRefusedInvite(nick)
		}
	}
}

func (h *Handler) onKick(msg ircmsg.Message) {
	// KICK <channel> <nick> [<reason>]
	if len(msg.Params) < 2 {
		return
	}

	nick := msg.Nick()
	channelName := msg.Params[0]
	affectedNick := msg.Params[1]
	reason := strings.Join(msg.Params[2:], " ")
	h.log.Trace().Str("event", "KICK").Str("nick", affectedNick).Str("kicked_by", nick).Str("channel", channelName).Str("reason", reason).Msg("kicked from channel")

	if !h.isOurCurrentNick(affectedNick) {
		return
	}

	ircChannel, _, found := h.getChannel(channelName)
	if !found {
		return
	}

	if sm := ircChannel.StateMachine(); sm != nil {
		sm.OnKicked(affectedNick, nick, reason)
	}
	// TODO set again or swap?
	//h.channels.Swap(channelName, ircChannel)
}

func (h *Handler) broadcastEvent(event string, data any) {
	bytes, err := json.Marshal(data)
	if err != nil {
		h.log.Error().Stack().Err(err).Msg("error marshalling data")
		return
	}

	h.sse.Publish(EventStreamKey, &sse.Event{
		Event: []byte(event),
		Data:  bytes,
	})
}

func (h *Handler) broadcastMessage(msg domain.IrcMessage) {
	h.sse.Publish(EventStreamKey, &sse.Event{
		Event: []byte("PRIVMSG"),
		Data:  msg.Bytes(),
	})
}

// onPrivMessage handles PRIVMSG events
func (h *Handler) onPrivMessage(msg ircmsg.Message) {
	if len(msg.Params) < 2 {
		return
	}
	// parse announce
	nick := msg.Nick()
	target := msg.Params[0]
	message := msg.Params[1]

	if message == "CLIENTINFO" {
		return
	}

	if h.isOurCurrentNick(target) {
		// this is a DM - possibly an invite bot answering our invite command
		h.log.Debug().Str("direct-message", target).Str("from-nick", nick).Str("msg", cleanMessage(message)).Msg("got direct-message")

		// a DM from an invite bot while a channel is still awaiting its invite is
		// a rejection, not the invite itself (that arrives as INVITE)
		h.handleInviteResponse(msg)

		// TODO create buffer with user/invite bot
		return
	}

	ircChannel, _, found := h.getChannel(target)
	if !found {
		if h.usesBouncer() {
			h.log.Trace().Str("channel", target).Msg("ignoring message from unmonitored bouncer channel")
			return
		}

		h.log.Error().Str("channel", target).Msg("channel not found")
		return
	}

	ircMsg, ok := ircChannel.OnMsg(msg, h.getCaseMapping())
	if !ok {
		return
	}

	// publish to SSE stream
	h.broadcastMessage(ircMsg)
}

// JoinChannels sends multiple join commands
func (h *Handler) JoinChannels() {
	h.log.Debug().Msg("Joining channels")
	for _, channel := range h.channels.Iterator() {
		if !channel.IsEnabled() {
			continue
		}

		if sm := channel.StateMachine(); sm != nil {
			sm.Start()
		} else {
			if err := h.JoinChannel(channel.Name, channel.GetPassword()); err != nil {
				h.log.Error().Stack().Err(err).Str("channel", channel.Name).Msg("error joining channel")
			}
		}
	}
}

// JoinChannel sends join command
func (h *Handler) JoinChannel(channel string, password string) error {
	params := []string{channel}
	// support channel password
	if password != "" {
		params = append(params, password)
	}

	h.log.Debug().Str("command", strings.Join(params, " ")).Msg("sending JOIN command")

	return h.Send("JOIN", params...)
}

// AddChannel registers a channel on an already-running handler and starts its
// join workflow. The Channel (and its state machine) MUST exist in h.channels
// before the JOIN is sent: otherwise the server's JOIN echo reaches handleJoin,
// finds no matching channel, and immediately parts it as "unwanted" - so a
// channel added to a live network never gets monitored until a full restart.
// Safe to call for a channel that already exists (refreshes config, starts it
// only if it is enabled and not already monitoring).
func (h *Handler) AddChannel(channel domain.IrcChannel) {
	channelName := channelMapKey(channel.Name)

	ircChannel, found := h.channels.Get(channelName)
	if !found {
		// a user-defined extra channel has no indexer announce processor
		ircChannel = NewChannel(h.log, h.GetNetwork().ID, channelName, false, false, nil)
		ircChannel.SetStateMachine(NewChannelStateMachine(ircChannel, h, ""))
		h.channels.Set(channelName, ircChannel)
	}

	ircChannel.Configure(channel.ID, channel.Enabled, channel.Password)

	if !ircChannel.IsEnabled() {
		h.log.Debug().Str("channel", channelName).Msg("channel added but disabled, not joining")
		return
	}

	if ircChannel.IsMonitoring() {
		// already joined and monitored, nothing to do
		return
	}

	h.log.Debug().Str("channel", channelName).Msg("adding and joining channel")

	if sm := ircChannel.StateMachine(); sm != nil {
		// Reset() first (mirrors UpdateChannel's re-join branch): Start() runs its
		// transition from Idle, so a channel parked in a sticky state - InviteFailed
		// or Parted, whose transition tables do not permit AwaitingInvite - is still
		// re-driven through the join workflow instead of having the transition
		// silently dropped as invalid.
		sm.Reset()
		sm.Start()
		return
	}

	if err := h.JoinChannel(ircChannel.Name, ircChannel.GetPassword()); err != nil {
		h.log.Error().Stack().Err(err).Str("channel", channelName).Msg("error joining channel")
	}
}

// RemoveChannel parts a channel on a running handler and removes it from
// tracking so it no longer counts toward network health, and voids any pending
// retry timers on its state machine.
func (h *Handler) RemoveChannel(name string) {
	channelName := channelMapKey(name)

	h.log.Debug().Str("channel", channelName).Msg("removing channel")

	if err := h.PartChannel(channelName); err != nil {
		h.log.Error().Stack().Err(err).Str("channel", channelName).Msg("error parting channel")
	}

	if ch, found := h.channels.Get(channelName); found {
		if sm := ch.StateMachine(); sm != nil {
			sm.Reset() // stop monitoring and void any pending timers
		}
	}

	h.channels.Del(channelName)
}

// UpdateChannel re-applies the persisted config (enabled, password) to an
// already-tracked channel and reconciles it on the fly - no network restart.
//   - disabled: part the channel
//   - enabled but not currently monitored (newly enabled, or a prior join failed
//     e.g. on a wrong key): (re)join with the updated config
//   - enabled and already monitored: the new config is stored for the next
//     (re)connect; we do not disrupt an active channel by re-joining
func (h *Handler) UpdateChannel(channel domain.IrcChannel) {
	channelName := channelMapKey(channel.Name)

	ircChannel, found := h.channels.Get(channelName)
	if !found {
		// not tracked yet - treat as an add
		h.AddChannel(channel)
		return
	}

	wasEnabled := ircChannel.IsEnabled()
	oldPassword := ircChannel.GetPassword()
	monitoring := ircChannel.IsMonitoring()

	ircChannel.Configure(channel.ID, channel.Enabled, channel.Password)

	enabledChanged := channel.Enabled != wasEnabled
	passwordChanged := channel.Password != oldPassword

	switch {
	case !enabledChanged && !passwordChanged:
		// nothing actionable changed

	case !channel.Enabled:
		h.log.Debug().Str("channel", channelName).Msg("channel disabled, parting")
		if err := h.PartChannel(channelName); err != nil {
			h.log.Error().Stack().Err(err).Str("channel", channelName).Msg("error parting channel")
		}
		ircChannel.ResetMonitoring()
		if sm := ircChannel.StateMachine(); sm != nil {
			sm.Reset()
		}

	case !monitoring:
		h.log.Debug().Str("channel", channelName).Msg("channel config changed, (re)joining")
		if sm := ircChannel.StateMachine(); sm != nil {
			sm.Reset()
			sm.Start()
		}

	default:
		h.log.Debug().Str("channel", channelName).Msg("channel config updated while monitoring; applied for next reconnect")
	}
}

// handleJoin listens for JOIN events. autobrr only cares about its own joins:
// if we joined a channel we don't track, part it; other users' joins are ignored
// (we don't track the channel user list).
func (h *Handler) handleJoin(msg ircmsg.Message) {
	if len(msg.Params) < 1 {
		return
	}

	channel := msg.Params[0]
	nick := msg.Nick()

	if !h.isOurCurrentNick(nick) {
		return
	}

	if _, _, found := h.getChannel(channel); !found {
		h.log.Debug().Str("channel", channel).Msg("joined unwanted channel, parting")

		if err := h.PartChannel(channel); err != nil {
			h.log.Error().Stack().Err(err).Str("channel", channel).Msg("error parting channel")
		}

		return
	}

	h.log.Info().Str("channel", channel).Msg("join channel")
}

func (h *Handler) setChannelError(channelName, errMsg string) {
	if ch, key, found := h.getChannel(channelName); found {
		ch.SetConnectionError(errMsg)
		if sm := ch.StateMachine(); sm != nil {
			sm.OnError(errMsg)
		}
		h.channels.Swap(key, ch)
	}
}

func (h *Handler) markPendingChannelErrors(errMsg string) {
	for name, channel := range h.channels.Iterator() {
		if !channel.IsEnabled() {
			continue
		}

		if channel.IsMonitoring() {
			continue
		}

		channel.SetConnectionError(errMsg)
		h.channels.Swap(name, channel)
	}
}

// handlePart listens for PART events. Only our own parts matter - other users'
// parts are ignored.
func (h *Handler) handlePart(msg ircmsg.Message) {
	if len(msg.Params) < 1 {
		return
	}

	channel := msg.Params[0]
	nick := msg.Nick()

	if !h.isOurCurrentNick(nick) {
		return
	}

	h.log.Debug().Str("channel", channel).Msg("PART channel")

	ircChannel, key, found := h.getChannel(channel)
	if !found {
		return
	}

	// clear the monitoring flag before OnParted so the Parted broadcast (and the
	// network health it carries) reflect that we left the channel
	ircChannel.ResetMonitoring()

	if sm := ircChannel.StateMachine(); sm != nil {
		sm.OnParted()
	}

	h.channels.Swap(key, ircChannel)

	h.log.Debug().Str("channel", channel).Msg("left channel")
}

// PartChannel parts/leaves channel
func (h *Handler) PartChannel(channel string) error {
	// if using bouncer we do not want to part any channels
	if h.usesBouncer() {
		h.log.Debug().Str("channel", channel).Msg("using bouncer, skipping part channel")
		return nil
	}

	h.log.Debug().Str("channel", channel).Msg("leaving channel")

	return h.Send("PART", channel)

	// TODO remove announceProcessor
}

// handleTopic listens for 332 ircevent.
func (h *Handler) handleTopic(msg ircmsg.Message) {
	if len(msg.Params) < 3 {
		return
	}
	channel := msg.Params[1]
	topic := msg.Params[2]

	h.log.Trace().Str("topic", topic).Str("channel", channel).Msg("TOPIC")

	// set topic for channel
	ircChannel, key, found := h.getChannel(channel)
	if found {
		h.log.Trace().Str("topic", topic).Str("channel", ircChannel.Name).Msg("set new channel topic")

		ircChannel.SetTopic(topic)

		h.channels.Swap(key, ircChannel)

		return
	}
}

// handleTopicChange listens for TOPIC events
func (h *Handler) handleTopicChange(msg ircmsg.Message) {
	if len(msg.Params) < 2 {
		return
	}
	channel := msg.Params[0]
	topic := msg.Params[1]

	h.log.Trace().Str("topic", topic).Str("channel", channel).Msg("TOPIC")

	// set topic for channel
	ircChannel, key, found := h.getChannel(channel)
	if found {
		h.log.Trace().Str("topic", topic).Str("channel", ircChannel.Name).Msg("set new channel topic")

		ircChannel.SetTopic(topic)

		h.channels.Swap(key, ircChannel)

		return
	}
}

// handleJoined listens for ENF OF NAMES event, this is where we know we are monitoring a channel
func (h *Handler) handleJoined(msg ircmsg.Message) {
	if len(msg.Params) < 2 {
		return
	}

	if !h.isOurEndOfNamesTarget(msg.Params[0]) {
		h.log.Trace().Interface("msg", msg).Msg("JOINED other user")
		return
	}

	// get channel
	channel := msg.Params[1]

	h.log.Debug().Str("channel", channel).Msg("JOINED")

	// check if channel is valid and if not lets part
	ircChannel, key, found := h.getChannel(channel)
	if found {
		h.m.Lock()
		delete(h.refusedOnFallback, key)
		h.m.Unlock()

		if sm := ircChannel.StateMachine(); sm != nil {
			sm.OnJoinSuccess()
		}

		//ircChannel.SetMonitoring()

		h.channels.Swap(key, ircChannel)

		h.log.Trace().Str("channel", ircChannel.Name).Msg("set monitoring")

		if ircChannel.DefaultChannel {
			h.log.Info().Str("channel", channel).Msg("monitoring channel")
		} else {
			h.log.Info().Str("channel", channel).Msg("joined extra channel")
		}

		// Notify state machine that we've joined a channel
		h.stateMachine.OnChannelJoined(channel)

		return
	}
}

// sendConnectCommands sends invite commands
func parseInviteCommands(msg string) ([]string, error) {
	connectCommands := strings.Split(strings.ReplaceAll(msg, "/msg", ""), ",")

	parsedCommands := make([]string, 0)

	for _, command := range connectCommands {
		cmd := strings.TrimSpace(command)

		// if there's an extra , (comma) the command will be empty so lets skip that
		if cmd == "" {
			continue
		}

		parsedCommands = append(parsedCommands, cmd)
	}

	return parsedCommands, nil
}

// sendConnectCommands sends invite commands
func (h *Handler) sendConnectCommands(msg string) error {
	connectCommands := strings.SplitSeq(strings.ReplaceAll(msg, "/msg", ""), ",")

	for command := range connectCommands {
		cmd := strings.TrimSpace(command)

		// if there's an extra , (comma) the command will be empty so lets skip that
		if cmd == "" {
			continue
		}

		if strings.HasPrefix(cmd, "/sleep") {
			_, duration, ok := strings.Cut(cmd, " ")
			if !ok {
				h.log.Warn().Str("command", cmd).Msg("sleep command missing duration")
				continue
			}
			secs, err := strconv.Atoi(strings.TrimSpace(duration))
			if err != nil {
				h.log.Error().Err(err).Str("command", cmd).Msg("error parsing sleep command")
				continue
			}
			h.log.Debug().Int("seconds", secs).Str("command", cmd).Msg("sleeping")
			time.Sleep(time.Duration(secs) * time.Second)
			continue
		}

		h.log.Debug().Str("command", cmd).Msg("sending connect command")

		params := strings.SplitN(cmd, " ", 2)

		if err := h.Send("PRIVMSG", params...); err != nil {
			h.log.Error().Err(err).Str("command", cmd).Msg("error handling connect command")
			return err
		}

		// TODO RETRY if error or not successful

		time.Sleep(1 * time.Second)
	}

	return nil
}

// handleInvite listens for INVITE events
func (h *Handler) handleInvite(msg ircmsg.Message) {
	if len(msg.Params) < 2 {
		return
	}
	if !h.isOurCurrentNick(msg.Params[0]) {
		return
	}

	// get channel
	channel := msg.Params[1]
	nick := msg.Nick()

	h.log.Trace().Str("nick", nick).Str("channel", channel).Msg("INVITE to join")
	h.log.Debug().Str("nick", nick).Str("channel", channel).Msg("INVITE, joining")

	ircChannel, _, found := h.getChannel(channel)
	if !found {
		h.log.Trace().Str("nick", nick).Str("channel", channel).Msg("invite to join unwanted channel, skipping")
		return
	}

	if sm := ircChannel.StateMachine(); sm != nil {
		sm.OnInvite(nick)
		return
	}

	if err := h.Send("JOIN", channel); err != nil {
		h.log.Error().Stack().Err(err).Str("channel", channel).Msg("error handling join")
	}
}

// joinErrorReason maps a JOIN-error numeric to a short human-readable cause.
var joinErrorReason = map[string]string{
	ircevent.ERR_CHANNELISFULL:  "channel is full (+l)",
	ircevent.ERR_INVITEONLYCHAN: "channel is invite-only (+i)",
	ircevent.ERR_BANNEDFROMCHAN: "banned from channel (+b)",
	ircevent.ERR_BADCHANNELKEY:  "wrong or missing channel password (+k)",
	ircevent.ERR_NEEDREGGEDNICK: "must be identified with services to join (+r)",
}

// handleJoinError handles the IRC error numerics for a failed JOIN and surfaces
// the failure on the specific channel immediately, instead of leaving it in
// Joining until the join timeout fires. Covers 471 (full), 473 (invite-only),
// 474 (banned), 475 (bad key) and 477 (need registered nick).
func (h *Handler) handleJoinError(msg ircmsg.Message) {
	if len(msg.Params) < 2 {
		return
	}

	channel := msg.Params[1]

	// the server's trailing text (e.g. "Cannot join channel (+k)"), if present
	serverReason := ""
	if len(msg.Params) > 2 {
		serverReason = msg.Params[len(msg.Params)-1]
	}

	cause := joinErrorReason[msg.Command]
	if cause == "" {
		cause = "join rejected"
	}

	errMsg := fmt.Sprintf("could not join %s: %s", channel, cause)
	if serverReason != "" {
		errMsg = fmt.Sprintf("%s (%s)", errMsg, serverReason)
	}

	h.log.Warn().Str("channel", channel).Str("numeric", msg.Command).Str("reason", serverReason).Msg("channel join rejected")

	if _, key, found := h.getChannel(channel); found && msg.Command == ircevent.ERR_INVITEONLYCHAN {
		h.m.Lock()
		if !h.caseMapping.equal(msg.Params[0], h.network.Nick) {
			if h.refusedOnFallback == nil {
				h.refusedOnFallback = map[string]bool{}
			}
			h.refusedOnFallback[key] = true
		}
		h.m.Unlock()
	}

	// A JOIN rejection is channel-scoped: record it on the channel (deduped and
	// cleared when the channel recovers) and let it gate network health via the
	// channel. It must NOT go into the network-level connectionErrors bucket, which
	// is reserved for genuine network-wide failures (NickServ/SASL auth) and is only
	// cleared on a successful (re)authentication - routing per-channel join errors
	// there leaks them (they never clear on a no-auth network, and survive channel
	// recovery, misrepresenting a healthy network as carrying stale errors).
	h.setChannelError(channel, errMsg)
	h.stateMachine.OnChannelError(channel, errMsg)
}

// handleErrNoSuchNick listens for ircevent.ERR_NOSUCHNICK events
func (h *Handler) handleErrNoSuchNick(msg ircmsg.Message) {
	if len(msg.Params) < 2 {
		return
	}

	// get channel
	nick := msg.Params[1]

	h.log.Debug().Str("nick", nick).Msg("no such nick")

	if h.identifiersEqual(nick, "NickServ") {
		h.handleNickServAbsent()
	}

	for _, channel := range h.channels.Iterator() {
		if !channel.IsEnabled() {
			continue
		}

		if h.identifiersEqual(inviteBotNick(channel.InviteCommand()), nick) {
			h.log.Debug().Str("nick", nick).Msg("no such nick, sending invite command")

			// start retry loop of invite command here
			if sm := channel.StateMachine(); sm != nil {
				sm.OnNoSuchNick(nick)
			}
		}
	}
}

// inviteBotNick returns the nick an invite command is sent to: its first
// whitespace-delimited token (sendInviteCommand PRIVMSGs that token). Matching
// the exact token with the server's case mapping - rather than a
// prefix of the whole command - avoids parking a channel on a message from an
// unrelated bot whose nick merely prefixes the real bot's (e.g. "voy" vs
// "voyager", or "voyager" vs an invite command starting "voyager2").
func inviteBotNick(inviteCommand string) string {
	fields := strings.Fields(inviteCommand)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// isChannelTarget reports whether an IRC message target names a channel rather
// than a user. Channels start with one of the RFC/ISUPPORT CHANTYPES prefixes.
func isChannelTarget(target string) bool {
	if target == "" {
		return false
	}
	switch target[0] {
	case '#', '&', '+', '!':
		return true
	default:
		return false
	}
}

// handleInviteResponse routes a NOTICE or DM from an invite bot to the channels
// awaiting an invite from that bot. A successful invite arrives as an INVITE
// event (or, for some trackers, a server force-join), so a plain message from the
// bot is only a *possible* rejection - not a definitive one. It is therefore NOT
// failed immediately: the channel state machine records the bot's reason and waits
// a short grace for a JOIN before concluding the request was refused (bad IRC key,
// account not registered, etc.). This avoids false-failing bots like PTP's
// Hummingbird that answer "attempting to join you" and then force-join us. See
// ChannelStateMachine.OnInviteBotResponse.
//
// The guards make this safe to call from the PRIVMSG and NOTICE hot paths: the
// message must be addressed to us directly, not to a channel (a channel announce
// is never matched - this also stops a bot that is both the announcer and the
// invite bot from tripping a sibling channel), and only channels in
// AwaitingInvite whose invite command targets this exact bot are touched, so
// ordinary bot chatter cannot raise a false error.
func (h *Handler) handleInviteResponse(msg ircmsg.Message) {
	// a direct message from the bot is addressed to our nick; a channel message
	// (announce, topic, etc.) targets the channel and must not be treated as an
	// invite reply
	if len(msg.Params) < 1 || isChannelTarget(msg.Params[0]) || !h.isOurCurrentNick(msg.Params[0]) {
		return
	}

	nick := msg.Nick()
	if nick == "" || h.identifiersEqual(nick, "NickServ") {
		return
	}

	reason := ""
	if len(msg.Params) > 0 {
		reason = strings.TrimSpace(msg.Params[len(msg.Params)-1])
	}

	for _, channel := range h.channels.Iterator() {
		if !channel.IsEnabled() {
			continue
		}

		sm := channel.StateMachine()
		if sm == nil || sm.CurrentState() != ChannelStateAwaitingInvite {
			continue
		}

		if botNick := inviteBotNick(channel.InviteCommand()); botNick == "" || !h.identifiersEqual(botNick, nick) {
			continue
		}

		errMsg := fmt.Sprintf("invite rejected by %s", msg.Nick())
		if reason != "" {
			errMsg = fmt.Sprintf("%s: %s", errMsg, reason)
		}

		h.log.Debug().Str("bot", nick).Str("channel", channel.Name).Str("reason", reason).Msg("invite bot responded; awaiting join confirmation")
		sm.OnInviteBotResponse(errMsg)
	}
}

// identifyCommand builds the NickServ IDENTIFY for the form currently selected
// for this connection, bare unless escalateIdentify has moved us to the
// account-qualified form.
func (h *Handler) identifyCommand() string {
	h.m.RLock()
	defer h.m.RUnlock()

	return h.identifyCommandLocked()
}

func (h *Handler) identifyCommandLocked() string {
	form := h.identifyAttempt
	account := h.network.Auth.Account
	password := h.network.Auth.Password

	if form == identifyFormAccount && account != "" {
		return fmt.Sprintf("IDENTIFY %s %s", account, password)
	}

	return fmt.Sprintf("IDENTIFY %s", password)
}

// NickServIdentify sends a NickServ IDENTIFY. The whole command is one trailing
// PRIVMSG parameter: split across parameters it lands past the message body,
// where every ircd discards it.
func (h *Handler) NickServIdentify() error {
	h.m.Lock()
	if h.authenticated || h.saslauthed || !h.network.Auth.NickServEnabled() {
		h.identifyOutstanding = false
		h.m.Unlock()
		return nil
	}

	command := h.identifyCommandLocked()
	h.identifyOutstanding = true
	h.identifySentAt = time.Now()
	h.m.Unlock()

	if err := h.Send("PRIVMSG", "NickServ", command); err != nil {
		h.m.Lock()
		h.identifyOutstanding = false
		h.m.Unlock()
		h.log.Error().Stack().Err(err).Msg("error identifying with nickserv")
		return err
	}

	return nil
}

const identifyLostAfter = 10 * time.Second

// identifyLost reports whether a NickServ greeting means the outstanding IDENTIFY
// will get no answer. Services greet an unidentified nick when they link, and an
// IDENTIFY sent before that link went down with the old one. A greeting soon
// after an IDENTIFY is the normal order at connect, and its answer is on the way.
func (h *Handler) identifyLost() bool {
	h.m.RLock()
	defer h.m.RUnlock()

	return h.identifyOutstanding && time.Since(h.identifySentAt) >= identifyLostAfter
}

// handleNickServAbsent schedules another IDENTIFY after the outstanding one got
// ERR_NOSUCHNICK. An ircd can accept clients before its services have linked
// (after a netsplit, or an outage the server recovers from first), and nothing
// else re-sends IDENTIFY, so without a retry the network stays unauthenticated
// until it is restarted. See https://github.com/autobrr/autobrr/issues/2770.
func (h *Handler) handleNickServAbsent() {
	h.m.Lock()
	if !h.identifyOutstanding || h.authenticated || h.saslauthed {
		h.m.Unlock()
		return
	}
	h.identifyOutstanding = false
	h.identifyRetries++
	h.identifyRetryGen++
	attempt := h.identifyRetries
	gen := h.identifyRetryGen
	if !slices.Contains(h.connectionErrors, nickServOfflineError) {
		h.connectionErrors = append(h.connectionErrors, nickServOfflineError)
	}
	h.m.Unlock()

	delay := identifyRetryDelay(attempt)

	// services can stay delinked for hours; warn once per connection, not on every retry
	event := h.log.Debug()
	if attempt == 1 {
		event = h.log.Warn()
		h.broadcastHealth()
	}
	event.Int("attempt", attempt).Dur("retry_in", delay).Msg("NickServ is not online, retrying identify")

	time.AfterFunc(delay, func() { h.retryIdentify(gen) })
}

// retryIdentifyEarly sends a scheduled identify retry now instead of waiting out
// its backoff. Any NOTICE from NickServ means services have linked again, and
// they typically greet a registered nick that has not identified as soon as they
// do, so the network authenticates within seconds of services coming back.
func (h *Handler) retryIdentifyEarly() {
	h.m.RLock()
	pending := h.identifyRetries > 0
	gen := h.identifyRetryGen
	h.m.RUnlock()

	if !pending {
		return
	}

	h.log.Debug().Msg("NickServ is back online, retrying identify")

	h.retryIdentify(gen)
}

// retryIdentify sends the IDENTIFY scheduled by handleNickServAbsent if it is
// still due. The check, the claim and the client it goes out on are taken under
// one lock, so neither another IDENTIFY nor a new connection can slip in between.
func (h *Handler) retryIdentify(gen uint64) {
	h.m.Lock()
	if !h.identifyRetryDueLocked(gen) {
		h.m.Unlock()
		return
	}
	client := h.client
	command := h.identifyCommandLocked()
	h.identifyOutstanding = true
	h.identifySentAt = time.Now()
	h.m.Unlock()

	if err := client.Send("PRIVMSG", "NickServ", command); err != nil {
		h.m.Lock()
		// a reconnect since the claim has reset it, and the new connection's own
		// IDENTIFY may be outstanding now
		if h.identifyRetryGen == gen {
			h.identifyOutstanding = false
		}
		h.m.Unlock()
		h.log.Error().Err(err).Msg("error identifying with nickserv")
	}
}

// identifyRetryDueLocked reports whether the retry scheduled as gen should still
// be sent: not superseded by a reconnect or a later miss, the network live and
// not yet authenticated, and no IDENTIFY already sent by another path.
// The caller must hold h.m.
func (h *Handler) identifyRetryDueLocked(gen uint64) bool {
	return h.identifyRetryGen == gen && h.clientState == ircLive && h.client != nil &&
		!h.identifyOutstanding && !h.authenticated && !h.saslauthed && h.network.Auth.NickServEnabled()
}

// identifyRetryDelay returns how long to wait before re-sending an IDENTIFY that
// found NickServ absent. It follows the connect retry schedule with no attempt
// limit: the connection is up, so retrying costs one PRIVMSG, while giving up
// would leave the network unauthenticated until it is restarted.
func identifyRetryDelay(attempt int) time.Duration {
	delay := connectRetryDelay
	for i := 1; i < attempt && delay < connectRetryMaxDelay; i++ {
		delay *= 2
	}

	return min(delay, connectRetryMaxDelay) + rand.N(connectRetryMaxJitter)
}

// canEscalateIdentify reports whether a failed bare IDENTIFY may be retried in
// the account-qualified form. Escalation is forward-only and happens at most
// once per connection: on services that do not support the account argument the
// retry comes back as "password incorrect", which is indistinguishable from
// genuinely bad credentials and must never drive another attempt.
func (h *Handler) canEscalateIdentify(currentNick string) bool {
	h.m.RLock()
	defer h.m.RUnlock()

	if h.authenticated || h.saslauthed || h.identifyEscalated || h.identifyAttempt != identifyFormBare {
		return false
	}

	if !h.network.Auth.NickServEnabled() || h.network.Auth.Account == "" {
		return false
	}

	// the account form resolves the same target as the bare form, so it can only
	// help when the account differs from the nick we are connected as
	return !h.caseMapping.equal(h.network.Auth.Account, currentNick)
}

// noticeAllowsIdentifyEscalation reports whether a NickServ NOTICE proves the
// bare IDENTIFY failed for a reason the account-qualified form can fix: either
// the nick we are connected as is unknown to NickServ, or NickServ wants the
// account spelled out.
func noticeAllowsIdentifyEscalation(notice string) bool {
	return contains(notice,
		"isn't registered",             // anope: Nick X isn't registered.
		"is not a registered nickname", // atheme
		"account does not exist",       // ergo
		"insufficient parameters",      // atheme with nickserv::no_nick_ownership
		"invalid parameters",           // ergo
		"help identify",                // anope, ircservices
		"syntax: identify",             // atheme, anope
	)
}

// shouldEscalateIdentify reports whether this NOTICE should move the connection
// to the account-qualified IDENTIFY form.
func (h *Handler) shouldEscalateIdentify(notice string) bool {
	return noticeAllowsIdentifyEscalation(notice) && h.canEscalateIdentify(h.CurrentNick())
}

// badCredentialsError describes a rejected password. An account-qualified
// attempt is ambiguous: the password may really be wrong, or the network may be
// running services that took the account name as the password.
func (h *Handler) badCredentialsError() string {
	h.m.RLock()
	escalated := h.identifyAttempt == identifyFormAccount
	h.m.RUnlock()

	if escalated {
		return "authentication failed: NickServ rejected the account-qualified IDENTIFY. Either the password is wrong, or this network only supports 'IDENTIFY <password>' and needs the nick grouped to the account instead"
	}

	return "authentication failed: Bad account credentials"
}

// escalateIdentify moves this connection to the account-qualified IDENTIFY form.
func (h *Handler) escalateIdentify() {
	h.m.Lock()
	h.identifyAttempt = identifyFormAccount
	h.identifyEscalated = true
	h.m.Unlock()
}

// resetSessionLocked clears what the previous session learned about our login,
// so the next one authenticates again. Stop must call it too: the old client's
// disconnect callback is ignored once Stop has replaced it.
// The caller must hold h.m.
func (h *Handler) resetSessionLocked() {
	h.authenticated = false
	h.saslauthed = false
	h.failedNickServAttempts = 0
	h.requestedNick = ""
	h.refusedOnFallback = nil
	h.handlerRequestedReconnect = false
	h.resetIdentifyForm()
}

// resetIdentifyForm starts a connection on the form that last authenticated on
// this network and re-arms escalation. Seeding from the learned form keeps a
// reconnect from re-sending a bare IDENTIFY already known to fail here; the
// escalation guards reject escalating out of the account form, so a connection
// that starts there stays there. A retry scheduled because NickServ was absent
// belongs to the old connection, so it is cancelled, its backoff starts over and
// its status is dropped until the new connection finds NickServ absent too.
// The caller must hold h.m.
func (h *Handler) resetIdentifyForm() {
	h.identifyAttempt = h.identifyFormLearned
	h.identifyEscalated = false
	h.identifyOutstanding = false
	h.identifyRetries = 0
	h.identifyRetryGen++
	h.connectionErrors = slices.DeleteFunc(h.connectionErrors, func(e string) bool { return e == nickServOfflineError })
}

// unlearnIdentifyForm drops a remembered account-qualified form once it has
// itself been rejected, so a later nick grouping or services change heals on the
// next connect instead of failing the same way forever.
func (h *Handler) unlearnIdentifyForm() {
	h.m.Lock()
	defer h.m.Unlock()

	if h.identifyAttempt == identifyFormAccount {
		h.identifyFormLearned = identifyFormBare
	}
}

// NickChange sets a new nick for our user
func (h *Handler) NickChange(nick string) error {
	h.log.Debug().Str("nick", nick).Msg("NICK change")

	h.m.Lock()
	h.requestedNick = nick
	h.m.Unlock()

	if client := h.getClient(); client != nil {
		client.SetNick(nick)
	}

	return nil
}

// CurrentNick returns our current nick set by the server
func (h *Handler) CurrentNick() string {
	h.m.RLock()
	currentNick := h.currentNick
	client := h.client
	h.m.RUnlock()

	if currentNick != "" {
		return currentNick
	}
	if client != nil {
		return client.CurrentNick()
	}

	return ""
}

// PreferredNick returns our preferred nick from settings
func (h *Handler) PreferredNick() string {
	if client := h.getClient(); client != nil {
		return client.PreferredNick()
	}

	return ""
}

// listens for MODE events
func (h *Handler) handleMode(msg ircmsg.Message) {
	h.log.Trace().Interface("msg", msg).Msg("MODE")

	// MODE <target> <modestring> [<args>...]
	if len(msg.Params) < 2 {
		return
	}

	target := msg.Params[0]
	modes := msg.Params[1]

	// if our nick is set +r (Identifies the nick as being Registered, settable by
	// services only) then we're authenticated
	if h.isOurCurrentNick(target) && modeAdds(modes, 'r') {
		h.setAuthenticated()

		return
	}

	if botModeEnabled, botModeChar := h.botModeConfig(); botModeEnabled && len(botModeChar) == 1 && h.isOurCurrentNick(target) && modeAdds(modes, botModeChar[0]) {
		h.authenticate()
	}
}

// modeAdds reports whether an IRC mode string adds the given flag: the flag
// appears in a '+' section and is not subsequently removed. This is stricter
// than a substring check, which could be tripped by an unrelated multi-char
// mode string that merely contains "+<flag>".
func modeAdds(modes string, flag byte) bool {
	adding := false
	added := false
	for i := 0; i < len(modes); i++ {
		switch modes[i] {
		case '+':
			adding = true
		case '-':
			adding = false
		case flag:
			added = adding
		}
	}
	return added
}

// listens for ERR_UMODEUNKNOWNFLAG events
func (h *Handler) handleModeUnknownFlag(_ ircmsg.Message) {
	// if Bot Mode setting failed, still try to authenticate
	h.authenticate()
}

func (h *Handler) SendMsg(channel, msg string) error {
	h.log.Debug().Str("command", msg).Msg("sending msg command")

	if err := h.Send("PRIVMSG", channel, msg); err != nil {
		h.log.Error().Stack().Err(err).Str("command", msg).Msg("error sending msg")
		return err
	}

	return nil
}

// cleanMessage irc line can contain lots of extra stuff like color so lets clean that
func cleanMessage(message string) string {
	return ircfmt.Strip(message)
}

// refuseConnect records why the network will not be connected and stops it, the same way the
// fatal failures inside the connect loop do, so the reason reaches the UI.
func (h *Handler) refuseConnect(reason string) error {
	h.log.Error().Str("reason", reason).Msg("refusing to connect")

	h.addConnectError(reason)
	h.stateMachine.OnError(reason)
	h.Stop()

	return errors.New("%s", reason)
}

func (h *Handler) addConnectError(message string) {
	h.m.Lock()
	defer h.m.Unlock()

	// dedup: a repeated identical failure (e.g. NickServ resending the same
	// "registered and protected" NOTICE several times) must not stack duplicates.
	if slices.Contains(h.connectionErrors, message) {
		return
	}

	h.connectionErrors = append(h.connectionErrors, message)
}

// clearConnectErrors drops any recorded network-level errors. It is called when
// the network reaches an operational state: a live, operational connection means
// any prior network-wide failure (a ban, a NickServ/SASL auth failure) no longer
// applies. This is the clear path for networks that never authenticate (no
// password/SASL/bot mode) and so never reach setAuthenticated, which also clears.
func (h *Handler) clearConnectErrors() {
	h.m.Lock()
	defer h.m.Unlock()

	h.connectionErrors = []string{}
}

func (h *Handler) ReportStatus(netw *domain.IrcNetworkWithHealth) {
	h.m.RLock()
	defer h.m.RUnlock()

	// only set connected and connected since if we have an active handler and connection
	if !h.network.Enabled {
		return
	}

	// Surface connection errors regardless of connection state. A network-level
	// failure (e.g. a NickServ authentication failure) drives the network into
	// Error and then Stop()s it - nilling the client and clearing connectedSince -
	// so if we only reported errors while connected, the UI would show the network
	// unhealthy with no reason at exactly the moment the reason matters. These
	// errors survive Stop()/onDisconnect and are cleared when the network next
	// reaches an operational state (clearConnectErrors) or re-authenticates.
	netw.ConnectionErrors = slices.Clone(h.connectionErrors)

	if h.client == nil {
		return
	}
	netw.Connected = h.connectedSince != time.Time{}
	netw.ConnectedSince = h.connectedSince
	if h.currentNick != "" {
		netw.CurrentNick = h.currentNick
	} else {
		netw.CurrentNick = h.client.CurrentNick()
	}
	netw.PreferredNick = h.client.PreferredNick()

	if !netw.Connected {
		return
	}

	netw.Healthy = h.computeHealthy()
}

// computeHealthy reports whether the network is healthy: the connection state
// machine is healthy AND every enabled announce (default) channel is monitoring
// without errors. Non-default channels (user-added extras) are surfaced
// per-channel and deliberately do not gate network health, so one flaky extra
// channel cannot flip the whole network red.
func (h *Handler) computeHealthy() bool {
	channelsHealthy := true

	for _, channel := range h.channels.Iterator() {
		snap := channel.Snapshot()
		if !snap.Enabled || !snap.DefaultChannel {
			continue
		}

		if !snap.Monitoring || len(snap.ConnectionErrors) > 0 {
			channelsHealthy = false
			break
		}
	}

	return h.stateMachine.IsHealthy() && channelsHealthy
}

// broadcastHealth pushes the current network-level health and connection errors to
// the UI via a HEALTH SSE event. Unlike the per-channel STATE events, this carries
// the network-wide failure reason (e.g. a NickServ authentication failure that
// stopped the whole network), so the UI can show WHY a network is unhealthy even
// when no individual channel error explains it. Called on settled network state
// transitions so the reason appears (and clears) in real time rather than only on
// the next poll.
func (h *Handler) broadcastHealth() {
	h.m.RLock()
	healthData := map[string]any{
		"network":           h.network.ID,
		"healthy":           h.computeHealthy(),
		"connection_errors": slices.Clone(h.connectionErrors),
	}
	h.m.RUnlock()

	// connected_since is deliberately omitted: it is the zero time while the network
	// is errored/stopped (exactly when this fires), which the UI would apply as a
	// bogus connection time. The periodic status poll (ReportStatus) is the source
	// of truth for connected_since.
	h.broadcastEvent("HEALTH", healthData)
}

// DetermineNetworkRestartRequired diff currentState and desiredState to determine if restart is required to reach desired state
func DetermineNetworkRestartRequired(currentState, desiredState domain.IrcNetwork) ([]string, bool) {
	restartNeeded := false
	var fieldsChanged []string

	if currentState.Server != desiredState.Server {
		restartNeeded = true
		fieldsChanged = append(fieldsChanged, "server")
	}
	if currentState.Port != desiredState.Port {
		restartNeeded = true
		fieldsChanged = append(fieldsChanged, "port")
	}
	if currentState.TLS != desiredState.TLS {
		restartNeeded = true
		fieldsChanged = append(fieldsChanged, "tls")
	}
	if currentState.TLSSkipVerify != desiredState.TLSSkipVerify {
		restartNeeded = true
		fieldsChanged = append(fieldsChanged, "tls skip verify")
	}
	if currentState.Pass != desiredState.Pass {
		restartNeeded = true
		fieldsChanged = append(fieldsChanged, "pass")
	}
	if currentState.InviteCommand != desiredState.InviteCommand {
		restartNeeded = true
		fieldsChanged = append(fieldsChanged, "invite command")
	}
	if currentState.UseBouncer != desiredState.UseBouncer {
		restartNeeded = true
		fieldsChanged = append(fieldsChanged, "use bouncer")
	}
	if currentState.BouncerAddr != desiredState.BouncerAddr {
		restartNeeded = true
		fieldsChanged = append(fieldsChanged, "bouncer addr")
	}
	if currentState.BotMode != desiredState.BotMode {
		restartNeeded = true
		fieldsChanged = append(fieldsChanged, "bot mode")
	}
	if currentState.UseProxy != desiredState.UseProxy {
		restartNeeded = true
		fieldsChanged = append(fieldsChanged, "use proxy")
	}
	if currentState.ProxyId != desiredState.ProxyId {
		restartNeeded = true
		fieldsChanged = append(fieldsChanged, "proxy id")
	}
	if currentState.Auth.Mechanism != desiredState.Auth.Mechanism {
		restartNeeded = true
		fieldsChanged = append(fieldsChanged, "auth mechanism")
	}
	if currentState.Auth.Account != desiredState.Auth.Account {
		restartNeeded = true
		fieldsChanged = append(fieldsChanged, "auth account")
	}
	if currentState.Auth.Password != desiredState.Auth.Password {
		restartNeeded = true
		fieldsChanged = append(fieldsChanged, "auth password")
	}

	return fieldsChanged, restartNeeded
}

type SSEMsg map[string]any

func (m SSEMsg) MustBytes() []byte {
	b, _ := json.Marshal(m)
	return b
}

func (m SSEMsg) MarshalJSON() ([]byte, error) {
	return json.Marshal(m)
}
