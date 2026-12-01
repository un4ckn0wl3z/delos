package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A yt-dlp on PATH that can't start (exit 127, as with /tmp mounted noexec) is skipped for
// Delos's own copy, its last words make the error, and yt-dlp gets a temp folder of its own.
func TestYtdlpBrokenOnPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts")
	}
	dir := t.TempDir()
	path, data := filepath.Join(dir, "path"), filepath.Join(dir, "data")
	os.MkdirAll(path, 0o755)
	os.MkdirAll(filepath.Join(data, "bin"), 0o755)
	broken := filepath.Join(path, "yt-dlp")
	os.WriteFile(broken, []byte("#!/bin/sh\necho 'error while loading shared libraries: libz.so.1: failed to map segment from shared object' >&2\nexit 127\n"), 0o755)
	os.WriteFile(filepath.Join(data, "bin", "yt-dlp"), []byte("#!/bin/sh\necho \"$TMPDIR\" >&2\necho 2025.11.12\n"), 0o755)
	t.Setenv("PATH", path+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("STREAMMKV_YTDLP", "")
	t.Setenv("STREAMMKV_YTDLP_JS", "node:none")
	yt.bin, yt.version, yt.managed = "", "", false
	defer func() { yt.bin, yt.version, yt.managed = "", "", false }()

	d := &Downloads{s: &Server{cfg: Config{DataDir: data}}}
	bin, _, err := d.ytdlp(context.Background())
	if err != nil || bin != filepath.Join(data, "bin", "yt-dlp") || yt.version != "2025.11.12" || !yt.managed {
		t.Fatalf("bin=%s version=%q err=%v", bin, yt.version, err)
	}
	if _, err := d.ytVersion(context.Background(), broken); err == nil || !strings.Contains(err.Error(), "exit status 127: error while loading shared libraries") {
		t.Fatalf("error = %v", err)
	}
	if !strings.Contains(strings.Join(d.ytEnv(), "\n"), "TMPDIR="+filepath.Join(data, "tmp")) {
		t.Fatal("yt-dlp has no temp folder of its own")
	}
}
