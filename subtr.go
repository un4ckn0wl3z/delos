package main

// Translated subtitles: an admin picks files, a folder or a series (Files tab, or the film /
// series page) and Delos translates one of their text subtitle tracks — the file's own or a
// .srt next to it — into another language, ahead of time, one file after the other. The result
// is a new subtitle track (subfiles.go) every player shows; the video isn't touched.
//
// Who translates, chosen each time: an LLM API (any OpenAI-compatible one: OpenAI, Gemini,
// OpenRouter, DeepSeek…), DeepL, or the admin's own PC — Delos Bridge there asks this server
// for work (POST /api/subtr/work with a worker token) and runs it on Ollama, so the server
// never has to reach the PC. The server's own part is light: reading the track (ffmpeg stream
// copy, cached) and sending text.

import (
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SubTrSettings: Settings → Subtitle translation.
type SubTrSettings struct {
	Off        bool   `json:"off,omitempty"`        // translating turned off (tracks already made still show)
	NoSidecars bool   `json:"noSidecars,omitempty"` // don't show .srt files next to videos
	Lang       string `json:"lang,omitempty"`       // default target, "" = th
	APIURL     string `json:"apiUrl,omitempty"`     // OpenAI-compatible, e.g. https://api.openai.com/v1
	APIKey     string `json:"apiKey,omitempty"`
	APIModel   string `json:"apiModel,omitempty"`
	DeepLKey   string `json:"deeplKey,omitempty"`
	PCModel    string `json:"pcModel,omitempty"`    // Ollama model on the admin's PC
	PCCtx      int    `json:"pcCtx,omitempty"`      // Ollama's context length (num_ctx) sent with each request; 0 = Ollama's own setting
	Batch      int    `json:"batch,omitempty"`      // lines per request, 0 = 40
	Context    int    `json:"context,omitempty"`    // earlier lines sent along, 0 = 15, -1 = none
	NoPairs    bool   `json:"noPairs,omitempty"`    // the earlier lines go without how they were translated
	NoVersions bool   `json:"noVersions,omitempty"` // translating again (same translator, model) replaces it, no v2
	NoAbout    bool   `json:"noAbout,omitempty"`    // don't send the film's / series' TMDB info
	Notes      string `json:"notes,omitempty"`      // style, names to keep…
	WriteSrt   bool   `json:"writeSrt,omitempty"`
	// picture subtitles (PGS / VobSub) are read first: the model that reads them ("" = the
	// translating one), for the API and for the PC
	APIVisionModel string `json:"apiVisionModel,omitempty"`
	PCVisionModel  string `json:"pcVisionModel,omitempty"`
	// subtitles from the sound (transcribe.go)
	STTOff      bool   `json:"sttOff,omitempty"`
	STTModel    string `json:"sttModel,omitempty"`   // the PC's Whisper model (large-v3-turbo)
	STTLang     string `json:"sttLang,omitempty"`    // the language spoken, "" = heard
	STTNoVAD    bool   `json:"sttNoVad,omitempty"`   // keep music and silence in (Whisper makes words up there)
	STTMaxLine  int    `json:"sttMaxLine,omitempty"` // characters a line (42)
	STTNoSrt    bool   `json:"sttNoSrt,omitempty"`   // don't write .<lang>.srt next to the video
	STTAPIURL   string `json:"sttApiUrl,omitempty"`  // OpenAI-compatible, …/v1
	STTAPIKey   string `json:"sttApiKey,omitempty"`
	STTAPIModel string `json:"sttApiModel,omitempty"` // whisper-1, whisper-large-v3…
	STTNoPrompt bool   `json:"sttNoPrompt,omitempty"` // don't give the listener hints (names, the part before)
}

func (c SubTrSettings) lang() string { return cmpOr(strings.ToLower(strings.TrimSpace(c.Lang)), "th") }
func (c SubTrSettings) context() int {
	switch {
	case c.Context < 0:
		return 0
	case c.Context == 0:
		return 15
	case c.Context > 60:
		return 60
	}
	return c.Context
}

func (c SubTrSettings) batch() int {
	if c.Batch < 5 || c.Batch > 200 {
		return 40
	}
	return c.Batch
}

var langNames = map[string]string{"th": "Thai", "en": "English", "ja": "Japanese", "ko": "Korean", "zh": "Simplified Chinese", "zh-tw": "Traditional Chinese",
	"vi": "Vietnamese", "id": "Indonesian", "ms": "Malay", "lo": "Lao", "my": "Burmese", "km": "Khmer", "fr": "French", "de": "German", "es": "Spanish",
	"it": "Italian", "pt": "Portuguese", "ru": "Russian", "ar": "Arabic", "hi": "Hindi", "nl": "Dutch", "pl": "Polish", "tr": "Turkish", "sv": "Swedish"}

func langName(code string) string { return cmpOr(langNames[strings.ToLower(code)], code) }

// ---------------------------------------------------------------- kept tracks

type trTrack struct {
	ID     string `json:"id"`
	Lang   string `json:"lang"`   // th
	From   string `json:"from"`   // the track it came from, as shown ("ENG · SDH", "Film.en.srt")
	Engine string `json:"engine"` // api | deepl | pc
	Model  string `json:"model,omitempty"`
	Lines  int    `json:"lines"`
	At     int64  `json:"at"`
	Srt    string `json:"srt,omitempty"`  // the .srt written next to the video (its name)
	Kind   string `json:"kind,omitempty"` // "" = a translation, "ocr" = picture subtitles read as text, "lyrics" = a song's
	Mode   string `json:"mode,omitempty"` // lyrics: how the song shows by default (orig | both | tr)
	Main   bool   `json:"main,omitempty"` // the language's ★ main translation, picked by an admin (none picked: the newest)
	Ver    int    `json:"ver,omitempty"`  // made again by the same translator and model: 2, 3… (0: the first)
	// lines an admin fixed by hand (subedit.go), by start time in ms → the text ("" = taken out);
	// kept when the same translator and model translate it again
	Edits map[string]string `json:"edits,omitempty"`
}

// sameSet: a translation made again by the same translator and model replaces the old one; another
// translator's (or model's) is kept beside it. Read pictures and song lyrics: one a language.
func (t trTrack) sameSet(o trTrack) bool {
	if t.Lang != o.Lang || t.Kind != o.Kind {
		return false
	}
	return t.Kind != "" || (t.Engine == o.Engine && t.Model == o.Model)
}

// trVersion: "" alone, " · v2" (" · v1" for the first) when the same translator and model made more.
func trVersion(all []trTrack, t trTrack) string {
	for _, o := range all {
		if o.ID != t.ID && o.Kind == "" && t.Kind == "" && o.sameSet(t) {
			return fmt.Sprintf(" · v%d", max(t.Ver, 1))
		}
	}
	return ""
}

// translator: who made it, as people see it ("DeepL", "gemma4:26b").
func (t trTrack) translator() string {
	if t.Model != "" {
		return t.Model
	}
	switch t.Engine {
	case "deepl":
		return "DeepL"
	case "pc":
		return "your PC"
	case "api":
		return "LLM API"
	}
	return t.Engine
}

// mainOf: the main translation into lang among tracks — the ★ one, else the newest; -1 for none.
func mainOf(tracks []trTrack, lang string) int {
	best := -1
	for i, t := range tracks {
		if t.Kind != "" || t.Lang != lang {
			continue
		}
		if t.Main {
			return i
		}
		if best < 0 || t.At > tracks[best].At {
			best = i
		}
	}
	return best
}

type trStore struct {
	mu   sync.Mutex
	dir  string
	m    map[string][]trTrack // "<lib>/<rel>" → tracks
	pins map[string]srcChoice // "<lib>/<rel>" → the track an admin picked to translate it from (sources.json)
	snds map[string]int       // "<lib>/<rel>" → the sound track (0:a:N) an admin picked to listen to (sounds.json)
}

func openTrStore(dataDir string) *trStore {
	st := &trStore{dir: filepath.Join(dataDir, "subtr"), m: map[string][]trTrack{}, pins: map[string]srcChoice{}, snds: map[string]int{}}
	if b, err := os.ReadFile(filepath.Join(st.dir, "index.json")); err == nil {
		json.Unmarshal(b, &st.m)
	}
	if b, err := os.ReadFile(filepath.Join(st.dir, "sources.json")); err == nil {
		json.Unmarshal(b, &st.pins)
	}
	if b, err := os.ReadFile(filepath.Join(st.dir, "sounds.json")); err == nil {
		json.Unmarshal(b, &st.snds)
	}
	return st
}

// sound: the sound track picked for this file, if one was.
func (st *trStore) sound(key string) (int, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	n, ok := st.snds[key]
	return n, ok
}

// setSound picks the sound track to listen to (nil: back to choosing by itself).
func (st *trStore) setSound(key string, n *int) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if n == nil {
		delete(st.snds, key)
	} else {
		st.snds[key] = *n
	}
	st.saveSoundsLocked()
}

func (st *trStore) saveSoundsLocked() {
	os.MkdirAll(st.dir, 0o755)
	b, _ := json.MarshalIndent(st.snds, "", " ")
	tmp := filepath.Join(st.dir, "sounds.json.tmp")
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, filepath.Join(st.dir, "sounds.json"))
	}
}

// pin: the track picked for this file, if one was.
func (st *trStore) pin(key string) (srcChoice, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	c, ok := st.pins[key]
	return c, ok
}

// setPin picks the track to translate a file from (nil: back to the job's choice).
func (st *trStore) setPin(key string, c *srcChoice) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if c == nil {
		delete(st.pins, key)
	} else {
		st.pins[key] = *c
	}
	st.savePinsLocked()
}

func (st *trStore) savePinsLocked() {
	os.MkdirAll(st.dir, 0o755)
	b, _ := json.MarshalIndent(st.pins, "", " ")
	tmp := filepath.Join(st.dir, "sources.json.tmp")
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, filepath.Join(st.dir, "sources.json"))
	}
}

func (st *trStore) file(id string) string { return filepath.Join(st.dir, id+".vtt") }

// fileOf: where a track's text is — WebVTT, or for song lyrics JSON (trLyrics).
func (st *trStore) fileOf(t trTrack) string {
	if t.Kind == "lyrics" {
		return filepath.Join(st.dir, t.ID+".json")
	}
	return st.file(t.ID)
}

func (st *trStore) saveLocked() {
	os.MkdirAll(st.dir, 0o755)
	b, _ := json.MarshalIndent(st.m, "", " ")
	tmp := filepath.Join(st.dir, "index.json.tmp")
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, filepath.Join(st.dir, "index.json"))
	}
}

func (st *trStore) list(key string) []trTrack {
	st.mu.Lock()
	defer st.mu.Unlock()
	return append([]trTrack(nil), st.m[key]...)
}

// put keeps a translation: it replaces the one in its set (sameSet), and keeps that one's ★.
// add keeps a track beside the others (a new version of a translation).
func (st *trStore) add(key string, t trTrack, vtt []byte) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	os.MkdirAll(st.dir, 0o755)
	if err := os.WriteFile(st.fileOf(t), vtt, 0o644); err != nil {
		return err
	}
	st.m[key] = append(st.m[key], t)
	st.saveLocked()
	return nil
}

func (st *trStore) put(key string, t trTrack, vtt []byte) (old *trTrack, err error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	os.MkdirAll(st.dir, 0o755)
	if err := os.WriteFile(st.fileOf(t), vtt, 0o644); err != nil {
		return nil, err
	}
	// the one it replaces: the newest version of the same set (the older ones stay)
	at := -1
	for i, x := range st.m[key] {
		if x.sameSet(t) && (at < 0 || max(x.Ver, 1) >= max(st.m[key][at].Ver, 1)) {
			at = i
		}
	}
	list := st.m[key][:0:0]
	for i, x := range st.m[key] {
		if i == at {
			x := x
			old = &x
			t.Main = x.Main
			os.Remove(st.fileOf(x))
			continue
		}
		list = append(list, x)
	}
	st.m[key] = append(list, t)
	st.saveLocked()
	return old, nil
}

