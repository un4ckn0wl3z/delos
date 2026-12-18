package main

// Helping the translator with who is talking (both optional, per translation):
//
//   - The characters: before translating, the translator reads the whole script once and writes
//     a short sheet — who is a man or a woman, who is senior to whom, how they speak to each other
//     in the target language (ผม/ฉัน/กู, คุณ/นาย/แก, ครับ/ค่ะ…). An admin can read and fix it; a
//     series keeps one sheet for all its episodes. Every request then carries it.
//   - The voices: each line gets a hint of who says it. "pitch": the server listens to the voice
//     of each line (how high it is → a man's or a woman's voice; ffmpeg at the lowest priority,
//     8 kHz mono). "pc": Delos Bridge on the admin's PC runs a speaker-diarization program
//     (pyannote / WhisperX — tools/delos-voices.py) over the film's sound and says who speaks
//     when (S1, S2 … the same voice all through) and each voice's gender.
//
// The hints go to the translator as «S1·m» in front of each line; it's told to use them and leave
// them out of its answer (and whatever is left of them is taken off).

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------- the voices

const pitchRate = 8000

// voiceHints: for each cue, "S1·m" / "·f" / "" — who speaks it and the voice. route: pitch | pc.
func (s *Server) voiceHints(ctx context.Context, key, abs string, cues []subCue, route string) ([]string, error) {
	hints := make([]string, len(cues))
	switch route {
	case "pitch":
		s.subtr.update(func(j *trJob) { j.Phase = "listening" })
		s.subtr.logf("  voices: listening on the server…")
		f0, err := s.cuePitch(ctx, abs, s.soundFor(ctx, key, abs), cues)
		if err != nil {
			return nil, err
		}
		n := 0
		for i, f := range f0 {
			if g := genderOf(f); g != "" {
				hints[i] = "·" + g
				n++
			}
		}
		s.subtr.logf("  voices: a man's or a woman's voice heard in %d of %d lines", n, len(cues))
	case "pc":
		v, err := s.pcVoices(ctx, key, abs)
		if err != nil {
			return nil, err
		}
		names := map[string]string{} // SPEAKER_03 → S1, in the order they first speak
		for i, c := range cues {
			sp := v.speakerAt(c.Start, c.End)
			if sp == "" {
				continue
			}
			if names[sp] == "" {
				names[sp] = fmt.Sprintf("S%d", len(names)+1)
			}
			g := ""
			switch strings.ToLower(v.Speakers[sp].Gender) {
			case "male", "m", "man":
				g = "m"
			case "female", "f", "woman":
				g = "f"
			}
			hints[i] = names[sp] + "·" + g
		}
		s.subtr.logf("  voices: %d different voices", len(names))
	default:
		return nil, errors.New("listen to the voices: pitch or pc")
	}
	return hints, nil
}

// genderOf: a man's voice speaks around 85–155 Hz, a woman's around 165–255 Hz.
func genderOf(f0 float64) string {
	switch {
	case f0 <= 0:
		return ""
	case f0 < 150:
		return "m"
	case f0 > 175:
		return "f"
	}
	return ""
}

// cuePitch: the typical pitch (Hz, 0 = not heard) of the voice in each cue — the film's sound
// read once, start to end, keeping only what falls inside the cues.
func (s *Server) cuePitch(ctx context.Context, abs string, track int, cues []subCue) ([]float64, error) {
	name, args := lowPriority(s.cfg.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-i", abs,
		"-map", fmt.Sprintf("0:a:%d", track), "-vn", "-sn", "-dn", "-ac", "1", "-ar", fmt.Sprint(pitchRate), "-f", "s16le", "-")
	// stopped once the last line is heard: the rest of the sound (end credits…) isn't read, and
	// ffmpeg would wait for it to be read forever
	run, stop := context.WithCancel(ctx)
	cmd := exec.CommandContext(run, name, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		stop()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		stop()
		return nil, err
	}
	defer cmd.Wait()
	defer stop() // before the Wait
	order := make([]int, len(cues))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool { return cues[order[a]].Start < cues[order[b]].Start })
	res := make([]float64, len(cues))
	buf := make([]byte, 64<<10)
	var pos int64 // samples read so far
	var win []int16
	k := 0
	var carry []byte
	for k < len(order) {
		n, err := out.Read(buf)
		if n > 0 {
			data := append(carry, buf[:n]...)
			whole := len(data) / 2 * 2
			carry = append([]byte(nil), data[whole:]...)
			for o := 0; o < whole; o += 2 {
				t := float64(pos) / pitchRate
				pos++
				for k < len(order) && t >= cues[order[k]].End {
					res[order[k]] = pitchOf(win)
					win = win[:0]
					k++
				}
				if k < len(order) && t >= cues[order[k]].Start && len(win) < pitchRate*8 {
					win = append(win, int16(binary.LittleEndian.Uint16(data[o:])))
				}
			}
		}
		if err != nil {
			break
		}
	}
	if k < len(order) {
		res[order[k]] = pitchOf(win)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return res, nil
}

