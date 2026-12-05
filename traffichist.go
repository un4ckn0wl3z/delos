package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Traffic history: what the server sent, per user, per day, as video / music / download /
// other (pictures, the library, the API, the web app). Every response goes through a
// counting writer (one addition per write); at its end the bytes go to the signed-in user
// (open-house guests: the guest account; nobody signed in: "—"). Kept in memory and saved
// once a minute to traffic_history.json; 13 months are kept.

const (
	trafficKeepDays = 400
	trafficNobody   = "—"
)

var trafficKinds = []string{"video", "music", "download", "other"}

type TrafficDay map[string]map[string]int64 // user → kind → bytes

type TrafficHistory struct {
	mu    sync.Mutex
	file  string
	Days  map[string]TrafficDay `json:"days"` // "2006-01-02" (server time) → …
	Since string                `json:"since,omitempty"`
	dirty bool
}

func NewTrafficHistory(dataDir string) *TrafficHistory {
	t := &TrafficHistory{file: filepath.Join(dataDir, "traffic_history.json"), Days: map[string]TrafficDay{}}
	if b, err := os.ReadFile(t.file); err == nil {
		if err := json.Unmarshal(b, t); err != nil {
			log.Printf("traffic history: %v", err)
		}
		if t.Days == nil {
			t.Days = map[string]TrafficDay{}
		}
	}
	if t.Since == "" {
		t.Since = time.Now().Format("2006-01-02")
		t.dirty = true
	}
	go func() {
		for range time.Tick(time.Minute) {
			t.save()
		}
	}()
	return t
}

func (t *TrafficHistory) Add(user, kind string, n int64) {
	if n <= 0 {
		return
	}
	if user == "" {
		user = trafficNobody
	}
	day := time.Now().Format("2006-01-02")
	t.mu.Lock()
	d := t.Days[day]
	if d == nil {
		d = TrafficDay{}
		t.Days[day] = d
		t.pruneLocked()
	}
	u := d[user]
	if u == nil {
		u = map[string]int64{}
		d[user] = u
	}
	u[kind] += n
	t.dirty = true
	t.mu.Unlock()
}

func (t *TrafficHistory) pruneLocked() {
	cut := time.Now().AddDate(0, 0, -trafficKeepDays).Format("2006-01-02")
	for k := range t.Days {
		if k < cut {
			delete(t.Days, k)
		}
	}
}

func (t *TrafficHistory) save() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if !t.dirty {
		t.mu.Unlock()
		return
	}
	b, err := json.Marshal(t)
	t.dirty = false
	t.mu.Unlock()
	if err != nil {
		return
	}
	if err := os.WriteFile(t.file+".tmp", b, 0o600); err == nil {
		os.Rename(t.file+".tmp", t.file)
	}
}

// Range: the days from..to (inclusive, "2006-01-02"), a copy.
func (t *TrafficHistory) Range(from, to string) map[string]TrafficDay {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[string]TrafficDay{}
	for k, d := range t.Days {
		if (from != "" && k < from) || (to != "" && k > to) {
			continue
		}
		c := TrafficDay{}
		for u, m := range d {
			c[u] = map[string]int64{}
			for kk, v := range m {
				c[u][kk] = v
			}
		}
		out[k] = c
	}
	return out
}

func (t *TrafficHistory) Clear() {
	t.mu.Lock()
	t.Days = map[string]TrafficDay{}
	t.Since = time.Now().Format("2006-01-02")
	t.dirty = true
	t.mu.Unlock()
	t.save()
}

// ---------------------------------------------------------------- counting

type ctxTrafficKey struct{}

// trafficOwner: filled in by auth (who the request is for); read when the response ends.
type trafficOwner struct{ user string }

func noteTrafficUser(ctx context.Context, user string) {
	if o, _ := ctx.Value(ctxTrafficKey{}).(*trafficOwner); o != nil {
		o.user = user
	}
}

// trafficKind: what a request's bytes count as.
func trafficKind(r *http.Request) string {
	p := r.URL.Path
	switch {
	case p == "/api/audio" || p == "/api/lyrics":
		return "music"
	case p == "/api/raw":
		if audioExts[strings.ToLower(filepath.Ext(r.URL.Query().Get("path")))] {
			return "music"
		}
		return "video"
	case strings.HasPrefix(p, "/api/stream"), p == "/api/subtitle", p == "/api/ass", p == "/api/pgs", p == "/api/vobsub",
		strings.HasPrefix(p, "/api/trickplay"), p == "/api/keyframe":
		return "video"
	case p == "/api/download", strings.HasPrefix(p, "/api/offline/"):
		return "download"
	}
	return "other"
}

type countingWriter struct {
	http.ResponseWriter
	n, done int64 // written; already added to the history
	add     func(int64)
}

// a long stream (a transcode, a whole download) is added as it goes, not only at its end
func (c *countingWriter) settle(force bool) {
	if d := c.n - c.done; d > 0 && (force || d >= 16<<20) {
		c.done = c.n
		c.add(d)
	}
}

func (c *countingWriter) Write(b []byte) (int, error) {
	n, err := c.ResponseWriter.Write(b)
	c.n += int64(n)
	c.settle(false)
	return n, err
}

// ReadFrom keeps sendfile where the writer under us has it
func (c *countingWriter) ReadFrom(r io.Reader) (int64, error) {
	if rf, ok := c.ResponseWriter.(io.ReaderFrom); ok {
		n, err := rf.ReadFrom(r)
		c.n += n
		c.settle(false)
		return n, err
	}
	n, err := io.Copy(struct{ io.Writer }{c}, r)
	return n, err
}

func (c *countingWriter) Flush() {
	if f, ok := c.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (c *countingWriter) Unwrap() http.ResponseWriter { return c.ResponseWriter }

func (s *Server) countTraffic(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o := &trafficOwner{}
		kind := trafficKind(r)
		cw := &countingWriter{ResponseWriter: w, add: func(n int64) { s.trafficHist.Add(o.user, kind, n) }}
		defer cw.settle(true)
		h.ServeHTTP(cw, r.WithContext(context.WithValue(r.Context(), ctxTrafficKey{}, o)))
	})
}

// ---------------------------------------------------------------- admin

func (s *Server) trafficHistoryRoutes(mux *http.ServeMux) {
	// ?from=2006-01-02&to=…: {"days": {day: {user: {kind: bytes}}}, "since", "kinds"}
	mux.HandleFunc("GET /api/admin/traffic/history", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		days := s.trafficHist.Range(q.Get("from"), q.Get("to"))
		s.trafficHist.mu.Lock()
		since := s.trafficHist.Since
		s.trafficHist.mu.Unlock()
		writeJSON(w, 200, map[string]any{"days": days, "since": since, "kinds": trafficKinds, "today": time.Now().Format("2006-01-02")})
	}))
	mux.HandleFunc("DELETE /api/admin/traffic/history", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		s.trafficHist.Clear()
		log.Printf("traffic history cleared by %s", userOf(r))
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
}
