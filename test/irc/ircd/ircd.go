// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

//go:build irc_integration_test || e2e || simulation

// Package ircd is a minimal, in-process IRC server for autobrr's integration
// tests. It implements just enough of the protocol for the ergochat/irc-go
// client (used by internal/irc) to register, authenticate (NONE / SASL PLAIN /
// NickServ), join channels, and exchange messages - plus scriptable channel
// modes (+k/+i/+r), auditorium-style hidden announcers, and virtual bots that
// stand in for tracker announcers and invite gatekeepers.
//
// It is deliberately not a conforming IRCd: it models only the behaviour the
// autobrr handler relies on, so tests can reproduce the per-tracker setups in
// irc_test.md (channel modes, invite commands, auth mechanisms) without Docker
// or an external binary.
package ircd

import (
	"fmt"
	"maps"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// serverName is the source used for server-originated messages/numerics.
const serverName = "test.ircd"

// userHost is the fixed user@host mask used in message prefixes. The handler
// only ever matches on the nick, so the mask is cosmetic.
const userHost = "test@ircd.local"

// Server is an in-process IRC server bound to an ephemeral loopback port.
type Server struct {
	tb testing.TB
	ln net.Listener

	mu       sync.Mutex
	channels map[string]*Channel // lowercase name -> channel
	bots     map[string]*Bot     // lowercase nick -> virtual bot
	conns    map[string]*conn    // lowercase nick -> registered real connection
	accounts map[string]string   // lowercase account -> password (SASL/NickServ)

	// requireValidSASL rejects SASL logins that don't match a registered account.
	// Off by default so tests that don't care about credentials just work.
	requireValidSASL   bool
	wildcardEndOfNames bool

	botMode           bool
	loggedInAtConnect bool

	// banReason, if set, makes the server reject every client with a 465
	// (ERR_YOUREBANNEDCREEP) carrying this reason and then close the link -
	// modelling a K-Line/G-Line. By default the ban is sent just AFTER the welcome
	// (in-session); banAtRegistration sends it BEFORE registration completes
	// (before 001), modelling a connect-time G-Line.
	banReason         string
	banAtRegistration bool

	// nickServOffline answers messages to NickServ with a 401 (ERR_NOSUCHNICK),
	// modelling services that have not linked to the server yet.
	nickServOffline bool
	nickServMisses  int

	// nickServScript replaces the default NickServ, which accepts every IDENTIFY.
	nickServScript NickServScript

	heldNick string // taken by a client we do not model

	joinOnConnectNick, joinOnConnectChannel string

	closed chan struct{}
	wg     sync.WaitGroup
}

// Option configures a Server at construction.
type Option func(*Server)

// WithAccount registers an account name/password usable for SASL and NickServ.
func WithAccount(name, password string) Option {
	return func(s *Server) { s.accounts[strings.ToLower(name)] = password }
}

// NickServScript answers a message to NickServ from the client on nick. It returns
// the NOTICE texts to send back and whether the client is now identified.
type NickServScript func(nick, text string) (replies []string, identified bool)

// WithNickServScript replaces the default NickServ, for services that reject or
// ignore an IDENTIFY.
func WithNickServScript(script NickServScript) Option {
	return func(s *Server) { s.nickServScript = script }
}

// NickHeld answers a NICK for nick with 433 (ERR_NICKNAMEINUSE), like a server
// that still holds the previous connection of the client. SendNickChange can
// still move a client onto it, and that ends the hold.
func NickHeld(nick string) Option {
	return func(s *Server) { s.heldNick = nick }
}

func (s *Server) nickHeld(nick string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.EqualFold(nick, s.heldNick)
}

// JoinOnConnect has the server join a client to channel when it registers as
// nick, bypassing +i, like a network that joins its users at connect. A client
// that registers on another nick and later takes nick is not joined.
func JoinOnConnect(nick, channel string) Option {
	return func(s *Server) { s.joinOnConnectNick, s.joinOnConnectChannel = nick, channel }
}

// RequireValidSASL makes SASL logins fail unless they match a registered
// account (see WithAccount). Use it to exercise the SASL-failure path.
func RequireValidSASL() Option {
	return func(s *Server) { s.requireValidSASL = true }
}

// BotMode advertises IRCv3 bot mode (BOT=B) in RPL_ISUPPORT. A client setting +B
// on itself gets the MODE echoed back like any other self MODE.
func BotMode() Option {
	return func(s *Server) { s.botMode = true }
}

// LoggedInAtConnect logs every client in to its nick before the end of MOTD and
// sets +r, like a network that identifies a client from its certificate or server
// password. NickServ never hears an IDENTIFY for such a client.
func LoggedInAtConnect() Option {
	return func(s *Server) { s.loggedInAtConnect = true }
}

// WildcardEndOfNames makes RPL_ENDOFNAMES use "*" as its target, matching the
// soju bouncer form consumed by Handler.handleJoined.
func WildcardEndOfNames() Option {
	return func(s *Server) { s.wildcardEndOfNames = true }
}

// Banned makes the server ban every client just after registration with a 465
// (ERR_YOUREBANNEDCREEP) carrying reason, then close the connection - modelling an
// in-session K-Line/G-Line. Use it to exercise the handler's ban handling.
func Banned(reason string) Option {
	return func(s *Server) { s.banReason = reason }
}

// BannedAtRegistration makes the server reject every client BEFORE registration
// completes (a 465 in place of the welcome, then close) - modelling a connect-time
// G-Line. This drives the handler's connect path, exercising the fatal-error
// short-circuit of the reconnect backoff.
func BannedAtRegistration(reason string) Option {
	return func(s *Server) { s.banReason = reason; s.banAtRegistration = true }
}

// NickServOffline starts the server with its services not linked: messages to
// NickServ get a 401 (ERR_NOSUCHNICK) until SetNickServOnline brings it back.
func NickServOffline() Option {
	return func(s *Server) { s.nickServOffline = true }
}

// SetNickServOnline links or delinks NickServ at runtime.
func (s *Server) SetNickServOnline(online bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nickServOffline = !online
}

// LinkNickServ brings NickServ online the way Anope does when it links: every
// client still on an unidentified nick gets a NOTICE asking it to identify.
func (s *Server) LinkNickServ() {
	s.mu.Lock()
	s.nickServOffline = false
	conns := maps.Clone(s.conns)
	s.mu.Unlock()

	for nick, c := range conns {
		c.sendf(":NickServ!services@%s NOTICE %s :This nickname is registered and protected. If it is your nick, type /msg NickServ IDENTIFY password. Otherwise, please choose a different nick.", serverName, nick)
	}
}

// NickServMisses returns how many messages to NickServ were answered with a 401
// while it was offline.
func (s *Server) NickServMisses() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nickServMisses
}