// setMain makes id the ★ main translation of its language; false when there's no such one.
func (st *trStore) setMain(key, id string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	v := st.m[key]
	at := -1
	for i, t := range v {
		if t.ID == id && t.Kind == "" {
			at = i
		}
	}
	if at < 0 {
		return false
	}
	for i := range v {
		if v[i].Kind == "" && v[i].Lang == v[at].Lang {
			v[i].Main = i == at
		}
	}
	st.saveLocked()
	return true
}

// setSrt notes the .srt written next to the video for a track ("" none).
func (st *trStore) setSrt(key, id, name string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i, t := range st.m[key] {
		if t.ID == id && t.Srt != name {
			st.m[key][i].Srt = name
			st.saveLocked()
		}
	}
}

func (st *trStore) remove(key, id string) *trTrack {
	st.mu.Lock()
	defer st.mu.Unlock()
	var gone *trTrack
	list := st.m[key][:0:0]
	for _, x := range st.m[key] {
		if x.ID == id {
			x := x
			gone = &x
			os.Remove(st.fileOf(x))
			continue
		}
		list = append(list, x)
	}
	if len(list) == 0 {
		delete(st.m, key)
	} else {
		st.m[key] = list
	}
	st.saveLocked()
	return gone
}

// move: files moved (filemgr.go) keep their translations.
func (st *trStore) move(mv func(string) (string, bool)) {
	st.mu.Lock()
	defer st.mu.Unlock()
	changed := false
	stem := func(k string) string { b := path.Base(k); return strings.TrimSuffix(b, path.Ext(b)) }
	for k, v := range st.m {
		if n, ok := mv(k); ok {
			delete(st.m, k)
			// a .srt written next to it was renamed with it (moveSidecars)
			ob, nb := stem(k), stem(n)
			for i, t := range v {
				if t.Srt != "" && len(t.Srt) >= len(ob) && strings.EqualFold(t.Srt[:len(ob)], ob) {
					v[i].Srt = nb + t.Srt[len(ob):]
				}
			}
			st.m[n] = v
			changed = true
		}
	}
	if changed {
		st.saveLocked()
	}
	pinned := false // the picked tracks follow their files too
	for k, v := range st.pins {
		if n, ok := mv(k); ok {
			delete(st.pins, k)
			st.pins[n], pinned = v, true
		}
	}
	if pinned {
		st.savePinsLocked()
	}
	snd := false
	for k, v := range st.snds {
		if n, ok := mv(k); ok {
			delete(st.snds, k)
			st.snds[n], snd = v, true
		}
	}
	if snd {
		st.saveSoundsLocked()
	}
}

// forget: files deleted — their translations go too.
func (st *trStore) forget(key string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	changed := false
	for k, v := range st.m {
		if k == key || strings.HasPrefix(k, key+"/") {
			for _, t := range v {
				os.Remove(st.fileOf(t))
			}
			delete(st.m, k)
			changed = true
		}
	}
	if changed {
		st.saveLocked()
	}
	pinned := false
	for k := range st.pins {
		if k == key || strings.HasPrefix(k, key+"/") {
			delete(st.pins, k)
			pinned = true
		}
	}
	if pinned {
		st.savePinsLocked()
	}
	snd := false
	for k := range st.snds {
		if k == key || strings.HasPrefix(k, key+"/") {
			delete(st.snds, k)
			snd = true
		}
	}
	if snd {
		st.saveSoundsLocked()
	}
}

func (st *trStore) count() (files, tracks int) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, v := range st.m {
		files++
		tracks += len(v)
	}
	return
}

// ---------------------------------------------------------------- the job

type trJob struct {
	Title      string   `json:"title"`
	Lib        string   `json:"lib,omitempty"`  // started from a series page: which one
	Show       string   `json:"show,omitempty"` //
	Lang       string   `json:"lang"`
	Engine     string   `json:"engine"`
	Files      int      `json:"files"`
	Done       int      `json:"done"`
	Current    string   `json:"current,omitempty"`
	Phase      string   `json:"phase,omitempty"` // reading (picture subtitles) | translating
	Sent       *trSent  `json:"sent,omitempty"`  // the last request to the translator
	Lines      int      `json:"lines"`           // of the current file
	LinesDone  int      `json:"linesDone"`       //
	Translated int      `json:"translated"`
	Skipped    int      `json:"skipped"`
	Failed     int      `json:"failed"`
	Finished   bool     `json:"finished"`
	Cancelled  bool     `json:"cancelled,omitempty"`
	Heard      bool     `json:"heard,omitempty"` // subtitles from the sound, not a translation
	Started    int64    `json:"started"`
	Log        []string `json:"log"`
	cancel     context.CancelFunc
}

// trSent: what went to the translator (its instructions, the lines), as the box shows it.
type trSent struct {
	File   string `json:"file"`
	System string `json:"system"`
	User   string `json:"user"`
}

type (
	ctxKeySent    struct{} // func(system, user string): told what's sent
	ctxKeyPreview struct{} // set: build the request, send nothing (errPreview)
	ctxKeyLyrics  struct{} // set: these are song lyrics
	ctxKeyPairs   struct{} // set: the earlier lines come with how they were translated
)

var errPreview = errors.New("preview")

// sentTo tells the job (or a preview) what is about to go to the translator; errPreview when
// this is only a preview.
func sentTo(ctx context.Context, system, user string) error {
	if h, ok := ctx.Value(ctxKeySent{}).(func(string, string)); ok {
		h(system, user)
	}
	if ctx.Value(ctxKeyPreview{}) != nil {
		return errPreview
	}
	return nil
}

type subTr struct {
	mu      sync.Mutex
	job     *trJob
	store   *trStore
	pc      pcWorker // Delos Bridge on the admin's PC
	browser pcWorker // an admin's open page (Tesseract)
	sheets  sheetStore
	stories sheetStore // story notes, per file (voices.go)
	audio   audioFiles
}

func newSubTr(dataDir string) *subTr {
	return &subTr{store: openTrStore(dataDir), pc: pcWorker{who: "your PC"}, browser: pcWorker{who: "the browser"}, stories: sheetStore{name: "stories.json"}}
}

func (t *subTr) update(f func(j *trJob)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.job != nil {
		f(t.job)
	}
}

func (t *subTr) logf(format string, a ...any) {
	t.update(func(j *trJob) {
		j.Log = append(j.Log, fmt.Sprintf(format, a...))
		if len(j.Log) > 400 {
			j.Log = j.Log[len(j.Log)-400:]
		}
	})
}

func (s *Server) subtrRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/subtr", s.adminOnly(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.subtrAdmin()) }))
	mux.HandleFunc("POST /api/admin/subtr/settings", s.adminOnly(s.handleSubtrSettings))
	mux.HandleFunc("POST /api/admin/subtr/start", s.adminOnly(s.handleSubtrStart))
	mux.HandleFunc("POST /api/admin/subtr/cancel", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		s.subtr.update(func(j *trJob) {
			if !j.Finished && j.cancel != nil {
				j.Cancelled = true
				j.cancel()
			}
		})
		writeJSON(w, 200, map[string]any{"ok": true})
	}))
	mux.HandleFunc("POST /api/admin/subtr/test", s.adminOnly(s.handleSubtrTest))
	mux.HandleFunc("POST /api/admin/subtr/sources", s.adminOnly(s.handleSubtrSources))
	mux.HandleFunc("POST /api/admin/subtr/preview", s.adminOnly(s.handleSubtrPreview))
	mux.HandleFunc("POST /api/admin/lyrics/mode", s.adminOnly(s.handleLyricsMode))
	mux.HandleFunc("GET /api/admin/subtr/tracks", s.adminOnly(s.handleSubtrTracks))
	mux.HandleFunc("POST /api/admin/subtr/remove", s.adminOnly(s.handleSubtrRemove))
	mux.HandleFunc("POST /api/admin/subtr/main", s.adminOnly(s.handleSubtrMain))
	mux.HandleFunc("POST /api/admin/subtr/pin", s.adminOnly(s.handleSubtrPin))
	mux.HandleFunc("POST /api/admin/subtr/sound", s.adminOnly(s.handleSubtrSound))
	mux.HandleFunc("GET /api/admin/subtr/lines", s.adminOnly(s.handleSubtrLines))
	mux.HandleFunc("POST /api/admin/subtr/lines", s.adminOnly(s.handleSubtrLinesSave))
	mux.HandleFunc("POST /api/admin/subtr/workertoken", s.adminOnly(s.handleWorkerToken))
	mux.HandleFunc("POST /api/subtr/work", s.handleSubtrWork)  // Delos Bridge, with its worker token
	mux.HandleFunc("GET /api/subtr/audio", s.handleSubtrAudio) // … and the sound for its voices program
	mux.HandleFunc("POST /api/admin/subtr/characters", s.adminOnly(s.handleSubtrCharacters))
	mux.HandleFunc("POST /api/admin/subtr/browserwork", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		serveWork(w, r, &s.subtr.browser) // an admin's page reading picture subtitles (web/ocr.js)
	}))
}

// subtrAdmin: settings (keys only as "set"), which translators can run, the PC, the job.
func (s *Server) subtrAdmin() map[string]any {
	c := s.settings.Get().SubTr
	s.subtr.mu.Lock()
	var job *trJob
	if s.subtr.job != nil {
		j := *s.subtr.job
		j.Log = append([]string{}, j.Log...)
		job = &j
	}
	s.subtr.mu.Unlock()
	pcOn, models, seen := s.subtr.pc.state()
	files, tracks := s.subtr.store.count()
	return map[string]any{
		"on": !c.Off, "noSidecars": c.NoSidecars, "lang": c.lang(), "langs": langNames, "apiUrl": c.APIURL, "apiKeySet": c.APIKey != "", "apiModel": c.APIModel,
		"deeplKeySet": c.DeepLKey != "", "pcModel": c.PCModel, "pcCtx": c.PCCtx, "pairs": !c.NoPairs, "versions": !c.NoVersions, "batch": c.batch(), "context": c.context(), "about": !c.NoAbout, "notes": c.Notes, "writeSrt": c.WriteSrt,
		"engines":        map[string]bool{"api": c.APIURL != "" && c.APIModel != "", "deepl": c.DeepLKey != "", "pc": pcOn && c.PCModel != ""},
		"ocr":            map[string]bool{"api": c.APIURL != "" && cmpOr(c.APIVisionModel, c.APIModel) != "", "pc": pcOn && c.PCVisionModel != "", "browser": true},
		"apiVisionModel": c.APIVisionModel, "pcVisionModel": c.PCVisionModel,
		"pc": map[string]any{"online": pcOn, "models": models, "seen": seen, "voices": pcOn && s.subtr.pc.hasVoices(), "transcribe": pcOn && s.subtr.pc.hasTranscribe()},
		"stt": map[string]any{"on": !c.STTOff, "model": c.sttModelPC(), "lang": c.STTLang, "vad": !c.STTNoVAD, "maxLine": c.sttLine(), "srt": !c.STTNoSrt,
			"prompt": !c.STTNoPrompt, "apiUrl": c.STTAPIURL, "apiKeySet": c.STTAPIKey != "", "apiModel": c.sttModelAPI(), "api": c.STTAPIURL != "" && c.STTAPIKey != "", "pc": pcOn && s.subtr.pc.hasTranscribe()},
		"job": job, "kept": map[string]int{"files": files, "tracks": tracks},
	}
}