// pitchOf: the median pitch of the voiced 40 ms frames (autocorrelation, 70–400 Hz); 0 when
// too few frames are clearly voiced.
func pitchOf(x []int16) float64 {
	const frame, hop = 320, 160
	minLag, maxLag := pitchRate/400, pitchRate/70
	var energy float64
	for _, v := range x {
		energy += float64(v) * float64(v)
	}
	if len(x) < frame || energy == 0 {
		return 0
	}
	floor := energy / float64(len(x)) * 0.3 // quieter frames than this are pauses
	var f0s []float64
	f := make([]float64, frame)
	for at := 0; at+frame <= len(x); at += hop {
		var e float64
		for i := 0; i < frame; i++ {
			f[i] = float64(x[at+i])
			e += f[i] * f[i]
		}
		if e/frame < floor {
			continue
		}
		rs := make([]float64, maxLag+2)
		best := 0.0
		for lag := minLag; lag <= maxLag+1; lag++ {
			var c, e1, e2 float64
			for i := 0; i+lag < frame; i++ {
				c += f[i] * f[i+lag]
				e1 += f[i] * f[i]
				e2 += f[i+lag] * f[i+lag]
			}
			rs[lag] = c / math.Sqrt(e1*e2+1)
			if rs[lag] > best && lag <= maxLag {
				best = rs[lag]
			}
		}
		// the shortest period that repeats about as well as the best (2, 3 periods repeat too)
		bestLag := 0
		for lag := minLag + 1; lag <= maxLag; lag++ {
			if rs[lag] >= best*0.9 && rs[lag] >= rs[lag-1] && rs[lag] >= rs[lag+1] {
				bestLag = lag
				break
			}
		}
		if best > 0.6 && bestLag > minLag {
			f0s = append(f0s, float64(pitchRate)/float64(bestLag))
		}
	}
	if len(f0s) < 5 {
		return 0
	}
	sort.Float64s(f0s)
	return f0s[len(f0s)/2]
}

// pcVoicesResult: what tools/delos-voices.py prints — who speaks when, and each voice.
type pcVoicesResult struct {
	Segments []struct {
		Start, End float64
		Speaker    string
	} `json:"segments"`
	Speakers map[string]struct {
		Gender string `json:"gender"`
	} `json:"speakers"`
}

func (v *pcVoicesResult) speakerAt(a, b float64) string {
	best, bestLen := "", 0.0
	for _, s := range v.Segments {
		if l := math.Min(b, s.End) - math.Max(a, s.Start); l > bestLen {
			best, bestLen = s.Speaker, l
		}
	}
	return best
}

// pcVoices: who speaks when in the file, worked out on the admin's PC (Delos Bridge fetches the
// sound from /api/subtr/audio and runs its voices program); kept, so it's done once per file.
func (s *Server) pcVoices(ctx context.Context, key, abs string) (*pcVoicesResult, error) {
	st, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	cache := s.voicesCache(key, abs, st) // also written when the sound was made subtitles of (transcribe.go)
	var v pcVoicesResult
	if b, err := os.ReadFile(cache); err == nil && json.Unmarshal(b, &v) == nil && len(v.Segments) > 0 {
		s.subtr.logf("  voices: worked out before (%d stretches of speech)", len(v.Segments))
		return &v, nil
	}
	if on, _, _ := s.subtr.pc.state(); !on {
		return nil, errors.New("your PC isn't connected (Delos Bridge)")
	}
	if !s.subtr.pc.hasVoices() {
		return nil, errors.New("set the voices program on Delos Bridge's page on your PC first")
	}
	s.subtr.update(func(j *trJob) { j.Phase = "listening" })
	s.subtr.logf("  voices: your PC is listening to the film…")
	id := s.subtr.audio.add(abs, s.soundFor(ctx, key, abs))
	defer s.subtr.audio.remove(id)
	out, err := s.subtr.pc.do(ctx, &pcTask{Kind: "voices", Audio: id, timeout: 3 * time.Hour})
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil || len(v.Segments) == 0 {
		return nil, fmt.Errorf("the voices program gave nothing usable: %s", clip(out, 200))
	}
	os.MkdirAll(filepath.Dir(cache), 0o755)
	os.WriteFile(cache, []byte(out), 0o644)
	return &v, nil
}

