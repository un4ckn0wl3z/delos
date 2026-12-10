package main

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"os"
	"sort"
	"sync"
	"time"
)

// The Discord side: one IPC connection to the Discord client on this computer (a named pipe on
// Windows, a Unix socket on macOS / Linux), frames of {opcode u32 LE, length u32 LE, JSON}.
// The same protocol the Delos desktop app speaks (app/lib/discord.dart).
//
// Everything runs in one goroutine (run): it owns the connection, so nothing needs locking
// except the wanted state the HTTP handlers write into.

const (
	opHandshake = 0
	opFrame     = 1
	opClose     = 2
	opPing      = 3
	opPong      = 4
)

// ipcConn: a connection to Discord. Poll returns (0, nil) when nothing has arrived yet.
type ipcConn interface {
	Write(b []byte) error
	Poll(buf []byte) (int, error)
	Close() error
}

// dialDiscord tries discord-ipc-0 … 9 (Discord, PTB, Canary, Vesktop…); set per platform.
var dialDiscord func() (ipcConn, error)

var errNoDiscord = errors.New("Discord is not running")

var (
	sourceTTL   = 90 * time.Second // a page that stopped reporting (closed, asleep) is forgotten
	minInterval = 4 * time.Second  // Discord allows about 5 updates per 20 s
	retryWait   = 15 * time.Second // between tries to reach a Discord that isn't running
	idleClose   = 30 * time.Second // after clearing, let go of Discord
)

// source: one browser tab of one paired Delos site.
type source struct {
	origin   string
	clientID string
	activity json.RawMessage // nil = nothing playing
	changed  time.Time       // when activity last changed (the newest change wins)
	seen     time.Time       // when the tab last reported
}

type Presence struct {
	mu      sync.Mutex
	sources map[string]*source // origin + "\x00" + tab
	remote  map[string]*source // origin → what the user plays on another device (follow.go)
	status  string             // idle · connecting · connected · notRunning
	user    string             // the Discord account (from READY)
	kick    chan struct{}
	now     func() time.Time
}

func NewPresence() *Presence {
	return &Presence{sources: map[string]*source{}, remote: map[string]*source{}, status: "idle", kick: make(chan struct{}, 1), now: time.Now}
}

// Set: what one tab is playing now (activity nil = nothing).
func (p *Presence) Set(origin, tab, clientID string, activity json.RawMessage) {
	p.mu.Lock()
	now := p.now()
	k := origin + "\x00" + tab
	s := p.sources[k]
	if s == nil {
		s = &source{origin: origin}
		p.sources[k] = s
	}
	if !bytes.Equal(s.activity, activity) || s.clientID != clientID {
		s.changed = now
	}
	s.activity, s.clientID, s.seen = activity, clientID, now
	p.mu.Unlock()
	p.poke()
}

// SetRemote: what the user plays on another device, from their server (nil = nothing).
// Only the start time moving a little (each device reports its position now and then) isn't
// a change: Discord keeps the bar steady.
func (p *Presence) SetRemote(origin, clientID string, activity json.RawMessage) {
	p.mu.Lock()
	now := p.now()
	s := p.remote[origin]
	if activity == nil {
		if s == nil {
			p.mu.Unlock()
			return
		}
		delete(p.remote, origin)
	} else {
		if s == nil {
			s = &source{origin: origin}
			p.remote[origin] = s
		}
		if s.clientID != clientID || !sameButTime(s.activity, activity) {
			s.activity, s.changed = activity, now
		}
		s.clientID, s.seen = clientID, now
	}
	p.mu.Unlock()
	p.poke()
}