// missNickServ reports whether NickServ is offline, counting the miss if so.
func (s *Server) missNickServ() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.nickServOffline {
		return false
	}
	s.nickServMisses++
	return true
}

// New starts a server on 127.0.0.1:0 and registers cleanup with tb.
func New(tb testing.TB, opts ...Option) *Server {
	tb.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		tb.Fatalf("ircd: listen: %v", err)
	}

	s := &Server{
		tb:       tb,
		ln:       ln,
		channels: map[string]*Channel{},
		bots:     map[string]*Bot{},
		conns:    map[string]*conn{},
		accounts: map[string]string{},
		closed:   make(chan struct{}),
	}
	for _, o := range opts {
		o(s)
	}

	s.wg.Go(s.acceptLoop)

	tb.Cleanup(s.Close)
	return s
}

// Addr is the host:port the server is listening on.
func (s *Server) Addr() string { return s.ln.Addr().String() }

// Host is the listen host (127.0.0.1).
func (s *Server) Host() string {
	host, _, _ := net.SplitHostPort(s.Addr())
	return host
}

// Port is the ephemeral port the server bound.
func (s *Server) Port() int {
	_, p, _ := net.SplitHostPort(s.Addr())
	n, _ := strconv.Atoi(p)
	return n
}

// Close shuts the server down and drops all connections. Safe to call twice.
func (s *Server) Close() {
	select {
	case <-s.closed:
		return
	default:
		close(s.closed)
	}

	_ = s.ln.Close()

	s.mu.Lock()
	conns := make([]*conn, 0, len(s.conns))
	for _, c := range s.conns {
		conns = append(conns, c)
	}
	s.mu.Unlock()

	for _, c := range conns {
		c.close()
	}
	s.wg.Wait()
}

func (s *Server) acceptLoop() {
	for {
		nc, err := s.ln.Accept()
		if err != nil {
			return // listener closed on Close()
		}
		c := newConn(s, nc)
		s.wg.Go(c.serve)
	}
}

// ---- channels & modes ----

// Channel is a test channel with scriptable modes.
type Channel struct {
	name       string
	key        string          // +k channel key; "" = none
	inviteOnly bool            // +i
	regOnly    bool            // +r / needs a registered (authenticated) nick
	invited    map[string]bool // nicks that have been INVITE'd (lowercase)
	visible    []string        // extra names shown in NAMES (announcers/bots)
	members    map[string]*conn
	joins      int // count of successful joins (to assert (no) rejoin)
}

