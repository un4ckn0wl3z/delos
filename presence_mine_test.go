package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestPresencePick(t *testing.T) {
	yes, no := true, false
	p := &presence{devs: map[string]*devActivity{}}
	now := time.Now().Unix()
	p.devs["phone"] = &devActivity{a: &Activity{Kind: "music", Title: "Song", Playing: &yes}, seen: now, changed: now - 50}
	p.devs["pc"] = &devActivity{a: &Activity{Kind: "video", Title: "Film", Playing: &no}, seen: now, changed: now - 5}
	p.devs["tab"] = &devActivity{seen: now, changed: now} // nothing playing there
	p.refresh(now)
	if p.activity == nil || p.activity.Title != "Song" {
		t.Fatalf("a paused film shouldn't hide a playing song: %+v", p.activity)
	}
	// the phone asks what plays elsewhere: the paused film
	if a, _, k := p.pick("phone", "", now); a == nil || k != "pc" {
		t.Fatalf("elsewhere: %v %q", a, k)
	}
	// the computer asking (its desktop app shows the film itself)
	p.devs["pc"].host = "DESKTOP-1"
	if a, _, _ := p.pick("phone", "desktop-1", now); a != nil {
		t.Fatalf("same computer: %+v", a)
	}
	// newest of two playing
	p.devs["tv"] = &devActivity{a: &Activity{Kind: "video", Title: "On TV", Playing: &yes}, seen: now, changed: now - 1}
	p.refresh(now)
	if p.activity.Title != "On TV" {
		t.Fatalf("newest: %q", p.activity.Title)
	}
	// a device gone quiet stops showing
	p.devs["tv"].seen = now - devGone
	p.refresh(now)
	if p.activity.Title != "Song" || p.devs["tv"] != nil {
		t.Fatalf("gone: %q", p.activity.Title)
	}
}

func TestPresenceToken(t *testing.T) {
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
	call := func(method, p string, q url.Values) int {
		got = ""
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest(method, p+"?"+q.Encode(), nil))
		return w.Code
	}
	gen, _ := users.GenOf("boss")
	tok := s.makePresenceToken("boss", gen, time.Now().Add(time.Hour))
	if c := call("GET", "/api/presence/mine", url.Values{"pt": {tok}}); c != 200 || got != "boss" {
		t.Fatalf("mine: %d %q", c, got)
	}
	for _, x := range []struct{ m, p string }{{"GET", "/api/libraries"}, {"POST", "/api/presence"}, {"GET", "/api/raw"}, {"POST", "/api/presence/mine"}} {
		if c := call(x.m, x.p, url.Values{"pt": {tok}}); c != 401 {
			t.Errorf("%s %s: %d, want 401", x.m, x.p, c)
		}
	}
	if c := call("GET", "/api/libraries", url.Values{"token": {tok}}); c != 401 {
		t.Errorf("pt as session: %d", c)
	}
	old := s.makePresenceToken("boss", gen, time.Now().Add(-time.Second))
	if c := call("GET", "/api/presence/mine", url.Values{"pt": {old}}); c != 401 {
		t.Errorf("expired: %d", c)
	}
	tvt := s.makeTVToken("boss", gen, "x/y", time.Now().Add(time.Hour))
	if c := call("GET", "/api/presence/mine", url.Values{"pt": {tvt}}); c != 401 {
		t.Errorf("tv token as pt: %d", c)
	}
}