// sameButTime: a and b differ at most in a start time less than 10 s apart.
func sameButTime(a, b json.RawMessage) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	var x, y map[string]any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return bytes.Equal(a, b)
	}
	// the start, and how long (end − start; -1 = no end); both taken out of the activity
	times := func(m map[string]any) (float64, float64) {
		ts, _ := m["timestamps"].(map[string]any)
		delete(m, "timestamps")
		if ts == nil {
			return -1, -1
		}
		st, _ := ts["start"].(float64)
		if end, ok := ts["end"].(float64); ok {
			return st, end - st
		}
		return st, -1
	}
	sx, lx := times(x)
	sy, ly := times(y)
	if (sx < 0) != (sy < 0) || sx-sy > 10000 || sy-sx > 10000 || lx-ly > 1000 || ly-lx > 1000 {
		return false
	}
	ex, _ := json.Marshal(x)
	ey, _ := json.Marshal(y)
	return bytes.Equal(ex, ey)
}

// Forget everything from one site (when it is unpaired).
func (p *Presence) Forget(origin string) {
	p.mu.Lock()
	delete(p.remote, origin)
	for k, s := range p.sources {
		if s.origin == origin {
			delete(p.sources, k)
		}
	}
	p.mu.Unlock()
	p.poke()
}

func (p *Presence) Status() (status, user string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status, p.user
}

func (p *Presence) setStatus(st, user string) {
	p.mu.Lock()
	if st != p.status {
		log.Printf("discord: %s", st)
	}
	p.status, p.user = st, user
	p.mu.Unlock()
}

func (p *Presence) poke() {
	select {
	case p.kick <- struct{}{}:
	default:
	}
}

// pick: the activity to show — the most recently changed one among live tabs on this computer;
// when none plays anything, what the user plays on another device (newest first).
func (p *Presence) pick() (json.RawMessage, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	var best *source
	for k, s := range p.sources {
		if now.Sub(s.seen) > sourceTTL {
			delete(p.sources, k)
			continue
		}
		if s.activity != nil && (best == nil || s.changed.After(best.changed)) {
			best = s
		}
	}
	if best == nil {
		for o, s := range p.remote {
			if now.Sub(s.seen) > sourceTTL { // the server stopped answering
				delete(p.remote, o)
				continue
			}
			if best == nil || s.changed.After(best.changed) || (s.changed.Equal(best.changed) && o < best.origin) {
				best = s
			}
		}
	}
	if best == nil {
		return nil, ""
	}
	return best.activity, best.clientID
}

