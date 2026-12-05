package main

import (
	"net/http"
)

// Watched marks: ✓ on films and episodes someone has watched — to the end, or marked by hand —
// so nobody has to remember whether they've seen it. Taken off one by one, a season at a time,
// or all at once. Marks made by hand don't count toward the ranking's badges.

func (s *Server) watchedRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/watched", s.auth(s.handleWatchedSet))
	mux.HandleFunc("POST /api/watched/clear", s.auth(s.handleWatchedClear))
}

// doneOf: path → when, everything this user watched to the end or marked watched.
func (s *Server) doneOf(user string) map[string]int64 {
	done := s.progress.DoneOf(user)
	for p, t := range s.stats.FinishedOf(user) {
		if done[p] == 0 {
			done[p] = t
		}
	}
	return done
}

// POST /api/watched {"paths":[…], "on": true|false}
func (s *Server) handleWatchedSet(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Paths []string `json:"paths"`
		On    bool     `json:"on"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	if len(b.Paths) == 0 || len(b.Paths) > 5000 {
		httpErr(w, 400, "paths: 1 to 5000")
		return
	}
	for _, p := range b.Paths {
		if _, _, err := s.resolveFor(r, p); err != nil {
			httpErr(w, 404, p+": "+err.Error())
			return
		}
	}
	user := userOf(r)
	s.progress.SetDone(user, b.Paths, b.On)
	if !b.On {
		s.stats.Unfinish(user, b.Paths)
	}
	writeJSON(w, 200, map[string]any{"ok": true, "count": len(b.Paths)})
}

// POST /api/watched/clear — every watched mark of this user goes
func (s *Server) handleWatchedClear(w http.ResponseWriter, r *http.Request) {
	user := userOf(r)
	n := s.progress.ClearDone(user)
	if m := s.stats.Unfinish(user, nil); m > n {
		n = m
	}
	writeJSON(w, 200, map[string]any{"ok": true, "cleared": n})
}
