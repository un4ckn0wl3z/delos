package main

import (
	"net/http/httptest"
	"testing"
)

// What an open-house guest needs just to see the library: the pictures too (a missed
// prefix shows the library with every poster broken).
func TestGuestSeesPictures(t *testing.T) {
	for _, p := range []string{"/api/lib/main", "/api/cover/abc", "/api/avatar/x", "/api/img/w342/a.jpg", "/api/img/ext/b.png", "/api/trickplay"} {
		if !guestAllowed(httptest.NewRequest("GET", p, nil)) {
			t.Errorf("guest can't GET %s", p)
		}
	}
	for _, p := range []string{"/api/admin/settings", "/api/meta/edit"} {
		if guestAllowed(httptest.NewRequest("POST", p, nil)) {
			t.Errorf("guest can POST %s", p)
		}
	}
}
