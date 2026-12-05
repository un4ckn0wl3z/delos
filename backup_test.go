package main

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func snapTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	os.MkdirAll(data, 0o700)
	media := filepath.Join(dir, "old-media", "Movies")
	os.MkdirAll(media, 0o755)
	users, err := NewUserStore(data)
	if err != nil {
		t.Fatal(err)
	}
	users.AddBootstrap("boss", "secret1")
	libs, _, err := NewLibraryStore(data, media, map[string]bool{".mkv": true})
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{cfg: Config{DataDir: data}, users: users, libs: libs, settings: NewSettingsStore(data)}
	s.progress = NewProgressStore(data, "boss")
	s.stats = NewStats(data)
	s.clients = NewClients(data)
	s.parties = NewParties(s, data)
	s.musicStates = NewMusicStates(data)
	s.snaps = &Snapshots{s: s}
	// a bit of everything: data, a nested folder, caches and programs that stay out
	os.WriteFile(filepath.Join(data, "secret.key"), []byte(strings.Repeat("k", 32)), 0o600)
	os.MkdirAll(filepath.Join(data, "chat", "files"), 0o700)
	os.WriteFile(filepath.Join(data, "chat", "files", "a.jpg"), []byte("jpg"), 0o600)
	os.MkdirAll(filepath.Join(data, "index"), 0o700)
	os.WriteFile(filepath.Join(data, "index", "main.json"), []byte(`{"edits":1}`), 0o600)
	os.MkdirAll(filepath.Join(data, "covers"), 0o700)
	os.WriteFile(filepath.Join(data, "covers", "c.jpg"), []byte("cover"), 0o600)
	for _, junk := range []string{"bin/ffmpeg", "tmp/x", "trickplay/y", "lyrics/z", "rtorrent/session", "abc.vtt", "x.tmp"} {
		p := filepath.Join(data, filepath.FromSlash(junk))
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, []byte("junk"), 0o600)
	}
	return s, dir
}

func snapNames(t *testing.T, file string) []string {
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, _ := gzip.NewReader(f)
	tr := tar.NewReader(gz)
	var names []string
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		names = append(names, h.Name)
	}
	return names
}

func TestSnapshotCreateAndRestore(t *testing.T) {
	s, dir := snapTestServer(t)
	data := s.cfg.DataDir
	info, err := s.snaps.Create("manual", false)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(s.snaps.Dir(), info.Name)
	names := snapNames(t, file)
	if names[0] != "manifest.json" {
		t.Fatalf("manifest not first: %v", names)
	}
	have := strings.Join(names, " ")
	for _, want := range []string{"data/users.json", "data/libraries.json", "data/secret.key", "data/chat/files/a.jpg", "data/index/main.json"} {
		if !strings.Contains(have, want) {
			t.Errorf("missing %s in %v", want, names)
		}
	}
	for _, not := range []string{"bin/", "tmp/", "trickplay", "lyrics", "rtorrent", ".vtt", ".tmp", "covers/", "backups"} {
		if strings.Contains(have, not) {
			t.Errorf("%s shouldn't be in the snapshot: %v", not, names)
		}
	}
	if m, err := readManifest(file); err != nil || m.Libraries[0].Path == "" || m.Users != 1 {
		t.Fatalf("manifest %+v %v", m, err)
	}
	if l := s.snaps.List(); len(l) != 1 || l[0].Kind != "manual" {
		t.Fatalf("list %+v", l)
	}
	withArt, _ := s.snaps.Create("auto", true)
	if !strings.Contains(strings.Join(snapNames(t, filepath.Join(s.snaps.Dir(), withArt.Name)), " "), "data/covers/c.jpg") {
		t.Error("artwork missing")
	}

	// change things after the snapshot, then restore it with the media moved
	os.WriteFile(filepath.Join(data, "chat", "files", "a.jpg"), []byte("changed"), 0o600)
	os.WriteFile(filepath.Join(data, "later.json"), []byte("{}"), 0o600)
	oldMedia := filepath.Join(dir, "old-media")
	newMedia := filepath.Join(dir, "new-media")
	os.MkdirAll(filepath.Join(newMedia, "Movies"), 0o755)
	if _, err := s.snaps.Stage(file, []PathMap{{From: oldMedia, To: newMedia}}, true); err != nil {
		t.Fatal(err)
	}
	applyPendingRestore(data)
	if b, _ := os.ReadFile(filepath.Join(data, "chat", "files", "a.jpg")); string(b) != "jpg" {
		t.Errorf("chat file not restored: %q", b)
	}
	if _, err := os.Stat(filepath.Join(data, "later.json")); err == nil {
		t.Error("a file made after the snapshot survived the restore")
	}
	for _, kept := range []string{"bin/ffmpeg", "trickplay/y", "rtorrent/session", "covers/c.jpg"} {
		if _, err := os.Stat(filepath.Join(data, filepath.FromSlash(kept))); err != nil {
			t.Errorf("%s should be left alone: %v", kept, err)
		}
	}
	if _, err := os.Stat(filepath.Join(data, ".restore")); err == nil {
		t.Error(".restore left behind")
	}
	var lf struct{ Libraries []Library }
	b, _ := os.ReadFile(filepath.Join(data, "libraries.json"))
	json.Unmarshal(b, &lf)
	if len(lf.Libraries) != 1 || lf.Libraries[0].Path != filepath.Join(newMedia, "Movies") {
		t.Fatalf("library not mapped: %+v", lf.Libraries)
	}
	// nothing staged: nothing happens
	applyPendingRestore(data)
}

