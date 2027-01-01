// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

//go:build irc_integration_test

package irc_test

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/test/irc/harness"
	"github.com/autobrr/autobrr/test/irc/ircd"

	"github.com/stretchr/testify/require"
)

// TestConnectJoinAnnounce is the vertical-slice smoke test: a None-auth network
// connects to the in-process server, joins a channel, and an announcer's line is
// parsed into a release. It proves the whole pipeline end to end over a socket.
func TestConnectJoinAnnounce(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#test", ircd.Announcer("announcer"))

	def := harness.MinimalDefinition("test", "#test", "announcer")

	network := domain.IrcNetwork{
		ID:       1,
		Name:     "Test",
		Enabled:  true,
		Server:   srv.Host(),
		Port:     srv.Port(),
		Nick:     "autobrr",
		Auth:     domain.IRCAuth{Mechanism: domain.IRCAuthMechanismNone},
		Channels: []domain.IrcChannel{{Name: "#test", Enabled: true}},
	}

	inst := harness.Start(t, network, []*domain.IndexerDefinition{def})

	inst.WaitForMonitoring("#test", 10*time.Second)

	var status domain.IrcNetworkWithHealth
	inst.Handler.ReportStatus(&status)
	require.True(t, status.Connected, "a registered network must report connected")
	require.False(t, status.ConnectedSince.IsZero())

	srv.Announce("#test", "announcer", "New torrent: Some.Release.2024.1080p.BluRay.x264-GRP in Movies")

	rls, ok := inst.Releases.Wait(5 * time.Second)
	require.True(t, ok, "no release produced from announce")
	require.Equal(t, "Some.Release.2024.1080p.BluRay.x264-GRP", rls.TorrentName)
}

// TestStopThenRunRejoins covers https://github.com/autobrr/autobrr/issues/2760: a
// network restart (Stop then Run, as RestartNetwork does) must rejoin its channels.
// The old connection's disconnect callback fires after the new Run has started, so
// a Stop that left the network state machine in FullyOperational rejected the new
// connection's Connected transition and the channel stayed Idle.
func TestStopThenRunRejoins(t *testing.T) {
	tests := []struct {
		name    string
		auth    domain.IRCAuth
		account bool
		restart func(inst *harness.Instance, defs []*domain.IndexerDefinition) error
	}{
		{
			name: "none stop and run",
			auth: harness.None(),
			restart: func(inst *harness.Instance, _ []*domain.IndexerDefinition) error {
				inst.Handler.Stop()
				return inst.Handler.Run()
			},
		},
		{
			name: "nickserv stop and run",
			auth: harness.NickServ("autobrr", "nspass"),
			restart: func(inst *harness.Instance, _ []*domain.IndexerDefinition) error {
				inst.Handler.Stop()
				return inst.Handler.Run()
			},
		},
		{
			name: "nickserv restart",
			auth: harness.NickServ("autobrr", "nspass"),
			restart: func(inst *harness.Instance, defs []*domain.IndexerDefinition) error {
				return inst.Handler.Restart(defs)
			},
		},
		{
			name:    "sasl stop and run",
			auth:    harness.SASL("autobrr", "s3cret"),
			account: true,
			restart: func(inst *harness.Instance, _ []*domain.IndexerDefinition) error {
				inst.Handler.Stop()
				return inst.Handler.Run()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var srvOpts []ircd.Option
			if tt.account {
				srvOpts = append(srvOpts, ircd.WithAccount("autobrr", "s3cret"))
			}
			srv := ircd.New(t, srvOpts...)

			chanOpts := []ircd.ChannelOption{ircd.Announcer("ann")}
			if tt.auth.Mechanism != domain.IRCAuthMechanismNone {
				// +r only lets an authenticated client in, so rejoining proves the
				// second session logged in again
				chanOpts = append(chanOpts, ircd.RegisteredOnly())
			}
			srv.AddChannel("#chan", chanOpts...)

			defs := harness.Defs(harness.MinimalDefinition("chan", "#chan", "ann"))
			net := harness.Network(srv, "autobrr", tt.auth, harness.Channel("#chan"))

			inst := harness.Start(t, net, defs)
			inst.WaitForMonitoring("#chan", 10*time.Second)
			inst.WaitForHealthy(10 * time.Second)

			since := inst.StateCount("#chan")

			require.NoError(t, tt.restart(inst, defs))

			inst.WaitForStateSince("#chan", "Monitoring", since, 10*time.Second)

			srv.Announce("#chan", "ann", "New torrent: Some.Release.2024.1080p.BluRay.x264-GRP in Movies")

			rls, ok := inst.Releases.Wait(5 * time.Second)
			require.True(t, ok, "no release produced from an announce after the restart")
			require.Equal(t, "Some.Release.2024.1080p.BluRay.x264-GRP", rls.TorrentName)
		})
	}
}