// JoinCount returns how many times a client has successfully joined the channel.
// Tests use it to assert that, e.g., a kicked channel is not auto-rejoined.
func (s *Server) JoinCount(channel string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ch := s.channels[strings.ToLower(channel)]; ch != nil {
		return ch.joins
	}
	return 0
}

// ChannelOption configures a channel.
type ChannelOption func(*Channel)

// Key sets the channel key (+k); joining requires the matching key.
func Key(k string) ChannelOption { return func(c *Channel) { c.key = k } }

// InviteOnly marks the channel +i; joining requires a prior INVITE.
func InviteOnly() ChannelOption { return func(c *Channel) { c.inviteOnly = true } }

// RegisteredOnly marks the channel +r; joining requires an authenticated nick.
func RegisteredOnly() ChannelOption { return func(c *Channel) { c.regOnly = true } }

// Announcer lists nick in NAMES so the joining client "sees" it present.
func Announcer(nick string) ChannelOption {
	return func(c *Channel) { c.visible = append(c.visible, nick) }
}

// HiddenAnnouncer models an auditorium (+u): the announcer is NOT listed in
// NAMES, so the client never sees it, yet its announces still reach the channel.
func HiddenAnnouncer(string) ChannelOption { return func(c *Channel) {} }

// AddChannel creates (or reconfigures) a channel.
func (s *Server) AddChannel(name string, opts ...ChannelOption) *Channel {
	s.mu.Lock()
	defer s.mu.Unlock()

	ch := &Channel{
		name:    name,
		invited: map[string]bool{},
		members: map[string]*conn{},
	}
	for _, o := range opts {
		o(ch)
	}
	s.channels[strings.ToLower(name)] = ch
	return ch
}

// Invite pre-authorises nick to join an +i channel (as if a bot INVITE'd it).
func (s *Server) Invite(nick, channel string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ch := s.channels[strings.ToLower(channel)]; ch != nil {
		ch.invited[strings.ToLower(nick)] = true
	}
}