func (s *Server) handleSubtrSettings(w http.ResponseWriter, r *http.Request) {
	var b struct {
		On, NoSidecars, WriteSrt, About, Pairs, Versions         *bool
		Lang, APIURL, APIKey, APIModel, DeepLKey, PCModel, Notes *string
		APIVisionModel, PCVisionModel                            *string
		Batch, Context, PCCtx                                    *int
		STT                                                      *struct {
			On, VAD, Srt, Prompt                  *bool
			Model, Lang, APIURL, APIKey, APIModel *string
			MaxLine                               *int
		}
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	st := s.settings.Get()
	c := &st.SubTr
	if b.On != nil {
		c.Off = !*b.On
	}
	if b.NoSidecars != nil {
		c.NoSidecars = *b.NoSidecars
	}
	if b.WriteSrt != nil {
		c.WriteSrt = *b.WriteSrt
	}
	if b.Lang != nil {
		v := strings.ToLower(strings.TrimSpace(*b.Lang))
		if len(v) > 12 {
			httpErr(w, 400, "language: a code like th, en, ja")
			return
		}
		c.Lang = v
	}
	if b.APIURL != nil {
		v := strings.TrimRight(strings.TrimSpace(*b.APIURL), "/")
		v = strings.TrimSuffix(v, "/chat/completions")
		if v != "" && !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") {
			httpErr(w, 400, "the API address starts with https:// (e.g. https://api.openai.com/v1)")
			return
		}
		c.APIURL = v
	}
	if b.APIKey != nil {
		c.APIKey = strings.TrimSpace(*b.APIKey)
	}
	if b.APIModel != nil {
		c.APIModel = strings.TrimSpace(*b.APIModel)
	}
	if b.DeepLKey != nil {
		c.DeepLKey = strings.TrimSpace(*b.DeepLKey)
	}
	if b.PCModel != nil {
		c.PCModel = strings.TrimSpace(*b.PCModel)
	}
	if b.Notes != nil {
		v := strings.TrimSpace(*b.Notes)
		if len(v) > 4000 {
			v = v[:4000]
		}
		c.Notes = v
	}
	if b.Batch != nil {
		c.Batch = *b.Batch
	}
	if b.Context != nil {
		c.Context = *b.Context
		if c.Context == 0 {
			c.Context = -1
		}
	}
	if b.About != nil {
		c.NoAbout = !*b.About
	}
	if b.Pairs != nil {
		c.NoPairs = !*b.Pairs
	}
	if b.Versions != nil {
		c.NoVersions = !*b.Versions
	}
	if b.PCCtx != nil {
		v := *b.PCCtx
		if v != 0 && (v < 2048 || v > 262144) {
			httpErr(w, 400, "context length: empty (Ollama's own), or 2048 to 262144 tokens")
			return
		}
		c.PCCtx = v
	}
	if b.APIVisionModel != nil {
		c.APIVisionModel = strings.TrimSpace(*b.APIVisionModel)
	}
	if x := b.STT; x != nil { // subtitles from the sound
		if x.On != nil {
			c.STTOff = !*x.On
		}
		if x.VAD != nil {
			c.STTNoVAD = !*x.VAD
		}
		if x.Srt != nil {
			c.STTNoSrt = !*x.Srt
		}
		if x.Prompt != nil {
			c.STTNoPrompt = !*x.Prompt
		}
		if x.Model != nil {
			c.STTModel = strings.TrimSpace(*x.Model)
		}
		if x.Lang != nil {
			c.STTLang = langCode(*x.Lang)
		}
		if x.APIURL != nil {
			c.STTAPIURL = strings.TrimRight(strings.TrimSpace(*x.APIURL), "/")
		}
		if x.APIKey != nil && *x.APIKey != "" {
			c.STTAPIKey = strings.TrimSpace(*x.APIKey)
		}
		if x.APIModel != nil {
			c.STTAPIModel = strings.TrimSpace(*x.APIModel)
		}
		if x.MaxLine != nil {
			c.STTMaxLine = *x.MaxLine
		}
	}
	if b.PCVisionModel != nil {
		c.PCVisionModel = strings.TrimSpace(*b.PCVisionModel)
	}
	if err := s.settings.Set(st); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, s.subtrAdmin())
}

// trRun: what a translation job was asked for.
type trRun struct {
	lang, engine, model       string
	redo                      bool
	eng                       translateFunc
	rd                        *picReader
	choice, fallback          *srcChoice // the job's pick, and what to use where a file hasn't got it
	c                         SubTrSettings
	lyricsMode                string                                           // songs: how they show by default (orig | both | tr); "" = keep / orig
	voices                    string                                           // "" | pitch | pc: hints of who says each line (voices.go)
	sheet, rebuild            bool                                             // the characters sheet first (made again when rebuild)
	rebuilt                   map[string]bool                                  // sheets made again in this job: once each, not per episode
	story, whole              bool                                             // read the whole story first (notes kept per file) / send the whole script with every part
	chat                      func(context.Context, []chatMsg) (string, error) // nil for DeepL
	hints                     string                                           // transcribe: words to listen for, from the box
	transcribe, diarize, bare bool                                             // subtitles from the sound instead (transcribe.go); who is talking too
	spoken                    string                                           // … the language spoken, "" = the setting's / heard
}

type subtrReq struct {
	Paths             []string
	Lib, Show, Title  string
	Lang, Engine, OCR string
	Redo              bool
	Source            *srcChoice // nil: the best one
	Fallback          *srcChoice // a file without the Source one: this one instead (several files)
	LyricsMode        string
	Voices            string // "" | pitch | pc
	Characters        bool   // write the characters sheet first (if there's none)
	Rebuild           bool   // … even if there is one (and the story notes)
	Story             bool   // read the whole script first: notes on the story, who is who to whom, names
	Whole             bool   // send the whole script with every part (many more tokens)
	Transcribe        bool   // subtitles from the sound instead (engine pc | api)
	Spoken            string // … the language spoken ("" = the setting's, or heard)
	Diarize           bool   // … and who is talking (the PC's program)
	Bare              bool   // … only videos with no subtitles at all
	Hints             string // … words to listen for (names, made-up words)
}

// subtrPrepare: the job a start (or a preview) asks for, and its files; code+message on a problem.
func (s *Server) subtrPrepare(b subtrReq, preview bool) (*trRun, []string, int, error) {
	c := s.settings.Get().SubTr
	if b.Transcribe { // subtitles from the sound
		if c.STTOff {
			return nil, nil, 403, errors.New("subtitles from the sound are turned off (Settings → Subtitles from audio)")
		}
		run := &trRun{engine: b.Engine, redo: b.Redo, c: c, transcribe: true, diarize: b.Diarize && b.Engine == "pc", spoken: langCode(b.Spoken), bare: b.Bare, hints: strings.TrimSpace(b.Hints)}
		switch b.Engine {
		case "pc":
			if !preview {
				if on, _, _ := s.subtr.pc.state(); !on || !s.subtr.pc.hasTranscribe() {
					return nil, nil, 400, errors.New("your PC isn't ready: Delos Bridge running there, with its transcribe program set (on the bridge's page)")
				}
			}
			run.model = c.sttModelPC()
		case "api":
			if c.STTAPIURL == "" || c.STTAPIKey == "" {
				return nil, nil, 400, errors.New("set up the speech-to-text API first (Settings → Subtitles from audio)")
			}
			run.model = c.sttModelAPI()
		default:
			return nil, nil, 400, errors.New("who listens: pc or api")
		}
		files := s.subtrFiles(b.Paths, b.Lib, b.Show)
		if len(files) == 0 {
			return nil, nil, 400, errors.New("no videos there")
		}
		return run, files, 0, nil
	}
	if c.Off {
		return nil, nil, 403, errors.New("subtitle translation is turned off (Settings → Subtitle translation)")
	}
	run := &trRun{lang: cmpOr(strings.ToLower(strings.TrimSpace(b.Lang)), c.lang()), engine: b.Engine, redo: b.Redo, choice: b.Source, fallback: b.Fallback, c: c,
		voices: b.Voices, sheet: b.Characters || b.Rebuild, rebuild: b.Rebuild, story: b.Story, whole: b.Whole}
	switch b.Voices {
	case "", "pitch":
	case "pc":
		if !preview {
			if on, _, _ := s.subtr.pc.state(); !on || !s.subtr.pc.hasVoices() {
				return nil, nil, 400, errors.New("hearing who speaks needs your PC: Delos Bridge running there, with its voices program set (on the bridge's page)")
			}
		}
	default:
		return nil, nil, 400, errors.New("voices: pitch or pc")
	}
	switch b.LyricsMode {
	case "", "orig", "both", "tr":
		run.lyricsMode = b.LyricsMode
	default:
		return nil, nil, 400, errors.New("show lyrics as: orig, both or tr")
	}
	var err error
	if run.eng, run.model, err = s.translator(b.Engine, c, !preview); err != nil {
		return nil, nil, 400, err
	}
	switch b.Engine {
	case "api":
		run.chat = func(ctx context.Context, m []chatMsg) (string, error) {
			return openAIChat(ctx, c.APIURL, c.APIKey, c.APIModel, m)
		}
	case "pc":
		run.chat = func(ctx context.Context, m []chatMsg) (string, error) {
			return s.subtr.pc.chat(ctx, c.PCModel, c.PCCtx, m)
		}
	}
	if b.OCR != "" {
		if run.rd, err = s.picReader(b.OCR, c, !preview); err != nil {
			return nil, nil, 400, err
		}
	}
	files := s.subtrFiles(b.Paths, b.Lib, b.Show)
	if len(files) == 0 {
		return nil, nil, 400, errors.New("no videos or songs there")
	}
	if run.choice != nil {
		run.choice.single = len(files) == 1
	}
	return run, files, 0, nil
}

// POST /api/admin/subtr/start {paths: [files or folders] | lib, show; title, lang, engine, ocr,
// source, redo, lyricsMode} — videos get subtitles, songs (music libraries) their lyrics
func (s *Server) handleSubtrStart(w http.ResponseWriter, r *http.Request) {
	var b subtrReq
	if !decodeJSON(w, r, &b) {
		return
	}
	run, files, code, err := s.subtrPrepare(b, false)
	if err != nil {
		httpErr(w, code, err.Error())
		return
	}
	lang := run.lang
	ctx, cancel := context.WithCancel(context.Background())
	s.subtr.mu.Lock()
	if s.subtr.job != nil && !s.subtr.job.Finished {
		busy := s.subtr.job.Title
		s.subtr.mu.Unlock()
		cancel()
		httpErr(w, 409, "busy with "+busy+" — wait for it or cancel it")
		return
	}
	title := cmpOr(b.Title, filepath.Base(files[0]))
	if b.Title == "" && len(files) > 1 {
		title = fmt.Sprintf("%d files", len(files))
	}
	s.subtr.job = &trJob{Title: title, Lib: b.Lib, Show: b.Show, Lang: lang, Engine: b.Engine, Files: len(files), Heard: run.transcribe, Started: time.Now().Unix(), Log: []string{}, cancel: cancel}
	s.subtr.mu.Unlock()
	if run.transcribe {
		log.Printf("subtitles: %s started making subtitles from the sound of %s (%s, %d files)", userOf(r), title, b.Engine, len(files))
	} else {
		log.Printf("subtitles: %s started translating %s into %s (%s, %d files)", userOf(r), title, lang, b.Engine, len(files))
	}
	go s.runSubtr(ctx, files, run)
	writeJSON(w, 200, map[string]any{"files": len(files)})
}

// subtrFiles: the video files to work on — a series' episodes, or what was picked (folders:
// every video inside), sorted.
func (s *Server) subtrFiles(paths []string, libID, show string) []string {
	var files []string
	seen := map[string]bool{}
	add := func(key string) {
		if !seen[key] {
			seen[key] = true
			files = append(files, key)
		}
	}
	if show != "" {
		// a series: its episodes — only those picked, when some are (one episode from its page)
		only := map[string]bool{}
		for _, p := range paths {
			only[strings.Trim(p, "/")] = true
		}
		for _, it := range s.index.Items(libID) {
			if it.Show == show && (len(only) == 0 || only[it.Path]) {
				add(it.Path)
			}
		}
		sort.Strings(files)
		return files
	}
	for _, p := range paths {
		lib, abs, rel, err := s.libDir(p)
		if err != nil {
			continue
		}
		fi, err := os.Stat(abs)
		if err != nil {
			continue
		}
		if !fi.IsDir() {
			if s.libs.Accepts(lib.Type, abs) {
				add(joinKey(lib.ID, rel))
			}
			continue
		}
		filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && s.libs.Accepts(lib.Type, d.Name()) {
				if r2, err := filepath.Rel(lib.Path, p); err == nil {
					add(joinKey(lib.ID, filepath.ToSlash(r2)))
				}
			}
			return nil
		})
	}
	sort.Strings(files)
	return files
}