// TestBouncerWildcardEndOfNames exercises soju's wildcard 366 target. Without
// the bouncer-specific self-target handling the channel never reaches Monitoring
// and no announces can be processed.
func TestBouncerWildcardEndOfNames(t *testing.T) {
	srv := ircd.New(t, ircd.WildcardEndOfNames())
	srv.AddChannel("#bouncer", ircd.Announcer("announcer"))

	def := harness.MinimalDefinition("bouncer", "#bouncer", "announcer")
	network := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#bouncer"))
	network.UseBouncer = true

	inst := harness.Start(t, network, harness.Defs(def))
	inst.WaitForMonitoring("#bouncer", 10*time.Second)

	srv.Announce("#bouncer", "announcer", "New torrent: Bouncer.Release.2026.1080p.WEB-DL.x264-GRP in TV")
	_, ok := inst.Releases.Wait(5 * time.Second)
	require.True(t, ok, "no release produced after wildcard end-of-NAMES")
}

// TestMixedCaseSelfNickChange covers irc-go's exact source-nick comparison: the
// server may use an equivalent case variant in the NICK prefix, and autobrr must
// still track the server-selected new nick and treat it as its own afterwards.
func TestMixedCaseSelfNickChange(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#nick", ircd.Announcer("announcer"))

	def := harness.MinimalDefinition("nick", "#nick", "announcer")
	network := harness.Network(srv, "AutoBrr", harness.None(), harness.Channel("#nick"))
	inst := harness.Start(t, network, harness.Defs(def))
	inst.WaitForMonitoring("#nick", 10*time.Second)

	srv.SendNickChange("AutoBrr", "AUTOBRR", "AutoBrr_")

	require.Eventually(t, func() bool {
		return inst.Handler.CurrentNick() == "AutoBrr_"
	}, 5*time.Second, 10*time.Millisecond, "current nick did not follow the mixed-case NICK event")

	// the INVITE is routed to the new nick only and the rejoin is echoed with it,
	// so reaching Monitoring again proves both sides moved to the new nick
	chanop := srv.AddBot("chanop", nil)
	srv.Kick("#nick", "AutoBrr_", "chanop", "testing the new nick")
	inst.WaitForState("#nick", "Kicked", 5*time.Second)

	since := inst.StateCount("#nick")
	chanop.Invite("AutoBrr_", "#nick")
	inst.WaitForStateSince("#nick", "Monitoring", since, 5*time.Second)

	srv.Announce("#nick", "announcer", "New torrent: Nick.Release.2026.1080p.WEB-DL.x264-GRP in TV")
	_, ok := inst.Releases.Wait(5 * time.Second)
	require.True(t, ok, "no release produced after rejoining under the new nick")
}

// ---- auth

// TestSASLAuth verifies a SASL PLAIN login: the +r (registered-only) channel can
// only be joined once the client is authenticated, so reaching Monitoring proves
// SASL succeeded.
func TestSASLAuth(t *testing.T) {
	srv := ircd.New(t, ircd.WithAccount("autobrr", "s3cret"))
	srv.AddChannel("#sasl", ircd.RegisteredOnly(), ircd.Announcer("ann"))

	def := harness.MinimalDefinition("sasl", "#sasl", "ann")
	net := harness.Network(srv, "autobrr", harness.SASL("autobrr", "s3cret"), harness.Channel("#sasl"))

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForMonitoring("#sasl", 10*time.Second)
}

// TestNickServAuth verifies NickServ IDENTIFY: again the +r channel gates on being
// authenticated, so Monitoring proves the IDENTIFY exchange worked.
func TestNickServAuth(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#ns", ircd.RegisteredOnly(), ircd.Announcer("ann"))

	def := harness.MinimalDefinition("ns", "#ns", "ann")
	net := harness.Network(srv, "autobrr", harness.NickServ("autobrr", "nspass"), harness.Channel("#ns"))

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForMonitoring("#ns", 10*time.Second)
}

// TestBotModeAuth verifies that a network with bot mode joins once the +B echo
// arrives, whatever the login. With SASL the 900 lands before registration ends,
// so that echo finds the client already authenticated and still has to start the
// joins. NickServ answers with both a NOTICE and +r, and the second signal must
// not join again.
func TestBotModeAuth(t *testing.T) {
	tests := []struct {
		name string
		auth domain.IRCAuth
	}{
		{name: "none", auth: harness.None()},
		{name: "nickserv", auth: harness.NickServ("autobrr", "nspass")},
		{name: "sasl", auth: harness.SASL("autobrr", "s3cret")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := ircd.New(t, ircd.WithAccount("autobrr", "s3cret"), ircd.BotMode())
			srv.AddChannel("#bot", ircd.Announcer("ann"))

			def := harness.MinimalDefinition("bot", "#bot", "ann")
			net := harness.Network(srv, "autobrr", tt.auth, harness.Channel("#bot"))
			net.BotMode = true

			inst := harness.Start(t, net, harness.Defs(def))
			inst.WaitForMonitoring("#bot", 10*time.Second)
			inst.WaitForHealthy(5 * time.Second)

			time.Sleep(500 * time.Millisecond)
			require.Equal(t, 1, srv.JoinCount("#bot"), "expected a single join")
		})
	}
}

