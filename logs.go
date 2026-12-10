package main

// The server's log, readable in /admin → Logs: everything it prints also goes to a file a day in
// <data>/logs (kept for a number of days an admin picks, 14 by default) and the latest lines stay
// in memory for the live view. "audit:" lines say who signed in (or failed to) and every change
// an admin made, with the address it came from.

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	logRing       = 5000 // lines kept in memory
	logKeepFallbk = 14   // days, when the setting is 0
)

var reLogFile = regexp.MustCompile(`^delos-\d{4}-\d{2}-\d{2}\.log$`)

type LogLine struct {
	Seq  int64  `json:"seq"`
	T    int64  `json:"t"` // unix ms
	Text string `json:"text"`
}

type LogBook struct {
	mu      sync.Mutex
	dir     string
	keep    func() int // days of files to keep
	ring    []LogLine  // oldest first, at most logRing
	seq     int64
	f       *os.File
	day     string
	partial []byte
	now     func() time.Time
}

func NewLogBook(dir string) *LogBook {
	b := &LogBook{dir: dir, keep: func() int { return logKeepFallbk }, now: time.Now}
	os.MkdirAll(dir, 0o700)
	return b
}

// Write takes what the log package writes (one or more whole lines).
func (b *LogBook) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	b.file(now)
	if b.f != nil {
		b.f.Write(p)
	}
	data := append(b.partial, p...)
	b.partial = nil
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			b.partial = append([]byte(nil), data...)
			break
		}
		line := strings.TrimRight(string(data[:i]), "\r")
		data = data[i+1:]
		b.seq++
		b.ring = append(b.ring, LogLine{Seq: b.seq, T: now.UnixMilli(), Text: line})
	}
	if over := len(b.ring) - logRing; over > 0 {
		b.ring = append(b.ring[:0:0], b.ring[over:]...)
	}
	return len(p), nil
}

// file: today's file open (a new one each day; old ones pruned then). Locked by the caller.
func (b *LogBook) file(now time.Time) {
	day := now.Format("2006-01-02")
	if day == b.day && b.f != nil {
		return
	}
	if b.f != nil {
		b.f.Close()
		b.f = nil
	}
	b.day = day
	f, err := os.OpenFile(filepath.Join(b.dir, "delos-"+day+".log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err == nil {
		b.f = f
	}
	go b.prune()
}

// SetKeep: how many days of files to keep (asked at each new day).
func (b *LogBook) SetKeep(f func() int) {
	b.mu.Lock()
	b.keep = f
	b.mu.Unlock()
	go b.prune()
}

// prune: files older than the days kept.
func (b *LogBook) prune() {
	b.mu.Lock()
	keep := b.keep
	b.mu.Unlock()
	days := keep()
	if days <= 0 {
		days = logKeepFallbk
	}
	cut := b.now().AddDate(0, 0, -days).Format("2006-01-02")
	ents, _ := os.ReadDir(b.dir)
	for _, e := range ents {
		n := e.Name()
		if reLogFile.MatchString(n) && n[6:16] < cut {
			os.Remove(filepath.Join(b.dir, n))
		}
	}
}

// After: the lines in memory after seq.
func (b *LogBook) After(seq int64) ([]LogLine, int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	i := sort.Search(len(b.ring), func(i int) bool { return b.ring[i].Seq > seq })
	return append([]LogLine(nil), b.ring[i:]...), b.seq
}

type logFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

func (b *LogBook) Files() []logFile {
	ents, _ := os.ReadDir(b.dir)
	var out []logFile
	for _, e := range ents {
		if !reLogFile.MatchString(e.Name()) {
			continue
		}
		if fi, err := e.Info(); err == nil {
			out = append(out, logFile{e.Name(), fi.Size()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out
}

// ---------------------------------------------------------------- audit

// clientAddr: where a request came from (a proxy on this machine passes it on).
func clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if f := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0]); f != "" {
			return f
		}
		if f := r.Header.Get("CF-Connecting-IP"); f != "" {
			return f
		}
	}
	return host
}

type statusRec struct {
	http.ResponseWriter
	code int
}

func (w *statusRec) WriteHeader(c int) {
	if w.code == 0 {
		w.code = c
	}
	w.ResponseWriter.WriteHeader(c)
}

func (w *statusRec) Write(p []byte) (int, error) {
	if w.code == 0 {
		w.code = 200
	}
	return w.ResponseWriter.Write(p)
}

func (w *statusRec) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusRec) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// auditAdmin wraps an admin handler: every change (not a GET) is written down — who, what, the
// fields a JSON body set (never their values: keys and passwords go through here), the answer.
func auditAdmin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" || r.Method == "HEAD" || r.Method == "OPTIONS" {
			h(w, r)
			return
		}
		var body bytes.Buffer
		if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") && r.Body != nil {
			r.Body = struct {
				io.Reader
				io.Closer
			}{io.TeeReader(r.Body, &limitedBuf{&body, 64 << 10}), r.Body}
		}
		rec := &statusRec{ResponseWriter: w}
		h(rec, r)
		what := ""
		var m map[string]json.RawMessage
		if body.Len() > 0 && json.Unmarshal(body.Bytes(), &m) == nil && len(m) > 0 {
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			what = " {" + strings.Join(keys, ", ") + "}"
		}
		code := rec.code
		if code == 0 {
			code = 200
		}
		log.Printf("audit: %s %s %s%s → %d (from %s)", userOf(r), r.Method, r.URL.Path, what, code, clientAddr(r))
	}
}

type limitedBuf struct {
	b   *bytes.Buffer
	max int
}

func (l *limitedBuf) Write(p []byte) (int, error) {
	if room := l.max - l.b.Len(); room > 0 {
		l.b.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// ---------------------------------------------------------------- /api/admin/logs

func (s *Server) logRoutes(mux *http.ServeMux) {
	// ?after=<seq> → {lines, seq, files, keepDays}
	mux.HandleFunc("GET /api/admin/logs", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		lines, seq := s.logs.After(after)
		if lines == nil {
			lines = []LogLine{}
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, map[string]any{"lines": lines, "seq": seq, "files": s.logs.Files(), "keepDays": s.logKeepDays()})
	}))
	// ?file=delos-2026-12-10.log, or ?all=1 → every file in a .zip
	mux.HandleFunc("GET /api/admin/logs/download", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("all") == "1" {
			w.Header().Set("Content-Type", "application/zip")
			w.Header().Set("Content-Disposition", `attachment; filename="delos-logs-`+time.Now().Format("2006-01-02")+`.zip"`)
			z := zip.NewWriter(w)
			for _, f := range s.logs.Files() {
				src, err := os.Open(filepath.Join(s.logs.dir, f.Name))
				if err != nil {
					continue
				}
				if dst, err := z.Create(f.Name); err == nil {
					io.Copy(dst, src)
				}
				src.Close()
			}
			z.Close()
			return
		}
		name := r.URL.Query().Get("file")
		if !reLogFile.MatchString(name) {
			httpErr(w, 400, "no such log file")
			return
		}
		f, err := os.Open(filepath.Join(s.logs.dir, name))
		if err != nil {
			httpErr(w, 404, "no such log file")
			return
		}
		defer f.Close()
		fi, _ := f.Stat()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		http.ServeContent(w, r, name, fi.ModTime(), f)
	}))
}

func (s *Server) logKeepDays() int {
	if d := s.settings.Get().LogKeepDays; d > 0 {
		return d
	}
	return logKeepFallbk
}
