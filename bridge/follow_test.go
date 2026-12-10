package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestFollow(t *testing.T) {
	s, pres := testServer(t)
	site := "https://media.example.com"
	act := `{"type":2,"details":"Song on the phone","timestamps":{"start":1000000,"end":1240000}}`
	var gotHost string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost = r.URL.Query().Get("host")
		switch r.URL.Query().Get("pt") {
		case "good":
			w.Write([]byte(`{"activity":{},"discord":` + act + `}`))
		default:
			w.WriteHeader(401)
		}
	}))
	defer srv.Close()

	// unpaired: no; then only the site's own address
	if w := do(s, "POST", "/v1/follow", site, `{"url":"`+site+`/api/presence/mine?pt=x","clientId":"1576887610863919255"}`, nil); w.Code != 403 {
		t.Fatalf("unpaired: %d", w.Code)
	}
	s.store.Set(site, true)
	if w := do(s, "POST", "/v1/follow", site, `{"url":"https://evil.example/api/presence/mine?pt=x","clientId":"1576887610863919255"}`, nil); w.Code != 400 {
		t.Fatalf("other site: %d", w.Code)
	}
	if w := do(s, "POST", "/v1/follow", site, `{"url":"`+site+`/api/presence/mine?discord=1&pt=x","clientId":"1576887610863919255"}`, nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"following":true`) {
		t.Fatalf("follow: %d %s", w.Code, w.Body)
	}

	// what the server says
	a, err := readRemote(srv.Client(), srv.URL+"/api/presence/mine?discord=1&pt=good")
	if err != nil || !strings.Contains(string(a), "Song on the phone") || gotHost == "" {
		t.Fatalf("read: %s %v host=%q", a, err, gotHost)
	}
	if _, err := readRemote(srv.Client(), srv.URL+"/api/presence/mine?pt=bad"); err != errSignedOut {
		t.Fatalf("bad token: %v", err)
	}

	// shown when no tab here plays anything; a tab here wins
	pres.SetRemote(site, "1576887610863919255", json.RawMessage(act))
	if got, _ := pres.pick(); !strings.Contains(string(got), "phone") {
		t.Fatalf("remote: %s", got)
	}
	pres.Set(site, "tab1", "1576887610863919255", json.RawMessage(`{"type":3,"details":"Film here"}`))
	if got, _ := pres.pick(); !strings.Contains(string(got), "Film here") {
		t.Fatalf("local first: %s", got)
	}
	pres.Set(site, "tab1", "1576887610863919255", nil)
	// the start moving a little (the phone reported again) isn't a change
	pres.mu.Lock()
	before := pres.remote[site].changed
	pres.mu.Unlock()
	time.Sleep(5 * time.Millisecond)
	pres.SetRemote(site, "1576887610863919255", json.RawMessage(`{"type":2,"details":"Song on the phone","timestamps":{"start":1002000,"end":1242000}}`))
	pres.mu.Lock()
	same := pres.remote[site].changed.Equal(before) && strings.Contains(string(pres.remote[site].activity), `1000000`)
	pres.mu.Unlock()
	if !same {
		t.Fatal("a 2 s jitter counted as a change")
	}
	pres.SetRemote(site, "1576887610863919255", json.RawMessage(`{"type":2,"details":"Song on the phone","timestamps":{"start":1300000,"end":1540000}}`))
	pres.mu.Lock()
	moved := strings.Contains(string(pres.remote[site].activity), `1300000`)
	pres.mu.Unlock()
	if !moved {
		t.Fatal("a seek didn't count")
	}
	// stop following: gone
	do(s, "POST", "/v1/follow", site, `{"url":""}`, nil)
	if got, _ := pres.pick(); got != nil {
		t.Fatalf("after stop: %s", got)
	}
	if len(s.store.Follows()) != 0 {
		t.Fatal("still stored")
	}
}

func TestSameButTime(t *testing.T) {
	a := json.RawMessage(`{"details":"x","timestamps":{"start":1000}}`)
	if !sameButTime(a, json.RawMessage(`{"details":"x","timestamps":{"start":5000}}`)) {
		t.Error("4 s apart")
	}
	if sameButTime(a, json.RawMessage(`{"details":"y","timestamps":{"start":1000}}`)) {
		t.Error("other title")
	}
	if sameButTime(a, json.RawMessage(`{"details":"x"}`)) {
		t.Error("paused")
	}
}

func TestHomeFollowed(t *testing.T) {
	s, _ := testServer(t)
	s.store.Set("https://a.example", true)
	s.store.Set("https://b.example", true)
	s.store.SetFollow("https://b.example", Follow{URL: "https://b.example/api/presence/mine?pt=x", ClientID: "1576887610863919255"})
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "127.0.0.1:" + strconv.Itoa(s.port)
	s.ServeHTTP(w, r)
	if n := strings.Count(w.Body.String(), "other devices"); n != 1 {
		t.Fatalf("followed shown %d times:\n%s", n, w.Body)
	}
}