// TestNickServLoggedInAtConnect verifies that a NickServ network joins when the
// server has already logged the client in before the end of MOTD. No IDENTIFY
// goes out for a client that is logged in, so no NickServ reply starts the joins.
func TestNickServLoggedInAtConnect(t *testing.T) {
	for _, botMode := range []bool{false, true} {
		name := "plain"
		if botMode {
			name = "bot mode"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			srv := ircd.New(t, ircd.LoggedInAtConnect(), ircd.BotMode())
			srv.AddChannel("#ns", ircd.RegisteredOnly(), ircd.Announcer("ann"))

			def := harness.MinimalDefinition("ns", "#ns", "ann")
			net := harness.Network(srv, "autobrr", harness.NickServ("autobrr", "nspass"), harness.Channel("#ns"))
			net.BotMode = botMode

			inst := harness.Start(t, net, harness.Defs(def))
			inst.WaitForMonitoring("#ns", 10*time.Second)
			inst.WaitForHealthy(5 * time.Second)
		})
	}
}

// TestNickServOfflineRetriesIdentify covers https://github.com/autobrr/autobrr/issues/2770:
// an ircd can accept clients before its services link, so the first IDENTIFY gets
// a 401. The network must keep waiting to authenticate instead of failing, and
// identify and join once NickServ is back, without a restart.
func TestNickServOfflineRetriesIdentify(t *testing.T) {
	srv := ircd.New(t, ircd.NickServOffline())
	srv.AddChannel("#ns", ircd.RegisteredOnly(), ircd.Announcer("ann"))

	def := harness.MinimalDefinition("ns", "#ns", "ann")
	net := harness.Network(srv, "autobrr", harness.NickServ("autobrr", "nspass"), harness.Channel("#ns"))

	inst := harness.Start(t, net, harness.Defs(def))

	require.Eventually(t, func() bool { return srv.NickServMisses() > 0 }, 10*time.Second, 10*time.Millisecond, "IDENTIFY never reached the server")

	// give the handler time to act on the 401, then check it did not treat it as fatal
	time.Sleep(500 * time.Millisecond)

	var status domain.IrcNetworkWithHealth
	inst.Handler.ReportStatus(&status)
	require.False(t, inst.Handler.Stopped(), "a missing NickServ must not stop the network")
	require.True(t, status.Connected, "expected the network to stay connected while NickServ is offline")
	require.Equal(t, []string{"NickServ is not online: retrying identify"}, status.ConnectionErrors, "expected the wait to be reported, and not as an auth failure")

	srv.SetNickServOnline(true)

	// the first retry waits out the connect backoff: 15s plus up to 10s of jitter
	inst.WaitForMonitoring("#ns", 40*time.Second)
	inst.WaitForHealthy(5 * time.Second)
}

// TestNickServLinkRetriesIdentifyEarly verifies the network identifies as soon as
// NickServ links and greets it, instead of waiting out the retry backoff.
func TestNickServLinkRetriesIdentifyEarly(t *testing.T) {
	srv := ircd.New(t, ircd.NickServOffline())
	srv.AddChannel("#ns", ircd.RegisteredOnly(), ircd.Announcer("ann"))

	def := harness.MinimalDefinition("ns", "#ns", "ann")
	net := harness.Network(srv, "autobrr", harness.NickServ("autobrr", "nspass"), harness.Channel("#ns"))

	inst := harness.Start(t, net, harness.Defs(def))

	require.Eventually(t, func() bool { return srv.NickServMisses() > 0 }, 10*time.Second, 10*time.Millisecond, "IDENTIFY never reached the server")

	// let the handler schedule its retry before NickServ comes back
	time.Sleep(500 * time.Millisecond)

	srv.LinkNickServ()

	// well inside the 15s first retry, so only the early retry can get here
	inst.WaitForMonitoring("#ns", 5*time.Second)
	inst.WaitForHealthy(5 * time.Second)

	var status domain.IrcNetworkWithHealth
	inst.Handler.ReportStatus(&status)
	require.Empty(t, status.ConnectionErrors, "expected the status to clear once identified")
}

