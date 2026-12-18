package main

// Subtitles from a film's sound (speech to text), for videos with none: an admin starts it like a
// translation (same job, one at a time), and picks who listens each time —
//
//   - the PC: Delos Bridge fetches the sound (/api/subtr/audio) and runs its transcribe program
//     (tools/delos-transcribe.py: faster-whisper or WhisperX on the graphics card), which can tell
//     who is talking too — kept as the voices of that file, so a translation uses them as they are;
//   - an API: OpenAI-compatible /audio/transcriptions (OpenAI, Groq…); the server cuts the sound
//     into parts (ffmpeg, the sound only, low priority) small enough for it.
//
// The words become a track of their own (kind "stt", "From audio"), with lines cut to a readable
// length; it can be translated, fixed with ✎, and written next to the video as .<lang>.srt.

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// sttWord / sttSeg: what a speech-to-text program or API gives back.
type sttWord struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Word  string  `json:"word"`
}

type sttSeg struct {
	Start    float64   `json:"start"`
	End      float64   `json:"end"`
	Text     string    `json:"text"`
	Words    []sttWord `json:"words,omitempty"`
	NoSpeech float64   `json:"no_speech_prob,omitempty"`
	AvgLogP  float64   `json:"avg_logprob,omitempty"`
	Speaker  string    `json:"speaker,omitempty"`
}

type sttResult struct {
	Language string          `json:"language"`
	Segments []sttSeg        `json:"segments"`
	Words    []sttWord       `json:"words,omitempty"` // the API's, for the whole part
	Voices   *pcVoicesResult `json:"voices,omitempty"`
}

func (c SubTrSettings) sttModelPC() string {
	return cmpOr(strings.TrimSpace(c.STTModel), "large-v3-turbo")
}
func (c SubTrSettings) sttModelAPI() string {
	return cmpOr(strings.TrimSpace(c.STTAPIModel), "whisper-1")
}
func (c SubTrSettings) sttLine() int {
	if c.STTMaxLine < 20 || c.STTMaxLine > 80 {
		return 42
	}
	return c.STTMaxLine
}

// langCode: "en", "english", "English" → "en" (Whisper's API says the language's name).
func langCode(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || len(s) == 2 {
		return s
	}
	for k, v := range langNames {
		if strings.EqualFold(v, s) {
			return k
		}
	}
	if strings.HasPrefix(s, "chinese") {
		return "zh"
	}
	for k, v := range subLangWords { // eng, jpn…
		if k == s && len(v) == 3 {
			for k2, v2 := range subLangWords {
				if v2 == v && len(k2) == 2 {
					return k2
				}
			}
		}
	}
	return s
}