// audioFiles: the files Delos Bridge may fetch the sound of now (one per voices task).
type audioFiles struct {
	mu sync.Mutex
	m  map[string]soundRef
}

type soundRef struct {
	abs   string
	track int // 0:a:N
}

func (a *audioFiles) add(abs string, track int) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.m == nil {
		a.m = map[string]soundRef{}
	}
	id := fmt.Sprintf("%x", time.Now().UnixNano())
	a.m[id] = soundRef{abs, track}
	return id
}

func (a *audioFiles) remove(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.m, id)
}

func (a *audioFiles) get(id string) (soundRef, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r, ok := a.m[id]
	return r, ok
}

// soundTrack: which of a video's sound tracks (0:a:N) to listen to — the one an admin picked for
// it, else one in the language spoken, else the default one, else the first. Also how it was chosen.
func (s *Server) soundTrack(key string, audio []AudioInfo, lang string) (int, string) {
	if n, ok := s.subtr.store.sound(key); ok && n < len(audio) {
		return n, "picked"
	}
	if lang != "" {
		want := iso3(lang)
		for _, a := range audio {
			if strings.EqualFold(a.Language, want) || strings.EqualFold(a.Language, lang) {
				return a.Index, "its language"
			}
		}
	}
	for _, a := range audio {
		if a.Default {
			return a.Index, "the default"
		}
	}
	return 0, "the first"
}

// soundName: "2. JPN · ac3 5.1 · Commentary", as the log says it.
func soundName(audio []AudioInfo, n int) string {
	for _, a := range audio {
		if a.Index == n {
			l := fmt.Sprintf("%d. %s · %s", n+1, strings.ToUpper(cmpOr(a.Language, "und")), a.Codec)
			if a.Layout != "" {
				l += " " + a.Layout
			}
			if a.Title != "" {
				l += " · " + a.Title
			}
			return l
		}
	}
	return fmt.Sprint(n + 1)
}

// soundFor: the track to hear who is talking in (translations: no language to go by).
func (s *Server) soundFor(ctx context.Context, key, abs string) int {
	st, err := os.Stat(abs)
	if err != nil {
		return 0
	}
	info, err := s.media.Probe(ctx, abs, st)
	if err != nil || len(info.Audio) < 2 {
		return 0
	}
	n, _ := s.soundTrack(key, info.Audio, "")
	if n != 0 {
		s.subtr.logf("  voices: sound track %s", soundName(info.Audio, n))
	}
	return n
}

// GET /api/subtr/audio?wt=<worker token>&id= — the film's sound for Delos Bridge's voices
// program: mono, 16 kHz, Opus (about 15 MB an hour), made as it goes at the lowest priority.
func (s *Server) handleSubtrAudio(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.workerTokenUser(r.URL.Query().Get("wt")); !ok {
		httpErr(w, 401, "unauthorized")
		return
	}
	snd, ok := s.subtr.audio.get(r.URL.Query().Get("id"))
	if !ok {
		httpErr(w, 404, "no such sound")
		return
	}
	name, args := lowPriority(s.cfg.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-i", snd.abs,
		"-map", fmt.Sprintf("0:a:%d", snd.track), "-vn", "-sn", "-dn", "-ac", "1", "-ar", "16000", "-c:a", "libopus", "-b:a", "32k", "-f", "ogg", "-")
	cmd := exec.CommandContext(r.Context(), name, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	if err := cmd.Start(); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	w.Header().Set("Content-Type", "audio/ogg")
	io.Copy(w, out)
	cmd.Wait()
}

// ---------------------------------------------------------------- the characters

// sheetKey: one sheet per series, per film, else per file.
func (s *Server) sheetKey(key string) string {
	lib, rel, _ := strings.Cut(key, "/")
	s.index.mu.RLock()
	defer s.index.mu.RUnlock()
	if li := s.index.libs[lib]; li != nil {
		if it := li.Items[rel]; it != nil {
			if it.Show != "" {
				return "show:" + lib + "/" + it.Show
			}
			if it.MovieID != 0 {
				return fmt.Sprintf("movie:%s/%d", lib, it.MovieID)
			}
		}
	}
	return "file:" + key
}

type charSheet struct {
	Text string `json:"text"`
	At   int64  `json:"at"`
	By   string `json:"by"` // a model, or the admin who edited it
	Lang string `json:"lang"`
}

type sheetStore struct {
	mu   sync.Mutex
	name string // the file in data/subtr ("" = characters.json)
	file string
	m    map[string]charSheet
}

func (st *sheetStore) load(dataDir string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.m != nil {
		return
	}
	st.file = filepath.Join(dataDir, "subtr", cmpOr(st.name, "characters.json"))
	st.m = map[string]charSheet{}
	if b, err := os.ReadFile(st.file); err == nil {
		json.Unmarshal(b, &st.m)
	}
}

func (st *sheetStore) get(k string) (charSheet, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	c, ok := st.m[k]
	return c, ok && strings.TrimSpace(c.Text) != ""
}

func (st *sheetStore) put(k string, c charSheet) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if strings.TrimSpace(c.Text) == "" {
		delete(st.m, k)
	} else {
		st.m[k] = c
	}
	os.MkdirAll(filepath.Dir(st.file), 0o755)
	b, _ := json.MarshalIndent(st.m, "", " ")
	if os.WriteFile(st.file+".tmp", b, 0o644) == nil {
		os.Rename(st.file+".tmp", st.file)
	}
}