// TestNickServIdentifiesAfterRegainingNick replays a reconnect that lands on a
// fallback nick while the server still holds the old connection. NickServ rejects
// the bare IDENTIFY and never answers the account form, so that IDENTIFY stays
// outstanding when the client gets its nick back. The silence is an assumption:
// the logs of the outage do not show what NickServ sent.
func TestNickServIdentifiesAfterRegainingNick(t *testing.T) {
	var accountFormSent atomic.Bool
	srv := ircd.New(t, ircd.NickHeld("autobrr"), ircd.WithNickServScript(func(nick, text string) ([]string, bool) {
		switch {
		case nick == "autobrr" && text == "IDENTIFY nspass":
			return []string{"Password accepted - you are now recognized."}, true
		case nick == "autobrr":
			return nil, false
		case len(strings.Fields(text)) == 2:
			return []string{"Nick " + nick + " isn't registered."}, false
		default:
			accountFormSent.Store(true)
			return nil, false
		}
	}))
	srv.AddChannel("#ns", ircd.RegisteredOnly(), ircd.Announcer("ann"))

	def := harness.MinimalDefinition("ns", "#ns", "ann")
	net := harness.Network(srv, "autobrr", harness.NickServ("autobrr", "nspass"), harness.Channel("#ns"))

	inst := harness.Start(t, net, harness.Defs(def))

	require.Eventually(t, accountFormSent.Load, 10*time.Second, 10*time.Millisecond, "the account form of IDENTIFY never reached NickServ")

	srv.SendNickChange("autobrr_0", "autobrr_0", "autobrr")

	inst.WaitForMonitoring("#ns", 5*time.Second)
}

// TestNickServGreetingReplacesLostIdentify replays a services outage that loses
// an IDENTIFY: NickServ never answers it, and greets the nick when it links again.
func TestNickServGreetingReplacesLostIdentify(t *testing.T) {
	var identifies atomic.Int32
	srv := ircd.New(t, ircd.WithNickServScript(func(string, string) ([]string, bool) {
		if identifies.Add(1) == 1 {
			return nil, false
		}
		return []string{"Password accepted - you are now recognized."}, true
	}))
	srv.AddChannel("#ns", ircd.RegisteredOnly(), ircd.Announcer("ann"))

	def := harness.MinimalDefinition("ns", "#ns", "ann")
	net := harness.Network(srv, "autobrr", harness.NickServ("autobrr", "nspass"), harness.Channel("#ns"))

	inst := harness.Start(t, net, harness.Defs(def))

	require.Eventually(t, func() bool { return identifies.Load() == 1 }, 10*time.Second, 10*time.Millisecond, "IDENTIFY never reached NickServ")

	time.Sleep(11 * time.Second)
	srv.LinkNickServ()

	inst.WaitForMonitoring("#ns", 5*time.Second)
}

// TestNoneAuthJoinsDirectly verifies the simplest path: no auth, direct join.
func TestNoneAuthJoinsDirectly(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#none", ircd.Announcer("ann"))

	def := harness.MinimalDefinition("none", "#none", "ann")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#none"))

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForMonitoring("#none", 10*time.Second)
}

// TestBannedStopsAndSurfacesReason verifies end to end that a server ban (465
// ERR_YOUREBANNEDCREEP, e.g. a G-Line) stops the network and surfaces the ban
// reason to the UI via a network-level HEALTH event, rather than reconnecting into
// a ban loop.
func TestBannedStopsAndSurfacesReason(t *testing.T) {
	const reason = "You are not welcome on this network. G-Lined: reconnect loop."
	srv := ircd.New(t, ircd.Banned(reason))
	srv.AddChannel("#none", ircd.Announcer("ann"))

	def := harness.MinimalDefinition("none", "#none", "ann")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#none"))

	inst := harness.Start(t, net, harness.Defs(def))

	// the ban reason is surfaced at the network level...
	inst.WaitForNetworkError("G-Lined", 10*time.Second)
	// ...and the handler stops rather than reconnecting into the ban
	inst.WaitForStopped(10 * time.Second)
}

// TestBannedAtRegistrationAbortsReconnectFast verifies the fatal-error
// short-circuit of the reconnect backoff: a connect-time ban (465 sent before
// registration completes) fails Connect(), but because handleBanned already
// stopped the handler, the retry loop aborts IMMEDIATELY (returns Unrecoverable)
// instead of waiting out the 15s reconnect backoff before noticing. The reason is
// still surfaced and the handler ends stopped.
func TestBannedAtRegistrationAbortsReconnectFast(t *testing.T) {
	const reason = "You are not welcome on this network. G-Lined: reconnect loop."
	srv := ircd.New(t, ircd.BannedAtRegistration(reason))
	srv.AddChannel("#none", ircd.Announcer("ann"))

	def := harness.MinimalDefinition("none", "#none", "ann")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#none"))

	start := time.Now()
	// Run returns an error here (the connect fails fatally); AllowRunError tolerates it
	inst := harness.Start(t, net, harness.Defs(def), harness.Options{AllowRunError: true})
	elapsed := time.Since(start)

	// without the short-circuit, Run would block ~15s on the reconnect backoff
	// before the retry loop noticed the Stop()
	require.LessOrEqual(t, elapsed, 10*time.Second, "Run blocked on a fatal ban; reconnect backoff was not short-circuited")

	inst.WaitForNetworkError("G-Lined", 5*time.Second)
	require.True(t, inst.Handler.Stopped(), "handler should be stopped after a connect-time ban")
}