func (s *Server) runSubtr(ctx context.Context, files []string, run *trRun) {
	// what goes to the translator, for "What was sent" in the box
	ctx = context.WithValue(ctx, ctxKeySent{}, func(system, user string) {
		s.subtr.update(func(j *trJob) {
			j.Sent = &trSent{File: j.Current, System: clip(system, 12000), User: clip(user, 12000)}
		})
	})
	defer s.subtr.update(func(j *trJob) {
		j.Finished, j.Current = true, ""
		if j.cancel != nil {
			j.cancel()
		}
	})
	for i, key := range files {
		if ctx.Err() != nil {
			s.subtr.logf("Cancelled.")
			return
		}
		s.subtr.update(func(j *trJob) { j.Current, j.Done, j.Lines, j.LinesDone = key, i, 0, 0 })
		res, err := s.translateOne(ctx, key, run)
		name := key
		if k := strings.LastIndex(name, "/"); k >= 0 {
			name = name[k+1:]
		}
		switch {
		case err != nil && ctx.Err() != nil:
			s.subtr.logf("Cancelled.")
			return
		case err != nil:
			s.subtr.update(func(j *trJob) { j.Failed++ })
			s.subtr.logf("✗ %s: %v", name, err)
		case res == "":
			s.subtr.update(func(j *trJob) { j.Translated++ })
			s.subtr.logf("✓ %s", name)
		default:
			s.subtr.update(func(j *trJob) { j.Skipped++ })
			s.subtr.logf("– %s: %s", name, res)
		}
		s.subtr.update(func(j *trJob) { j.Done = i + 1 })
	}
}

// translateOne: a video's subtitles or a song's lyrics; "" when translated, else why it was skipped.
func (s *Server) translateOne(ctx context.Context, key string, run *trRun) (string, error) {
	if run.transcribe {
		return s.transcribeFile(ctx, key, run)
	}
	if lib, _, _, err := s.libDir(key); err == nil && lib.Type == LibMusic {
		return s.translateLyrics(ctx, key, run)
	}
	return s.translateFile(ctx, key, run)
}

// translateFile: "" when translated, else why it was skipped.
func (s *Server) translateFile(ctx context.Context, key string, run *trRun) (string, error) {
	lang, redo, engine, model, eng, rd, choice, c := run.lang, run.redo, run.engine, run.model, run.eng, run.rd, run.choice, run.c
	_, abs, _, err := s.libDir(key)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	info, ex, err := s.probeAll(ctx, key, abs, st)
	if err != nil {
		return "", err
	}
	want := iso3(lang)
	// already in that language (the file's own track, a file next to it, or done before):
	// skipped, unless asked to translate anyway
	if !redo {
		mine := s.subtr.store.list(key)
		for _, t := range info.Subs {
			if t.Language == want || strings.EqualFold(t.Language, lang) {
				if t.Extra == "translated" {
					// another translator's (or model's) is kept beside this one: not a reason to skip
					for _, m := range mine {
						if m.ID == t.Ref && m.Engine == engine && m.Model == model {
							if c := s.settings.Get().SubTr; !c.NoVersions {
								return "already translated by " + m.translator() + " (tick “translate anyway” for a new version)", nil
							}
							return "already translated by " + m.translator(), nil
						}
					}
					continue
				}
				return "already has " + langName(lang) + " subtitles (tick “translate anyway”)", nil
			}
		}
	}
	src, pi := -1, -1
	// the track to start from: the one picked for this very file, else the job's pick (one file: that
	// one; several: the one like it in each), else the job's fallback, else the best one
	why := ""
	if p, ok := s.subtr.store.pin(key); ok {
		p.single = true
		if i := p.find(info.Subs); i >= 0 {
			choice, why = &p, " (picked for this file)"
		} else {
			s.subtr.logf("  the subtitles picked for this file (%s) aren't in it any more — using the job's choice", p.label())
		}
	}
	if choice != nil && why == "" && choice.find(info.Subs) < 0 && run.fallback != nil && run.fallback.find(info.Subs) >= 0 {
		choice, why = run.fallback, " (the fallback)"
	}
	if choice != nil {
		i := choice.find(info.Subs)
		if i < 0 {
			return "no subtitles like the ones chosen (" + choice.label() + ")", nil
		}

		if info.Subs[i].Text {
			src = i
		} else if o := ocrOf(info.Subs, info.Subs[i].Language); o >= 0 {
			src = o // read before: start from those words
		} else {
			pi = i
		}
	} else if src = pickSource(info.Subs, want); src < 0 {
		pi = pickPicture(info.Subs, want)
	}
	var cues []subCue
	var label string
	if src < 0 {
		// picture subtitles: read them first (kept as their own track, so that's done once)
		if pi < 0 {
			return "no subtitles to translate from", nil
		}
		if rd == nil {
			return "picture subtitles (PGS / VobSub) — choose how to read them", nil
		}
		if ctx.Value(ctxKeyPreview{}) != nil {
			p := info.Subs[pi]
			return "", previewNote(fmt.Sprintf("Its subtitles are pictures (%s, %s): they're read first with %s — each request asks to read the words in up to %d pictures, exactly as written — then the words are translated like any subtitles.",
				strings.ToUpper(cmpOr(p.Language, "und")), p.Codec, rd.model, rd.batch))
		}
		if cues, err = s.readPictures(ctx, key, abs, info, info.Subs[pi], rd); err != nil {
			return "", err
		}
		if len(cues) == 0 {
			return "no words found in the picture subtitles", nil
		}
		label = strings.ToUpper(cmpOr(info.Subs[pi].Language, "und")) + " · read from pictures"
	} else {
		from := info.Subs[src]
		var vtt []byte
		if from.Extra != "" {
			vtt, err = extraVTT(ex[src-(len(info.Subs)-len(ex))])
		} else {
			var f string
			if f, err = s.embeddedVTT(abs, st, src); err == nil {
				vtt, err = os.ReadFile(f)
			}
		}
		if err != nil {
			return "", err
		}
		if cues = parseSubs(string(vtt)); len(cues) == 0 {
			return "the subtitles are empty", nil
		}
		label = strings.ToUpper(cmpOr(from.Language, "und"))
		if from.Title != "" {
			label += " · " + from.Title
		}
	}
	s.subtr.logf("%s — from %s%s, %d lines", filepath.Base(abs), label, why, len(cues))
	// the words of each cue; empty ones (just styling) stay as they are
	text := make([]string, len(cues))
	var todo []int
	for i, c := range cues {
		if text[i] = cleanCue(c.Text); text[i] != "" {
			todo = append(todo, i)
		}
	}
	// who says each line, from the sound (optional): «S1·m» in front of it
	var hints []string
	if run.voices != "" && run.chat == nil {
		// DeepL takes the lines as they are: «S1·m» would be translated along with them
		s.subtr.logf("  voices: not listened to — DeepL can't use them")
	} else if run.voices != "" {
		if ctx.Value(ctxKeyPreview{}) != nil {
			hints = make([]string, len(cues))
			for i := range hints {
				hints[i] = map[bool]string{true: "S1·m", false: "S2·f"}[i%2 == 0] // what they look like
			}
		} else if hints, err = s.voiceHints(ctx, key, abs, cues, run.voices); err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			s.subtr.logf("  voices: %v — translating without them", err)
			hints = nil
		}
	}
	marked := withHints(text, hints)
	// what the translator is told besides the lines: the film / series (who is who, the tone),
	// the characters sheet and the admin's notes
	var hint []string
	if !c.NoAbout {
		if a := s.index.aboutFile(key); a != "" {
			hint = append(hint, "What is being translated (for context: who is who, how they talk to each other, names):\n"+a)
		}
	}
	if run.sheet {
		var lines []string
		for _, i := range todo {
			lines = append(lines, marked[i])
		}
		sheet, err := s.characters(ctx, key, lines, run)
		if err != nil {
			if errors.Is(err, errPreview) || ctx.Err() != nil {
				return "", err
			}
			s.subtr.logf("  characters: %v — translating without them", err)
		}
		if sheet != "" {
			hint = append(hint, "The characters (who is who, how they speak to each other):\n"+sheet)
		}
	}
	if (run.story || run.whole) && run.chat == nil {
		s.subtr.logf("  story: DeepL can't read the whole story — translating without it")
	} else if run.story || run.whole {
		var lines []string
		for _, i := range todo {
			lines = append(lines, marked[i])
		}
		if run.story {
			story, err := s.story(ctx, key, lines, run)
			if err != nil {
				if errors.Is(err, errPreview) || ctx.Err() != nil {
					return "", err
				}
				s.subtr.logf("  story: %v — translating without it", err)
			}
			if story != "" {
				hint = append(hint, "The story, read from the whole script (what happens, who is who to whom, names):\n"+story)
			}
		}
		if run.whole {
			hint = append(hint, "The whole script, for context only (don't translate it — only the lines you're sent):\n"+s.scriptFor(lines, run, s.index.aboutFile(key), "the whole script"))
		}
	}
	if hints != nil {
		hint = append(hint, hintNote)
	}
	if c.Notes != "" {
		hint = append(hint, "Notes from the admin:\n"+c.Notes)
	}
	notes := strings.Join(hint, "\n\n")
	s.subtr.update(func(j *trJob) { j.Phase, j.Lines, j.LinesDone = "translating", len(todo), 0 })
	out := make([]string, len(cues))
	batch, back := c.batch(), c.context()
	for k := 0; k < len(todo); k += batch {
		idx := todo[k:min(len(todo), k+batch)]
		in := make([]string, len(idx))
		for n, i := range idx {
			in[n] = marked[i]
		}
		var ctxLines []string
		pairs := run.chat != nil && !c.NoPairs // the earlier lines with how they were translated (LLMs)
		for n := max(0, k-back); n < k; n++ {
			l := marked[todo[n]]
			if t := out[todo[n]]; pairs && t != "" {
				l += "  ⇒  " + t
			}
			ctxLines = append(ctxLines, l)
		}
		bctx := ctx
		if pairs {
			bctx = context.WithValue(ctx, ctxKeyPairs{}, true)
		}
		res, err := translateSplit(bctx, eng, in, ctxLines, lang, notes, 0)
		if err != nil {
			return "", err
		}
		for n, i := range idx {
			out[i] = strings.TrimSpace(hintRe.ReplaceAllString(res[n], " "))
		}
		s.subtr.update(func(j *trJob) { j.LinesDone = k + len(idx) })
	}
	done := make([]subCue, 0, len(cues))
	for i, c := range cues {
		if t := strings.TrimSpace(out[i]); t != "" {
			done = append(done, subCue{Start: c.Start, End: c.End, Text: t})
		}
	}
	t := trTrack{ID: fmt.Sprintf("%x%04x", time.Now().UnixNano(), rand.IntN(0x10000)), Lang: lang, From: label, Engine: engine, Model: model, Lines: len(done), At: time.Now().Unix()}
	// made before by the same translator and model: a new version beside it (v2, v3…), or (versions
	// off) in its place; the lines fixed by hand in the newest one stay as they were fixed
	var last *trTrack
	for _, o := range s.subtr.store.list(key) {
		if o.sameSet(t) && (last == nil || max(o.Ver, 1) > max(last.Ver, 1)) {
			o := o
			last = &o
		}
	}
	if last != nil && len(last.Edits) > 0 {
		done, t.Edits = keepEdits(done, last.Edits)
		t.Lines = len(done)
	}
	if last != nil && !c.NoVersions {
		t.Ver = max(last.Ver, 1) + 1
		if err := s.subtr.store.add(key, t, writeVTT(done)); err != nil {
			return "", err
		}
		s.subtr.logf("  kept as v%d, beside the one made before", t.Ver)
		s.syncSrt(key, abs, lang, c.WriteSrt)
		return "", nil
	}
	if last != nil {
		t.Ver = last.Ver
	}
	old, err := s.subtr.store.put(key, t, writeVTT(done))
	if err != nil {
		return "", err
	}
	if old != nil && old.Srt != "" {
		os.Remove(filepath.Join(filepath.Dir(abs), old.Srt))
	}
	s.syncSrt(key, abs, lang, c.WriteSrt)
	return "", nil
}

