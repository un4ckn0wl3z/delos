package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestTVToken(t *testing.T) {
	dir := t.TempDir()
	users, err := NewUserStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := users.AddBootstrap("boss", "secret1"); err != nil {
		t.Fatal(err)
	}
	s := &Server{cfg: Config{Secret: []byte("k"), TokenTTL: time.Hour}, users: users, settings: NewSettingsStore(dir), clients: NewClients(dir)}
	var got string
	h := s.auth(func(w http.ResponseWriter, r *http.Request) { got = userOf(r); w.WriteHeader(200) })
	call := func(p string, q url.Values) int {
		got = ""
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest("GET", p+"?"+q.Encode(), nil))
		return w.Code
	}
	gen, _ := users.GenOf("boss")
	const file = "main/Films/A|B (2001).mkv"
	tok := s.makeTVToken("boss", gen, file, time.Now().Add(time.Hour))

	// the file as it is, and the light AC3 stream
	if c := call("/api/raw", url.Values{"path": {file}, "tvt": {tok}}); c != 200 || got != "boss" {
		t.Fatalf("raw: %d %q", c, got)
	}
	if c := call("/api/stream", url.Values{"path": {file}, "tvt": {tok}, "v": {"copy"}, "acodec": {"ac3"}}); c != 200 {
		t.Fatalf("stream copy: %d", c)
	}
	// nothing else: another file, another endpoint, re-encoding, burn-in
	for _, x := range []struct {
		p string
		q url.Values
	}{
		{"/api/raw", url.Values{"path": {"main/other.mkv"}, "tvt": {tok}}},
		{"/api/download", url.Values{"path": {file}, "tvt": {tok}}},
		{"/api/libraries", url.Values{"tvt": {tok}}},
		{"/api/stream", url.Values{"path": {file}, "tvt": {tok}, "v": {"transcode"}}},
		{"/api/stream", url.Values{"path": {file}, "tvt": {tok}, "v": {"copy"}, "burn": {"0"}}},
		{"/api/raw", url.Values{"path": {file}, "tvt": {tok + "x"}}},
	} {
		if c := call(x.p, x.q); c != 401 {
			t.Errorf("%s %v: got %d, want 401", x.p, x.q, c)
		}
	}
	// a session token is not a TV token, and the other way round
	sess, _ := s.makeToken("boss", gen)
	if c := call("/api/raw", url.Values{"path": {file}, "tvt": {sess}}); c != 401 {
		t.Errorf("session as tvt: %d", c)
	}
	if c := call("/api/libraries", url.Values{"token": {tok}}); c != 401 {
		t.Errorf("tvt as session: %d", c)
	}
	// expired
	old := s.makeTVToken("boss", gen, file, time.Now().Add(-time.Second))
	if c := call("/api/raw", url.Values{"path": {file}, "tvt": {old}}); c != 401 {
		t.Errorf("expired: %d", c)
	}
	// admin switches: no AC3 stream, then no TV tokens at all
	st := s.settings.Get()
	st.TVConvertOff = true
	s.settings.Set(st)
	if c := call("/api/stream", url.Values{"path": {file}, "tvt": {tok}, "v": {"copy"}}); c != 401 {
		t.Errorf("convert off: %d", c)
	}
	if c := call("/api/raw", url.Values{"path": {file}, "tvt": {tok}}); c != 200 {
		t.Errorf("convert off, raw: %d", c)
	}
	st.TVCastOff = true
	s.settings.Set(st)
	if c := call("/api/raw", url.Values{"path": {file}, "tvt": {tok}}); c != 401 {
		t.Errorf("cast off: %d", c)
	}
	st.TVCastOff = false
	s.settings.Set(st)
	// signed out everywhere: void
	if err := users.Revoke("boss"); err != nil {
		t.Fatal(err)
	}
	if c := call("/api/raw", url.Values{"path": {file}, "tvt": {tok}}); c != 401 {
		t.Errorf("revoked: %d", c)
	}
}

// TVs get plain http on the same port when the phone talks https (many TVs can't open https).
func TestTVBase(t *testing.T) {
	dir := t.TempDir()
	s := &Server{settings: NewSettingsStore(dir)}
	r := httptest.NewRequest("POST", "https://delos.example:26480/api/tvtoken", nil)
	if got := s.tvBase(r); got != "http://delos.example:26480" {
		t.Fatalf("https: %q", got)
	}
	if got := s.tvBase(httptest.NewRequest("POST", "http://box:8080/api/tvtoken", nil)); got != "" {
		t.Fatalf("http: %q", got)
	}
	st := s.settings.Get()
	st.TVHTTPSOnly = true
	s.settings.Set(st)
	if got := s.tvBase(r); got != "" {
		t.Fatalf("https only: %q", got)
	}
	st.TVBase = "http://192.168.1.10:8080"
	s.settings.Set(st)
	if got := s.tvBase(r); got != "http://192.168.1.10:8080" {
		t.Fatalf("set: %q", got)
	}
}
