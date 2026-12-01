package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"9.0", "n8.1.1-12-gabc", true},
		{"9.0", "n9.0.1-3-gabc-20251101", false},
		{"9.0", "6.1.1-3ubuntu5", true},
		{"2025.11.12", "2025.10.22", true},
		{"2025.11.12", "2025.11.12", false},
		{"2.5.6", "2.5.10", false},
		{"9.0", "N-121212-gdeadbeef", true}, // a master build: no version to compare
		{"", "1.0", false},
	} {
		if got := newerVersion(c.a, c.b); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

// The ffmpeg update end to end against a fake GitHub: newest release branch picked, the
// archive unpacked, the new binaries checked and put in <data>/bin, where PATH finds them.
func TestToolsUpdateFFmpeg(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("uses the linux64 build and tar -J")
	}
	if _, err := exec.LookPath("xz"); err != nil {
		t.Skip("no xz")
	}
	dir := t.TempDir()
	// the archive, laid out like BtbN's
	pkg := filepath.Join(dir, "pkg", "ffmpeg-n9.0-latest-linux64-gpl-9.0", "bin")
	os.MkdirAll(pkg, 0o755)
	for _, n := range []string{"ffmpeg", "ffprobe"} {
		os.WriteFile(filepath.Join(pkg, n), []byte("#!/bin/sh\necho \""+n+" version n9.0-test Copyright (c) the FFmpeg developers\"\n"), 0o755)
	}
	tarball := filepath.Join(dir, "ffmpeg-n9.0-latest-linux64-gpl-9.0.tar.xz")
	if out, err := exec.Command("tar", "-cJf", tarball, "-C", filepath.Join(dir, "pkg"), ".").CombinedOutput(); err != nil {
		t.Fatalf("tar: %v %s", err, out)
	}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/BtbN/FFmpeg-Builds/releases/tags/latest":
			json.NewEncoder(w).Encode(map[string]any{"tag_name": "latest", "assets": []map[string]any{
				{"name": "ffmpeg-master-latest-linux64-gpl.tar.xz", "browser_download_url": srv.URL + "/nope"},
				{"name": "ffmpeg-n8.1-latest-linux64-gpl-8.1.tar.xz", "browser_download_url": srv.URL + "/nope"},
				{"name": "ffmpeg-n9.0-latest-linux64-gpl-shared-9.0.tar.xz", "browser_download_url": srv.URL + "/nope"},
				{"name": "ffmpeg-n9.0-latest-win64-gpl-9.0.zip", "browser_download_url": srv.URL + "/nope"},
				{"name": "ffmpeg-n9.0-latest-linux64-gpl-9.0.tar.xz", "browser_download_url": srv.URL + "/ff.tar.xz"},
			}})
		case "/ff.tar.xz":
			http.ServeFile(w, r, tarball)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	old := ghAPI
	ghAPI = srv.URL
	defer func() { ghAPI = old }()
	t.Setenv("PATH", os.Getenv("PATH")) // NewTools changes it; put it back afterwards

	s := &Server{cfg: Config{DataDir: filepath.Join(dir, "data"), FFmpeg: "ffmpeg", FFprobe: "ffprobe"}}
	s.tools = NewTools(s)
	tl := s.tools
	if err := tl.Update("ffmpeg"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		v := tl.View("ffmpeg")
		if v.Job != nil && !v.Job.Running {
			if v.Job.Error != "" {
				t.Fatalf("update failed: %s", v.Job.Error)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("update didn't finish")
		}
		time.Sleep(50 * time.Millisecond)
	}
	v := tl.View("ffmpeg")
	if v.Source != "delos" || v.Version != "n9.0-test" || !strings.HasPrefix(v.Extra["ffprobe"], "n9.0-test") {
		t.Fatalf("after update: source=%s version=%q ffprobe=%q", v.Source, v.Version, v.Extra["ffprobe"])
	}
	if v.Latest == nil || v.Latest.Version != "9.0" || v.Latest.Newer {
		t.Fatalf("latest = %+v", v.Latest)
	}
	if entries, _ := os.ReadDir(tl.binDir()); len(entries) != 2 {
		t.Fatalf("<data>/bin holds %d entries, want ffmpeg and ffprobe only", len(entries))
	}
	if err := tl.UseSystem("ffmpeg"); err != nil {
		t.Fatal(err)
	}
	if v := tl.View("ffmpeg"); v.Source == "delos" {
		t.Fatal("still Delos's copy after UseSystem")
	}
}
