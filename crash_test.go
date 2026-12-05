package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// a tiny protobuf writer for test tombstones
type pbw struct{ b []byte }

func (w *pbw) varint(x uint64) {
	for x >= 0x80 {
		w.b = append(w.b, byte(x)|0x80)
		x >>= 7
	}
	w.b = append(w.b, byte(x))
}
func (w *pbw) u(num int, v uint64) { w.varint(uint64(num)<<3 | 0); w.varint(v) }
func (w *pbw) s(num int, v []byte) {
	w.varint(uint64(num)<<3 | 2)
	w.varint(uint64(len(v)))
	w.b = append(w.b, v...)
}
func (w *pbw) str(num int, v string) { w.s(num, []byte(v)) }

func frame(pc uint64, fn, file string) []byte {
	var w pbw
	w.u(1, pc)
	w.u(2, pc+0x7000000000)
	w.str(4, fn)
	w.u(5, 24)
	w.str(6, file)
	w.str(8, "abc123")
	return w.b
}

func testTombstone(fn string) []byte {
	var sig, th, th2, ent, ent2, logs, msg, t pbw
	sig.u(1, 11)
	sig.str(2, "SIGSEGV")
	sig.u(3, 1)
	sig.str(4, "SEGV_MAPERR")
	sig.u(8, 1)
	sig.u(9, 0x18)
	th.u(1, 4242)
	th.str(2, "mpv/vo")
	th.s(4, frame(0x1234, fn, "/data/app/x/lib/arm64/libmpv.so"))
	th.s(4, frame(0x5678, "mp_dispatch_queue_process", "/data/app/x/lib/arm64/libmpv.so"))
	th.s(4, frame(0x9abc, "__start_thread", "/apex/com.android.runtime/lib64/bionic/libc.so"))
	ent.u(1, 4242)
	ent.s(2, th.b)
	th2.u(1, 4200)
	th2.str(2, "1.ui")
	th2.s(4, frame(0x42, "epoll_wait", "/apex/com.android.runtime/lib64/bionic/libc.so"))
	ent2.u(1, 4200)
	ent2.s(2, th2.b)
	msg.str(1, "12-05 14:13:01.123")
	msg.u(4, 4)
	msg.str(5, "flutter")
	msg.str(6, "leaving the player")
	logs.str(1, "main")
	logs.s(2, msg.b)
	t.u(1, 1)
	t.str(2, "samsung/a54/a54:14/UP1A/user/release-keys")
	t.u(5, 4200)
	t.u(6, 4242)
	t.str(9, "dev.un4ckn0wl3z.streammkv")
	t.s(10, sig.b)
	t.s(16, ent.b)
	t.s(16, ent2.b)
	t.s(17, []byte{8, 1}) // a memory mapping we skip
	t.s(18, logs.b)
	return t.b
}

func gz64(b []byte) string {
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	z.Write(b)
	z.Close()
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestTombstoneDecode(t *testing.T) {
	ts, err := decodeTombstone(testTombstone("vo_android_uninit"))
	if err != nil {
		t.Fatal(err)
	}
	if got := ts.title(); got != "SIGSEGV in libmpv.so (vo_android_uninit) — thread mpv/vo" {
		t.Fatalf("title %q", got)
	}
	txt := ts.text()
	for _, want := range []string{"signal 11 (SIGSEGV), code 1 (SEGV_MAPERR), fault addr 0x18", "#00 pc 0000000000001234  /data/app/x/lib/arm64/libmpv.so (vo_android_uninit+24) (BuildId: abc123)", `tid 4200 "1.ui"`, "I flutter: leaving the player", "arm64"} {
		if !strings.Contains(txt, want) {
			t.Errorf("missing %q in\n%s", want, txt)
		}
	}
	if _, err := decodeTombstone([]byte("plain text, not a tombstone")); err == nil {
		t.Error("text decoded as a tombstone")
	}
}

func TestCrashReports(t *testing.T) {
	s := testServer(t)
	post := func(body map[string]any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "/api/crash", bytes.NewReader(b))
		r = withUser(r, "alice")
		w := httptest.NewRecorder()
		s.handleCrashReport(w, r)
		return w
	}
	for i := 0; i < 2; i++ {
		if w := post(map[string]any{"kind": "native", "time": 1764900000000 + i, "version": "2.8.73", "platform": "android", "device": "samsung SM-A546E", "os": "Android 14", "traceGz": gz64(testTombstone("vo_android_uninit"))}); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	post(map[string]any{"kind": "native", "platform": "android", "traceGz": gz64(testTombstone("ao_audiotrack_uninit"))})
	post(map[string]any{"kind": "dart", "platform": "android", "title": "Null check operator used on a null value", "text": "Null check operator used on a null value\n#0 _PlayerScreenState.build (package:streammkv/screens/player_screen.dart:1102:7)\n#1 StatefulElement.build"})
	post(map[string]any{"kind": "dart", "platform": "android", "title": "Null check operator used on a null value", "text": "Null check operator used on a null value\n#0 _PlayerScreenState.build (package:streammkv/screens/player_screen.dart:1102:9)\n#1 StatefulElement.build"})
	if w := post(map[string]any{"kind": "native", "traceGz": "!!"}); w.Code != 400 {
		t.Fatal("bad trace accepted", w.Code)
	}
	l := s.crashes.List()
	if len(l) != 3 {
		t.Fatalf("%d groups: %+v", len(l), l)
	}
	var vo CrashGroup
	for _, g := range l {
		if strings.Contains(g.Title, "vo_android_uninit") {
			vo = g
		}
	}
	if vo.Count != 2 || vo.Where != "libmpv.so vo_android_uninit" || vo.Users[0] != "alice" || vo.Text != "" {
		t.Fatalf("group %+v", vo)
	}
	full, _ := s.crashes.Get(vo.ID)
	if !strings.Contains(full.Text, "samsung SM-A546E") || len(full.Recent) != 2 {
		t.Fatalf("full %+v", full)
	}
	// survives a restart
	if c := NewCrashes(s.cfg.DataDir); len(c.g) != 3 {
		t.Fatal("not saved")
	}
	if s.crashes.Delete("") != 3 || len(s.crashes.List()) != 0 {
		t.Fatal("clear")
	}
	_ = http.StatusOK
}

func testServer(t *testing.T) *Server {
	dir := t.TempDir()
	return &Server{cfg: Config{DataDir: dir}, crashes: NewCrashes(dir)}
}

func withUser(r *http.Request, u string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), ctxUser, u))
}

