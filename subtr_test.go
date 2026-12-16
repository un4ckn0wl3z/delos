package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseSubsAndText(t *testing.T) {
	srt := "1\r\n00:00:01,500 --> 00:00:03,000\r\n<i>Hello</i> there\r\nfriend\r\n\r\n2\r\n00:01:02,000 --> 00:01:04,250\r\n{\\an8}Up top\r\n\r\n"
	c := parseSubs(decodeSubText([]byte(srt)))
	if len(c) != 2 || c[0].Start != 1.5 || c[1].End != 64.25 || c[0].Text != "<i>Hello</i> there\nfriend" {
		t.Fatalf("%+v", c)
	}
	if cleanCue(c[0].Text) != "Hello there\nfriend" || cleanCue(c[1].Text) != "Up top" {
		t.Fatal(cleanCue(c[0].Text), cleanCue(c[1].Text))
	}
	v := string(writeVTT(c))
	if !strings.HasPrefix(v, "WEBVTT\n\n00:00:01.500 --> 00:00:03.000\n") {
		t.Fatal(v)
	}
	if !strings.Contains(string(writeSRT(c)), "2\n00:01:02,000 --> 00:01:04,250\n") {
		t.Fatal(string(writeSRT(c)))
	}
	// an old Thai file (TIS-620): สวัสดี
	if got := decodeSubText([]byte{0xCA, 0xC7, 0xD1, 0xCA, 0xB4, 0xD5}); got != "สวัสดี" {
		t.Fatalf("thai %q", got)
	}
	if got := decodeSubText([]byte("caf\xe9 \x93x\x94")); got != "café “x”" {
		t.Fatalf("1252 %q", got)
	}
	if got := decodeSubText([]byte{0xFF, 0xFE, 'h', 0, 'i', 0}); got != "hi" {
		t.Fatalf("utf16 %q", got)
	}
}

func TestSidecars(t *testing.T) {
	dir := t.TempDir()
	touch := func(p string) {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755)
		os.WriteFile(filepath.Join(dir, p), []byte("1\n00:00:01,000 --> 00:00:02,000\nHi\n"), 0o644)
	}
	touch("Film (2020).mkv")
	touch("Film (2020).en.srt")
	touch("Film (2020).srt")
	touch("Other.srt")
	touch("Subs/2_English.srt")
	touch("Subs/3_Thai.srt")
	got := sidecarFiles(filepath.Join(dir, "Film (2020).mkv"))
	if len(got) != 4 {
		t.Fatalf("%v", got)
	}
	l, title := sidecarLang(filepath.Join(dir, "Film (2020).en.srt"), "Film (2020)")
	if l != "eng" || title != "en" {
		t.Fatal(l, title)
	}
	if l, _ := sidecarLang(filepath.Join(dir, "Subs/3_Thai.srt"), "Film (2020)"); l != "tha" {
		t.Fatal(l)
	}
	// two videos in the folder: Subs/ isn't one film's
	touch("Second.mkv")
	if got := sidecarFiles(filepath.Join(dir, "Film (2020).mkv")); len(got) != 2 {
		t.Fatalf("%v", got)
	}
	// they follow the video
	moveSidecars(sidecarsBeside(filepath.Join(dir, "Film (2020).mkv")), filepath.Join(dir, "Film (2020).mkv"), filepath.Join(dir, "New.mkv"))
	if !fileExists(filepath.Join(dir, "New.en.srt")) || !fileExists(filepath.Join(dir, "New.srt")) || fileExists(filepath.Join(dir, "Film (2020).srt")) {
		t.Fatal("not moved")
	}
}

func TestPickSource(t *testing.T) {
	subs := []SubInfo{
		{Index: 0, Language: "eng", Title: "Forced", Text: true, Forced: true},
		{Index: 1, Language: "eng", Title: "SDH", Text: true},
		{Index: 2, Language: "eng", Text: true},
		{Index: 3, Language: "fre", Text: true},
		{Index: 4, Language: "eng", Text: false},
	}
	if i := pickSource(subs, "tha"); i != 2 {
		t.Fatal(i)
	}
	if i := pickSource(subs[3:], "tha"); i != 0 {
		t.Fatal(i)
	}
	if i := pickSource(subs[4:], "tha"); i != -1 {
		t.Fatal(i)
	}
}

