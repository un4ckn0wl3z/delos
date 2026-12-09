package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"2.8.91", "2.8.90", true}, {"v2.8.91", "2.8.91", false}, {"2.8.10", "2.8.9", true}, {"2.9", "2.8.99", true},
		{"2.8.9", "2.8.10", false}, {"3.0.0", "dev", false}, {"x", "1.0", false}} {
		if newer(c.a, c.b) != c.want {
			t.Errorf("newer(%s, %s) != %v", c.a, c.b, c.want)
		}
	}
}

// a fake GitHub: the latest release with this system's bridge (bin), its digest, and SHA256SUMS
func fakeGitHub(t *testing.T, tag string, bin []byte, digest string, sums bool) *httptest.Server {
	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/releases/latest":
			a := []map[string]any{{"name": assetName(), "browser_download_url": ts.URL + "/dl/bin", "digest": digest, "size": len(bin)}}
			if sums {
				a = append(a, map[string]any{"name": "SHA256SUMS", "browser_download_url": ts.URL + "/dl/sums"})
			}
			json.NewEncoder(w).Encode(map[string]any{"tag_name": tag, "assets": a})
		case "/dl/bin":
			w.Write(bin)
		case "/dl/sums":
			h := sha256.Sum256(bin)
			w.Write([]byte("0000  delos-server-linux-amd64\n" + hex.EncodeToString(h[:]) + "  " + assetName() + "\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	return ts
}

func testUpdater(t *testing.T, ts *httptest.Server) (*Updater, string, *string) {
	exe := filepath.Join(t.TempDir(), "delos-bridge")
	os.WriteFile(exe, []byte("old"), 0o755)
	restarted := new(string)
	u := &Updater{api: ts.URL, repo: "o/r", exe: exe, client: ts.Client(), restart: func(e string) { *restarted = e }, on: func() bool { return true }}
	return u, exe, restarted
}

func TestUpdate(t *testing.T) {
	old := version
	version = "2.8.90"
	defer func() { version = old }()
	bin := []byte("the new bridge")
	h := sha256.Sum256(bin)
	good := "sha256:" + hex.EncodeToString(h[:])

	// newer, with GitHub's digest: put in place, restarted into
	u, exe, restarted := testUpdater(t, fakeGitHub(t, "v2.8.91", bin, good, false))
	if err := u.Check(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(bin) || *restarted != exe {
		t.Fatalf("not updated: %q, restarted %q", b, *restarted)
	}
	if _, latest, st := u.Status(); latest != "2.8.91" || st == "" {
		t.Fatalf("status %q %q", latest, st)
	}

	// the same version: nothing
	u, exe, restarted = testUpdater(t, fakeGitHub(t, "v2.8.90", bin, good, false))
	u.Check(context.Background(), true)
	if b, _ := os.ReadFile(exe); string(b) != "old" || *restarted != "" {
		t.Fatal("updated to the same version")
	}

	// a download that doesn't match: thrown away, the old one stays
	u, exe, restarted = testUpdater(t, fakeGitHub(t, "v2.8.91", bin, "sha256:"+hex.EncodeToString(make([]byte, 32)), false))
	if err := u.Check(context.Background(), true); err == nil {
		t.Fatal("a bad checksum was accepted")
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" || *restarted != "" {
		t.Fatal("a bad download replaced the bridge")
	}
	if _, err := os.Stat(exe + ".new"); err == nil {
		t.Fatal("the bad download was left behind")
	}

	// no digest: SHA256SUMS
	u, exe, _ = testUpdater(t, fakeGitHub(t, "v2.9.0", bin, "", true))
	if err := u.Check(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(bin) {
		t.Fatal("not updated from SHA256SUMS")
	}

	// no checksum at all: refused
	u, exe, _ = testUpdater(t, fakeGitHub(t, "v2.9.0", bin, "", false))
	if err := u.Check(context.Background(), true); err == nil {
		t.Fatal("updated without a checksum")
	}

	// only looking (install=false): nothing changes
	u, exe, restarted = testUpdater(t, fakeGitHub(t, "v2.9.0", bin, good, false))
	u.Check(context.Background(), false)
	if b, _ := os.ReadFile(exe); string(b) != "old" || *restarted != "" {
		t.Fatal("installed while only looking")
	}

	// a development build never updates
	version = "dev"
	u, exe, _ = testUpdater(t, fakeGitHub(t, "v9.0.0", bin, good, false))
	u.Check(context.Background(), true)
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatal("a dev build updated itself")
	}
}

func TestStoreAutoUpdate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	st, _ := openStore(p)
	if !st.AutoUpdate() {
		t.Fatal("off by default")
	}
	st.Set("https://a.example", true)
	st.SetAutoUpdate(false)
	st2, err := openStore(p)
	if err != nil || st2.AutoUpdate() || !st2.Has("https://a.example") {
		t.Fatalf("not kept: %v %v", err, st2.AutoUpdate())
	}
	// an old config (origins only): on
	os.WriteFile(p, []byte(`{"origins":["https://a.example"]}`), 0o600)
	st3, _ := openStore(p)
	if !st3.AutoUpdate() {
		t.Fatal("old config: off")
	}
}