// run keeps Discord showing what pick says, until stop is closed.
func (p *Presence) run(stop <-chan struct{}) {
	var (
		conn      ipcConn
		connID    string // the Application ID this connection shook hands with
		ready     bool
		user      string
		inbuf     []byte
		tmp       = make([]byte, 64<<10)
		openedAt  time.Time
		retryAt   time.Time
		sent      []byte // the activity Discord has (nil = none)
		sentOK    bool   // sent is known to be what Discord shows
		lastSend  time.Time
		compat    int // after each error, leave out one more of the newer fields (see strip)
		compatFor string
		pending   string // nonce of the last SET_ACTIVITY
	)
	drop := func(why string, wait time.Duration) {
		if conn != nil {
			conn.Close()
		}
		conn, ready, inbuf, sentOK, pending, user = nil, false, nil, false, "", ""
		retryAt = p.now().Add(wait)
		p.setStatus(why, "")
	}
	send := func(op uint32, v any) bool {
		body, _ := json.Marshal(v)
		frame := make([]byte, 8+len(body))
		binary.LittleEndian.PutUint32(frame[0:], op)
		binary.LittleEndian.PutUint32(frame[4:], uint32(len(body)))
		copy(frame[8:], body)
		if err := conn.Write(frame); err != nil {
			drop("notRunning", retryWait)
			return false
		}
		return true
	}
	setActivity := func(act []byte) {
		args := map[string]any{"pid": os.Getpid()}
		if act != nil {
			args["activity"] = json.RawMessage(act)
		}
		pending = nonce()
		if send(opFrame, map[string]any{"cmd": "SET_ACTIVITY", "args": args, "nonce": pending}) {
			sent, sentOK, lastSend = act, true, p.now()
		}
	}

	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			if conn != nil && ready && sentOK && sent != nil {
				setActivity(nil)
				time.Sleep(200 * time.Millisecond)
			}
			if conn != nil {
				conn.Close()
			}
			return
		case <-tick.C:
		case <-p.kick:
		}
		now := p.now()
		want, wantID := p.pick()
		if wantID != "" && wantID != compatFor {
			compat, compatFor = 0, wantID
		}

		if conn == nil {
			if want == nil {
				if st, _ := p.Status(); st != "idle" && st != "notRunning" {
					p.setStatus("idle", "")
				}
				continue
			}
			if now.Before(retryAt) {
				continue
			}
			c, err := dialDiscord()
			if err != nil {
				drop("notRunning", retryWait)
				continue
			}
			conn, connID, openedAt = c, wantID, now
			p.setStatus("connecting", "")
			if !send(opHandshake, map[string]any{"v": 1, "client_id": wantID}) {
				continue
			}
		}

		// what Discord said
		for conn != nil {
			n, err := conn.Poll(tmp)
			if err != nil {
				drop("notRunning", 5*time.Second)
				break
			}
			if n == 0 {
				break
			}
			inbuf = append(inbuf, tmp[:n]...)
		}
		for conn != nil && len(inbuf) >= 8 {
			op := binary.LittleEndian.Uint32(inbuf[0:])
			ln := binary.LittleEndian.Uint32(inbuf[4:])
			if ln > 1<<20 {
				drop("notRunning", retryWait)
				break
			}
			if uint32(len(inbuf)-8) < ln {
				break
			}
			body := inbuf[8 : 8+ln]
			inbuf = inbuf[8+ln:]
			var msg map[string]any
			if json.Unmarshal(body, &msg) != nil {
				continue
			}
			switch op {
			case opFrame:
				evt, _ := msg["evt"].(string)
				cmd, _ := msg["cmd"].(string)
				nc, _ := msg["nonce"].(string)
				switch {
				case cmd == "DISPATCH" && evt == "READY":
					ready, sentOK = true, false
					user = ""
					if d, ok := msg["data"].(map[string]any); ok {
						if u, ok := d["user"].(map[string]any); ok {
							user, _ = u["global_name"].(string)
							if user == "" {
								user, _ = u["username"].(string)
							}
						}
					}
					p.setStatus("connected", user)
				case evt == "ERROR":
					m := ""
					if d, ok := msg["data"].(map[string]any); ok {
						m, _ = d["message"].(string)
					}
					log.Printf("discord: error: %s", m)
					if nc != "" && nc == pending && compat < 4 {
						compat++ // an older Discord: try again with fewer fields
						sentOK, lastSend = false, time.Time{}
					}
				}
			case opClose: // e.g. an unknown Application ID
				log.Printf("discord: closed: %v", msg["message"])
				drop("notRunning", retryWait)
			case opPing:
				send(opPong, msg)
			}
		}
		if conn == nil {
			continue
		}
		if !ready {
			if now.Sub(openedAt) > 10*time.Second {
				drop("notRunning", retryWait)
			}
			continue
		}
		if want != nil && wantID != connID {
			drop("connecting", 0) // another application: reconnect with it
			continue
		}

		var act []byte
		if want != nil {
			act = strip(want, compat)
		}
		if sentOK && bytes.Equal(act, sent) {
			if act == nil && now.Sub(lastSend) > idleClose {
				conn.Close()
				conn, ready, inbuf, sentOK = nil, false, nil, false
				p.setStatus("idle", "")
			}
			continue
		}
		if now.Sub(lastSend) < minInterval {
			continue
		}
		setActivity(act)
	}
}

// strip: the activity with the newer fields left out for older Discord clients, as canonical
// JSON (sorted keys) so equal activities compare equal.
func strip(raw json.RawMessage, compat int) []byte {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	drop := [][]string{1: {"status_display_type"}, 2: {"buttons"}, 3: {"assets"}, 4: {"type"}}
	for i := 1; i <= compat && i < len(drop); i++ {
		for _, k := range drop[i] {
			delete(m, k)
		}
	}
	b, _ := json.Marshal(m) // encoding/json sorts map keys
	return b
}

func nonce() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// sortedOrigins is a small helper for the pages.
func sortedOrigins(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for o := range m {
		out = append(out, o)
	}
	sort.Strings(out)
	return out
}