// transcribeFile: "" when done, else why it was skipped.
func (s *Server) transcribeFile(ctx context.Context, key string, run *trRun) (string, error) {
	c := run.c
	lib, abs, _, err := s.libDir(key)
	if err != nil {
		return "", err
	}
	if lib.Type == LibMusic {
		return "songs aren't made subtitles for", nil
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !run.redo {
		for _, t := range s.subtr.store.list(key) {
			if t.Kind == "stt" {
				return "has subtitles from its sound already (tick “make them again”)", nil
			}
		}
	}
	info, err := s.media.Probe(ctx, abs, st)
	if err != nil {
		return "", err
	}
	if len(info.Audio) == 0 {
		return "no sound in it", nil
	}
	if run.bare && !run.redo {
		if len(info.Subs) > 0 {
			return "has subtitles of its own", nil
		}
		for _, x := range s.extraSubs(key, abs) {
			if x.Extra != "stt" {
				return "has subtitles beside it or translated", nil
			}
		}
	}
	if ctx.Value(ctxKeyPreview{}) != nil {
		return "", previewNote("Its sound goes to " + map[string]string{"pc": "your PC (Delos Bridge's transcribe program, " + c.sttModelPC() + ")", "api": "the speech-to-text API (" + c.sttModelAPI() + ")"}[run.engine] + " — nothing is translated.")
	}
	track, why := s.soundTrack(key, info.Audio, cmpOr(run.spoken, c.STTLang))
	if len(info.Audio) > 1 {
		s.subtr.logf("  sound: %s (%s)", soundName(info.Audio, track), why)
	}
	hint := s.sttHint(key, cmpOr(run.spoken, c.STTLang), run)
	if hint != "" {
		s.subtr.logf("  hints for the listener: %s", clip(hint, 160))
	}
	s.subtr.update(func(j *trJob) { j.Phase = "listening" })
	var res *sttResult
	switch run.engine {
	case "pc":
		res, err = s.sttPC(ctx, abs, track, hint, run)
	case "api":
		res, err = s.sttAPI(ctx, key, abs, st, track, info.Duration, hint, run)
	default:
		return "", errors.New("who listens: pc or api")
	}
	if err != nil {
		return "", err
	}
	lang := langCode(cmpOr(res.Language, run.spoken))
	cues := sttCues(dropEchoes(res, hint), c.sttLine())
	if len(cues) == 0 {
		return "no words heard in it", nil
	}
	model := map[string]string{"pc": c.sttModelPC(), "api": c.sttModelAPI()}[run.engine]
	t := trTrack{ID: fmt.Sprintf("%x%04x", time.Now().UnixNano(), rand.IntN(0x10000)), Lang: cmpOr(lang, "und"), Kind: "stt",
		From: "the sound", Engine: run.engine, Model: model, Lines: len(cues), At: time.Now().Unix()}
	if !c.STTNoSrt && lang != "" {
		t.Srt = writeSrtNext(abs, lang, writeSRT(cues), s.subtr.store.list(key))
	}
	old, err := s.subtr.store.put(key, t, writeVTT(cues))
	if err != nil {
		return "", err
	}
	if old != nil && old.Srt != "" && old.Srt != t.Srt {
		os.Remove(filepath.Join(filepath.Dir(abs), old.Srt))
	}
	// who is talking, heard in the same go: kept as this file's voices (voices.go reads them)
	if res.Voices != nil && len(res.Voices.Segments) > 0 {
		if b, err := json.Marshal(res.Voices); err == nil {
			p := s.voicesCache(key, abs, st)
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, b, 0o644)
		}
		s.subtr.logf("  who is talking: %d voices, kept for translating it", len(res.Voices.Speakers))
	}
	s.subtr.logf("%s — %d lines heard (%s)", filepath.Base(abs), len(cues), strings.ToUpper(t.Lang))
	return "", nil
}

// voicesCache: where a file's voices are kept (one place, whoever heard them).
func (s *Server) voicesCache(key, abs string, st os.FileInfo) string {
	sum := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%d", key, st.Size(), st.ModTime().Unix())))
	return filepath.Join(s.cfg.DataDir, "subtr", "voices", hex.EncodeToString(sum[:10])+".json")
}

// sttPC: Delos Bridge's transcribe program, on the sound it fetches.
func (s *Server) sttPC(ctx context.Context, abs string, track int, hint string, run *trRun) (*sttResult, error) {
	if on, _, _ := s.subtr.pc.state(); !on {
		return nil, errors.New("your PC isn't connected (Delos Bridge)")
	}
	if !s.subtr.pc.hasTranscribe() {
		return nil, errors.New("set the transcribe program on Delos Bridge's page on your PC first")
	}
	c := run.c
	args := []string{"--model", c.sttModelPC()}
	if l := cmpOr(run.spoken, c.STTLang); l != "" {
		args = append(args, "--language", l)
	}
	if c.STTNoVAD {
		args = append(args, "--no-vad")
	}
	if run.diarize {
		args = append(args, "--diarize")
	}
	plain := args
	if hint != "" {
		args = append(args[:len(args):len(args)], "--prompt="+hint)
	}
	s.subtr.logf("  your PC is listening to it (%s)…", c.sttModelPC())
	id := s.subtr.audio.add(abs, track)
	defer s.subtr.audio.remove(id)
	out, err := s.subtr.pc.do(ctx, &pcTask{Kind: "transcribe", Audio: id, Args: args, timeout: 4 * time.Hour})
	if err != nil && hint != "" && strings.Contains(err.Error(), "--prompt") { // an older delos-transcribe.py
		s.subtr.logf("  your PC's delos-transcribe.py takes no hints — listening without them (update it from Delos's guide)")
		out, err = s.subtr.pc.do(ctx, &pcTask{Kind: "transcribe", Audio: id, Args: plain, timeout: 4 * time.Hour})
	}
	if err != nil {
		return nil, err
	}
	var res sttResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		return nil, fmt.Errorf("the transcribe program gave nothing usable: %s", clip(out, 200))
	}
	return &res, nil
}

