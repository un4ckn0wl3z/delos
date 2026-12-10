package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMinClient(t *testing.T) {
	old := version
	version = "2.9.2"
	defer func() { version = old }()
	for _, c := range []struct {
		v  string
		on bool
		ok bool
	}{{"2.9.0", true, true}, {"2.9.2", true, true}, {"2.9.3", true, false}, {"", true, false}, {"", false, true}, {"abc", false, false}, {"3", true, false}, {"2", true, true}} {
		if err := checkMinClient(c.v, c.on); (err == nil) != c.ok {
			t.Errorf("checkMinClient(%q, %v) = %v", c.v, c.on, err)
		}
	}

	dir := t.TempDir()
	users, err := NewUserStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	users.AddBootstrap("boss", "secret1")
	s := &Server{cfg: Config{Secret: []byte("k"), TokenTTL: time.Hour}, users: users, settings: NewSettingsStore(dir), clients: NewClients(dir)}
	gen, _ := users.GenOf("boss")
	tok, _ := s.makeToken("boss", gen)
	h := s.auth(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	call := func(client string) (int, string) {
		r := httptest.NewRequest("GET", "/api/libraries", nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		if client != "" {
			r.Header.Set("X-Delos-Client", client)
		}
		w := httptest.NewRecorder()
		h(w, r)
		return w.Code, w.Body.String()
	}
	st := s.settings.Get()
	st.MinClient = "2.9.0"
	s.settings.Set(st)
	if c, _ := call("app/2.8.5/android/14"); c != 200 {
		t.Fatalf("off: %d", c)
	}
	st.MinClientOn = true
	s.settings.Set(st)
	if c, b := call("app/2.8.5/android/14"); c != 426 || !strings.Contains(b, "2.9.0 or newer") {
		t.Fatalf("old app: %d %s", c, b)
	}
	if c, b := call("web/2.8.0"); c != 426 || !strings.Contains(b, "reload") {
		t.Fatalf("old page: %d %s", c, b)
	}
	for _, ok := range []string{"app/2.9.0/ios/18", "app/2.10.1/windows/11", "app/dev/linux/x", "app//android/14", "web/", ""} {
		if c, _ := call(ok); c != 200 {
			t.Errorf("%q: %d", ok, c)
		}
	}
	// sign-in too
	r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"username":"boss","password":"secret1"}`))
	r.Header.Set("X-Delos-Client", "app/2.1.0/android/14")
	w := httptest.NewRecorder()
	s.handleLogin(w, r)
	if w.Code != 426 {
		t.Fatalf("login: %d", w.Code)
	}
}
