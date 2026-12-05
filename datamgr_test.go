package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDataManager(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "users.json"), []byte(`{"version":1,"users":{}}`), 0o600)
	os.WriteFile(filepath.Join(dir, "watchlists.json"), []byte(`{"a":[]}`), 0o600)
	os.MkdirAll(filepath.Join(dir, "index"), 0o700)
	os.WriteFile(filepath.Join(dir, "index", "main.json"), []byte(`{}`), 0o600)
	os.MkdirAll(filepath.Join(dir, "tls"), 0o700)
	os.WriteFile(filepath.Join(dir, "tls", "x.json"), []byte(`{}`), 0o600)
	os.MkdirAll(filepath.Join(dir, "trickplay"), 0o700)
	os.WriteFile(filepath.Join(dir, "trickplay", "y.json"), []byte(`{}`), 0o600)
	s := &Server{cfg: Config{DataDir: dir}}

	for _, bad := range []string{"../x.json", "/etc/x.json", "tls/x.json", "acme.json", "trickplay/y.json", ".edits/a.json", "secret.key", ""} {
		if _, err := s.dataRel(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	list := func() []dataFileInfo {
		w := httptest.NewRecorder()
		s.handleDataList(w, httptest.NewRequest("GET", "/api/admin/data", nil))
		var v struct{ Files []dataFileInfo }
		json.Unmarshal(w.Body.Bytes(), &v)
		return v.Files
	}
	if l := list(); len(l) != 3 || l[0].Path != "users.json" || l[2].Path != "index/main.json" {
		t.Fatalf("list %+v", l)
	}
	stage := func(body string) int {
		w := httptest.NewRecorder()
		s.handleDataStage(w, httptest.NewRequest("POST", "/api/admin/data/stage", bytes.NewBufferString(body)))
		return w.Code
	}
	if c := stage(`{"path":"users.json","content":{"version":1,"users":{"x":{"admin":true}}}}`); c != 200 {
		t.Fatal("stage", c)
	}
	if c := stage(`{"path":"users.json","content":"{not json"}`); c != 200 { // a JSON string is valid JSON…
		t.Fatal(c)
	}
	stage(`{"path":"users.json","content":{"version":1,"users":{"x":{"admin":true,"big":9007199254740993}}}}`)
	stage(`{"path":"watchlists.json","delete":true}`)
	stage(`{"path":"index/new.json","content":[1,2]}`)
	if c := stage(`{"path":"tls/x.json","content":{}}`); c != 400 {
		t.Fatal("tls staged", c)
	}
	if st := s.dataStaged(); len(st) != 3 || st["watchlists.json"] != "delete" || st["index/new.json"] != "edit" {
		t.Fatalf("staged %+v", st)
	}
	// nothing changes until a restart with .ready
	applyPendingEdits(dir)
	if b, _ := os.ReadFile(filepath.Join(dir, "users.json")); string(b) != `{"version":1,"users":{}}` {
		t.Fatal("applied without .ready")
	}
	os.WriteFile(filepath.Join(dir, dataEditsDir, ".ready"), []byte("admin"), 0o600)
	applyPendingEdits(dir)
	if b, _ := os.ReadFile(filepath.Join(dir, "users.json")); string(b) != `{"version":1,"users":{"x":{"admin":true,"big":9007199254740993}}}` {
		t.Fatalf("users.json = %s", b)
	}
	if fileExists(filepath.Join(dir, "watchlists.json")) || !fileExists(filepath.Join(dir, "index", "new.json")) || fileExists(filepath.Join(dir, dataEditsDir)) {
		t.Fatal("delete / new file / cleanup")
	}
}