// sttAPI: the sound in parts of up to 10 minutes (about 2.4 MB each), one request each. Each part
// heard is kept until the whole file is done, so a job stopped half way (cancelled, an error, a
// restart) carries on from there; an API that says to wait (429: its limit) is waited for.
func (s *Server) sttAPI(ctx context.Context, key, abs string, st os.FileInfo, track int, dur float64, hint string, run *trRun) (*sttResult, error) {
	c := run.c
	if c.STTAPIURL == "" || c.STTAPIKey == "" {
		return nil, errors.New("set up the speech-to-text API first (Settings → Subtitles from audio)")
	}
	const part = 600.0
	n := int(math.Ceil(dur / part))
	if dur <= 0 {
		n = 1000 // unknown: until a part comes back empty
	}
	lang := cmpOr(run.spoken, c.STTLang)
	parts := s.sttPartsDir(key, st, track, c.STTAPIURL, c.sttModelAPI(), lang)
	all := &sttResult{}
	kept := 0
	for i := 0; i < n; i++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		at := float64(i) * part
		s.subtr.update(func(j *trJob) { j.Phase = "listening"; j.Lines, j.LinesDone = n, i })
		pf := filepath.Join(parts, fmt.Sprintf("%04d.json", i))
		var r *sttResult
		if b, err := os.ReadFile(pf); err == nil {
			var x sttResult
			if json.Unmarshal(b, &x) == nil {
				r = &x
				kept++
			}
		}
		if r == nil {
			if kept > 0 {
				s.subtr.logf("  %d parts heard before — carrying on from part %d", kept, i+1)
				kept = 0
			}
			snd, err := s.sttAudioPart(ctx, abs, track, at, part)
			if err != nil {
				return nil, err
			}
			if len(snd) < 2000 {
				break
			}
			s.subtr.logf("  the API is listening: part %d of %d…", i+1, n)
			r, err = s.sttAsk(ctx, c, lang, partHint(hint, all, run.c.STTNoPrompt), snd)
			if err != nil {
				return nil, err
			}
			if b, err := json.Marshal(r); err == nil {
				os.MkdirAll(parts, 0o755)
				os.WriteFile(pf, b, 0o644)
			}
		}
		if all.Language == "" {
			all.Language = r.Language
		}
		for _, sg := range r.Segments {
			sg.Start += at
			sg.End += at
			for k := range sg.Words {
				sg.Words[k].Start += at
				sg.Words[k].End += at
			}
			// the API gives the words for the whole part: share them out to their stretch
			if len(sg.Words) == 0 {
				for _, w := range r.Words {
					if w.Start+at >= sg.Start-0.05 && w.Start+at < sg.End {
						sg.Words = append(sg.Words, sttWord{Start: w.Start + at, End: w.End + at, Word: w.Word})
					}
				}
			}
			all.Segments = append(all.Segments, sg)
		}
	}
	os.RemoveAll(parts) // all heard: the parts aren't needed any more
	return all, nil
}