// ---- kick

// TestKickDoesNotRejoin verifies the deliberate policy that a kicked channel is
// NOT auto-rejoined (to avoid bans): after a KICK the channel reports Kicked and
// the server never sees a second join.
func TestKickDoesNotRejoin(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#k", ircd.Announcer("ann"))

	def := harness.MinimalDefinition("k", "#k", "ann")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#k"))

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForMonitoring("#k", 10*time.Second)

	require.Equal(t, 1, srv.JoinCount("#k"), "join count before kick")

	srv.Kick("#k", "autobrr", "chanop", "you were naughty")

	inst.WaitForState("#k", "Kicked", 10*time.Second)

	// give any (unwanted) rejoin attempt time to happen, then assert none did
	time.Sleep(500 * time.Millisecond)
	require.Equal(t, 1, srv.JoinCount("#k"), "kicked channel must not auto-rejoin")
}

// ---- modes

// TestChannelKeyMissingErrors verifies a +k channel joined without a key surfaces
// the specific 475 (bad key) reason on the channel instead of stalling.
func TestChannelKeyMissingErrors(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#locked", ircd.Key("s3cr3t"), ircd.Announcer("ann"))

	def := harness.MinimalDefinition("locked", "#locked", "ann")
	// channel supplies NO password -> JOIN #locked without a key -> 475
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#locked"))

	inst := harness.Start(t, net, harness.Defs(def))

	inst.WaitForState("#locked", "Error", 10*time.Second)
	require.Contains(t, inst.LastError("#locked"), "+k", "expected a +k (bad key) reason")
}

// TestChannelKeyProvidedJoins verifies supplying the channel password lets the
// +k join succeed (proves the password is sent on JOIN).
func TestChannelKeyProvidedJoins(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#locked", ircd.Key("s3cr3t"), ircd.Announcer("ann"))

	def := harness.MinimalDefinition("locked", "#locked", "ann")
	net := harness.Network(srv, "autobrr", harness.None(), harness.ChannelWithPassword("#locked", "s3cr3t"))

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForMonitoring("#locked", 10*time.Second)
}

// TestInviteOnlyWithoutInviteErrors verifies a +i channel joined directly (no
// invite command configured) surfaces the 473 reason.
func TestInviteOnlyWithoutInviteErrors(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#invonly", ircd.InviteOnly(), ircd.Announcer("ann"))

	def := harness.MinimalDefinition("invonly", "#invonly", "ann")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#invonly"))

	inst := harness.Start(t, net, harness.Defs(def))

	inst.WaitForState("#invonly", "Error", 10*time.Second)
	require.Contains(t, inst.LastError("#invonly"), "+i", "expected a +i (invite-only) reason")
}

// ---- invite

const inviteCmd = "Gatekeeper enter #inv autobrr IRCKEY"

// TestInviteAccepted verifies the happy invite path: the handler messages the
// gatekeeper, the bot INVITEs it, and it joins the +i channel.
func TestInviteAccepted(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#inv", ircd.InviteOnly(), ircd.Announcer("Gatekeeper"))
	srv.AddBot("Gatekeeper", func(b *ircd.Bot, from, text string) {
		b.Invite(from, "#inv")
	})

	def := harness.InviteDefinition("inv", "#inv", "Gatekeeper", "Gatekeeper")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#inv"))
	net.InviteCommand = inviteCmd

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForMonitoring("#inv", 15*time.Second)
}

// TestInviteRejectedParks verifies the fix from this session: a present bot that
// answers the invite command with a message (rejection) parks the channel in
// InviteFailed with the bot's reason surfaced - it does NOT keep retrying.
func TestInviteRejectedParks(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#inv", ircd.InviteOnly(), ircd.Announcer("Gatekeeper"))
	srv.AddBot("Gatekeeper", func(b *ircd.Bot, from, text string) {
		b.Notice(from, "Invalid IRCKEY - request denied")
	})

	def := harness.InviteDefinition("inv", "#inv", "Gatekeeper", "Gatekeeper")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#inv"))
	net.InviteCommand = inviteCmd

	inst := harness.Start(t, net, harness.Defs(def))

	inst.WaitForState("#inv", "InviteFailed", 15*time.Second)
	require.Contains(t, inst.LastError("#inv"), "Invalid IRCKEY", "expected the bot's rejection reason to be surfaced")
}

