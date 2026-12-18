package main

// Subtitles that aren't inside the video file: .srt / .vtt files lying next to it (as torrents
// often bring them: "Film.en.srt", "Subs/English.srt") and the ones Delos translated (subtr.go).
// Players see them as more subtitle tracks after the file's own: /api/probe lists them with
// "extra": "file" | "translated", /api/subtitle serves them as WebVTT. Nothing is converted
// ahead of time — a small text file is read when someone picks it.

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

var sidecarExts = map[string]bool{".srt": true, ".vtt": true}

// extraSub: a subtitle track from outside the file.
type extraSub struct {
	SubInfo
	file string // a file next to the video (sidecar)
	vtt  string // a translated track, kept in <data>/subtr
}

// sidecarFiles: subtitle files that belong to the video at abs — "<name>.srt", "<name>.<anything>.srt",
// and in a Subs / Subtitles folder beside it: "<name>/*.srt" (a series), or every file there when
// the video is alone in its folder (a film).
func sidecarFiles(abs string) []string {
	dir, name := filepath.Split(abs)
	base := strings.TrimSuffix(name, filepath.Ext(name))
	lb := strings.ToLower(base)
	var out []string
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	videos := 0
	var subDirs []string
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() {
			if l := strings.ToLower(n); l == "subs" || l == "subtitles" || l == "sub" {
				subDirs = append(subDirs, filepath.Join(dir, n))
			}
			continue
		}
		ext := strings.ToLower(filepath.Ext(n))
		if videoLike[ext] {
			videos++
		}
		if !sidecarExts[ext] {
			continue
		}
		stem := strings.ToLower(strings.TrimSuffix(n, filepath.Ext(n)))
		if stem == lb || strings.HasPrefix(stem, lb+".") || strings.HasPrefix(stem, lb+"_") || strings.HasPrefix(stem, lb+" ") {
			out = append(out, filepath.Join(dir, n))
		}
	}
	for _, sd := range subDirs {
		// Subs/<episode name>/*.srt
		if ents, err := os.ReadDir(filepath.Join(sd, base)); err == nil {
			for _, e := range ents {
				if !e.IsDir() && sidecarExts[strings.ToLower(filepath.Ext(e.Name()))] {
					out = append(out, filepath.Join(sd, base, e.Name()))
				}
			}
		}
		if videos != 1 {
			continue
		}
		if ents, err := os.ReadDir(sd); err == nil {
			for _, e := range ents {
				if !e.IsDir() && sidecarExts[strings.ToLower(filepath.Ext(e.Name()))] {
					out = append(out, filepath.Join(sd, e.Name()))
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// the video extensions sidecarFiles counts (a film alone in its folder owns Subs/)
var videoLike = map[string]bool{".mkv": true, ".mp4": true, ".m4v": true, ".avi": true, ".mov": true, ".webm": true, ".ts": true, ".m2ts": true, ".wmv": true, ".mpg": true, ".mpeg": true, ".flv": true, ".ogv": true}

// language names and codes found in subtitle file names → ISO 639-2 (as ffprobe reports tracks)
var subLangWords = map[string]string{
	"en": "eng", "eng": "eng", "english": "eng", "th": "tha", "tha": "tha", "thai": "tha",
	"ja": "jpn", "jp": "jpn", "jpn": "jpn", "japanese": "jpn", "ko": "kor", "kor": "kor", "korean": "kor",
	"zh": "chi", "chi": "chi", "zho": "chi", "chs": "chi", "cht": "chi", "chinese": "chi", "fr": "fre", "fre": "fre", "fra": "fre", "french": "fre",
	"de": "ger", "ger": "ger", "deu": "ger", "german": "ger", "es": "spa", "spa": "spa", "spanish": "spa",
	"it": "ita", "ita": "ita", "italian": "ita", "pt": "por", "por": "por", "portuguese": "por", "ru": "rus", "rus": "rus", "russian": "rus",
	"vi": "vie", "vie": "vie", "vietnamese": "vie", "id": "ind", "ind": "ind", "indonesian": "ind", "ms": "may", "may": "may", "malay": "may",
	"ar": "ara", "ara": "ara", "arabic": "ara", "hi": "hin", "hin": "hin", "hindi": "hin", "nl": "dut", "dut": "dut", "dutch": "dut",
	"pl": "pol", "pol": "pol", "polish": "pol", "tr": "tur", "tur": "tur", "turkish": "tur", "sv": "swe", "swe": "swe", "swedish": "swe",
}

var wordRe = regexp.MustCompile(`[A-Za-z]+`)

// sidecarLang: the language a subtitle file's name gives ("Film.en.srt", "2_English.srt"), and
// what else it says (SDH, forced…).
func sidecarLang(file, videoBase string) (lang, title string) {
	stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	rest := stem
	if r, ok := strings.CutPrefix(strings.ToLower(stem), strings.ToLower(videoBase)); ok {
		rest = stem[len(stem)-len(r):]
	}
	rest = strings.Trim(rest, " ._-")
	for _, w := range wordRe.FindAllString(rest, -1) {
		if l, ok := subLangWords[strings.ToLower(w)]; ok && lang == "" {
			lang = l
		}
	}
	if rest == "" {
		rest = "file"
	}
	return lang, rest
}

// extraSubs: the subtitle tracks of the video at abs (key "<lib>/<rel>") that aren't in the file.
func (s *Server) extraSubs(key, abs string) []extraSub {
	var out []extraSub
	set := s.settings.Get().SubTr
	written := map[string]bool{}
	tracks := s.subtr.store.list(key)
	for _, t := range tracks {
		if t.Srt != "" {
			written[strings.ToLower(t.Srt)] = true
		}
	}
	if !set.NoSidecars {
		base := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
		for _, f := range sidecarFiles(abs) {
			if filepath.Dir(f) == filepath.Dir(abs) && written[strings.ToLower(filepath.Base(f))] {
				continue // ours, shown as the translated track
			}
			lang, title := sidecarLang(f, base)
			codec := "subrip"
			if strings.EqualFold(filepath.Ext(f), ".vtt") {
				codec = "webvtt"
			}
			low := strings.ToLower(title)
			out = append(out, extraSub{SubInfo: SubInfo{Codec: codec, Language: lang, Title: title, Text: true, Extra: "file",
				Forced: strings.Contains(low, "forced")}, file: f})
		}
	}
	// a language's main translation first (players pick the first one in a language they want),
	// the others after it in the order they were made
	main := map[int]bool{}
	for _, t := range tracks {
		if t.Kind == "" {
			main[mainOf(tracks, t.Lang)] = true
		}
	}
	order := make([]trTrack, 0, len(tracks))
	for i, t := range tracks {
		if main[i] {
			order = append(order, t)
		}
	}
	for i, t := range tracks {
		if !main[i] {
			order = append(order, t)
		}
	}
	for _, t := range order {
		if t.Kind == "lyrics" {
			continue
		}
		kind, title := "translated", "Translated · "+t.translator()+trVersion(tracks, t)
		if t.Kind == "ocr" {
			kind, title = "ocr", "Read from pictures"
			if t.Model != "" {
				title += " · " + t.Model
			}
		}
		if t.Kind == "stt" {
			kind, title = "stt", "From audio · "+t.translator()
		}
		out = append(out, extraSub{SubInfo: SubInfo{Codec: "webvtt", Language: iso3(t.Lang), Title: title,
			Text: true, Extra: kind, Ref: t.ID}, vtt: s.subtr.store.file(t.ID)})
	}
	return out
}

// probeAll: the file's own tracks, then the ones from outside it (numbered after them).
func (s *Server) probeAll(ctx context.Context, key, abs string, st os.FileInfo) (*ProbeInfo, []extraSub, error) {
	info, err := s.media.Probe(ctx, abs, st)
	if err != nil {
		return nil, nil, err
	}
	ex := s.extraSubs(key, abs)
	if len(ex) == 0 {
		return info, nil, nil
	}
	cp := *info
	cp.Subs = append(append([]SubInfo{}, info.Subs...), make([]SubInfo, 0, len(ex))...)
	for i := range ex {
		ex[i].Index = len(info.Subs) + i
		cp.Subs = append(cp.Subs, ex[i].SubInfo)
	}
	return &cp, ex, nil
}

// extraVTT: an outside track as WebVTT.
func extraVTT(x extraSub) ([]byte, error) {
	if x.vtt != "" {
		return os.ReadFile(x.vtt)
	}
	b, err := os.ReadFile(x.file)
	if err != nil {
		return nil, err
	}
	if len(b) > 8<<20 {
		return nil, errors.New("subtitle file too big")
	}
	cues := parseSubs(decodeSubText(b))
	if len(cues) == 0 {
		return nil, errors.New("no subtitles in " + filepath.Base(x.file))
	}
	return writeVTT(cues), nil
}

// embeddedVTT: one of the file's own text tracks as WebVTT, extracted once and cached on disk.
func (s *Server) embeddedVTT(path string, st os.FileInfo, idx int) (string, error) {
	key := cacheKey(path, strconv.FormatInt(st.ModTime().UnixNano(), 10), strconv.Itoa(idx))
	file := filepath.Join(s.cfg.CacheDir, key+".vtt")
	lock := s.media.keyLock(key)
	lock.Lock()
	defer lock.Unlock()
	if _, err := os.Stat(file); err == nil {
		return file, nil
	}
	// detached from the request so the cache still fills if the client gives up
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.cfg.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin",
		"-i", path, "-map", fmt.Sprintf("0:s:%d", idx), "-c:s", "webvtt", "-f", "webvtt", "pipe:1")
	var stderr bytes.Buffer
	cmd.Stderr = &limitedWriter{buf: &stderr, max: 4096}
	out, err := cmd.Output()
	if err != nil {
		return "", errors.New("subtitle extraction failed: " + strings.TrimSpace(stderr.String()))
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return "", err
	}
	return file, os.Rename(tmp, file)
}

// ---------------------------------------------------------------- text

// decodeSubText: subtitle file bytes as text — UTF-8 (with or without a BOM), UTF-16 with a
// BOM, else an old 8-bit code page: Thai (TIS-620 / Windows-874) when its letters show, or
// Windows-1252.
func decodeSubText(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return string(b[3:])
	case len(b) >= 2 && (b[0] == 0xFF && b[1] == 0xFE || b[0] == 0xFE && b[1] == 0xFF):
		order := binary.ByteOrder(binary.LittleEndian)
		if b[0] == 0xFE {
			order = binary.BigEndian
		}
		u := make([]uint16, 0, len(b)/2)
		for i := 2; i+1 < len(b); i += 2 {
			u = append(u, order.Uint16(b[i:]))
		}
		return string(utf16.Decode(u))
	case utf8.Valid(b):
		return string(b)
	}
	thai, high := 0, 0
	for _, c := range b {
		if c >= 0x80 {
			high++
			if c >= 0xA1 && c <= 0xFB {
				thai++
			}
		}
	}
	var sb strings.Builder
	for _, c := range b {
		switch {
		case c < 0x80:
			sb.WriteByte(c)
		case thai*10 >= high*7 && c >= 0xA1 && c <= 0xFB:
			sb.WriteRune(rune(c) + 0x0E01 - 0xA1)
		case c >= 0x80 && c <= 0x9F:
			sb.WriteRune(cp1252[c-0x80])
		default:
			sb.WriteRune(rune(c))
		}
	}
	return sb.String()
}

var cp1252 = [32]rune{'€', '\u0081', '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', '\u008d', 'Ž', '\u008f',
	'\u0090', '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', '\u009d', 'ž', 'Ÿ'}

type subCue struct {
	Start, End float64
	Text       string
}

var cueTimeRe = regexp.MustCompile(`^\s*((?:\d+:)?\d{1,2}:\d{2}[.,]\d{1,3})\s*-->\s*((?:\d+:)?\d{1,2}:\d{2}[.,]\d{1,3})`)

func parseSubTime(v string) float64 {
	v = strings.ReplaceAll(v, ",", ".")
	parts := strings.Split(v, ":")
	t := 0.0
	for _, p := range parts {
		f, _ := strconv.ParseFloat(p, 64)
		t = t*60 + f
	}
	return t
}

// parseSubs reads SubRip or WebVTT: the timing line, then the text up to a blank line.
func parseSubs(text string) []subCue {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	var out []subCue
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		m := cueTimeRe.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		c := subCue{Start: parseSubTime(m[1]), End: parseSubTime(m[2])}
		var body []string
		for i++; i < len(lines) && strings.TrimSpace(lines[i]) != ""; i++ {
			if cueTimeRe.MatchString(lines[i]) { // no blank line between cues
				i--
				break
			}
			body = append(body, strings.TrimRight(lines[i], " \t"))
		}
		c.Text = strings.Join(body, "\n")
		if c.End > c.Start && strings.TrimSpace(c.Text) != "" {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Start < out[b].Start })
	return out
}

func fmtSubTime(t float64, sep string) string {
	ms := int64(math.Round(t * 1000))
	return fmt.Sprintf("%02d:%02d:%02d%s%03d", ms/3600000, ms/60000%60, ms/1000%60, sep, ms%1000)
}

func writeVTT(cues []subCue) []byte {
	var b bytes.Buffer
	b.WriteString("WEBVTT\n\n")
	for _, c := range cues {
		fmt.Fprintf(&b, "%s --> %s\n%s\n\n", fmtSubTime(c.Start, "."), fmtSubTime(c.End, "."), c.Text)
	}
	return b.Bytes()
}

func writeSRT(cues []subCue) []byte {
	var b bytes.Buffer
	for i, c := range cues {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, fmtSubTime(c.Start, ","), fmtSubTime(c.End, ","), c.Text)
	}
	return b.Bytes()
}