// sttHint: words for the listener to expect — those typed in the box, and (sound in English
// only: names in another script or spelling would pull it the wrong way) the title, the
// characters TMDB lists, and the names in the 👥 characters sheet. Whisper reads about 200 tokens.
func (s *Server) sttHint(key, lang string, run *trRun) string {
	if run.c.STTNoPrompt {
		return ""
	}
	var parts []string
	seen := map[string]bool{}
	var names []string
	addName := func(n string) {
		n = strings.TrimSpace(n)
		if n == "" || len(n) > 40 || seen[strings.ToLower(n)] {
			return
		}
		seen[strings.ToLower(n)] = true
		names = append(names, n)
	}
	if lang == "en" {
		title, roles := s.index.sttNames(key)
		if title != "" {
			parts = append(parts, title+".")
		}
		for _, r := range roles {
			addName(r)
		}
		s.subtr.sheets.load(s.cfg.DataDir)
		if sh, ok := s.subtr.sheets.get(s.sheetKey(key)); ok {
			for _, l := range strings.Split(sh.Text, "\n") { // "Broly — man — …": the name before the first dash
				l = strings.TrimLeft(l, "-•* ")
				n, _, ok := strings.Cut(l, " — ")
				if !ok {
					n, _, ok = strings.Cut(l, " - ")
				}
				if n = strings.TrimSpace(n); ok && n != "" && utf8.RuneCountInString(n) <= 30 {
					addName(n)
				}
			}
		}
	}
	for _, w := range strings.FieldsFunc(run.hints, func(r rune) bool { return r == ',' || r == '\n' || r == ';' }) {
		addName(w)
	}
	if len(names) > 0 {
		parts = append(parts, strings.Join(names, ", ")+".")
	}
	h := strings.Join(parts, " ")
	if r := []rune(h); len(r) > 600 {
		h = string(r[:600])
		if i := strings.LastIndex(h, ","); i > 0 {
			h = h[:i] + "."
		}
	}
	return h
}

// partHint: for a part after the first, the end of what was heard before it too, so it carries on
// in the same way (names spelt the same, the sentence that was cut).
func partHint(hint string, before *sttResult, off bool) string {
	if off || len(before.Segments) == 0 {
		return hint
	}
	var tail []string
	n := 0
	for i := len(before.Segments) - 1; i >= 0 && n < 300; i-- {
		t := strings.TrimSpace(before.Segments[i].Text)
		tail = append([]string{t}, tail...)
		n += len(t)
	}
	prev := strings.Join(tail, " ")
	if r := []rune(prev); len(r) > 300 {
		prev = string(r[len(r)-300:])
	}
	return strings.TrimSpace(hint + " " + prev)
}

// dropEchoes: Whisper sometimes says its hint back over silence or music — those stretches go.
func dropEchoes(r *sttResult, hint string) *sttResult {
	if hint == "" || r == nil {
		return r
	}
	low := strings.ToLower(hint)
	out := *r
	out.Segments = nil
	for _, sg := range r.Segments {
		t := strings.ToLower(strings.TrimSpace(sg.Text))
		if utf8.RuneCountInString(t) >= 12 && strings.Contains(low, strings.TrimRight(t, ".!?")) {
			continue
		}
		out.Segments = append(out.Segments, sg)
	}
	return &out
}

// sttPartsDir: where the parts heard of a file are kept until it's done (same file, sound track,
// API, model and language only); parts left from a week ago are cleared.
func (s *Server) sttPartsDir(key string, st os.FileInfo, track int, url, model, lang string) string {
	root := filepath.Join(s.cfg.DataDir, "subtr", "sttparts")
	if es, err := os.ReadDir(root); err == nil {
		for _, e := range es {
			if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > 7*24*time.Hour {
				os.RemoveAll(filepath.Join(root, e.Name()))
			}
		}
	}
	sum := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%d|%d|%s|%s|%s", key, st.Size(), st.ModTime().Unix(), track, url, model, lang)))
	return filepath.Join(root, hex.EncodeToString(sum[:10]))
}

// sttAsk: one part to the API; told to wait (429, its limit), it waits as long as it says and
// asks again; a server error or a dropped line is tried again a few times.
func (s *Server) sttAsk(ctx context.Context, c SubTrSettings, lang, prompt string, snd []byte) (*sttResult, error) {
	fails := 0
	for waits := 0; ; {
		r, err := sttRequest(ctx, c, lang, prompt, snd)
		if err == nil || ctx.Err() != nil {
			return r, err
		}
		var he *sttHTTPError
		isHTTP := errors.As(err, &he)
		switch {
		case isHTTP && he.code == 429:
			if waits++; waits > 30 {
				return nil, err
			}
			d := he.wait
			if d <= 0 {
				d = time.Minute
			}
			d = min(d+5*time.Second, 2*time.Hour)
			s.subtr.update(func(j *trJob) { j.Phase = "waiting" })
			s.subtr.logf("  the API asks to wait %s (its limit) — carrying on at %s", d.Round(time.Second), time.Now().Add(d).Format("15:04"))
			if sleepCtx(ctx, d) != nil {
				return nil, ctx.Err()
			}
			s.subtr.update(func(j *trJob) { j.Phase = "listening" })
		case !isHTTP || he.code >= 500: // a dropped line, or a problem at their end
			if fails++; fails > 3 {
				return nil, err
			}
			s.subtr.logf("  %v — trying again in 30 s", err)
			if sleepCtx(ctx, 30*time.Second) != nil {
				return nil, ctx.Err()
			}
		default:
			return nil, err
		}
	}
}