// characters: the sheet for key's film / series — kept, or written now from this file's lines
// (with their voice hints) by the chat translator. "" when there's none and it can't be made.
func (s *Server) characters(ctx context.Context, key string, lines []string, run *trRun) (string, error) {
	s.subtr.sheets.load(s.cfg.DataDir)
	k := s.sheetKey(key)
	// "make the sheet again": once in this job — the next episodes of the series use the new one
	again := run.rebuild && !run.rebuilt[k]
	if c, ok := s.subtr.sheets.get(k); ok && !again {
		return c.Text, nil
	}
	if run.chat == nil {
		s.subtr.logf("  characters: DeepL can't write the sheet — translating without it")
		return "", nil
	}
	about := s.index.aboutFile(key)
	script := s.scriptFor(lines, run, about, "characters")
	sys := "You help translate a film or TV episode into " + langName(run.lang) + ". From its details and its script, write a short sheet of the characters who speak, one line each: " +
		"name — man or woman — age and role — who they are to the others (senior / junior, family, friends, boss…) — how they speak and are spoken to in " + langName(run.lang) +
		": the pronouns and polite words for each important pair (for Thai e.g. ผม/ฉัน/กู/หนู, คุณ/นาย/แก/พี่/น้อง, ครับ/ค่ะ/คะ/นะ). At most 25 lines; plain text, no preamble."
	if run.voices != "" {
		sys += " Each script line starts with «…» from the sound: S1, S2… is the same voice all through (when known), m = a man's voice, f = a woman's, nothing = not sure. Use it to tell who says what."
	}
	user := ""
	if about != "" {
		user = "Details:\n" + about + "\n\n"
	}
	user += "Script:\n" + script
	if err := sentTo(ctx, sys, user); err != nil {
		return "", err
	}
	s.subtr.update(func(j *trJob) { j.Phase = "characters" })
	s.subtr.logf("  characters: working out who's who…")
	out, err := run.chat(ctx, []chatMsg{{Role: "system", Content: sys}, {Role: "user", Content: user}})
	if err != nil {
		if run.engine == "pc" && strings.Contains(strings.ToLower(err.Error()), "context length") {
			err = fmt.Errorf("%w — the script is too long for the model as set up: set a bigger context length in Ollama on your PC, or under Settings → Subtitle translation", err)
		}
		return "", err
	}
	if i := strings.LastIndex(out, "</think>"); i >= 0 {
		out = out[i+8:]
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "", nil
	}
	s.subtr.sheets.put(k, charSheet{Text: out, At: time.Now().Unix(), By: run.model, Lang: run.lang})
	if run.rebuilt == nil {
		run.rebuilt = map[string]bool{}
	}
	run.rebuilt[k] = true
	return out, nil
}

// scriptFor: the script, one line each, cut to fit what the model can take: 60 000 characters, or —
// on the PC with a context length set — what fits in it besides the instructions, the details and
// the answer. what: for the log.
func (s *Server) scriptFor(lines []string, run *trRun, about, what string) string {
	limit, cut := 60000, 0
	if run.engine == "pc" && run.c.PCCtx > 0 {
		limit = min(limit, max(3000, (run.c.PCCtx-1500)*3-len(about))) // ~3 characters a token
	}
	var script strings.Builder
	for i, l := range lines {
		if script.Len() > limit {
			script.WriteString("…\n")
			cut = len(lines) - i
			break
		}
		script.WriteString(strings.ReplaceAll(l, "\n", " / ") + "\n")
	}
	if cut > 0 {
		s.subtr.logf("  %s: from the first %d of %d lines (the rest doesn't fit the context length)", what, len(lines)-cut, len(lines))
	}
	return script.String()
}