var (
	subTagRe = regexp.MustCompile(`</?[a-zA-Z][^>]*>|\{\\[^}]*\}`)
	subWsRe  = regexp.MustCompile(`[ \t]+`)
)

// cleanCue: a cue's words without styling (<i>, {\an8}…), for translating.
func cleanCue(s string) string {
	s = subTagRe.ReplaceAllString(s, "")
	s = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&nbsp;", " ").Replace(s)
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(subWsRe.ReplaceAllString(l, " ")); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// iso3: a language as ffprobe names tracks (th → tha); unknown codes stay as they are.
func iso3(code string) string {
	if l, ok := subLangWords[strings.ToLower(code)]; ok {
		return l
	}
	return code
}

// sidecarsBeside: a video's subtitle files in its own folder (the ones that go with it when it
// moves, is renamed or deleted — a Subs folder stays).
func sidecarsBeside(abs string) []string {
	var out []string
	for _, f := range sidecarFiles(abs) {
		if filepath.Dir(f) == filepath.Dir(abs) {
			out = append(out, f)
		}
	}
	return out
}

// moveSidecars: the video moved from abs to dest — its subtitle files follow, renamed to match
// ("Old.en.srt" → "New.en.srt"). Best effort: one that can't move stays.
func moveSidecars(files []string, abs, dest string) {
	oldBase := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
	newBase := strings.TrimSuffix(filepath.Base(dest), filepath.Ext(dest))
	for _, f := range files {
		name := filepath.Base(f)
		if len(name) >= len(oldBase) && strings.EqualFold(name[:len(oldBase)], oldBase) {
			name = newBase + name[len(oldBase):]
		}
		to := filepath.Join(filepath.Dir(dest), name)
		if fileExists(to) {
			continue
		}
		if err := os.Rename(f, to); err != nil {
			if b, err := os.ReadFile(f); err == nil && os.WriteFile(to, b, 0o644) == nil {
				os.Remove(f)
			}
		}
	}
}