// The LLM gets the lines as a JSON array and answers one; a wrong count is tried again in halves.
func TestChatTranslate(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(401)
			w.Write([]byte(`{"error":{"message":"bad key"}}`))
			return
		}
		var b struct{ Messages []chatMsg }
		json.NewDecoder(r.Body).Decode(&b)
		u := b.Messages[len(b.Messages)-1].Content.(string)
		arr := u[strings.LastIndex(u, "\n")+1:]
		var in []string
		json.Unmarshal([]byte(arr), &in)
		out := make([]string, len(in))
		for i, s := range in {
			out[i] = "TH:" + s
		}
		if len(in) == 4 { // merges two lines when given four
			out = out[:3]
		}
		res, _ := json.Marshal(out)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": "```json\n" + string(res) + "\n```"}}}})
	}))
	defer srv.Close()
	s := &Server{subtr: &subTr{}}
	eng, _, err := s.translator("api", SubTrSettings{APIURL: srv.URL + "/v1", APIKey: "k", APIModel: "m"}, true)
	if err != nil {
		t.Fatal(err)
	}
	in := []string{"a", "b", "c\nd", "e"}
	res, err := translateSplit(context.Background(), eng, in, nil, "th", "", 0)
	if err != nil || len(res) != 4 || res[2] != "TH:c\nd" || res[3] != "TH:e" {
		t.Fatalf("%q %v", res, err)
	}
	if calls.Load() != 3 {
		t.Fatal("calls", calls.Load())
	}
	eng, _, _ = s.translator("api", SubTrSettings{APIURL: srv.URL + "/v1", APIKey: "wrong", APIModel: "m"}, true)
	calls.Store(0)
	if _, err := translateSplit(context.Background(), eng, in, nil, "th", "", 0); err == nil || !strings.Contains(err.Error(), "bad key") || calls.Load() != 1 {
		t.Fatal(err, calls.Load())
	}
}

func TestDeepL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Text   []string `json:"text"`
			Target string   `json:"target_lang"`
		}
		json.NewDecoder(r.Body).Decode(&b)
		if r.Header.Get("Authorization") != "DeepL-Auth-Key x:fx" || b.Target != "TH" {
			w.WriteHeader(403)
			return
		}
		var tr []map[string]string
		for _, s := range b.Text {
			tr = append(tr, map[string]string{"text": "ไทย " + s})
		}
		json.NewEncoder(w).Encode(map[string]any{"translations": tr})
	}))
	defer srv.Close()
	deeplBase = srv.URL
	defer func() { deeplBase = "" }()
	res, err := deeplTranslate(context.Background(), "x:fx", []string{"one", "two"}, nil, "th", "")
	if err != nil || len(res) != 2 || res[1] != "ไทย two" {
		t.Fatal(res, err)
	}
}

// The admin's PC: Delos Bridge asks for work with its worker token and sends the answer back.
func TestPCWorker(t *testing.T) {
	workWait = 2 * time.Second
	defer func() { workWait = 25 * time.Second }()
	dir := t.TempDir()
	users, err := NewUserStore(dir)
	if err != nil {
		t.Skip(err)
	}
	s := &Server{cfg: Config{DataDir: dir, Secret: []byte("0123456789abcdef0123456789abcdef")}, users: users, subtr: &subTr{}}
	if _, err := users.Add("admin", "secret-pass-1", true); err != nil {
		t.Skip(err)
	}
	w := httptest.NewRecorder()
	s.handleWorkerToken(w, withUser(httptest.NewRequest("POST", "/", nil), "admin"))
	var tk struct{ Token string }
	json.Unmarshal(w.Body.Bytes(), &tk)
	if _, ok := s.workerTokenUser(tk.Token); !ok {
		t.Fatal("token", w.Body.String())
	}
	work := func(body string) map[string]json.RawMessage {
		w := httptest.NewRecorder()
		s.handleSubtrWork(w, httptest.NewRequest("POST", "/api/subtr/work?wt="+tk.Token, strings.NewReader(body)))
		var m map[string]json.RawMessage
		json.Unmarshal(w.Body.Bytes(), &m)
		if w.Code != 200 {
			t.Error(w.Code, w.Body.String())
		}
		return m
	}
	// the bridge says hello (no work yet: answers after a while — not waited for here)
	go work(`{"models":["qwen3:8b"]}`)
	time.Sleep(100 * time.Millisecond)
	if on, models, _ := s.subtr.pc.state(); !on || len(models) != 1 {
		t.Fatal("not online")
	}
	done := make(chan string)
	go func() {
		out, err := s.subtr.pc.chat(context.Background(), "qwen3:8b", 16384, []chatMsg{{Role: "user", Content: "hi"}})
		if err != nil {
			out = "ERR " + err.Error()
		}
		done <- out
	}()
	var task pcTask
	for i := 0; i < 50 && task.ID == ""; i++ {
		m := work(`{}`)
		json.Unmarshal(m["task"], &task)
	}
	if task.Model != "qwen3:8b" || task.Messages[0].Content != "hi" || task.Ctx != 16384 {
		t.Fatalf("%+v", task)
	}
	go work(`{"result":{"id":"` + task.ID + `","content":"[\"สวัสดี\"]"}}`)
	if got := <-done; got != `["สวัสดี"]` {
		t.Fatal(got)
	}
	w = httptest.NewRecorder()
	s.handleSubtrWork(w, httptest.NewRequest("POST", "/api/subtr/work?wt=bad.token", strings.NewReader(`{}`)))
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
	_ = errors.New
	_ = io.EOF
}

