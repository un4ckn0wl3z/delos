package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTrafficHistory(t *testing.T) {
	dir := t.TempDir()
	s := &Server{trafficHist: NewTrafficHistory(dir)}
	h := s.countTraffic(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u := r.Header.Get("X-User"); u != "" {
			noteTrafficUser(r.Context(), u)
		}
		w.Write([]byte(strings.Repeat("x", 1000)))
		if r.URL.Path == "/api/stream" { // a long stream: more than one settle
			for i := 0; i < 20; i++ {
				w.Write(make([]byte, 1<<20))
			}
		}
	}))
	get := func(path, user string) {
		r := httptest.NewRequest("GET", path, nil)
		if user != "" {
			r.Header.Set("X-User", user)
		}
		h.ServeHTTP(httptest.NewRecorder(), r)
	}
	get("/api/raw?path=main/Film.mkv", "sun")
	get("/api/raw?path=music/Song.flac", "sun")
	get("/api/stream?path=main/Film.mkv", "sun")
	get("/api/lib/main", "aabb")
	get("/api/download?path=x", "aabb")
	get("/app.js", "")
	day := time.Now().Format("2006-01-02")
	d := s.trafficHist.Range(day, day)[day]
	want := map[string]map[string]int64{
		"sun":         {"video": 2000 + 20<<20, "music": 1000},
		"aabb":        {"other": 1000, "download": 1000},
		trafficNobody: {"other": 1000},
	}
	for u, m := range want {
		for k, v := range m {
			if d[u][k] != v {
				t.Errorf("%s %s = %d, want %d", u, k, d[u][k], v)
			}
		}
	}
	s.trafficHist.save()
	if again := NewTrafficHistory(dir); again.Days[day]["sun"]["music"] != 1000 {
		t.Fatal("not saved")
	}
	if got := s.trafficHist.Range("2000-01-01", "2000-12-31"); len(got) != 0 {
		t.Fatal("range")
	}
}