// sttHTTPError: the API answered with an error; for 429 (its limit), how long it said to wait.
type sttHTTPError struct {
	code int
	wait time.Duration
	msg  string
}

func (e *sttHTTPError) Error() string { return e.msg }

var reTryIn = regexp.MustCompile(`(?i)try again in ((?:\d+(?:\.\d+)?(?:h|ms|m|s))+)`)

// waitOf: how long a 429 says to wait — Retry-After (seconds) or "try again in 19m24s".
func waitOf(h http.Header, body string) time.Duration {
	if n, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After"))); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	if m := reTryIn.FindStringSubmatch(body); m != nil {
		if d, err := time.ParseDuration(m[1]); err == nil {
			return d
		}
	}
	return 0
}

// sttAudioPart: [at, at+length) of a sound track as small mono MP3.
func (s *Server) sttAudioPart(ctx context.Context, abs string, track int, at, length float64) ([]byte, error) {
	name, args := lowPriority(s.cfg.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-ss", fmt.Sprintf("%.3f", at), "-i", abs,
		"-t", fmt.Sprintf("%.3f", length), "-map", fmt.Sprintf("0:a:%d", track), "-vn", "-sn", "-dn", "-ac", "1", "-ar", "16000", "-c:a", "libmp3lame", "-b:a", "32k", "-f", "mp3", "-")
	var out, errb bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("couldn't take the sound out: %v %s", err, clip(strings.TrimSpace(errb.String()), 200))
	}
	return out.Bytes(), nil
}

var sttClient = &http.Client{Timeout: 10 * time.Minute}

// sttRequest: POST {url}/audio/transcriptions (OpenAI-compatible), with the times of the words.
func sttRequest(ctx context.Context, c SubTrSettings, lang, prompt string, snd []byte) (*sttResult, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "part.mp3")
	fw.Write(snd)
	mw.WriteField("model", c.sttModelAPI())
	mw.WriteField("response_format", "verbose_json")
	mw.WriteField("timestamp_granularities[]", "segment")
	mw.WriteField("timestamp_granularities[]", "word")
	mw.WriteField("temperature", "0")
	if lang != "" {
		mw.WriteField("language", lang)
	}
	if prompt != "" {
		mw.WriteField("prompt", prompt)
	}
	mw.Close()
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.STTAPIURL, "/")+"/audio/transcriptions", &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.STTAPIKey)
	resp, err := sttClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode != 200 {
		e := &sttHTTPError{code: resp.StatusCode, msg: fmt.Sprintf("the speech-to-text API answered %s: %s", resp.Status, clip(strings.TrimSpace(string(b)), 300))}
		if e.code == 429 {
			e.wait = waitOf(resp.Header, string(b))
		}
		return nil, e
	}
	var r sttResult
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("the speech-to-text API's answer: %v", err)
	}
	return &r, nil
}