func TestAboutFile(t *testing.T) {
	ix := &Indexer{libs: map[string]*LibIndex{"tv": {
		Items: map[string]*Item{"Show/S01E02.mkv": {Path: "tv/Show/S01E02.mkv", Show: "show", Season: 1, Episode: 2, EpisodeTitle: "The Box", EpisodeOverview: "They open it."}},
		Shows: map[string]*ShowMeta{"show": {Title: "Show", Year: 2020, Genres: []string{"Drama"}, Overview: "Two friends.", Cast: []Person{{Name: "Ann Lee", Role: "May"}}}},
	}}}
	a := ix.aboutFile("tv/Show/S01E02.mkv")
	for _, want := range []string{"TV series: Show (2020)", "Genres: Drama", "Ann Lee as May", "S01E02 “The Box”", "They open it."} {
		if !strings.Contains(a, want) {
			t.Fatalf("missing %q in:\n%s", want, a)
		}
	}
	if ix.aboutFile("tv/nope.mkv") != "" {
		t.Fatal("unknown file")
	}
}

func TestSrcChoice(t *testing.T) {
	subs := []SubInfo{
		{Index: 0, Language: "tha", Codec: "subrip", Text: true},
		{Index: 1, Language: "eng", Title: "SDH", Codec: "subrip", Text: true},
		{Index: 2, Language: "eng", Codec: "hdmv_pgs_subtitle"},
		{Index: 3, Language: "eng", Codec: "subrip", Extra: "file", Title: "en", Text: true},
	}
	c := &srcChoice{Index: 1, Lang: "eng", Title: "SDH", Codec: "subrip", single: true}
	if c.find(subs) != 1 {
		t.Fatal("single")
	}
	// another episode: the track like it, wherever it is
	c = &srcChoice{Index: 5, Lang: "eng", Title: "SDH", Codec: "subrip"}
	if c.find(subs) != 1 {
		t.Fatal("like it")
	}
	// a .srt beside each episode is named after it
	c = &srcChoice{Lang: "eng", Title: "S01E01.en", Codec: "subrip", Extra: "file"}
	if c.find(subs) != 3 {
		t.Fatal("file")
	}
	if (&srcChoice{Lang: "jpn", Codec: "subrip"}).find(subs) != -1 {
		t.Fatal("none")
	}
}

// Translations into one language: one set per translator + model, ★ main kept on remake.
func TestTrStoreSets(t *testing.T) {
	st := openTrStore(t.TempDir())
	k := "main/Film.mkv"
	put := func(id, engine, model string, at int64) {
		if _, err := st.put(k, trTrack{ID: id, Lang: "th", Engine: engine, Model: model, At: at}, []byte("WEBVTT\n")); err != nil {
			t.Fatal(err)
		}
	}
	put("a", "pc", "gemma4:26b", 1)
	put("b", "deepl", "", 2)
	put("o", "api", "", 3)
	st.put(k, trTrack{ID: "r", Lang: "th", Kind: "ocr", At: 4}, []byte("WEBVTT\n"))
	if n := len(st.list(k)); n != 4 {
		t.Fatal(n)
	}
	if m := mainOf(st.list(k), "th"); st.list(k)[m].ID != "o" {
		t.Fatal("newest should be main", m)
	}
	if !st.setMain(k, "a") || st.setMain(k, "r") {
		t.Fatal("setMain")
	}
	put("a2", "pc", "gemma4:26b", 5) // the same translator again: replaces a, keeps its ★
	v := st.list(k)
	if len(v) != 4 || v[mainOf(v, "th")].ID != "a2" {
		t.Fatalf("%+v", v)
	}
	put("q", "pc", "qwen3:8b", 6) // another model on the PC: kept beside
	if v = st.list(k); len(v) != 5 || v[mainOf(v, "th")].ID != "a2" {
		t.Fatalf("%+v", v)
	}
	if (trTrack{Engine: "deepl"}).translator() != "DeepL" {
		t.Fatal("name")
	}
}

func TestKeepEdits(t *testing.T) {
	cues := []subCue{{Start: 1.023, End: 2, Text: "a"}, {Start: 3.5, End: 4, Text: "b"}, {Start: 5, End: 6, Text: "c"}}
	out, kept := keepEdits(cues, map[string]string{"1023": "A!", "5000": "", "9999": "gone"})
	if len(out) != 2 || out[0].Text != "A!" || out[1].Text != "b" || len(kept) != 2 || kept["5000"] != "" {
		t.Fatalf("%+v %v", out, kept)
	}
	if _, k := keepEdits(cues, map[string]string{"1": "x"}); k != nil {
		t.Fatal("no match should keep no edits")
	}
}