func TestSnapshotRejectsBadPaths(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "delos-evil.tar.gz")
	f, _ := os.Create(file)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	mb, _ := json.Marshal(SnapshotManifest{App: "delos", Format: 1})
	tw.WriteHeader(&tar.Header{Name: "manifest.json", Size: int64(len(mb)), Mode: 0o600, Typeflag: tar.TypeReg})
	tw.Write(mb)
	body := []byte("pwned")
	tw.WriteHeader(&tar.Header{Name: "data/../../escape.txt", Size: int64(len(body)), Mode: 0o600, Typeflag: tar.TypeReg})
	tw.Write(body)
	tw.Close()
	gz.Close()
	f.Close()
	dst := filepath.Join(dir, "out")
	os.MkdirAll(dst, 0o700)
	if err := extractSnapshot(file, dst); err == nil {
		t.Fatal("a path outside the folder was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "escape.txt")); err == nil {
		t.Fatal("wrote outside the folder")
	}
}

func TestMapPath(t *testing.T) {
	maps := []PathMap{{From: "/home/a/media", To: "/srv/media"}, {From: "/home/a/media/Music", To: "/mnt/music/"}}
	for in, want := range map[string]string{
		"/home/a/media/Movies":     "/srv/media/Movies",
		"/home/a/media/Music/Rock": "/mnt/music/Rock",
		"/home/a/media":            "/srv/media",
		"/home/a/mediaX":           "/home/a/mediaX",
		"/other":                   "/other",
	} {
		if got := mapPath(in, maps); got != want {
			t.Errorf("%s → %s, want %s", in, got, want)
		}
	}
}

func TestSnapshotPrune(t *testing.T) {
	s, _ := snapTestServer(t)
	st := s.settings.Get()
	st.BackupKeep = 2
	s.settings.Set(st)
	dir := s.snaps.Dir()
	os.MkdirAll(dir, 0o700)
	for i, kind := range []string{"auto", "auto", "auto", "manual"} {
		mb, _ := json.Marshal(SnapshotManifest{App: "delos", Format: 1, Kind: kind, Created: int64(1000 + i)})
		p := filepath.Join(dir, "delos-t"+string(rune('a'+i))+"-"+kind+".tar.gz")
		f, _ := os.Create(p)
		gz := gzip.NewWriter(f)
		tw := tar.NewWriter(gz)
		tw.WriteHeader(&tar.Header{Name: "manifest.json", Size: int64(len(mb)), Mode: 0o600, Typeflag: tar.TypeReg})
		tw.Write(mb)
		tw.Close()
		gz.Close()
		f.Close()
	}
	s.snaps.prune()
	var kinds []string
	for _, x := range s.snaps.List() {
		kinds = append(kinds, x.Kind)
	}
	sort.Strings(kinds)
	if strings.Join(kinds, ",") != "auto,auto,manual" {
		t.Fatalf("after prune: %v", kinds)
	}
}
