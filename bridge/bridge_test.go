package main

import (
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeDiscord: an in-memory Discord client on the other end of the IPC connection.
type fakeDiscord struct {
	mu     sync.Mutex
	in     []byte           // what the bridge wrote, not parsed yet
	out    []byte           // what the bridge will read
	frames []map[string]any // parsed frames from the bridge (op in "_op")
	closed bool
	onSet  func(f map[string]any) // reply to SET_ACTIVITY
}

type fakeConn struct{ d *fakeDiscord }

func (c fakeConn) Write(b []byte) error {
	d := c.d
	d.mu.Lock()
	defer d.mu.Unlock()
	d.in = append(d.in, b...)
	for len(d.in) >= 8 {
		op := binary.LittleEndian.Uint32(d.in)
		n := binary.LittleEndian.Uint32(d.in[4:])
		if uint32(len(d.in)-8) < n {
			break
		}
		var m map[string]any
		json.Unmarshal(d.in[8:8+n], &m)
		d.in = d.in[8+n:]
		m["_op"] = float64(op)
		d.frames = append(d.frames, m)
		if op == opHandshake {
			d.reply(opFrame, map[string]any{"cmd": "DISPATCH", "evt": "READY", "data": map[string]any{"user": map[string]any{"username": "tester"}}})
		} else if m["cmd"] == "SET_ACTIVITY" && d.onSet != nil {
			d.onSet(m)
		}
	}
	return nil
}

func (d *fakeDiscord) reply(op uint32, v any) {
	b, _ := json.Marshal(v)
	h := make([]byte, 8)
	binary.LittleEndian.PutUint32(h, op)
	binary.LittleEndian.PutUint32(h[4:], uint32(len(b)))
	d.out = append(d.out, append(h, b...)...)
}

func (c fakeConn) Poll(buf []byte) (int, error) {
	c.d.mu.Lock()
	defer c.d.mu.Unlock()
	n := copy(buf, c.d.out)
	c.d.out = c.d.out[n:]
	return n, nil
}

func (c fakeConn) Close() error { c.d.mu.Lock(); c.d.closed = true; c.d.mu.Unlock(); return nil }

func (d *fakeDiscord) sets() []map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []map[string]any
	for _, f := range d.frames {
		if f["cmd"] == "SET_ACTIVITY" {
			out = append(out, f)
		}
	}
	return out
}

