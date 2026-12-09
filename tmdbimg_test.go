package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
)

func TestTMDBImages(t *testing.T) {
	var hits atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/w342/poster.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write([]byte("\xff\xd8jpegdata"))
		case "/w342/html.jpg":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html>blocked</html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer up.Close()
	old := tmdbImgFrom
	tmdbImgFrom = up.URL + "/"
	defer func() { tmdbImgFrom = old }()

	s := &Server{cfg: Config{DataDir: t.TempDir()}}
	s.tmdbImgs = newTMDBImages(s)

	if sz, f, ok := tmdbImgParts(tmdbImg + "w342/poster.jpg"); !ok || sz != "w342" || f != "poster.jpg" {
		t.Fatal("parts", sz, f, ok)
	}
	for _, bad := range []string{tmdbImg + "w342/../x.jpg", tmdbImg + "huge/x.jpg", "https://example.com/w342/x.jpg", tmdbImg + "w342/x.exe"} {
		if _, _, ok := tmdbImgParts(bad); ok {
			t.Error("accepted", bad)
		}
	}

	// first: fetched from TMDB and kept; then from the copy, TMDB not asked again
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/api/img/w342/poster.jpg", nil)
		r.SetPathValue("size", "w342")
		r.SetPathValue("file", "poster.jpg")
		s.handleTMDBImg(w, r)
		if w.Code != 200 || w.Body.String() != "\xff\xd8jpegdata" {
			t.Fatalf("round %d: %d %q", i, w.Code, w.Body.String())
		}
		if cc := w.Header().Get("Cache-Control"); cc != "private, max-age=31536000, immutable" {
			t.Error("cache-control", cc)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("TMDB asked %d times, want 1", hits.Load())
	}
	if _, err := os.Stat(s.tmdbImgs.path("w342", "poster.jpg")); err != nil {
		t.Fatal(err)
	}
	// TMDB down: the copy still serves
	up.Close()
	if _, err := s.tmdbImgs.get(context.Background(), "w342", "poster.jpg"); err != nil {
		t.Fatal("copy not used when TMDB is down:", err)
	}
	// not a picture / missing / bad names: 404, nothing kept
	for _, c := range [][2]string{{"w342", "html.jpg"}, {"w342", "none.jpg"}, {"w342", "..%2Fx.jpg"}, {"big", "poster.jpg"}} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/api/img/x", nil)
		r.SetPathValue("size", c[0])
		r.SetPathValue("file", c[1])
		s.handleTMDBImg(w, r)
		if w.Code != 404 {
			t.Errorf("%v: %d", c, w.Code)
		}
	}
	if _, err := os.Stat(s.tmdbImgs.path("w342", "html.jpg")); err == nil {
		t.Error("kept a page that isn't a picture")
	}
}
