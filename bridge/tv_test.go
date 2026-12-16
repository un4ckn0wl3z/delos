package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// a TV's AVTransport / RenderingControl, answering SOAP like a real one
type fakeTV struct {
	mu   sync.Mutex
	acts []string
	uri  string
	// what it says it does ("" = PLAYING at 0:01:05 of 1:30:00)
	state, pos, dur string
}

func (f *fakeTV) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	a := r.Header.Get("SOAPACTION")
	a = strings.Trim(a[strings.Index(a, "#")+1:], `"`)
	f.mu.Lock()
	f.acts = append(f.acts, a)
	if a == "SetAVTransportURI" {
		f.uri = leaves(body)["CurrentURI"]
	}
	uri := f.uri
	state, pos, dur := f.state, f.pos, f.dur
	f.mu.Unlock()
	if state == "" {
		state, pos, dur = "PLAYING", "0:01:05", "1:30:00"
	}
	out := ""
	switch a {
	case "GetTransportInfo":
		out = "<CurrentTransportState>" + state + "</CurrentTransportState>"
	case "GetPositionInfo":
		out = "<RelTime>" + pos + "</RelTime><TrackDuration>" + dur + "</TrackDuration><TrackURI>" + strings.ReplaceAll(uri, "&", "&amp;") + "</TrackURI>"
	case "GetVolume":
		out = "<CurrentVolume>23</CurrentVolume>"
	}
	w.Write([]byte(`<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:` + a + `Response>` + out + `</u:` + a + `Response></s:Body></s:Envelope>`))
}

func (f *fakeTV) did(a string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, x := range f.acts {
		if x == a {
			return true
		}
	}
	return false
}

func TestTVs(t *testing.T) {
	s, _ := testServer(t)
	tv := &fakeTV{}
	ts := httptest.NewServer(tv)
	defer ts.Close()
	s.tv.m["uuid:lg-c6"] = &Renderer{ID: "uuid:lg-c6", Name: "LG C6", IP: "127.0.0.1", Seen: time.Now(),
		avt: ts.URL + "/avt", avtType: "urn:schemas-upnp-org:service:AVTransport:1", rc: ts.URL + "/rc", rcType: "urn:schemas-upnp-org:service:RenderingControl:1"}
	s.tv.last = time.Now()
	site := "https://media.example.com:26480"

	// not paired: nothing
	if w := do(s, "GET", "/v1/tvs", site, "", nil); w.Code != 403 {
		t.Fatalf("unpaired list: %d", w.Code)
	}
	if w := do(s, "POST", "/v1/tv", site, `{"id":"uuid:lg-c6","action":"stop"}`, nil); w.Code != 403 || tv.did("Stop") {
		t.Fatalf("unpaired stop: %d", w.Code)
	}
	s.store.Set(site, true)

	w := do(s, "GET", "/v1/tvs", site, "", nil)
	var l struct {
		TVs []Renderer `json:"tvs"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &l) != nil || len(l.TVs) != 1 || l.TVs[0].Name != "LG C6" {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}

	// only the asking site's own files
	if w := do(s, "POST", "/v1/tv", site, `{"id":"uuid:lg-c6","action":"play","uri":"http://192.168.1.9/x.mkv"}`, nil); w.Code != 403 || tv.did("SetAVTransportURI") {
		t.Fatalf("other site: %d %s", w.Code, w.Body)
	}
	uri := site + "/api/raw?path=main%2Fa.mkv&tvt=abc"
	if w := do(s, "POST", "/v1/tv", site, `{"id":"uuid:lg-c6","action":"play","uri":"`+uri+`","meta":"<DIDL-Lite/>"}`, nil); w.Code != 200 {
		t.Fatalf("play: %d %s", w.Code, w.Body)
	}
	if !tv.did("SetAVTransportURI") || !tv.did("Play") || tv.uri != uri {
		t.Fatalf("the TV got %v %q", tv.acts, tv.uri)
	}

	w = do(s, "POST", "/v1/tv", site, `{"id":"uuid:lg-c6","action":"state"}`, nil)
	var st struct {
		State         string
		Pos, Duration float64
		URI           string
		Volume        int
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &st) != nil || st.State != "PLAYING" || st.Pos != 65 || st.Duration != 5400 || st.URI != uri || st.Volume != 23 {
		t.Fatalf("state: %d %s", w.Code, w.Body)
	}
	for _, a := range []string{`"action":"pause"`, `"action":"seek","pos":600`, `"action":"volume","volume":30`} {
		if w := do(s, "POST", "/v1/tv", site, `{"id":"uuid:lg-c6",`+a+`}`, nil); w.Code != 200 {
			t.Fatalf("%s: %d", a, w.Code)
		}
	}
	if !tv.did("Pause") || !tv.did("Seek") || !tv.did("SetVolume") {
		t.Fatalf("the TV got %v", tv.acts)
	}
	if w := do(s, "POST", "/v1/tv", site, `{"id":"uuid:gone","action":"pause"}`, nil); w.Code != 404 {
		t.Fatalf("gone: %d", w.Code)
	}
}

func TestSameSite(t *testing.T) {
	o := "https://media.example.com:26480"
	for u, want := range map[string]bool{
		o + "/api/raw?path=x":                       true,
		"https://media.example.com/api/raw":         false, // another port
		"http://media.example.com:26480/api/raw":    true,  // the same port over plain http (links for TVs)
		"http://media.example.com/api/raw":          false,
		"https://user@media.example.com:26480/x":    false,
		"https://media.example.com:26480.evil.com/": false,
	} {
		if sameSite(u, o) != want {
			t.Errorf("%s: want %v", u, want)
		}
	}
}