// Who had a crash: one row per user × device × OS × version, counted, so the admin page can
// filter by them; kept across a restart, capped, and rebuilt for groups saved before it.
func TestCrashWho(t *testing.T) {
	s := testServer(t)
	post := func(user, device, version string) {
		b, _ := json.Marshal(map[string]any{"kind": "dart", "platform": "android", "version": version, "device": device, "os": "Android 14",
			"title": "Server did not respond (timeout)", "text": "Server did not respond (timeout)\n#0 Api._req (package:streammkv/api.dart:60)"})
		r := withUser(httptest.NewRequest("POST", "/api/crash", bytes.NewReader(b)), user)
		w := httptest.NewRecorder()
		s.handleCrashReport(w, r)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	post("anuwat", "Xiaomi 21051182G", "2.8.75")
	post("anuwat", "Xiaomi 21051182G", "2.8.75")
	post("anuwat", "samsung SM-A528B", "2.8.75")
	post("bee", "Xiaomi 21051182G", "2.8.78")
	l := s.crashes.List()
	if len(l) != 1 || l[0].Count != 4 {
		t.Fatalf("%+v", l)
	}
	got := map[string]int{}
	for _, w := range l[0].Who {
		got[w.User+"|"+w.Device+"|"+w.Version] = w.Count
		if w.OS != "Android 14" || w.Last == 0 {
			t.Errorf("row %+v", w)
		}
	}
	want := map[string]int{"anuwat|Xiaomi 21051182G|2.8.75": 2, "anuwat|samsung SM-A528B|2.8.75": 1, "bee|Xiaomi 21051182G|2.8.78": 1}
	if len(got) != len(want) {
		t.Fatalf("who %v", got)
	}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("%s: %d, want %d", k, got[k], n)
		}
	}
	// a copy: counting more doesn't change what List handed out
	before := l[0].Who[0].Count
	post("anuwat", "Xiaomi 21051182G", "2.8.75")
	post("bee", "Xiaomi 21051182G", "2.8.78")
	if l[0].Who[0].Count != before {
		t.Error("List shares Who with the store")
	}
	// survives a restart
	c := NewCrashes(s.cfg.DataDir)
	if g := c.List()[0]; len(g.Who) != 3 || g.Count != 6 {
		t.Fatalf("after restart %+v", g)
	}

	// a group saved before Who existed: rebuilt from its Recent list
	g := &CrashGroup{ID: "old", Kind: "dart", Platform: "android", Count: 40, Users: []string{"x"}, Versions: []string{"2.8.70"},
		Recent: []CrashOccur{{Time: 1, User: "x", Device: "Pixel 7", Version: "2.8.70"}, {Time: 2, User: "x", Device: "Pixel 7", Version: "2.8.70"}, {Time: 3, User: "y", Device: "OnePlus 9", Version: "2.8.71"}}}
	c.mu.Lock()
	c.saveLocked(g)
	c.mu.Unlock()
	old, ok := NewCrashes(s.cfg.DataDir).Get("old")
	if !ok || len(old.Who) != 2 || old.Who[0].Count != 2 || old.Who[1].User != "y" || old.Who[1].Last != 3 {
		t.Fatalf("old group %+v", old.Who)
	}

	// capped: the one not seen for the longest goes
	cg := &CrashGroup{}
	for i := 0; i < crashMaxWho+5; i++ {
		cg.tally(CrashOccur{Time: int64(1000 + i), User: "u", Device: strings.Repeat("d", i%7+1), Version: string(rune('a' + i%26)), OS: string(rune('A' + i/26))})
	}
	if len(cg.Who) != crashMaxWho {
		t.Fatalf("%d rows", len(cg.Who))
	}
	for _, w := range cg.Who {
		if w.Last < 1005 {
			t.Fatalf("kept an old row %+v", w)
		}
	}
}