// story: notes on this file's story, read from its whole script by the chat translator — what
// happens, who is who to whom, names — sent with every part, so a line is translated knowing the
// whole film / episode. Kept per file (data/subtr/stories.json); made again with "make them again".
func (s *Server) story(ctx context.Context, key string, lines []string, run *trRun) (string, error) {
	s.subtr.stories.load(s.cfg.DataDir)
	k := "file:" + key
	if c, ok := s.subtr.stories.get(k); ok && !run.rebuild {
		return c.Text, nil
	}
	about := s.index.aboutFile(key)
	script := s.scriptFor(lines, run, about, "story")
	sys := "You help translate a film or TV episode into " + langName(run.lang) + ". Read its details and its whole script, then write notes for the translator, in English, plain text, no preamble, at most 300 words: " +
		"1) what happens, in 5 to 10 sentences; 2) who is who to whom, by name — family (whose father, mother, son, sister…), couples, friends, bosses, rivals — and who is older or senior; " +
		"3) names, places and words that come back, with how to write them in " + langName(run.lang) + "."
	if run.voices != "" {
		sys += " Each script line starts with «…» from the sound: S1, S2… is the same voice all through (when known), m = a man's voice, f = a woman's, nothing = not sure."
	}
	user := ""
	if about != "" {
		user = "Details:\n" + about + "\n\n"
	}
	user += "Script:\n" + script
	if err := sentTo(ctx, sys, user); err != nil {
		return "", err
	}
	s.subtr.update(func(j *trJob) { j.Phase = "story" })
	s.subtr.logf("  story: reading the whole script…")
	out, err := run.chat(ctx, []chatMsg{{Role: "system", Content: sys}, {Role: "user", Content: user}})
	if err != nil {
		if run.engine == "pc" && strings.Contains(strings.ToLower(err.Error()), "context length") {
			err = fmt.Errorf("%w — the script is too long for the model as set up: set a bigger context length in Ollama on your PC, or under Settings → Subtitle translation", err)
		}
		return "", err
	}
	if i := strings.LastIndex(out, "</think>"); i >= 0 {
		out = out[i+8:]
	}
	out = strings.TrimSpace(out)
	if out != "" {
		s.subtr.stories.put(k, charSheet{Text: out, At: time.Now().Unix(), By: run.model, Lang: run.lang})
	}
	return out, nil
}

// POST /api/admin/subtr/characters {paths | lib, show} → {key, text, at, by}: the sheet of the
// first file's film / series. With "text" (and "key"): saves it as edited ("" removes it).
func (s *Server) handleSubtrCharacters(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Paths     []string
		Lib, Show string
		Key       string
		Text      *string
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	s.subtr.sheets.load(s.cfg.DataDir)
	k := b.Key
	if k == "" {
		files := s.subtrFiles(b.Paths, b.Lib, b.Show)
		if len(files) == 0 {
			httpErr(w, 400, "no videos there")
			return
		}
		k = s.sheetKey(files[0])
	}
	if b.Text != nil {
		t := strings.TrimSpace(*b.Text)
		if len(t) > 20000 {
			t = t[:20000]
		}
		s.subtr.sheets.put(k, charSheet{Text: t, At: time.Now().Unix(), By: userOf(r)})
	}
	c, _ := s.subtr.sheets.get(k)
	writeJSON(w, 200, map[string]any{"key": k, "text": c.Text, "at": c.At, "by": c.By})
}

// hintRe: a hint the translator kept in its answer, wherever it is (only our «S1·m» form, not « » quotes)
var hintRe = regexp.MustCompile(`\s*«S?\d*·[mf]?»\s*`)

// withHints: the lines as the translator gets them — «S1·m» in front when there's a hint.
func withHints(text []string, hints []string) []string {
	if hints == nil {
		return text
	}
	out := make([]string, len(text))
	for i, t := range text {
		if h := hints[i]; h != "" && t != "" {
			out[i] = "«" + h + "» " + t
		} else {
			out[i] = t
		}
	}
	return out
}

const hintNote = "Each line may start with «…» saying who says it, from the sound: S1, S2… is the same voice all through the film (when known); m = a man's voice, f = a woman's. Use it to choose the pronouns and polite particles. Never put «…» in your answer."