// sttCues: subtitle lines from what was heard — no more than two lines of maxLine characters, 1 to
// 7 seconds each, split at the words' own times when there are some (else shared out by length);
// stretches Whisper made up over music (it repeats itself, or isn't sure there's speech) left out.
func sttCues(r *sttResult, maxLine int) []subCue {
	var out []subCue
	var last string
	repeat := 0
	for _, sg := range r.Segments {
		txt := strings.Join(strings.Fields(sg.Text), " ")
		if txt == "" || (sg.NoSpeech > 0.6 && sg.AvgLogP < -1) {
			continue
		}
		if txt == last {
			if repeat++; repeat >= 2 {
				continue // "Thank you. Thank you. Thank you." over the credits
			}
		} else {
			repeat = 0
		}
		last = txt
		words := sg.Words
		if len(words) == 0 { // no times for the words: share the stretch out by their length
			ws := strings.Fields(txt)
			total := 0
			for _, w := range ws {
				total += utf8.RuneCountInString(w) + 1
			}
			t := sg.Start
			for _, w := range ws {
				d := (sg.End - sg.Start) * float64(utf8.RuneCountInString(w)+1) / float64(max(1, total))
				words = append(words, sttWord{Start: t, End: t + d, Word: w})
				t += d
			}
		}
		spaced := !noSpaces(txt)
		var cur []sttWord
		flush := func() {
			if len(cur) == 0 {
				return
			}
			var sb strings.Builder
			for i, w := range cur {
				if i > 0 && spaced && !strings.HasPrefix(w.Word, " ") {
					sb.WriteByte(' ')
				}
				sb.WriteString(w.Word)
			}
			text := wrapLine(strings.Join(strings.Fields(sb.String()), map[bool]string{true: " ", false: ""}[spaced]), maxLine)
			a, b := cur[0].Start, cur[len(cur)-1].End
			if b-a < 1 {
				b = a + 1
			}
			if n := len(out); n > 0 && out[n-1].End > a {
				out[n-1].End = a
			}
			out = append(out, subCue{Start: a, End: b, Text: text})
			cur = nil
		}
		for _, w := range words {
			w.Word = strings.TrimSpace(w.Word)
			if w.Word == "" {
				continue
			}
			if len(cur) > 0 {
				n := 0
				for _, x := range cur {
					n += utf8.RuneCountInString(x.Word) + 1
				}
				long := n+utf8.RuneCountInString(w.Word) > maxLine*2 || w.End-cur[0].Start > 7
				gap := w.Start-cur[len(cur)-1].End > 1.2
				end := strings.ContainsAny(cur[len(cur)-1].Word[len(cur[len(cur)-1].Word)-1:], ".?!。？！") && n > maxLine/2
				if long || gap || end {
					flush()
				}
			}
			cur = append(cur, w)
		}
		flush()
	}
	return out
}

// noSpaces: Thai, Japanese, Chinese… are written without spaces between words.
func noSpaces(s string) bool {
	for _, r := range s {
		if (r >= 0x0E00 && r <= 0x0E7F) || (r >= 0x3040 && r <= 0x30FF) || (r >= 0x4E00 && r <= 0x9FFF) {
			return true
		}
	}
	return false
}

// wrapLine: one line, or two of about equal length, broken at a space.
func wrapLine(s string, maxLine int) string {
	if utf8.RuneCountInString(s) <= maxLine || !strings.Contains(s, " ") {
		return s
	}
	mid, best := utf8.RuneCountInString(s)/2, -1
	rs := []rune(s)
	for i, r := range rs {
		if r == ' ' && (best < 0 || iabs(i-mid) < iabs(best-mid)) {
			best = i
		}
	}
	return string(rs[:best]) + "\n" + string(rs[best+1:])
}

func iabs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// sttNames: the film's or series' title and the characters TMDB lists for it (for the listener).
func (ix *Indexer) sttNames(key string) (string, []string) {
	lib, rel, _ := strings.Cut(key, "/")
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	li := ix.libs[lib]
	if li == nil {
		return "", nil
	}
	it := li.Items[rel]
	if it == nil {
		return "", nil
	}
	var title string
	var cast []Person
	if sh := li.Shows[it.Show]; it.Show != "" && sh != nil {
		title, cast = sh.Title, sh.Cast
	} else if m := li.Movies[it.MovieID]; it.MovieID != 0 && m != nil {
		title, cast = m.Title, m.Cast
	} else {
		title = it.Title
	}
	var roles []string
	for _, p := range cast {
		if len(roles) == 20 {
			break
		}
		r := p.Role
		if i := strings.Index(r, "("); i >= 0 {
			r = r[:i] // "Son Goku (voice)"
		}
		for _, n := range strings.Split(r, "/") { // "Goku / Kakarot"
			if n = strings.TrimSpace(n); n != "" && !strings.EqualFold(n, "himself") && !strings.EqualFold(n, "herself") {
				roles = append(roles, n)
			}
		}
	}
	return title, roles
}
