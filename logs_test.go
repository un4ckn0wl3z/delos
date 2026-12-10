package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLogBook(t *testing.T) {
	dir := t.TempDir()
	b := NewLogBook(dir)
	day := time.Date(2026, 12, 10, 13, 0, 0, 0, time.Local)
	b.now = func() time.Time { return day }
	// an old file to prune, and one to keep
	os.WriteFile(filepath.Join(dir, "delos-2026-11-01.log"), []byte("old\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "delos-2026-12-05.log"), []byte("recent\n"), 0o600)
	b.SetKeep(func() int { return 14 })
	l := log.New(b, "", 0)
	l.Print("one")
	b.Write([]byte("two\nthr"))
	b.Write([]byte("ee\n"))
	lines, seq := b.After(0)
	if len(lines) != 3 || lines[2].Text != "three" || seq != 3 {
		t.Fatalf("lines: %+v", lines)
	}
	if after, _ := b.After(2); len(after) != 1 || after[0].Text != "three" {
		t.Fatalf("after 2: %+v", after)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "delos-2026-12-10.log"))
	if string(got) != "one\ntwo\nthree\n" {
		t.Fatalf("file: %q", got)
	}
	time.Sleep(100 * time.Millisecond) // prune runs on its own
	if _, err := os.Stat(filepath.Join(dir, "delos-2026-11-01.log")); err == nil {
		t.Error("a file older than 14 days was kept")
	}
	if fs := b.Files(); len(fs) != 2 || fs[0].Name != "delos-2026-12-10.log" {
		t.Errorf("files: %+v", fs)
	}
	// a new day: a new file
	day = day.Add(24 * time.Hour)
	l.Print("four")
	if _, err := os.Stat(filepath.Join(dir, "delos-2026-12-11.log")); err != nil {
		t.Error("no file for the new day")
	}
	// memory keeps the latest only
	for i := 0; i < logRing+10; i++ {
		l.Print(fmt.Sprint("x", i))
	}
	if all, _ := b.After(0); len(all) != logRing || all[len(all)-1].Text != fmt.Sprint("x", logRing+9) {
		t.Fatalf("ring: %d", len(all))
	}
}

func TestAuditAndLogRoutes(t *testing.T) {
	dir := t.TempDir()
	users, err := NewUserStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	users.AddBootstrap("boss", "secret1")
	s := &Server{cfg: Config{Secret: []byte("k"), TokenTTL: time.Hour, DataDir: dir}, users: users, settings: NewSettingsStore(dir), clients: NewClients(dir)}
	s.logs = NewLogBook(filepath.Join(dir, "logs"))
	old := log.Writer()
	log.SetOutput(s.logs)
	defer log.SetOutput(old)
	gen, _ := users.GenOf("boss")
	tok, _ := s.makeToken("boss", gen)
	mux := http.NewServeMux()
	s.logRoutes(mux)
	mux.HandleFunc("POST /api/admin/settings", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		writeJSON(w, 200, map[string]any{})
	}))
	do := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+tok)
		r.Header.Set("Content-Type", "application/json")
		r.RemoteAddr = "203.0.113.7:5555"
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	do("POST", "/api/admin/settings", `{"tmdbKey":"SECRET-VALUE","lyrics":true}`)
	w := do("GET", "/api/admin/logs", "")
	var res struct {
		Lines []LogLine
		Files []logFile
	}
	json.Unmarshal(w.Body.Bytes(), &res)
	var audit string
	for _, l := range res.Lines {
		if strings.Contains(l.Text, "audit:") {
			audit = l.Text
		}
	}
	if !strings.Contains(audit, "boss POST /api/admin/settings {lyrics, tmdbKey} → 200 (from 203.0.113.7)") {
		t.Fatalf("audit line: %q", audit)
	}
	if strings.Contains(audit, "SECRET") {
		t.Fatal("a value went into the log")
	}
	if len(res.Files) != 1 {
		t.Fatalf("files: %+v", res.Files)
	}
	if w := do("GET", "/api/admin/logs/download?file="+res.Files[0].Name, ""); w.Code != 200 || !strings.Contains(w.Body.String(), "audit:") {
		t.Fatalf("download: %d", w.Code)
	}
	if w := do("GET", "/api/admin/logs/download?file=../users.json", ""); w.Code != 400 {
		t.Fatalf("path outside: %d", w.Code)
	}
	w = do("GET", "/api/admin/logs/download?all=1", "")
	zr, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil || len(zr.File) != 1 {
		t.Fatalf("zip: %v", err)
	}
}