// TestInviteBotCaseVariantDMTarget verifies a bot DM is still recognized when
// the server uses different casing for our nick in the message target.
func TestInviteBotCaseVariantDMTarget(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#inv", ircd.InviteOnly(), ircd.Announcer("Gatekeeper"))
	srv.AddBot("Gatekeeper", func(b *ircd.Bot, from, text string) {
		b.Privmsg(strings.ToLower(from), "Invalid IRCKEY - request denied")
	})

	def := harness.InviteDefinition("inv", "#inv", "Gatekeeper", "Gatekeeper")
	net := harness.Network(srv, "AutoBrr", harness.None(), harness.Channel("#inv"))
	net.InviteCommand = inviteCmd
	net.UseBouncer = true

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForState("#inv", "InviteFailed", 15*time.Second)
}

// TestInviteBotAbsentRetries verifies the counterpart: when the gatekeeper is not
// present (no such nick), the channel keeps retrying via backoff rather than
// parking - the bot may simply not be connected yet.
func TestInviteBotAbsentRetries(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#inv", ircd.InviteOnly(), ircd.Announcer("Gatekeeper"))
	// deliberately no AddBot -> PRIVMSG to Gatekeeper yields 401 no-such-nick

	def := harness.InviteDefinition("inv", "#inv", "Gatekeeper", "Gatekeeper")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#inv"))
	net.InviteCommand = inviteCmd

	inst := harness.Start(t, net, harness.Defs(def))

	// an absent bot routes into the invite backoff loop
	inst.WaitForState("#inv", "AwaitingInviteBot", 15*time.Second)
	// and must NOT have parked in InviteFailed
	require.NotContains(t, strings.ToLower(inst.LastError("#inv")), "rejected", "absent bot must not surface a rejection error")
}

// TestInviteLateAcceptRecovers verifies a bot that first rejects (parking the
// channel) and later INVITEs it anyway still recovers - the park is not terminal.
func TestInviteLateAcceptRecovers(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#inv", ircd.InviteOnly(), ircd.Announcer("Gatekeeper"))

	// the gatekeeper rejects the invite command, parking the channel
	bot := srv.AddBot("Gatekeeper", func(b *ircd.Bot, from, text string) {
		b.Notice(from, "Invalid IRCKEY - request denied")
	})

	def := harness.InviteDefinition("inv", "#inv", "Gatekeeper", "Gatekeeper")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#inv"))
	net.InviteCommand = inviteCmd

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForState("#inv", "InviteFailed", 15*time.Second)

	// the gatekeeper later invites us anyway (e.g. an admin approved the request);
	// the parked channel must accept the INVITE and join
	bot.Invite("autobrr", "#inv")
	inst.WaitForMonitoring("#inv", 15*time.Second)
}

// TestInvitePositiveAckForceJoin verifies the PTP / Hummingbird flow end to end:
// the invite bot answers the invite command with a POSITIVE NOTICE ("attempting
// to join you") and the server then force-joins us. The positive message must not
// be mistaken for a rejection - the channel must reach Monitoring, and no invite
// error may be surfaced. Regression test for a bot reply being treated as a
// failure even though the join succeeds.
func TestInvitePositiveAckForceJoin(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#inv", ircd.InviteOnly(), ircd.Announcer("Gatekeeper"))
	srv.AddBot("Gatekeeper", func(b *ircd.Bot, from, text string) {
		// acknowledge positively, then force-join - like Hummingbird
		b.Notice(from, "Hello! Attempting to join you to #inv")
		b.ForceJoin(from, "#inv")
	})

	def := harness.InviteDefinition("inv", "#inv", "Gatekeeper", "Gatekeeper")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#inv"))
	net.InviteCommand = inviteCmd

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForMonitoring("#inv", 15*time.Second)
	// the whole network must report healthy (reached operational), not just the channel
	inst.WaitForHealthy(15 * time.Second)

	require.Empty(t, inst.LastError("#inv"), "a positive-ack force-join must not surface an error")
}

