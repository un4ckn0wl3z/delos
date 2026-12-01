package main

// JSON API replies go out gzipped (a big library list shrinks ~85–90 %) for clients that
// say they take gzip — browsers, and the apps (Dart's HttpClient asks for it by default).
// The choice is made at the first write, from the reply's own headers, so media streams,
// server-sent events and anything not JSON pass straight through (and keep sendfile).

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"
)

const gzipMin = 1024 // smaller replies aren't worth it

var gzipPool = sync.Pool{New: func() any {
	w, _ := gzip.NewWriterLevel(io.Discard, 5) // fast, and nearly as small as the best level
	return w
}}

func gzipJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") || r.Method == http.MethodHead ||
			!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		g := &gzipResponse{ResponseWriter: w}
		defer g.finish()
		next.ServeHTTP(g, r)
	})
}

type gzipResponse struct {
	http.ResponseWriter
	status  int
	decided bool
	gz      *gzip.Writer
}

func (g *gzipResponse) WriteHeader(code int) {
	if g.decided || g.status != 0 {
		return
	}
	if code < 200 { // 1xx: informational, pass on
		g.ResponseWriter.WriteHeader(code)
		return
	}
	g.status = code
}

// decide: compress when the reply is JSON, not compressed already, and big enough.
func (g *gzipResponse) decide(n int) {
	g.decided = true
	status := g.status
	if status == 0 {
		status = http.StatusOK
	}
	h := g.Header()
	if strings.HasPrefix(h.Get("Content-Type"), "application/json") && h.Get("Content-Encoding") == "" &&
		n >= gzipMin && status != http.StatusNoContent && status != http.StatusNotModified {
		h.Set("Content-Encoding", "gzip")
		h.Del("Content-Length")
		h.Add("Vary", "Accept-Encoding")
		gz := gzipPool.Get().(*gzip.Writer)
		gz.Reset(g.ResponseWriter)
		g.gz = gz
	}
	g.ResponseWriter.WriteHeader(status)
}

func (g *gzipResponse) Write(b []byte) (int, error) {
	if !g.decided {
		g.decide(len(b))
	}
	if g.gz != nil {
		return g.gz.Write(b)
	}
	return g.ResponseWriter.Write(b)
}

// ReadFrom keeps the fast path (sendfile) for files that go out uncompressed.
func (g *gzipResponse) ReadFrom(src io.Reader) (int64, error) {
	if !g.decided {
		g.decide(1 << 20)
	}
	if g.gz == nil {
		if rf, ok := g.ResponseWriter.(io.ReaderFrom); ok {
			return rf.ReadFrom(src)
		}
	}
	return io.Copy(struct{ io.Writer }{g}, src)
}

// Flush for server-sent events and other streamed replies.
func (g *gzipResponse) Flush() {
	if !g.decided {
		g.decide(0)
	}
	if g.gz != nil {
		g.gz.Flush()
	}
	http.NewResponseController(g.ResponseWriter).Flush()
}

func (g *gzipResponse) Unwrap() http.ResponseWriter { return g.ResponseWriter }

func (g *gzipResponse) finish() {
	if !g.decided {
		g.decide(0) // headers only (e.g. 304), or nothing written
	}
	if g.gz != nil {
		g.gz.Close()
		gzipPool.Put(g.gz)
		g.gz = nil
	}
}