// getOrCreateChannel returns a configured channel, auto-creating a plain
// (mode-less) one for join targets the test didn't pre-declare.
func (s *Server) getOrCreateChannel(name string) *Channel {
	key := strings.ToLower(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := s.channels[key]
	if ch == nil {
		ch = &Channel{name: name, invited: map[string]bool{}, members: map[string]*conn{}}
		s.channels[key] = ch
	}
	return ch
}

// ---- virtual bots (announcers / invite gatekeepers) ----

// Bot is a scripted virtual user. It is not a real connection: the server
// invokes OnPrivmsg when a real client messages the bot, and the bot can push
// INVITE/NOTICE/PRIVMSG back to clients via its methods.
type Bot struct {
	srv  *Server
	nick string

	// OnPrivmsg is called (on the sender's read goroutine) when a real client
	// sends this bot a PRIVMSG - e.g. an invite command. from is the sender nick.
	OnPrivmsg func(b *Bot, from, text string)
}

// AddBot registers a virtual bot nick.
func (s *Server) AddBot(nick string, onPrivmsg func(b *Bot, from, text string)) *Bot {
	b := &Bot{srv: s, nick: nick, OnPrivmsg: onPrivmsg}
	s.mu.Lock()
	s.bots[strings.ToLower(nick)] = b
	s.mu.Unlock()
	return b
}

// Invite sends an INVITE from the bot to a client for a channel, and authorises
// the join on +i channels.
func (b *Bot) Invite(nick, channel string) {
	b.srv.Invite(nick, channel)
	b.srv.sendToNick(nick, fmt.Sprintf(":%s!%s INVITE %s %s", b.nick, userHost, nick, channel))
}

// Notice sends a NOTICE from the bot to a client (e.g. an invite rejection).
func (b *Bot) Notice(nick, text string) {
	b.srv.sendToNick(nick, fmt.Sprintf(":%s!%s NOTICE %s :%s", b.nick, userHost, nick, text))
}

// Privmsg sends a PRIVMSG from the bot directly to a client.
func (b *Bot) Privmsg(nick, text string) {
	b.srv.sendToNick(nick, fmt.Sprintf(":%s!%s PRIVMSG %s :%s", b.nick, userHost, nick, text))
}

// ForceJoin has the server push a client into a channel on the bot's behalf (see
// Server.ForceJoin). It models a gatekeeper that acknowledges the invite command
// and then force-joins you, rather than sending an INVITE you must act on yourself.
func (b *Bot) ForceJoin(nick, channel string) {
	b.srv.ForceJoin(nick, channel)
}

// ---- scripting helpers used by tests ----

// Announce broadcasts a channel PRIVMSG as if fromNick (an announcer) posted it.
func (s *Server) Announce(channel, fromNick, text string) {
	ch := s.getOrCreateChannel(channel)
	s.broadcast(ch, fmt.Sprintf(":%s!%s PRIVMSG %s :%s", fromNick, userHost, ch.name, text), nil)
}

// Kick removes nick from a channel by an operator and notifies it.
func (s *Server) Kick(channel, nick, by, reason string) {
	ch := s.getOrCreateChannel(channel)
	line := fmt.Sprintf(":%s!%s KICK %s %s :%s", by, userHost, ch.name, nick, reason)
	s.broadcast(ch, line, nil)
	s.sendToNick(nick, line)

	s.mu.Lock()
	delete(ch.members, strings.ToLower(nick))
	s.mu.Unlock()
}

// SendNickChange renames a client the way a server-forced nick change does and
// sends it the NICK event, whose source may differ in case from the
// connection's current nick. Later lookups and replies use newNick.
func (s *Server) SendNickChange(nick, sourceNick, newNick string) {
	oldKey, newKey := strings.ToLower(nick), strings.ToLower(newNick)

	s.mu.Lock()
	c := s.conns[oldKey]
	if c == nil {
		s.mu.Unlock()
		return
	}
	delete(s.conns, oldKey)
	s.conns[newKey] = c
	for _, ch := range s.channels {
		if ch.members[oldKey] == c {
			delete(ch.members, oldKey)
			ch.members[newKey] = c
		}
	}
	c.setNick(newNick)
	if strings.EqualFold(newNick, s.heldNick) {
		s.heldNick = ""
	}
	s.mu.Unlock()

	c.sendf(":%s!%s NICK :%s", sourceNick, userHost, newNick)
}

// ForceJoin pushes a client into a channel as if the server joined it (a
// SAJOIN-style force-join): it adds the nick to the channel, echoes the JOIN and
// sends the NAMES reply, bypassing the +i/+k/+r gate checks. This models a
// tracker whose invite bot acknowledges the request and then has the server join
// you, instead of sending an INVITE. No-op if the nick is not a connected client.
func (s *Server) ForceJoin(nick, channel string) {
	ch := s.getOrCreateChannel(channel)

	s.mu.Lock()
	c := s.conns[strings.ToLower(nick)]
	if c == nil {
		s.mu.Unlock()
		return
	}
	ch.members[strings.ToLower(nick)] = c
	ch.joins++
	names := ch.namesList(nick)
	s.mu.Unlock()

	// echo the JOIN to the joiner (and any other members) and send NAMES, mirroring
	// conn.joinOne so the handler's RPL_ENDOFNAMES join detection fires
	s.broadcast(ch, fmt.Sprintf(":%s!%s JOIN %s", nick, userHost, ch.name), nil)
	c.sendf(":%s 353 %s = %s :%s", serverName, nick, ch.name, strings.Join(names, " "))
	c.sendf(":%s 366 %s %s :End of /NAMES list.", serverName, s.endOfNamesTarget(nick), ch.name)
}

func (s *Server) endOfNamesTarget(nick string) string {
	if s.wildcardEndOfNames {
		return "*"
	}
	return nick
}

// sendToNick delivers a raw line to a registered client by nick (no-op if the
// nick is not a connected client).
func (s *Server) sendToNick(nick, line string) {
	s.mu.Lock()
	c := s.conns[strings.ToLower(nick)]
	s.mu.Unlock()
	if c != nil {
		c.send(line)
	}
}

// broadcast delivers a raw line to every member of a channel, optionally
// excluding one connection (e.g. the sender).
func (s *Server) broadcast(ch *Channel, line string, except *conn) {
	s.mu.Lock()
	members := make([]*conn, 0, len(ch.members))
	for _, c := range ch.members {
		if c != except {
			members = append(members, c)
		}
	}
	s.mu.Unlock()

	for _, c := range members {
		c.send(line)
	}
}

func (s *Server) getBot(nick string) *Bot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bots[strings.ToLower(nick)]
}

func (s *Server) registerConn(c *conn) {
	s.mu.Lock()
	s.conns[strings.ToLower(c.getNick())] = c
	s.mu.Unlock()
}

func (s *Server) unregisterConn(c *conn) {
	key := strings.ToLower(c.getNick())

	s.mu.Lock()
	if key != "" && s.conns[key] == c {
		delete(s.conns, key)
	}
	for _, ch := range s.channels {
		delete(ch.members, key)
	}
	s.mu.Unlock()
}

// checkAccount reports whether authcid/password is acceptable for SASL.
func (s *Server) checkAccount(authcid, password string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	want, ok := s.accounts[strings.ToLower(authcid)]
	if ok {
		return want == password
	}
	// unknown account: accept unless the test demanded strict validation
	return !s.requireValidSASL
}
