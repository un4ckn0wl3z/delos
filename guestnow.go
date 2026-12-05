package main

import (
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// What open-house guests are watching, for the admin's "Watching now". Guests all use one
// account and save nothing, so each browser sends a short "now playing" (POST /api/guest/now,
// with a random id of its own) while its player is open. It's kept in memory only and
// drops out 90 s after the last one.

const guestNowTTL = 90 // seconds

type guestNow struct {
	n      int // "guest 3": numbered in the order they first played something
	ip     string
	client string
	act    Activity
}

type GuestLive struct {
	mu   sync.Mutex
	m    map[string]*guestNow
	next int
}

func NewGuestLive() *GuestLive { return &GuestLive{m: map[string]*guestNow{}} }

var reGuestID = regexp.MustCompile(`^[A-Za-z0-9_-]{8,40}$`)

// remoteHost: the visitor's address (the first X-Forwarded-For hop behind a proxy).
func remoteHost(r *http.Request) string {
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		return strings.TrimSpace(strings.SplitN(f, ",", 2)[0])
	}
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return h
	}
	return r.RemoteAddr
}

func (g *GuestLive) prune(now int64) {
	for id, x := range g.m {
		if now-x.act.At > guestNowTTL {
			delete(g.m, id)
		}
	}
	if len(g.m) == 0 {
		g.next = 0
	}
}

// POST /api/guest/now {"id","activity"|null} — guests only (anyone else: ignored).
func (s *Server) handleGuestNow(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ID       string
		Activity *Activity
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	if !isGuest(r) || !reGuestID.MatchString(b.ID) {
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	now := time.Now().Unix()
	g := s.guestLive
	g.mu.Lock()
	defer g.mu.Unlock()
	g.prune(now)
	if b.Activity == nil { // closed the player
		delete(g.m, b.ID)
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	a := *b.Activity
	if a.Path == "" || !s.canAccess(r, strings.SplitN(a.Path, "/", 2)[0]) {
		httpErr(w, 400, "bad path")
		return
	}
	a.Title, a.Sub, a.Image = clip(a.Title, 200), clip(a.Sub, 200), ""
	if a.Kind != "music" {
		a.Kind = "video"
	}
	a.At = now
	x := g.m[b.ID]
	if x == nil {
		if len(g.m) >= 500 { // a flood: don't grow without end
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
		g.next++
		x = &guestNow{n: g.next}
		g.m[b.ID] = x
	}
	x.ip, x.client, x.act = remoteHost(r), clientOf(r).Label(), a
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// Now: the guests' rows for "Watching now" (the same shape as Chat.NowPlaying).
func (g *GuestLive) Now(account string) []map[string]any {
	now := time.Now().Unix()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.prune(now)
	out := []map[string]any{}
	for _, x := range g.m {
		a := x.act
		playing := a.Playing == nil || *a.Playing
		pos := a.Pos
		if playing {
			pos += float64(now - a.At)
			if a.Dur > 0 && pos > a.Dur {
				pos = a.Dur
			}
		}
		client := "🎪 guest " + strconv.Itoa(x.n) + " · " + x.ip
		if x.client != "" {
			client += " · " + x.client
		}
		out = append(out, map[string]any{"user": account, "guest": true, "kind": a.Kind, "path": a.Path, "title": a.Title, "sub": a.Sub,
			"pos": pos, "duration": a.Dur, "playing": playing, "updated": a.At, "client": client})
	}
	return out
}
