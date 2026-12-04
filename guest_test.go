package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGuestMode(t *testing.T) {
	dir := t.TempDir()
	users, err := NewUserStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := users.AddBootstrap("boss", "secret1"); err != nil {
		t.Fatal(err)
	}
	if _, err := users.Add("festival", "secret2", false); err != nil {
		t.Fatal(err)
	}
	s := &Server{cfg: Config{Secret: []byte("k"), TokenTTL: time.Hour}, users: users, settings: NewSettingsStore(dir), clients: NewClients(dir)}

	type seen struct {
		user         string
		admin, guest bool
	}
	var got seen
	h := s.auth(func(w http.ResponseWriter, r *http.Request) {
		got = seen{userOf(r), isAdmin(r), isGuest(r)}
		w.WriteHeader(200)
	})
	call := func(method, path, tok string) int {
		got = seen{}
		r := httptest.NewRequest(method, path, nil)
		if tok != "" {
			r.Header.Set("Authorization", "Bearer "+tok)
		}
		w := httptest.NewRecorder()
		h(w, r)
		return w.Code
	}
	set := func(on bool, user string, until int64) {
		st := s.settings.Get()
		st.GuestOn, st.GuestUser, st.GuestUntil = on, user, until
		s.settings.Set(st)
	}

	// off: signing in is required
	if c := call("GET", "/api/libraries", ""); c != 401 {
		t.Fatalf("off: got %d, want 401", c)
	}
	// on: anonymous visitors browse as the guest account
	set(true, "festival", 0)
	if c := call("GET", "/api/libraries", ""); c != 200 || got != (seen{"festival", false, true}) {
		t.Fatalf("on: got %d %+v", c, got)
	}
	if c := call("GET", "/api/lib/main/movies", ""); c != 200 {
		t.Fatalf("lib: got %d", c)
	}
	// …but nothing personal or social, and no writes
	for _, x := range [][2]string{{"GET", "/api/chat"}, {"GET", "/api/events"}, {"POST", "/api/progress"}, {"POST", "/api/me/password"}, {"GET", "/api/download"}, {"GET", "/api/admin/users"}, {"POST", "/api/watchlist"}} {
		if c := call(x[0], x[1], ""); c != 403 {
			t.Errorf("%s %s as guest: got %d, want 403", x[0], x[1], c)
		}
	}
	// a signed-in user is still themselves
	gen, _ := users.Authenticate("boss", "secret1")
	tok, _ := s.makeToken("boss", gen)
	if c := call("GET", "/api/chat", tok); c != 200 || got != (seen{"boss", true, false}) {
		t.Fatalf("signed in: got %d %+v", c, got)
	}
	// an admin account is never handed to guests
	set(true, "boss", 0)
	if c := call("GET", "/api/libraries", ""); c != 401 {
		t.Fatalf("admin as guest: got %d, want 401", c)
	}
	// it ends by itself
	set(true, "festival", time.Now().Add(-time.Minute).Unix())
	if c := call("GET", "/api/libraries", ""); c != 401 {
		t.Fatalf("ended: got %d, want 401", c)
	}
	// each guest gets their own "videos at once" count
	r1 := httptest.NewRequest("GET", "/", nil)
	r1.RemoteAddr = "203.0.113.5:4000"
	r1 = r1.WithContext(guestContext(r1.Context(), "festival"))
	if k := limitKey(r1); k != "guest:203.0.113.5" {
		t.Fatalf("limit key %q", k)
	}
}
