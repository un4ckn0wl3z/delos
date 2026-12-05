package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoginPage(t *testing.T) {
	dir := t.TempDir()
	s := &Server{cfg: Config{DataDir: dir}, settings: NewSettingsStore(dir)}
	get := func() map[string]any {
		w := httptest.NewRecorder()
		s.handleLoginPage(w, httptest.NewRequest("GET", "/api/loginpage", nil))
		var m map[string]any
		json.Unmarshal(w.Body.Bytes(), &m)
		return m
	}
	m := get()
	if m["motto"] != defaultMotto || m["logo"] != "icon-192.png" || len(m["downloads"].([]any)) != len(loginPlatforms) {
		t.Fatalf("defaults: %v", m)
	}
	if u := m["downloads"].([]any)[0].(map[string]any)["url"].(string); !strings.Contains(u, "/releases/latest/download/") {
		t.Fatalf("default link %q", u)
	}
	set := func(body string) int {
		w := httptest.NewRecorder()
		s.handleLoginPageSet(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
		return w.Code
	}
	if c := set(`{"downloads":{"linux":{"url":"javascript:alert(1)"}}}`); c != 400 {
		t.Fatalf("bad link accepted: %d", c)
	}
	if c := set(`{"motto":"Films for friends","notice":"Hi","downloads":{"ios":{"hide":true},"android":{"url":"https://example.com/a.apk"}}}`); c != 200 {
		t.Fatalf("set: %d", c)
	}
	m = get()
	dl := m["downloads"].([]any)
	if m["motto"] != "Films for friends" || m["notice"] != "Hi" || len(dl) != len(loginPlatforms)-1 || dl[0].(map[string]any)["url"] != "https://example.com/a.apk" {
		t.Fatalf("after set: %v", m)
	}
	// a logo must be a picture
	w := httptest.NewRecorder()
	s.handleLoginLogoSet(w, httptest.NewRequest("POST", "/", strings.NewReader(`<svg><script>alert(1)</script></svg>`)))
	if w.Code != 400 {
		t.Fatalf("svg logo: %d", w.Code)
	}
	png := "\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32)
	w = httptest.NewRecorder()
	s.handleLoginLogoSet(w, httptest.NewRequest("POST", "/", strings.NewReader(png)))
	if w.Code != 200 || !strings.HasPrefix(get()["logo"].(string), "api/loginpage/logo?v=") {
		t.Fatalf("png logo: %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	s.handleLoginLogo(w, httptest.NewRequest("GET", "/api/loginpage/logo", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("serve logo: %d %v", w.Code, w.Header())
	}
}
