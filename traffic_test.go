package main

import (
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTrafficCounts(t *testing.T) {
	tr := &Traffic{conns: map[string]*countConn{}, lastTick: time.Now().Add(-time.Second), outs: []uint64{0}}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("x", 1<<20)
	var seen string
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.RemoteAddr
		io.WriteString(w, body)
	})}
	go srv.Serve(tr.Listen(ln))
	defer srv.Close()

	res, err := http.Get("http://" + ln.Addr().String() + "/")
	if err != nil {
		t.Fatal(err)
	}
	n, _ := io.Copy(io.Discard, res.Body)
	res.Body.Close()
	if n != 1<<20 {
		t.Fatalf("read %d", n)
	}
	if out := tr.out.Load(); out < 1<<20 {
		t.Fatalf("counted %d bytes out, want ≥ 1 MiB", out)
	}
	if tr.in.Load() == 0 {
		t.Fatal("nothing counted in")
	}
	tr.sample()
	if _, sent, ok := tr.Of(seen); !ok || sent < 1<<20 {
		t.Fatalf("connection %s: ok=%v sent=%d", seen, ok, sent)
	}
	if s := tr.Snapshot(); s["rateOut"].(uint64) == 0 {
		t.Fatalf("no speed: %v", s)
	}
}

// A file sent with sendfile (plain HTTP) is counted while it goes, and arrives whole.
func TestTrafficFile(t *testing.T) {
	tr := &Traffic{conns: map[string]*countConn{}, lastTick: time.Now()}
	f := t.TempDir() + "/f.bin"
	data := []byte(strings.Repeat("0123456789abcdef", 300000)) // ~4.6 MiB
	if err := os.WriteFile(f, data, 0o644); err != nil {
		t.Fatal(err)
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, f) })}
	go srv.Serve(tr.Listen(ln))
	defer srv.Close()
	for _, rng := range []string{"", "bytes=100-3000099"} {
		req, _ := http.NewRequest("GET", "http://"+ln.Addr().String()+"/", nil)
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(res.Body)
		res.Body.Close()
		want := data
		if rng != "" {
			want = data[100:3000100]
		}
		if string(got) != string(want) {
			t.Fatalf("range %q: got %d bytes, want %d", rng, len(got), len(want))
		}
	}
	if out := tr.out.Load(); out < uint64(len(data)+3000000) {
		t.Fatalf("counted %d", out)
	}
}