// TestInviteRejectThenLateForceJoinRecovers exercises the network-recovery fix end
// to end: the bot answers with a NOTICE (parking the channel in InviteFailed once
// the grace elapses with no join) and only LATER force-joins us. The channel must
// recover to Monitoring AND the network-level state machine must climb back out of
// the transient error to healthy, rather than staying stuck until a reconnect.
func TestInviteRejectThenLateForceJoinRecovers(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#inv", ircd.InviteOnly(), ircd.Announcer("Gatekeeper"))
	srv.AddBot("Gatekeeper", func(b *ircd.Bot, from, text string) {
		b.Notice(from, "Please hold, verifying your request...")
		// force-join only AFTER the grace (prod default 5s) has parked the channel
		go func() {
			time.Sleep(7 * time.Second)
			b.ForceJoin(from, "#inv")
		}()
	})

	def := harness.InviteDefinition("inv", "#inv", "Gatekeeper", "Gatekeeper")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#inv"))
	net.InviteCommand = inviteCmd

	inst := harness.Start(t, net, harness.Defs(def))

	// the bot answered but did not join in time -> parks
	inst.WaitForState("#inv", "InviteFailed", 15*time.Second)
	// the late force-join recovers the channel and the network returns to healthy
	inst.WaitForMonitoring("#inv", 15*time.Second)
	inst.WaitForHealthy(15 * time.Second)
}

// TestInviteRetriedAfterRegainingNick replays a reconnect that lands on a
// fallback nick while the server still holds the old connection, on a network
// whose invite bot refuses every nick but the configured one. The refusal parks
// the channel, and getting the nick back must request the invite again.
func TestInviteRetriedAfterRegainingNick(t *testing.T) {
	srv := ircd.New(t, ircd.NickHeld("autobrr"))
	srv.AddChannel("#inv", ircd.InviteOnly(), ircd.Announcer("Gatekeeper"))

	var requests atomic.Int32
	srv.AddBot("Gatekeeper", func(b *ircd.Bot, from, text string) {
		requests.Add(1)
		if from != "autobrr" {
			b.Notice(from, from+" is not permitted to join #inv. You must be a bot.")
			return
		}
		b.Invite(from, "#inv")
	})

	def := harness.InviteDefinition("inv", "#inv", "Gatekeeper", "Gatekeeper")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#inv"))
	net.InviteCommand = inviteCmd

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForState("#inv", "InviteFailed", 15*time.Second)

	srv.SendNickChange("autobrr_0", "autobrr_0", "autobrr")

	inst.WaitForMonitoring("#inv", 10*time.Second)
	require.EqualValues(t, 2, requests.Load(), "expected exactly one new invite request after regaining the nick")
}

// TestInviteRefusedOnOwnNickNotRetried verifies regaining the nick does not
// request again an invite the bot refused for that same nick: the refusal is
// about the credentials, and asking again only spams the bot.
func TestInviteRefusedOnOwnNickNotRetried(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#inv", ircd.InviteOnly(), ircd.Announcer("Gatekeeper"))

	var requests atomic.Int32
	srv.AddBot("Gatekeeper", func(b *ircd.Bot, from, text string) {
		requests.Add(1)
		b.Notice(from, "Invalid IRCKEY - request denied")
	})

	def := harness.InviteDefinition("inv", "#inv", "Gatekeeper", "Gatekeeper")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#inv"))
	net.InviteCommand = inviteCmd

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForState("#inv", "InviteFailed", 15*time.Second)

	srv.SendNickChange("autobrr", "autobrr", "Guest1")
	srv.SendNickChange("Guest1", "Guest1", "autobrr")

	time.Sleep(time.Second)
	require.EqualValues(t, 1, requests.Load(), "expected no new invite request for a nick the bot already refused")
	require.False(t, inst.Handler.Stopped(), "expected one lost nick to leave the network running")
}

// TestNickLossLoopStopsNetwork replays services that keep moving the client off
// its nick while irc-go keeps taking it back. Every round sends another IDENTIFY
// or invite request, and networks ban clients that do this, so the network must
// stop with a reason instead of looping until it is banned.
func TestNickLossLoopStopsNetwork(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#loop", ircd.Announcer("ann"))

	def := harness.MinimalDefinition("loop", "#loop", "ann")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#loop"))

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForMonitoring("#loop", 10*time.Second)

	for _, guest := range []string{"Guest1", "Guest2"} {
		srv.SendNickChange("autobrr", "autobrr", guest)
		srv.SendNickChange(guest, guest, "autobrr")
	}
	require.False(t, inst.Handler.Stopped(), "expected two lost nicks to leave the network running")

	srv.SendNickChange("autobrr", "autobrr", "Guest3")

	inst.WaitForNetworkError("nick change loop", 5*time.Second)
	inst.WaitForStopped(5 * time.Second)
}

