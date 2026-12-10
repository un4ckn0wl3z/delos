package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func (f *fakeTV) set(state, pos, dur string) {
	f.mu.Lock()
	f.state, f.pos, f.dur = state, pos, dur
	f.mu.Unlock()
}

func (f *fakeTV) playing() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.uri
}

func TestTVQueue(t *testing.T) {
	queueEvery = time.Hour // the test moves it on itself
	s, _ := testServer(t)
	tv := &fakeTV{}
	ts := httptest.NewServer(tv)
	defer ts.Close()
	s.tv.m["uuid:tv"] = &Renderer{ID: "uuid:tv", Name: "TV", IP: "127.0.0.1", Seen: time.Now(),
		avt: ts.URL + "/avt", avtType: "urn:schemas-upnp-org:service:AVTransport:1"}
	site := "https://media.example.com"
	s.store.Set(site, true)
	song := func(i string) string { return site + "/api/raw?path=m%2F" + i + ".flac&tvt=t" + i }
	q := `[{"uri":"` + song("1") + `","meta":"<a/>"},{"uri":"` + song("2") + `","meta":"<b/>"},{"uri":"` + song("3") + `","meta":"<c/>"}]`

	// another site's file anywhere in the list: refused
	bad := strings.Replace(q, song("3"), "http://192.168.1.5/x.flac", 1)
	if w := do(s, "POST", "/v1/tv", site, `{"id":"uuid:tv","action":"play","queue":`+bad+`,"index":0}`, nil); w.Code != 403 {
		t.Fatalf("other site in the list: %d", w.Code)
	}
	if w := do(s, "POST", "/v1/tv", site, `{"id":"uuid:tv","action":"play","queue":`+q+`,"index":0}`, nil); w.Code != 200 || tv.playing() != song("1") {
		t.Fatalf("play list: %d %q", w.Code, tv.playing())
	}
	state := func() (qi, qn int) {
		w := do(s, "POST", "/v1/tv", site, `{"id":"uuid:tv","action":"state"}`, nil)
		var st struct{ Qi, Qn int }
		json.Unmarshal(w.Body.Bytes(), &st)
		return st.Qi, st.Qn
	}
	if i, n := state(); i != 0 || n != 3 {
		t.Fatalf("state: %d/%d", i, n)
	}
	// plays, then ends by itself: the next one
	tv.set("PLAYING", "0:03:50", "0:04:00")
	s.checkQueue("uuid:tv")
	tv.set("STOPPED", "0:00:00", "0:00:00")
	s.checkQueue("uuid:tv")
	if tv.playing() != song("2") {
		t.Fatalf("after the first: %q", tv.playing())
	}
	if i, _ := state(); i != 1 {
		t.Fatalf("qi: %d", i)
	}
	// next / prev from the remote
	if w := do(s, "POST", "/v1/tv", site, `{"id":"uuid:tv","action":"next"}`, nil); w.Code != 200 || tv.playing() != song("3") {
		t.Fatalf("next: %q", tv.playing())
	}
	do(s, "POST", "/v1/tv", site, `{"id":"uuid:tv","action":"prev"}`, nil)
	if tv.playing() != song("2") {
		t.Fatalf("prev: %q", tv.playing())
	}
	// stopped half way through: the list is done
	tv.set("PLAYING", "0:01:00", "0:04:00")
	s.checkQueue("uuid:tv")
	tv.set("STOPPED", "0:00:00", "0:00:00")
	s.checkQueue("uuid:tv")
	if _, _, ok := s.queueAt("uuid:tv"); ok || tv.playing() != song("2") {
		t.Fatalf("stopped by hand: still a list, or %q", tv.playing())
	}
	// one file: no list
	do(s, "POST", "/v1/tv", site, `{"id":"uuid:tv","action":"play","queue":`+q+`,"index":2}`, nil)
	do(s, "POST", "/v1/tv", site, `{"id":"uuid:tv","action":"play","uri":"`+song("1")+`"}`, nil)
	if _, _, ok := s.queueAt("uuid:tv"); ok {
		t.Fatal("a single file kept the old list")
	}
}