func (d *fakeDiscord) handshakes() (ids []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, f := range d.frames {
		if f["_op"] == float64(opHandshake) {
			ids = append(ids, f["client_id"].(string))
		}
	}
	return
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func activityOf(f map[string]any) map[string]any {
	a, _ := f["args"].(map[string]any)["activity"].(map[string]any)
	return a
}

func startPresence(t *testing.T) (*Presence, *fakeDiscord) {
	minInterval, idleClose = 50*time.Millisecond, time.Hour
	d := &fakeDiscord{}
	dialDiscord = func() (ipcConn, error) { return fakeConn{d}, nil }
	p := NewPresence()
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { p.run(stop); close(done) }()
	t.Cleanup(func() { close(stop); <-done })
	return p, d
}

const appA, appB = "1576887610863919255", "1111111111111111111"

func TestPresenceShowsNewestAndClears(t *testing.T) {
	p, d := startPresence(t)
	p.Set("https://a", "t1", appA, json.RawMessage(`{"details":"Dune","type":3}`))
	waitFor(t, "first SET_ACTIVITY", func() bool { return len(d.sets()) == 1 })
	if h := d.handshakes(); len(h) != 1 || h[0] != appA {
		t.Fatalf("handshake %v", h)
	}
	if st, u := p.Status(); st != "connected" || u != "tester" {
		t.Fatalf("status %s %s", st, u)
	}
	if a := activityOf(d.sets()[0]); a["details"] != "Dune" {
		t.Fatalf("activity %v", a)
	}

	// the same thing again: nothing new goes to Discord
	p.Set("https://a", "t1", appA, json.RawMessage(`{"details":"Dune","type":3}`))
	time.Sleep(150 * time.Millisecond)
	if n := len(d.sets()); n != 1 {
		t.Fatalf("resent an unchanged activity (%d)", n)
	}

	// another tab starts something: the newest change wins; that tab stopping hands back
	p.Set("https://a", "t2", appA, json.RawMessage(`{"details":"Song","type":2}`))
	waitFor(t, "second tab", func() bool { s := d.sets(); return len(s) == 2 && activityOf(s[1])["details"] == "Song" })
	p.Set("https://a", "t2", appA, nil)
	waitFor(t, "back to the first tab", func() bool { s := d.sets(); return len(s) == 3 && activityOf(s[2])["details"] == "Dune" })

	// nothing playing anywhere: cleared (no activity in the args)
	p.Set("https://a", "t1", appA, nil)
	waitFor(t, "clear", func() bool { s := d.sets(); return len(s) == 4 && activityOf(s[3]) == nil })
}

func TestPresenceOlderDiscordAndOtherApp(t *testing.T) {
	p, d := startPresence(t)
	errs := 0
	d.onSet = func(f map[string]any) {
		if a := activityOf(f); a != nil && a["status_display_type"] != nil {
			errs++
			d.reply(opFrame, map[string]any{"evt": "ERROR", "nonce": f["nonce"], "data": map[string]any{"message": "child \"activity\" fails"}})
		}
	}
	p.Set("https://a", "t1", appA, json.RawMessage(`{"details":"Dune","status_display_type":2,"buttons":[]}`))
	waitFor(t, "retry without the newer field", func() bool {
		s := d.sets()
		return len(s) == 2 && activityOf(s[1])["status_display_type"] == nil && activityOf(s[1])["buttons"] != nil
	})
	if errs != 1 {
		t.Fatalf("errors %d", errs)
	}

	// a site with another Discord application: reconnect with its id
	p.Set("https://b", "t9", appB, json.RawMessage(`{"details":"Other"}`))
	waitFor(t, "second handshake", func() bool { h := d.handshakes(); return len(h) == 2 && h[1] == appB })
}

func TestPresenceForgetsSilentTabs(t *testing.T) {
	p := NewPresence()
	now := time.Now()
	p.now = func() time.Time { return now }
	p.Set("https://a", "t1", appA, json.RawMessage(`{"details":"x"}`))
	if a, _ := p.pick(); a == nil {
		t.Fatal("want the activity")
	}
	now = now.Add(sourceTTL + time.Second)
	if a, _ := p.pick(); a != nil {
		t.Fatal("a tab that stopped reporting should be forgotten")
	}
}

func TestStrip(t *testing.T) {
	in := json.RawMessage(`{"type":3,"details":"x","status_display_type":2,"buttons":[1],"assets":{}}`)
	if got := string(strip(in, 0)); got != `{"assets":{},"buttons":[1],"details":"x","status_display_type":2,"type":3}` {
		t.Fatal(got)
	}
	if got := string(strip(in, 4)); got != `{"details":"x"}` {
		t.Fatal(got)
	}
}

// ---------------------------------------------------------------- HTTP

func testServer(t *testing.T) (*Server, *Presence) {
	st, err := openStore(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	p := NewPresence()
	return newServer(26481, st, p), p
}

func do(s *Server, method, target, origin, body string, form url.Values) *httptest.ResponseRecorder {
	var r *http.Request
	if form != nil {
		r = httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		r = httptest.NewRequest(method, target, strings.NewReader(body))
	}
	r.Host = "127.0.0.1:26481"
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestHTTPPairingFlow(t *testing.T) {
	s, p := testServer(t)
	site := "https://media.example.com:26480"
	act := `{"clientId":"` + appA + `","tab":"abc","activity":{"details":"Dune"}}`

	// not paired: the status says so (without the Discord account), activity is refused
	w := do(s, "GET", "/v1/status", site, "", nil)
	if w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != site || strings.Contains(w.Body.String(), "discord") {
		t.Fatalf("status %d %q %s", w.Code, w.Header().Get("Access-Control-Allow-Origin"), w.Body)
	}
	if w := do(s, "POST", "/v1/activity", site, act, nil); w.Code != 403 {
		t.Fatalf("unpaired activity: %d", w.Code)
	}

	// the pairing page shows the site and a token
	w = do(s, "GET", "/pair?origin="+url.QueryEscape(site), "", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), site) || !strings.Contains(w.Body.String(), s.pageToken) ||
		w.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("pair page %d", w.Code)
	}

	// another site posting the form (even with the token) is refused; so is a wrong token
	f := url.Values{"token": {s.pageToken}, "origin": {site}}
	if w := do(s, "POST", "/pair", "https://evil.example", "", f); w.Code != 403 {
		t.Fatalf("cross-site pair: %d", w.Code)
	}
	if w := do(s, "POST", "/pair", "http://127.0.0.1:26481", "", url.Values{"token": {"nope"}, "origin": {site}}); w.Code != 403 {
		t.Fatalf("wrong token: %d", w.Code)
	}
	if w := do(s, "POST", "/pair", "http://127.0.0.1:26481", "", f); w.Code != 200 || !s.store.Has(site) {
		t.Fatalf("pair: %d", w.Code)
	}

	// paired: activity goes through, status includes Discord's state
	if w := do(s, "POST", "/v1/activity", site, act, nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"discord"`) {
		t.Fatalf("activity: %d %s", w.Code, w.Body)
	}
	if a, id := p.pick(); id != appA || !strings.Contains(string(a), "Dune") {
		t.Fatalf("pick %s %s", a, id)
	}
	if w := do(s, "POST", "/v1/activity", site, `{"clientId":"123","tab":"abc","activity":{}}`, nil); w.Code != 400 {
		t.Fatalf("bad client id: %d", w.Code)
	}
	if w := do(s, "POST", "/v1/activity", site, `{"tab":"abc","activity":null}`, nil); w.Code != 200 {
		t.Fatalf("clear: %d", w.Code)
	}

	// the config survives a restart
	st2, _ := openStore(s.store.path)
	if !st2.Has(site) {
		t.Fatal("not saved")
	}

	// unpair from the bridge's page
	if w := do(s, "POST", "/unpair", "http://localhost:26481", "", f); w.Code != 303 || s.store.Has(site) {
		t.Fatalf("unpair: %d", w.Code)
	}
}

func TestHTTPRebindingAndControl(t *testing.T) {
	s, _ := testServer(t)
	r := httptest.NewRequest("GET", "/v1/status", nil)
	r.Host = "evil.example:26481" // DNS rebinding
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusMisdirectedRequest {
		t.Fatalf("rebinding: %d", w.Code)
	}
	if w := do(s, "POST", "/control/quit", "", "", nil); w.Code != 403 {
		t.Fatalf("quit without token: %d", w.Code)
	}
	r = httptest.NewRequest("POST", "/control/quit", nil)
	r.Host = "127.0.0.1:26481"
	r.Header.Set("X-Bridge-Token", s.ctlToken)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	select {
	case <-s.quit:
	default:
		t.Fatalf("quit with token didn't stop (%d)", w.Code)
	}
}

func TestNormOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://Media.Example.com:26480": "https://media.example.com:26480",
		"https://x.dev/":                  "https://x.dev",
		"http://localhost:8090":           "http://localhost:8090",
		"https://x.dev/path":              "",
		"javascript:alert(1)":             "",
		"https://u:p@x.dev":               "",
		"":                                "",
	} {
		got, ok := normOrigin(in)
		if got != want || ok != (want != "") {
			t.Errorf("%q → %q %v", in, got, ok)
		}
	}
}