// TestRequestedNickChangesDoNotStopNetwork verifies nick edits made in the
// config are not counted as losses: the server acknowledges the new nick before
// the handler holds the edited config, so it looks like being moved off the nick.
func TestRequestedNickChangesDoNotStopNetwork(t *testing.T) {
	srv := ircd.New(t)
	srv.AddChannel("#edit", ircd.Announcer("ann"))

	def := harness.MinimalDefinition("edit", "#edit", "ann")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#edit"))

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForMonitoring("#edit", 10*time.Second)

	for _, edited := range []string{"autobrr1", "autobrr2", "autobrr3"} {
		require.NoError(t, inst.Handler.NickChange(edited))
		srv.SendNickChange("autobrr", "autobrr", edited)
		require.Eventually(t, func() bool { return inst.Handler.CurrentNick() == edited }, 5*time.Second, 10*time.Millisecond)

		require.NoError(t, inst.Handler.NickChange("autobrr"))
		srv.SendNickChange(edited, edited, "autobrr")
		require.Eventually(t, func() bool { return inst.Handler.CurrentNick() == "autobrr" }, 5*time.Second, 10*time.Millisecond)
	}

	time.Sleep(time.Second)
	require.False(t, inst.Handler.Stopped(), "expected requested nick changes to leave the network running")
}

// TestReconnectsForServerJoinAfterRegainingNick replays the Norbits reconnect: the
// server joins a client to its invite-only channel only when the client connects
// on its own nick. A reconnect lands on a fallback nick while the server holds the
// old connection, the JOIN gets 473, and getting the nick back must reconnect,
// because a JOIN on the regained nick is still refused.
func TestReconnectsForServerJoinAfterRegainingNick(t *testing.T) {
	srv := ircd.New(t, ircd.NickHeld("autobrr"), ircd.JoinOnConnect("autobrr", "#auto"))
	srv.AddChannel("#auto", ircd.InviteOnly(), ircd.Announcer("ann"))

	def := harness.MinimalDefinition("auto", "#auto", "ann")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#auto"))

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForState("#auto", "Error", 15*time.Second)

	srv.SendNickChange("autobrr_0", "autobrr_0", "autobrr")

	inst.WaitForMonitoring("#auto", 30*time.Second)
	require.Equal(t, 1, srv.JoinCount("#auto"), "expected the server join at connect to be the only join")
}

// TestRegainingNickWithoutRefusalKeepsConnection verifies that getting the nick
// back reconnects only after an invite-only refusal on the fallback nick.
func TestRegainingNickWithoutRefusalKeepsConnection(t *testing.T) {
	srv := ircd.New(t, ircd.NickHeld("autobrr"))
	srv.AddChannel("#open", ircd.Announcer("ann"))

	def := harness.MinimalDefinition("open", "#open", "ann")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#open"))

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForMonitoring("#open", 10*time.Second)

	srv.SendNickChange("autobrr_0", "autobrr_0", "autobrr")

	time.Sleep(3 * time.Second)
	require.Equal(t, 1, srv.JoinCount("#open"), "expected no reconnect and no second join")
}

// TestRegainingNickAfterRefusedChannelJoinedKeepsConnection verifies that a refused
// channel that joins later, here through a server join on the fallback nick, needs
// no reconnect when the nick comes back.
func TestRegainingNickAfterRefusedChannelJoinedKeepsConnection(t *testing.T) {
	srv := ircd.New(t, ircd.NickHeld("autobrr"), ircd.JoinOnConnect("autobrr", "#auto"))
	srv.AddChannel("#auto", ircd.InviteOnly(), ircd.Announcer("ann"))

	def := harness.MinimalDefinition("auto", "#auto", "ann")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#auto"))

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForState("#auto", "Error", 15*time.Second)

	srv.ForceJoin("autobrr_0", "#auto")
	inst.WaitForMonitoring("#auto", 10*time.Second)

	srv.SendNickChange("autobrr_0", "autobrr_0", "autobrr")

	time.Sleep(3 * time.Second)
	require.Equal(t, 1, srv.JoinCount("#auto"), "expected no reconnect and no second server join")
}

// TestRegainingNickAfterRefusedChannelRemovedKeepsConnection verifies that a refused
// channel that was removed since needs no reconnect when the nick comes back.
func TestRegainingNickAfterRefusedChannelRemovedKeepsConnection(t *testing.T) {
	srv := ircd.New(t, ircd.NickHeld("autobrr"), ircd.JoinOnConnect("autobrr", "#auto"))
	srv.AddChannel("#auto", ircd.InviteOnly(), ircd.Announcer("ann"))

	def := harness.MinimalDefinition("auto", "#auto", "ann")
	net := harness.Network(srv, "autobrr", harness.None(), harness.Channel("#auto"))

	inst := harness.Start(t, net, harness.Defs(def))
	inst.WaitForState("#auto", "Error", 15*time.Second)

	inst.Handler.RemoveChannel("#auto")
	srv.SendNickChange("autobrr_0", "autobrr_0", "autobrr")

	time.Sleep(3 * time.Second)
	require.Zero(t, srv.JoinCount("#auto"), "expected no reconnect and no server join")
}
