package main

import (
	"context"
	"net"
	"net/http"
	"strings"
	"time"
)

// Open house (guest mode): while it's on, anyone who opens the web app without
// signing in uses it as one account the admin picked — for a festival or a movie
// night. Guests can browse and watch whatever that account may see; everything
// personal or social (chat, requests, watchlist, playlists, parties, downloads,
// saving files, progress, profile) still needs a real sign-in. It ends by itself
// at GuestUntil when that is set.

// guestAccount is the account visitors use right now, or "" when guest mode is off.
// An admin account is never used for guests, even if one was picked or promoted later.
func (s *Server) guestAccount() string {
	st := s.settings.Get()
	if !st.GuestOn || st.GuestUser == "" {
		return ""
	}
	if st.GuestUntil > 0 && time.Now().Unix() >= st.GuestUntil {
		return ""
	}
	if !s.users.Exists(st.GuestUser) || s.users.IsAdmin(st.GuestUser) {
		return ""
	}
	return st.GuestUser
}

func guestContext(ctx context.Context, user string) context.Context {
	return context.WithValue(context.WithValue(context.WithValue(ctx, ctxUser, user), ctxAdmin, false), ctxGuest, true)
}

// What a guest may reach: reading the libraries and playing them, nothing else.
var guestPaths = map[string]bool{
	"/api/me": true, "/api/libraries": true, "/api/list": true, "/api/announcements": true,
	"/api/probe": true, "/api/keyframe": true, "/api/stream": true, "/api/stream/check": true,
	"/api/raw": true, "/api/audio": true, "/api/subtitle": true, "/api/pgs": true, "/api/vobsub": true,
	"/api/ass": true, "/api/lyrics": true, "/api/trickplay": true, "/api/trickplay/sheet": true,
	"/api/trailers": true, "/api/progress": true, "/api/music/state": true,
}
var guestPrefixes = []string{"/api/lib/", "/api/cover/", "/api/avatar/", "/api/img/"} // /api/img: posters (tmdbimg.go)

func guestAllowed(r *http.Request) bool {
	if r.Method == http.MethodPost && r.URL.Path == "/api/guest/now" { // what they're watching, for the admin (guestnow.go)
		return true
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	p := r.URL.Path
	if guestPaths[p] {
		return true
	}
	for _, pre := range guestPrefixes {
		if strings.HasPrefix(p, pre) {
			return true
		}
	}
	return false
}

// limitKey: whose "videos at once" limit a stream counts against. Guests all share
// one account, so each visitor (by address) gets their own count.
func limitKey(r *http.Request) string {
	if !isGuest(r) {
		return userOf(r)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return "guest:" + host
}

// guestStatus for the admin dashboard.
func (s *Server) guestStatus() map[string]any {
	st := s.settings.Get()
	reason := ""
	switch {
	case !st.GuestOn:
	case st.GuestUser == "":
		reason = "pick an account"
	case !s.users.Exists(st.GuestUser):
		reason = "the account " + st.GuestUser + " no longer exists"
	case s.users.IsAdmin(st.GuestUser):
		reason = st.GuestUser + " is an admin — guests can't use an admin account"
	case st.GuestUntil > 0 && time.Now().Unix() >= st.GuestUntil:
		reason = "ended"
	}
	return map[string]any{"on": st.GuestOn, "user": st.GuestUser, "until": st.GuestUntil, "active": s.guestAccount() != "", "reason": reason}
}