// syncSrt: the .srt next to the video is the language's main translation — written for it (when
// that's on, or one was written before), and taken away from the others.
func (s *Server) syncSrt(key, abs, lang string, write bool) {
	tracks := s.subtr.store.list(key)
	m := mainOf(tracks, lang)
	var keep string
	for i, t := range tracks {
		if t.Kind != "" || t.Lang != lang || t.Srt == "" {
			continue
		}
		write = true
		if i == m {
			keep = t.Srt
			continue
		}
		os.Remove(filepath.Join(filepath.Dir(abs), t.Srt))
		s.subtr.store.setSrt(key, t.ID, "")
	}
	if m < 0 || !write {
		return
	}
	b, err := os.ReadFile(s.subtr.store.file(tracks[m].ID))
	if err != nil {
		return
	}
	cues := parseSubs(string(b))
	if len(cues) == 0 {
		return
	}
	others := append([]trTrack(nil), tracks...)
	others[m].Srt = keep // its own name may be written over
	if name := writeSrtNext(abs, lang, writeSRT(cues), others); name != "" && name != keep {
		if keep != "" {
			os.Remove(filepath.Join(filepath.Dir(abs), keep))
		}
		s.subtr.store.setSrt(key, tracks[m].ID, name)
	}
}

// pickSource: the track to translate from — text, not forced, not already the target; English
// first, a plain one before SDH / hearing-impaired.
func pickSource(subs []SubInfo, want string) int {
	best, bestScore := -1, -1
	for i, t := range subs {
		if !t.Text || t.Language == want || t.Extra == "translated" {
			continue
		}
		low := strings.ToLower(t.Title)
		score := 10
		if t.Forced || strings.Contains(low, "forced") {
			score = 1
		}
		if t.Language == "eng" || t.Language == "en" {
			score += 20
		}
		if !strings.Contains(low, "sdh") && !strings.Contains(low, "hearing") && !strings.Contains(low, "cc") {
			score += 5
		}
		if t.Extra == "" {
			score += 1 // the file's own, when as good
		}
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	return best
}

// writeSrtNext writes the translation as "<video>.<lang>.srt" (or ….delos.srt when a file
// that isn't ours has that name) and returns the name used, "" when it couldn't.
func writeSrtNext(abs, lang string, srt []byte, mine []trTrack) string {
	dir := filepath.Dir(abs)
	base := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
	ours := map[string]bool{}
	for _, t := range mine {
		ours[t.Srt] = true
	}
	for _, name := range []string{base + "." + lang + ".srt", base + "." + lang + ".delos.srt"} {
		p := filepath.Join(dir, name)
		if fileExists(p) && !ours[name] {
			continue
		}
		if os.WriteFile(p, srt, 0o644) == nil {
			return name
		}
		return ""
	}
	return ""
}

// GET /api/admin/subtr/tracks?path= → the file's translations and other subtitle tracks
func (s *Server) handleSubtrTracks(w http.ResponseWriter, r *http.Request) {
	key := strings.Trim(r.URL.Query().Get("path"), "/")
	_, abs, _, err := s.libDir(key)
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	st, err := os.Stat(abs)
	if err != nil || st.IsDir() {
		httpErr(w, 404, "not a file")
		return
	}
	info, _, err := s.probeAll(r.Context(), key, abs, st)
	if err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	tr := s.subtr.store.list(key)
	if tr == nil {
		tr = []trTrack{}
	}
	writeJSON(w, 200, map[string]any{"translated": tr, "subs": info.Subs})
}

// POST /api/admin/subtr/remove {path, id}
func (s *Server) handleSubtrRemove(w http.ResponseWriter, r *http.Request) {
	var b struct{ Path, ID string }
	if !decodeJSON(w, r, &b) {
		return
	}
	key := strings.Trim(b.Path, "/")
	gone := s.subtr.store.remove(key, b.ID)
	if gone == nil {
		httpErr(w, 404, "no such translation")
		return
	}
	if gone.Srt != "" {
		if _, abs, _, err := s.libDir(key); err == nil {
			os.Remove(filepath.Join(filepath.Dir(abs), gone.Srt))
			if gone.Kind == "" {
				s.syncSrt(key, abs, gone.Lang, true) // the language's next main one gets it
			}
		}
	}
	log.Printf("subtitles: %s removed the %s translation of %s", userOf(r), gone.Lang, key)
	writeJSON(w, 200, map[string]any{"ok": true})
}

// POST /api/admin/subtr/pin {path, source} — the track to translate this one file from, kept for
// every later job (it wins over the job's choice); source null = back to the job's choice
func (s *Server) handleSubtrPin(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Path   string
		Source *srcChoice
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	key := strings.Trim(b.Path, "/")
	if _, _, _, err := s.libDir(key); err != nil || key == "" {
		httpErr(w, 404, "no such file")
		return
	}
	s.subtr.store.setPin(key, b.Source)
	writeJSON(w, 200, map[string]any{"ok": true})
}

// POST /api/admin/subtr/sound {path, track: N | null}: the sound track to make subtitles from
// (and to hear who is talking in), kept for the file; null: chosen by itself again
func (s *Server) handleSubtrSound(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Path  string
		Track *int
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	key := strings.Trim(b.Path, "/")
	if _, _, _, err := s.libDir(key); err != nil || key == "" {
		httpErr(w, 404, "no such file")
		return
	}
	if b.Track != nil && *b.Track < 0 {
		httpErr(w, 400, "no such sound track")
		return
	}
	s.subtr.store.setSound(key, b.Track)
	writeJSON(w, 200, map[string]any{"ok": true})
}

// POST /api/admin/subtr/main {path, id}: the ★ main translation of its language — first in the
// players, and the one in the .srt next to the video
func (s *Server) handleSubtrMain(w http.ResponseWriter, r *http.Request) {
	var b struct{ Path, ID string }
	if !decodeJSON(w, r, &b) {
		return
	}
	key := strings.Trim(b.Path, "/")
	if !s.subtr.store.setMain(key, b.ID) {
		httpErr(w, 404, "no such translation")
		return
	}
	for _, t := range s.subtr.store.list(key) {
		if t.ID == b.ID {
			if _, abs, _, err := s.libDir(key); err == nil {
				s.syncSrt(key, abs, t.Lang, s.settings.Get().SubTr.WriteSrt)
			}
			log.Printf("subtitles: %s made %s's translation the main %s one of %s", userOf(r), t.translator(), t.Lang, key)
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// POST /api/admin/subtr/test {engine} → {text}: a couple of lines, to check the setup
func (s *Server) handleSubtrTest(w http.ResponseWriter, r *http.Request) {
	var b struct{ Engine string }
	if !decodeJSON(w, r, &b) {
		return
	}
	c := s.settings.Get().SubTr
	eng, _, err := s.translator(b.Engine, c, true)
	if err != nil {
		httpErr(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	res, err := eng(ctx, []string{"Where have you been?", "We have to go. Now!"}, nil, c.lang(), c.Notes)
	if err != nil {
		httpErr(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"text": strings.Join(res, "\n")})
}

// ---------------------------------------------------------------- translators

// translateFunc translates lines (each one cue, maybe with \n) into lang; prev: the lines just
// before, for context. The answer has as many lines as in, or an error.
type translateFunc func(ctx context.Context, in, prev []string, lang, notes string) ([]string, error)

var errLineCount = errors.New("the answer didn't have one line per subtitle")

func (s *Server) translator(engine string, c SubTrSettings, online bool) (translateFunc, string, error) {
	switch engine {
	case "api":
		if c.APIURL == "" || c.APIModel == "" {
			return nil, "", errors.New("set up the LLM API first (Settings → Subtitle translation)")
		}
		return func(ctx context.Context, in, prev []string, lang, notes string) ([]string, error) {
			return chatTranslate(ctx, func(ctx context.Context, msgs []chatMsg) (string, error) {
				return openAIChat(ctx, c.APIURL, c.APIKey, c.APIModel, msgs)
			}, in, prev, lang, notes)
		}, c.APIModel, nil
	case "deepl":
		if c.DeepLKey == "" {
			return nil, "", errors.New("set up DeepL first (Settings → Subtitle translation)")
		}
		return func(ctx context.Context, in, prev []string, lang, notes string) ([]string, error) {
			return deeplTranslate(ctx, c.DeepLKey, in, prev, lang, notes)
		}, "DeepL", nil
	case "pc":
		if c.PCModel == "" {
			return nil, "", errors.New("choose the Ollama model for your PC first (Settings → Subtitle translation)")
		}
		if on, _, _ := s.subtr.pc.state(); !on && online {
			return nil, "", errors.New("your PC isn't connected: Delos Bridge has to be running there (Settings → Subtitle translation → Connect this PC)")
		}
		return func(ctx context.Context, in, prev []string, lang, notes string) ([]string, error) {
			return chatTranslate(ctx, func(ctx context.Context, msgs []chatMsg) (string, error) {
				return s.subtr.pc.chat(ctx, c.PCModel, c.PCCtx, msgs)
			}, in, prev, lang, notes)
		}, c.PCModel, nil
	}
	return nil, "", errors.New("choose who translates: api, deepl or pc")
}

// translateSplit: a batch the translator got wrong (lines merged or split) is tried again in
// halves, down to single lines; errors from the service itself are retried a few times.
func translateSplit(ctx context.Context, eng translateFunc, in, prev []string, lang, notes string, depth int) ([]string, error) {
	var res []string
	var err error
	for try := 0; try < 4; try++ {
		res, err = eng(ctx, in, prev, lang, notes)
		if err == nil && len(res) == len(in) {
			return res, nil
		}
		if errors.Is(err, errPreview) {
			return nil, err
		}
		if err == nil || errors.Is(err, errLineCount) {
			break
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var hs httpStatusErr
		if errors.As(err, &hs) && hs.code >= 400 && hs.code < 500 && hs.code != 429 && hs.code != 408 {
			return nil, err // wrong key, model, address: no use trying again
		}
		wait := time.Duration(3<<try) * time.Second
		if errors.As(err, &hs) && hs.retry > 0 {
			wait = hs.retry
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
	if err != nil && !errors.Is(err, errLineCount) {
		return nil, err
	}
	if len(in) == 1 {
		if len(res) > 1 {
			return []string{strings.Join(res, "\n")}, nil
		}
		return in, nil // keeps the original words rather than losing the line
	}
	h := len(in) / 2
	a, err := translateSplit(ctx, eng, in[:h], prev, lang, notes, depth+1)
	if err != nil {
		return nil, err
	}
	b, err := translateSplit(ctx, eng, in[h:], append(append([]string{}, prev...), in[:h]...), lang, notes, depth+1)
	if err != nil {
		return nil, err
	}
	return append(a, b...), nil
}

type httpStatusErr struct {
	code  int
	msg   string
	retry time.Duration
}

func (e httpStatusErr) Error() string { return fmt.Sprintf("HTTP %d: %s", e.code, e.msg) }

type chatMsg struct {
	Role    string   `json:"role"`
	Content any      `json:"content"`          // text, or OpenAI's parts (text and image_url)
	Images  []string `json:"images,omitempty"` // Ollama: base64 pictures
}

// chatTranslate: the subtitle lines as a JSON array to an LLM, its answer read back.
func chatTranslate(ctx context.Context, chat func(context.Context, []chatMsg) (string, error), in, prev []string, lang, notes string) ([]string, error) {
	sys := "You translate film and TV subtitles into " + langName(lang) + ". The user sends a JSON array of subtitle lines in order. " +
		"Reply with only a JSON array of strings with exactly the same number of items, each the translation of the item at the same position — " +
		"never merge, split, drop or reorder items. Write natural, spoken, short subtitle language that fits who is talking; keep names as they are; " +
		"keep a line break (\\n) inside an item where it is; for an item that is only a sound or music description, translate it briefly in the same brackets."
	if ctx.Value(ctxKeyLyrics{}) != nil {
		sys = "You translate song lyrics into " + langName(lang) + ", so a listener can follow what the song says. The user sends a JSON array of the song's lines in order. " +
			"Reply with only a JSON array of strings with exactly the same number of items, each the translation of the item at the same position — " +
			"never merge, split, drop or reorder items, even when lines repeat (a chorus). Keep the meaning, the images and the mood of the song, in natural " +
			langName(lang) + " that reads well (it needn't rhyme or fit the melody); keep names and words that are sung as they are (\"oh\", \"yeah\") as they are."
	}
	if notes != "" {
		sys += "\n\n" + notes
	}
	arr, _ := json.Marshal(in)
	user := ""
	if len(prev) > 0 {
		p, _ := json.Marshal(prev)
		if ctx.Value(ctxKeyPairs{}) != nil {
			user = "The lines just before, each with how it was translated (original ⇒ translation), for context only — don't translate them again; " +
				"keep names, pronouns and how people speak to each other the same as there: " + string(p) + "\n\n"
		} else {
			user = "The lines just before, for context only (don't translate them): " + string(p) + "\n\n"
		}
	}
	user += fmt.Sprintf("Translate these %d lines:\n%s", len(in), arr)
	if err := sentTo(ctx, sys, user); err != nil {
		return nil, err
	}
	out, err := chat(ctx, []chatMsg{{Role: "system", Content: sys}, {Role: "user", Content: user}})
	if err != nil {
		return nil, err
	}
	res, err := readJSONLines(out)
	if err != nil {
		return nil, err
	}
	if len(res) != len(in) {
		return res, errLineCount
	}
	return res, nil
}

// readJSONLines: the JSON array in an LLM's answer (maybe in ```json fences, or after thinking).
func readJSONLines(s string) ([]string, error) {
	if i := strings.LastIndex(s, "</think>"); i >= 0 {
		s = s[i+8:]
	}
	a, b := strings.Index(s, "["), strings.LastIndex(s, "]")
	if a < 0 || b < a {
		return nil, fmt.Errorf("%w (no JSON array)", errLineCount)
	}
	var raw []any
	if err := json.Unmarshal([]byte(s[a:b+1]), &raw); err != nil {
		return nil, fmt.Errorf("%w (%v)", errLineCount, err)
	}
	out := make([]string, len(raw))
	for i, v := range raw {
		switch x := v.(type) {
		case string:
			out[i] = x
		case nil:
		default:
			out[i] = fmt.Sprint(x)
		}
	}
	return out, nil
}

var llmClient = &http.Client{Timeout: 5 * time.Minute}

func openAIChat(ctx context.Context, base, key, model string, msgs []chatMsg) (string, error) {
	body, _ := json.Marshal(map[string]any{"model": model, "messages": msgs, "temperature": 0.2, "stream": false})
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	req.Header.Set("User-Agent", "Delos/"+version)
	resp, err := llmClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode != 200 {
		return "", statusErr(resp, b)
	}
	var r struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(b, &r); err != nil || len(r.Choices) == 0 {
		return "", fmt.Errorf("unexpected answer: %.200s", b)
	}
	return r.Choices[0].Message.Content, nil
}

func statusErr(resp *http.Response, b []byte) error {
	msg := strings.TrimSpace(string(b))
	var e struct {
		Error any    `json:"error"`
		Msg   string `json:"message"`
	}
	if json.Unmarshal(b, &e) == nil {
		switch x := e.Error.(type) {
		case string:
			msg = x
		case map[string]any:
			if m, ok := x["message"].(string); ok {
				msg = m
			}
		}
		if e.Msg != "" {
			msg = e.Msg
		}
	}
	if len(msg) > 300 {
		msg = msg[:300]
	}
	he := httpStatusErr{code: resp.StatusCode, msg: msg}
	if v, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && v > 0 && v < 600 {
		he.retry = time.Duration(v) * time.Second
	} else if resp.StatusCode == 429 {
		he.retry = 20 * time.Second
	}
	return he
}

var deeplBase = "" // tests

func deeplTranslate(ctx context.Context, key string, in, prev []string, lang, notes string) ([]string, error) {
	base := "https://api.deepl.com"
	if strings.HasSuffix(key, ":fx") {
		base = "https://api-free.deepl.com"
	}
	if deeplBase != "" {
		base = deeplBase
	}
	target := strings.ToUpper(lang)
	switch target {
	case "EN":
		target = "EN-US"
	case "PT":
		target = "PT-BR"
	case "ZH-TW":
		target = "ZH-HANT"
	}
	o := map[string]any{"text": in, "target_lang": target, "preserve_formatting": true}
	if ctxText := strings.TrimSpace(strings.Join(prev, "\n") + "\n" + notes); ctxText != "" {
		o["context"] = ctxText
	}
	body, _ := json.Marshal(o)
	shown, _ := json.MarshalIndent(o, "", "  ")
	if err := sentTo(ctx, "DeepL "+base+"/v2/translate (it takes no instructions; the context below goes in \"context\")", string(shown)); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/v2/translate", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "DeepL-Auth-Key "+key)
	resp, err := llmClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != 200 {
		return nil, statusErr(resp, b)
	}
	var r struct {
		Translations []struct {
			Text string `json:"text"`
		} `json:"translations"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	out := make([]string, len(r.Translations))
	for i, t := range r.Translations {
		out[i] = t.Text
	}
	if len(out) != len(in) {
		return out, errLineCount
	}
	return out, nil
}

// ---------------------------------------------------------------- the admin's PC (Delos Bridge + Ollama)

type pcTask struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind,omitempty"` // "" = chat (Ollama), "ocr" = read these images (the browser: Tesseract)
	Model    string    `json:"model,omitempty"`
	Messages []chatMsg `json:"messages,omitempty"`
	Lang     string    `json:"lang,omitempty"`   // ocr: Tesseract's language
	Images   []string  `json:"images,omitempty"` // ocr: PNG, base64
	Audio    string    `json:"audio,omitempty"`  // voices / transcribe: the sound to fetch (GET /api/subtr/audio?id=)
	Args     []string  `json:"args,omitempty"`   // transcribe: for the program (--model, --language, --diarize…)
	Ctx      int       `json:"ctx,omitempty"`    // chat: Ollama's context length (num_ctx); 0 = its own
	done     chan pcResult
	timeout  time.Duration // 0 = 10 minutes
}

type pcResult struct {
	content string
	err     error
}

// pcWorker: the bridge asks for work (long poll); a translation waits for its answer.
type pcWorker struct {
	voices     bool   // Delos Bridge has a voices program set (voices.go)
	transcribe bool   // … and a transcribe program (transcribe.go)
	who        string // in messages: "your PC", "the browser"
	mu         sync.Mutex
	seen       time.Time
	models     []string
	queue      []*pcTask
	pending    map[string]*pcTask
	wake       chan struct{}
}

func (p *pcWorker) hasVoices() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.voices
}

func (p *pcWorker) hasTranscribe() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.transcribe
}

func (p *pcWorker) state() (bool, []string, int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return time.Since(p.seen) < 75*time.Second, append([]string{}, p.models...), p.seen.Unix()
}

func (p *pcWorker) init() {
	if p.pending == nil {
		p.pending = map[string]*pcTask{}
		p.wake = make(chan struct{}, 1)
	}
}

func (p *pcWorker) chat(ctx context.Context, model string, numCtx int, msgs []chatMsg) (string, error) {
	return p.do(ctx, &pcTask{Model: model, Messages: msgs, Ctx: numCtx})
}

// do hands t to the worker and waits for its answer.
func (p *pcWorker) do(ctx context.Context, t *pcTask) (string, error) {
	t.ID, t.done = fmt.Sprintf("%x", rand.Uint64()), make(chan pcResult, 1)
	p.mu.Lock()
	p.init()
	p.queue = append(p.queue, t)
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
	drop := func() {
		p.mu.Lock()
		delete(p.pending, t.ID)
		for i, x := range p.queue {
			if x == t {
				p.queue = append(p.queue[:i], p.queue[i+1:]...)
				break
			}
		}
		p.mu.Unlock()
	}
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	limit := time.After(cmp.Or(t.timeout, 10*time.Minute))
	for {
		select {
		case r := <-t.done:
			return r.content, r.err
		case <-ctx.Done():
			drop()
			return "", ctx.Err()
		case <-limit:
			drop()
			return "", errors.New(p.who + " took too long over one part")
		case <-tick.C:
			if on, _, _ := p.state(); !on {
				drop()
				return "", errors.New(p.who + " went away (stopped asking for work)")
			}
		}
	}
}

// POST /api/subtr/work?wt=<worker token> {result: {id, content, error}, models: [...]} →
// {task} when there's work (within ~25 s), else {}.
func (s *Server) handleSubtrWork(w http.ResponseWriter, r *http.Request) {
	if user, ok := s.workerTokenUser(r.URL.Query().Get("wt")); !ok {
		httpErr(w, 401, "unauthorized")
		return
	} else {
		r = r.WithContext(context.WithValue(r.Context(), ctxUser, user))
	}
	serveWork(w, r, &s.subtr.pc)
}

// serveWork: one ask for work from a worker (Delos Bridge, or an admin's open page that reads
// picture subtitles with Tesseract): the answer to its last task, then its next task.
func serveWork(w http.ResponseWriter, r *http.Request, p *pcWorker) {
	var b struct {
		Result *struct {
			ID, Content, Error string
		}
		Models     []string
		Voices     *bool
		Transcribe *bool
	}
	if !decodeJSONMax(w, r, &b, 32<<20) {
		return
	}
	p.mu.Lock()
	p.init()
	p.seen = time.Now()
	if b.Voices != nil {
		p.voices = *b.Voices
	}
	if b.Transcribe != nil {
		p.transcribe = *b.Transcribe
	}
	if b.Models != nil {
		if len(b.Models) > 100 {
			b.Models = b.Models[:100]
		}
		p.models = b.Models
	}
	if b.Result != nil {
		if t := p.pending[b.Result.ID]; t != nil {
			delete(p.pending, t.ID)
			var err error
			if b.Result.Error != "" {
				err = errors.New(p.who + ": " + b.Result.Error)
			}
			t.done <- pcResult{b.Result.Content, err}
		}
	}
	// the bridge works on one thing at a time and brings its answer with its next ask: work it
	// was given but didn't answer never reached it (the connection dropped) — it goes out again
	if len(p.pending) > 0 {
		var again []*pcTask
		for _, t := range p.pending {
			again = append(again, t)
		}
		clear(p.pending)
		p.queue = append(again, p.queue...)
	}
	p.mu.Unlock()
	deadline := time.After(workWait)
	for {
		p.mu.Lock()
		if len(p.queue) > 0 {
			t := p.queue[0]
			p.queue = p.queue[1:]
			p.pending[t.ID] = t
			p.mu.Unlock()
			writeJSON(w, 200, map[string]any{"task": t})
			return
		}
		wake := p.wake
		p.mu.Unlock()
		select {
		case <-wake:
		case <-deadline:
			writeJSON(w, 200, map[string]any{})
			return
		case <-r.Context().Done():
			return
		}
	}
}

const workerTokenTTL = 365 * 24 * time.Hour

// how long an ask for work waits when there's none
var workWait = 25 * time.Second

// POST /api/admin/subtr/workertoken → {token}: lets Delos Bridge on this admin's PC take
// translation work (POST /api/subtr/work), and nothing else.
func (s *Server) handleWorkerToken(w http.ResponseWriter, r *http.Request) {
	me := userOf(r)
	gen, ok := s.users.GenOf(me)
	if !ok {
		httpErr(w, 403, "no such user")
		return
	}
	exp := time.Now().Add(workerTokenTTL)
	payload := base64.RawURLEncoding.EncodeToString([]byte("wt|" + strconv.FormatInt(exp.Unix(), 10) + "|" + strconv.Itoa(gen) + "|" + me))
	writeJSON(w, 200, map[string]any{"token": payload + "." + s.sign(payload), "exp": exp.Unix()})
}

// workerTokenUser: the admin a worker token belongs to (still an admin, password unchanged).
func (s *Server) workerTokenUser(tok string) (string, bool) {
	payload, sig, found := strings.Cut(tok, ".")
	if !found || !hmac.Equal([]byte(sig), []byte(s.sign(payload))) {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", false
	}
	parts := strings.SplitN(string(raw), "|", 4)
	if len(parts) != 4 || parts[0] != "wt" {
		return "", false
	}
	exp, err1 := strconv.ParseInt(parts[1], 10, 64)
	gen, err2 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || time.Now().Unix() >= exp {
		return "", false
	}
	admin, valid := s.users.Valid(parts[3], gen)
	return parts[3], valid && admin
}

// aboutFile: the film or episode a file is, from its TMDB details — title, genres, what it's about,
// the main cast and who they play — so the translator knows who is talking. "" when unknown.
func (ix *Indexer) aboutFile(key string) string {
	lib, rel, _ := strings.Cut(key, "/")
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	li := ix.libs[lib]
	if li == nil {
		return ""
	}
	it := li.Items[rel]
	if it == nil {
		return ""
	}
	cut := func(s string, n int) string {
		if r := []rune(strings.TrimSpace(s)); len(r) > n {
			return string(r[:n]) + "…"
		}
		return strings.TrimSpace(s)
	}
	cast := func(ps []Person) string {
		var out []string
		for _, p := range ps {
			if len(out) == 10 {
				break
			}
			if p.Role != "" {
				out = append(out, p.Name+" as "+p.Role)
			} else {
				out = append(out, p.Name)
			}
		}
		return strings.Join(out, "; ")
	}
	var b []string
	add := func(label, v string) {
		if v = strings.TrimSpace(v); v != "" {
			b = append(b, label+": "+v)
		}
	}
	other := func(orig, title string) string {
		if orig != title {
			return orig
		}
		return ""
	}
	if sh := li.Shows[it.Show]; it.Show != "" && sh != nil {
		t := sh.Title
		if sh.Year > 0 {
			t += fmt.Sprintf(" (%d)", sh.Year)
		}
		add("TV series", t)
		add("Original title", other(sh.OriginalTitle, sh.Title))
		add("Genres", strings.Join(sh.Genres, ", "))
		add("About the series", cut(sh.Overview, 700))
		add("Main cast (actor as character)", cast(sh.Cast))
		if it.Season > 0 || it.Episode > 0 {
			ep := fmt.Sprintf("S%02dE%02d", it.Season, it.Episode)
			if it.EpisodeTitle != "" {
				ep += " “" + it.EpisodeTitle + "”"
			}
			add("This episode", ep)
		}
		add("About this episode", cut(it.EpisodeOverview, 600))
	} else if m := li.Movies[it.MovieID]; it.MovieID != 0 && m != nil {
		t := m.Title
		if m.Year > 0 {
			t += fmt.Sprintf(" (%d)", m.Year)
		}
		add("Film", t)
		add("Original title", other(m.OriginalTitle, m.Title))
		add("Genres", strings.Join(m.Genres, ", "))
		add("Tagline", m.Tagline)
		add("What it's about", cut(m.Overview, 900))
		add("Main cast (actor as character)", cast(m.Cast))
	} else if it.Title != "" {
		t := it.Title
		if it.Year > 0 {
			t += fmt.Sprintf(" (%d)", it.Year)
		}
		add("Title", t)
	}
	return strings.Join(b, "\n")
}

// ---------------------------------------------------------------- reading picture subtitles

// ocrFunc reads the words in subtitle pictures (PNG) of a track in lang (ISO 639-2): one string
// per picture, or an error.
type ocrFunc func(ctx context.Context, imgs [][]byte, lang string) ([]string, error)

type picReader struct {
	read  ocrFunc
	route string // api | pc | browser
	model string
	batch int // pictures per request
}

// tesseractLangs: ISO 639-2 → Tesseract's trained data
var tesseractLangs = map[string]string{"eng": "eng", "tha": "tha", "jpn": "jpn", "chi": "chi_sim", "zho": "chi_sim", "kor": "kor", "fre": "fra", "fra": "fra",
	"ger": "deu", "deu": "deu", "spa": "spa", "ita": "ita", "por": "por", "rus": "rus", "vie": "vie", "ind": "ind", "may": "msa", "ara": "ara",
	"hin": "hin", "dut": "nld", "nld": "nld", "pol": "pol", "tur": "tur", "swe": "swe"}

// online: check that the PC / the browser is there now (not for a preview).
func (s *Server) picReader(route string, c SubTrSettings, online bool) (*picReader, error) {
	b64 := func(imgs [][]byte) []string {
		out := make([]string, len(imgs))
		for i, b := range imgs {
			out[i] = base64.StdEncoding.EncodeToString(b)
		}
		return out
	}
	switch route {
	case "api":
		model := cmpOr(c.APIVisionModel, c.APIModel)
		if c.APIURL == "" || model == "" {
			return nil, errors.New("set up the LLM API first (Settings → Subtitle translation)")
		}
		return &picReader{route: route, model: model, batch: 10, read: func(ctx context.Context, imgs [][]byte, lang string) ([]string, error) {
			parts := []map[string]any{{"type": "text", "text": ocrPrompt(len(imgs), lang)}}
			for _, u := range b64(imgs) {
				parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:image/png;base64," + u}})
			}
			out, err := openAIChat(ctx, c.APIURL, c.APIKey, model, []chatMsg{{Role: "user", Content: parts}})
			if err != nil {
				return nil, err
			}
			return countLines(readJSONLines(out))(len(imgs))
		}}, nil
	case "pc":
		if c.PCVisionModel == "" {
			return nil, errors.New("choose the Ollama vision model for your PC first (Settings → Subtitle translation)")
		}
		if on, _, _ := s.subtr.pc.state(); !on && online {
			return nil, errors.New("your PC isn't connected: Delos Bridge has to be running there")
		}
		return &picReader{route: route, model: c.PCVisionModel, batch: 6, read: func(ctx context.Context, imgs [][]byte, lang string) ([]string, error) {
			out, err := s.subtr.pc.chat(ctx, c.PCVisionModel, c.PCCtx, []chatMsg{{Role: "user", Content: ocrPrompt(len(imgs), lang), Images: b64(imgs)}})
			if err != nil {
				return nil, err
			}
			return countLines(readJSONLines(out))(len(imgs))
		}}, nil
	case "browser":
		if on, _, _ := s.subtr.browser.state(); !on && online {
			return nil, errors.New("keep the translate box open in this browser: it reads the pictures")
		}
		return &picReader{route: route, model: "Tesseract", batch: 20, read: func(ctx context.Context, imgs [][]byte, lang string) ([]string, error) {
			out, err := s.subtr.browser.do(ctx, &pcTask{Kind: "ocr", Lang: cmpOr(tesseractLangs[lang], "eng"), Images: b64(imgs)})
			if err != nil {
				return nil, err
			}
			return countLines(readJSONLines(out))(len(imgs))
		}}, nil
	}
	return nil, errors.New("read picture subtitles with: api, pc or browser")
}

func countLines(res []string, err error) func(int) ([]string, error) {
	return func(n int) ([]string, error) {
		if err != nil {
			return nil, err
		}
		if len(res) != n {
			return res, errLineCount
		}
		return res, nil
	}
}

func ocrPrompt(n int, lang string) string {
	l := langName(lang)
	if l == lang {
		for k, v := range subLangWords {
			if v == lang && len(k) == 2 {
				l = langName(k)
			}
		}
	}
	return fmt.Sprintf("These %d images are subtitles from a film, in order (language: %s). Read the words in each one exactly as written: "+
		"keep line breaks as \\n and the punctuation; don't translate, correct, explain or describe. "+
		"Reply with only a JSON array of %d strings, one per image in the same order; \"\" for an image with no words.", n, l, n)
}

// pickPicture: the picture subtitle track to read — not forced, not already the target, a
// format we can read; English first.
func pickPicture(subs []SubInfo, want string) int {
	best, bestScore := -1, -1
	for i, t := range subs {
		c := strings.ToLower(t.Codec)
		if t.Text || t.Extra != "" || t.Language == want || (c != "hdmv_pgs_subtitle" && c != "pgssub" && c != "dvd_subtitle") {
			continue
		}
		score := 10
		if t.Forced || strings.Contains(strings.ToLower(t.Title), "forced") {
			score = 1
		}
		if t.Language == "eng" {
			score += 20
		}
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	return best
}

// readPictures: a picture subtitle track read as text, kept as its own track ("Read from
// pictures") — a translation made later starts from it without reading again.
func (s *Server) readPictures(ctx context.Context, key, abs string, info *ProbeInfo, sub SubInfo, rd *picReader) ([]subCue, error) {
	s.subtr.update(func(j *trJob) { j.Phase, j.Lines, j.LinesDone = "reading", 0, 0 })
	pics, err := s.picCues(ctx, abs, sub, info.Duration)
	if err != nil {
		return nil, err
	}
	s.subtr.logf("%s — reading %d picture subtitles (%s) with %s", filepath.Base(abs), len(pics), strings.ToUpper(cmpOr(sub.Language, "und")), rd.model)
	s.subtr.update(func(j *trJob) { j.Lines = len(pics) })
	lang := cmpOr(sub.Language, "eng")
	var cues []subCue
	for k := 0; k < len(pics); k += rd.batch {
		part := pics[k:min(len(pics), k+rd.batch)]
		imgs := make([][]byte, len(part))
		for i, p := range part {
			imgs[i] = p.png()
		}
		words, err := ocrSplit(ctx, rd.read, imgs, lang)
		if err != nil {
			return nil, err
		}
		for i, p := range part {
			if t := cleanOCR(words[i]); t != "" {
				cues = append(cues, subCue{Start: p.Start, End: p.End, Text: t})
			}
		}
		s.subtr.update(func(j *trJob) { j.LinesDone = k + len(part) })
	}
	if len(cues) > 0 {
		t := trTrack{ID: fmt.Sprintf("%x%04x", time.Now().UnixNano(), rand.IntN(0x10000)), Kind: "ocr", Lang: lang, From: strings.ToUpper(lang) + " · " + sub.Codec,
			Engine: rd.route, Model: rd.model, Lines: len(cues), At: time.Now().Unix()}
		if _, err := s.subtr.store.put(key, t, writeVTT(cues)); err != nil {
			return nil, err
		}
	}
	return cues, nil
}

// ocrSplit: like translateSplit, for reading pictures.
func ocrSplit(ctx context.Context, read ocrFunc, imgs [][]byte, lang string) ([]string, error) {
	var res []string
	var err error
	for try := 0; try < 4; try++ {
		res, err = read(ctx, imgs, lang)
		if err == nil && len(res) == len(imgs) {
			return res, nil
		}
		if err == nil || errors.Is(err, errLineCount) || ctx.Err() != nil {
			break
		}
		var hs httpStatusErr
		if errors.As(err, &hs) && hs.code >= 400 && hs.code < 500 && hs.code != 429 && hs.code != 408 {
			return nil, err
		}
		wait := time.Duration(3<<try) * time.Second
		if errors.As(err, &hs) && hs.retry > 0 {
			wait = hs.retry
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil && !errors.Is(err, errLineCount) {
		return nil, err
	}
	if len(imgs) == 1 {
		if len(res) > 1 {
			return []string{strings.Join(res, "\n")}, nil
		}
		return []string{""}, nil // unreadable: left out
	}
	h := len(imgs) / 2
	a, err := ocrSplit(ctx, read, imgs[:h], lang)
	if err != nil {
		return nil, err
	}
	b, err := ocrSplit(ctx, read, imgs[h:], lang)
	if err != nil {
		return nil, err
	}
	return append(a, b...), nil
}

// cleanOCR: what OCR commonly gets wrong in subtitles — stray "|" for I, empty lines, spaces.
func cleanOCR(s string) string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		l = strings.TrimSpace(subWsRe.ReplaceAllString(l, " "))
		if l == "" {
			continue
		}
		l = ocrPipeRe.ReplaceAllString(l, "${1}I${2}")
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

var ocrPipeRe = regexp.MustCompile(`(^|[\s"'(\[-])\|([\s'.,!?]|$)`)

// ---------------------------------------------------------------- choosing the source track

// srcChoice: the subtitle track to translate from, as the admin picked it. For one file its
// index; for several (a series) a track like it in each: same language, title, format and kind.
type srcChoice struct {
	Index  int    `json:"index"`
	Lang   string `json:"lang"`
	Title  string `json:"title"`
	Codec  string `json:"codec"`
	Extra  string `json:"extra"`
	single bool
}

func (c *srcChoice) find(subs []SubInfo) int {
	if c.single && c.Index >= 0 && c.Index < len(subs) && subs[c.Index].Codec == c.Codec && subs[c.Index].Language == c.Lang {
		return c.Index
	}
	for i, t := range subs {
		if t.Language == c.Lang && t.Title == c.Title && t.Codec == c.Codec && t.Extra == c.Extra {
			return i
		}
	}
	// a file next to each episode is named after it: same language and kind is enough
	if c.Extra == "file" {
		for i, t := range subs {
			if t.Extra == "file" && t.Language == c.Lang {
				return i
			}
		}
	}
	return -1
}

func (c *srcChoice) label() string {
	l := strings.ToUpper(cmpOr(c.Lang, "und"))
	if c.Title != "" {
		l += " · " + c.Title
	}
	return l
}

// ocrOf: the words already read from a picture track in lang.
func ocrOf(subs []SubInfo, lang string) int {
	for i, t := range subs {
		if t.Extra == "ocr" && t.Language == lang {
			return i
		}
	}
	return -1
}

// POST /api/admin/subtr/sources {paths | lib, show} → {files, tracks: [{index, lang, title, codec,
// extra, text, in}]}: the subtitle tracks to choose from — every one of a single file; for
// several, those of the first few (in: how many of them have it).
func (s *Server) handleSubtrSources(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Paths     []string
		Lib, Show string
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	files := s.subtrFiles(b.Paths, b.Lib, b.Show)
	type track struct {
		SubInfo
		In int `json:"in"`
	}
	var out []*track
	looked := 0
	for _, key := range files {
		if looked == 4 {
			break
		}
		_, abs, _, err := s.libDir(key)
		if err != nil {
			continue
		}
		st, err := os.Stat(abs)
		if err != nil {
			continue
		}
		info, _, err := s.probeAll(r.Context(), key, abs, st)
		if err != nil {
			continue
		}
		looked++
	next:
		for _, t := range info.Subs {
			if t.Extra == "translated" {
				continue
			}
			for _, o := range out {
				if o.Language == t.Language && o.Title == t.Title && o.Codec == t.Codec && o.Extra == t.Extra {
					o.In++
					continue next
				}
			}
			out = append(out, &track{SubInfo: t, In: 1})
		}
	}
	if out == nil {
		out = []*track{}
	}
	// what each file has been translated into already (kept translations only: nothing probed)
	done, heard := map[string][]trTrack{}, map[string]trTrack{} // translations; subtitles from the sound
	for _, key := range files {
		for _, t := range s.subtr.store.list(key) {
			if t.Kind == "" {
				done[key] = append(done[key], t)
			} else if t.Kind == "stt" {
				heard[key] = t
			}
		}
	}
	pins := map[string]srcChoice{} // the tracks picked file by file
	for _, key := range files {
		if p, ok := s.subtr.store.pin(key); ok {
			pins[key] = p
		}
	}
	sounds := map[string]int{} // the sound tracks picked file by file
	for _, key := range files {
		if n, ok := s.subtr.store.sound(key); ok {
			sounds[key] = n
		}
	}
	var audio []AudioInfo // one file: its sound tracks, to pick one to listen to
	if len(files) == 1 {
		if _, abs, _, err := s.libDir(files[0]); err == nil {
			if st, err := os.Stat(abs); err == nil {
				if info, err := s.media.Probe(r.Context(), abs, st); err == nil {
					audio = info.Audio
				}
			}
		}
	}
	list := files // which they are, to pick file by file (Files tab)
	if len(list) > 500 {
		list = list[:500]
	}
	writeJSON(w, 200, map[string]any{"files": len(files), "looked": looked, "tracks": out, "done": done, "heard": heard, "pins": pins, "sounds": sounds, "audio": audio, "list": list})
}

// ---------------------------------------------------------------- song lyrics

// trLyrics: a song's translated lyrics as kept: the same LRC times as the original, and which
// original it was made from (when that changes, the translation no longer fits and isn't shown).
type trLyrics struct {
	Synced string `json:"synced,omitempty"`
	Plain  string `json:"plain,omitempty"`
	Src    string `json:"src"`
}

func lyricsHash(l Lyrics) string {
	sum := sha1.Sum([]byte(l.Synced + "\x00" + l.Plain))
	return hex.EncodeToString(sum[:8])
}

// lyricsTranslation: the translation to show with these lyrics — the default language's, else the
// newest — or nil (none, or the lyrics changed since).
func (s *Server) lyricsTranslation(key string, l Lyrics) *lyricsTr {
	if l.Synced == "" && l.Plain == "" {
		return nil
	}
	var pick *trTrack
	want := s.settings.Get().SubTr.lang()
	for _, t := range s.subtr.store.list(key) {
		if t.Kind != "lyrics" {
			continue
		}
		if t := t; pick == nil || t.Lang == want || (pick.Lang != want && t.At > pick.At) {
			pick = &t
		}
	}
	if pick == nil {
		return nil
	}
	b, err := os.ReadFile(s.subtr.store.fileOf(*pick))
	if err != nil {
		return nil
	}
	var tl trLyrics
	if json.Unmarshal(b, &tl) != nil || tl.Src != lyricsHash(l) {
		return nil
	}
	return &lyricsTr{Lang: pick.Lang, Mode: cmpOr(pick.Mode, "orig"), Synced: tl.Synced, Plain: tl.Plain}
}

var lrcStampRe = regexp.MustCompile(`^((?:\[\d+:\d+(?:[.:]\d+)?\])+)(.*)$`)

// translateLyrics: a song's lyrics into run.lang, the whole song in one request (with its title,
// artist, album) so the translator sees all of it. "" when translated, else why not.
func (s *Server) translateLyrics(ctx context.Context, key string, run *trRun) (string, error) {
	_, abs, _, err := s.libDir(key)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	l := s.songLyrics(ctx, key, abs, fi, false)
	if l.Synced == "" && l.Plain == "" {
		return "no lyrics", nil
	}
	var old *trTrack
	for _, t := range s.subtr.store.list(key) {
		if t.Kind == "lyrics" && t.Lang == run.lang {
			t := t
			old = &t
		}
	}
	if old != nil && !run.redo {
		if run.lyricsMode != "" && run.lyricsMode != old.Mode {
			s.subtr.store.setMode(key, old.ID, run.lyricsMode)
			return "already translated (now shown as " + run.lyricsMode + ")", nil
		}
		return "already translated", nil
	}
	// the lines: LRC keeps each line's times, so line i of the translation is line i of the song
	src := l.Plain
	if l.Synced != "" {
		src = l.Synced
	}
	lines := strings.Split(strings.ReplaceAll(src, "\r", ""), "\n")
	pre := make([]string, len(lines))
	text := make([]string, len(lines))
	var todo []int
	for i, ln := range lines {
		if l.Synced != "" {
			if m := lrcStampRe.FindStringSubmatch(ln); m != nil {
				pre[i], ln = m[1], m[2]
			} else {
				pre[i], ln = ln, "" // [ar: …] and other tags stay as they are
			}
		}
		if text[i] = strings.TrimSpace(ln); text[i] != "" {
			todo = append(todo, i)
		}
	}
	if len(todo) == 0 {
		return "no lyrics", nil
	}
	s.subtr.update(func(j *trJob) { j.Phase, j.Lines, j.LinesDone = "translating", len(todo), 0 })
	var hint []string
	if !run.c.NoAbout {
		if a := s.aboutSong(key); a != "" {
			hint = append(hint, "The song (for context):\n"+a)
		}
	}
	if run.c.Notes != "" {
		hint = append(hint, "Notes from the admin:\n"+run.c.Notes)
	}
	notes := strings.Join(hint, "\n\n")
	ctx = context.WithValue(ctx, ctxKeyLyrics{}, true)
	out := make([]string, len(lines))
	const per = 150 // a whole song at once; very long ones in parts
	for k := 0; k < len(todo); k += per {
		idx := todo[k:min(len(todo), k+per)]
		in := make([]string, len(idx))
		for n, i := range idx {
			in[n] = text[i]
		}
		var prev []string
		for n := max(0, k-run.c.context()); n < k; n++ {
			prev = append(prev, text[todo[n]])
		}
		res, err := translateSplit(ctx, run.eng, in, prev, run.lang, notes, 0)
		if err != nil {
			return "", err
		}
		for n, i := range idx {
			out[i] = strings.TrimSpace(strings.ReplaceAll(res[n], "\n", " "))
		}
		s.subtr.update(func(j *trJob) { j.LinesDone = k + len(idx) })
	}
	tl := trLyrics{Src: lyricsHash(l)}
	tr := make([]string, len(lines))
	for i := range lines {
		tr[i] = pre[i] + out[i]
		if l.Synced != "" && out[i] != "" {
			tr[i] = pre[i] + " " + out[i]
		}
	}
	if l.Synced != "" {
		tl.Synced = strings.Join(tr, "\n")
		tl.Plain = lrcPlain(tl.Synced)
	} else {
		tl.Plain = strings.Join(tr, "\n")
	}
	b, _ := json.Marshal(tl)
	mode := run.lyricsMode
	if mode == "" && old != nil {
		mode = old.Mode
	}
	t := trTrack{ID: fmt.Sprintf("%x%04x", time.Now().UnixNano(), rand.IntN(0x10000)), Kind: "lyrics", Lang: run.lang, Mode: cmpOr(mode, "orig"),
		From: l.Source, Engine: run.engine, Model: run.model, Lines: len(todo), At: time.Now().Unix()}
	if _, err := s.subtr.store.put(key, t, b); err != nil {
		return "", err
	}
	return "", nil
}

// aboutSong: title, artist, album, year and genres from the song's tags.
func (s *Server) aboutSong(key string) string {
	it, ok := s.itemByPath(key)
	if !ok {
		return ""
	}
	var b []string
	add := func(label, v string) {
		if v = strings.TrimSpace(v); v != "" {
			b = append(b, label+": "+v)
		}
	}
	add("Title", cmpOr(it.Title, strings.TrimSuffix(it.Name, filepath.Ext(it.Name))))
	add("Artist", cmpOr(it.Artist, it.AlbumArtist))
	album := it.Album
	if album != "" && it.Year > 0 {
		album += fmt.Sprintf(" (%d)", it.Year)
	}
	add("Album", album)
	add("Genres", strings.Join(it.Genres, ", "))
	return strings.Join(b, "\n")
}

func (st *trStore) setMode(key, id, mode string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i, t := range st.m[key] {
		if t.ID == id {
			st.m[key][i].Mode = mode
			st.saveLocked()
			return true
		}
	}
	return false
}

// POST /api/admin/lyrics/mode {paths, mode}: how these songs' lyrics show by default
// (orig | both | tr), for the translations they have.
func (s *Server) handleLyricsMode(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Paths []string
		Mode  string
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	if b.Mode != "orig" && b.Mode != "both" && b.Mode != "tr" {
		httpErr(w, 400, "mode: orig, both or tr")
		return
	}
	n := 0
	for _, key := range s.subtrFiles(b.Paths, "", "") {
		for _, t := range s.subtr.store.list(key) {
			if t.Kind == "lyrics" && s.subtr.store.setMode(key, t.ID, b.Mode) {
				n++
			}
		}
	}
	writeJSON(w, 200, map[string]any{"songs": n})
}

// ---------------------------------------------------------------- preview

// POST /api/admin/subtr/preview (as start) → {file, system, user, note, skipped}: what would go to
// the translator for the first file it would translate — built, not sent.
func (s *Server) handleSubtrPreview(w http.ResponseWriter, r *http.Request) {
	var b subtrReq
	if !decodeJSON(w, r, &b) {
		return
	}
	run, files, code, err := s.subtrPrepare(b, true)
	if err != nil {
		httpErr(w, code, err.Error())
		return
	}
	run.redo = true // show it even for a file done before
	var got *trSent
	ctx := context.WithValue(r.Context(), ctxKeyPreview{}, true)
	ctx = context.WithValue(ctx, ctxKeySent{}, func(system, user string) { got = &trSent{System: system, User: user} })
	var skipped []string
	for i, key := range files {
		if i == 8 {
			break
		}
		res, err := s.translateOne(ctx, key, run)
		if got != nil {
			got.File = key
			writeJSON(w, 200, map[string]any{"file": got.File, "system": got.System, "user": got.User, "skipped": skipped})
			return
		}
		var pe previewNote
		if errors.As(err, &pe) {
			writeJSON(w, 200, map[string]any{"file": key, "note": string(pe), "skipped": skipped})
			return
		}
		if err != nil && !errors.Is(err, errPreview) {
			skipped = append(skipped, path.Base(key)+": "+err.Error())
		} else if res != "" {
			skipped = append(skipped, path.Base(key)+": "+res)
		}
	}
	writeJSON(w, 200, map[string]any{"note": "nothing would be translated in the first files", "skipped": skipped})
}

// previewNote: a preview that stops before anything is sent (picture subtitles to read first).
type previewNote string

func (p previewNote) Error() string { return string(p) }
