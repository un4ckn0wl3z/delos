package main

// Song lyrics: a .lrc next to the file, lyrics in the file's tags, or LRCLIB (free, synced).
// Results (also "none found") are cached per file in <cache>/lyrics.

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// lyricStyles: the full-screen lyrics styles on the web (web/app.js, LF_STYLES).
var lyricStyles = map[string]bool{"punk": true, "glitch": true, "matrix": true, "karaoke": true, "neon": true, "typewriter": true, "minimal": true, "blood": true, "cult": true, "doom": true}

type Lyrics struct {
	Synced  string `json:"synced,omitempty"` // LRC: "[mm:ss.xx] line"
	Plain   string `json:"plain,omitempty"`
	Source  string `json:"source,omitempty"` // file | tags | lrclib | manual | picked
	Checked int64  `json:"checked"`
	// picked: chosen by hand from an LRCLIB search ("Artist – Track")
	Pick string `json:"pick,omitempty"`
	// a translation an admin had made (subtr.go), with how the song shows by default
	Tr *lyricsTr `json:"tr,omitempty"`
}

// lyricsTr: the song's lyrics translated — the same LRC times as the original, so line i of
// one is line i of the other. Mode: orig (only the original) | both | tr (only the translation).
type lyricsTr struct {
	Lang   string `json:"lang"`
	Mode   string `json:"mode"`
	Synced string `json:"synced,omitempty"`
	Plain  string `json:"plain,omitempty"`
}

var lyricsMu sync.Mutex // one LRCLIB lookup at a time (be polite)

// lrclibBase: where to look lyrics up online ("" = nowhere, admin turned it off).
func (s *Server) lrclibBase() string {
	switch src := s.settings.Get().LyricsSource; src {
	case "":
		if u := os.Getenv("STREAMMKV_LRCLIB_URL"); u != "" { // tests
			return strings.TrimRight(u, "/")
		}
		return "https://lrclib.net"
	case "off":
		return ""
	default:
		return src
	}
}

// GET /api/lyrics?path=<music file>[&refresh=1]
func (s *Server) handleLyrics(w http.ResponseWriter, r *http.Request) {
	if s.settings.Get().LyricsOff {
		httpErr(w, 404, "lyrics are turned off on this server")
		return
	}
	rel := r.URL.Query().Get("path")
	abs, fi, err := s.resolveFor(r, rel)
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	l := s.songLyrics(r.Context(), rel, abs, fi, r.URL.Query().Get("refresh") != "")
	l.Tr = s.lyricsTranslation(rel, l)
	writeJSON(w, 200, l)
}

// songLyrics: a song's lyrics — written in by hand, else (cached) a .lrc beside it, its tags or LRCLIB.
func (s *Server) songLyrics(ctx context.Context, rel, abs string, fi os.FileInfo, refresh bool) Lyrics {
	// written in by hand: before anything else
	if l, ok := s.manualLyrics(rel); ok {
		return l
	}
	// the lookup source is part of the key: switching it looks again
	sum := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%d|%s", rel, fi.Size(), fi.ModTime().Unix(), s.lrclibBase())))
	cache := filepath.Join(s.cfg.CacheDir, "lyrics", hex.EncodeToString(sum[:10])+".json")
	if !refresh {
		if b, err := os.ReadFile(cache); err == nil {
			var l Lyrics
			// "not found" is retried after a week (LRCLIB grows)
			if json.Unmarshal(b, &l) == nil && (l.Synced != "" || l.Plain != "" || time.Now().Unix()-l.Checked < 7*86400) {
				l.Tr = nil
				return l
			}
		}
	}
	l := s.findLyrics(ctx, rel, abs)
	l.Checked = time.Now().Unix()
	if b, err := json.Marshal(l); err == nil {
		os.MkdirAll(filepath.Dir(cache), 0o755)
		os.WriteFile(cache, b, 0o644)
	}
	return l
}

func (s *Server) findLyrics(ctx context.Context, rel, abs string) Lyrics {
	// 1) song.lrc / song.txt next to the file
	base := strings.TrimSuffix(abs, filepath.Ext(abs))
	if b, err := os.ReadFile(base + ".lrc"); err == nil && len(b) > 0 {
		t := strings.TrimPrefix(string(b), "\ufeff")
		if lrcHasTimes(t) {
			return Lyrics{Synced: t, Plain: lrcPlain(t), Source: "file"}
		}
		return Lyrics{Plain: t, Source: "file"}
	}
	// 2) tags (LYRICS, UNSYNCEDLYRICS, lyrics-eng, …)
	if t := s.tagLyrics(ctx, abs); t != "" {
		if lrcHasTimes(t) {
			return Lyrics{Synced: t, Plain: lrcPlain(t), Source: "tags"}
		}
		return Lyrics{Plain: t, Source: "tags"}
	}
	// 3) LRCLIB by artist / title / album / duration
	it, ok := s.itemByPath(rel)
	if !ok || it.Title == "" {
		return Lyrics{}
	}
	artist := it.Artist
	if artist == "" {
		artist = it.AlbumArtist
	}
	online := s.lrclibBase()
	if online == "" {
		return Lyrics{}
	}
	if l, ok := lrclibGet(ctx, online, artist, it.Title, it.Album, it.Duration); ok {
		return l
	}
	return Lyrics{}
}

func (s *Server) itemByPath(rel string) (Item, bool) {
	lib := strings.SplitN(rel, "/", 2)[0]
	for _, it := range s.index.Items(lib) {
		if it.Path == rel {
			return it, true
		}
	}
	return Item{}, false
}

func (s *Server) tagLyrics(ctx context.Context, abs string) string {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, s.cfg.FFprobe, "-v", "error", "-show_entries", "format_tags:stream_tags", "-of", "json", abs).Output()
	if err != nil {
		return ""
	}
	var p struct {
		Format  struct{ Tags map[string]string }   `json:"format"`
		Streams []struct{ Tags map[string]string } `json:"streams"`
	}
	if json.Unmarshal(out, &p) != nil {
		return ""
	}
	all := []map[string]string{p.Format.Tags}
	for _, st := range p.Streams {
		all = append(all, st.Tags)
	}
	for _, tags := range all {
		for k, v := range tags {
			if strings.Contains(strings.ToLower(k), "lyric") && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}

func lrclibGet(ctx context.Context, base, artist, title, album string, dur float64) (Lyrics, bool) {
	lyricsMu.Lock()
	defer lyricsMu.Unlock()
	q := url.Values{"artist_name": {artist}, "track_name": {title}}
	if album != "" {
		q.Set("album_name", album)
	}
	if dur > 0 {
		q.Set("duration", strconv.Itoa(int(dur+0.5)))
	}
	try := func(u string) (Lyrics, bool) {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
		req.Header.Set("User-Agent", "Delos/"+version+" (https://github.com/un4ckn0wl3z/delos)")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return Lyrics{}, false
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return Lyrics{}, false
		}
		var one struct {
			Synced       string `json:"syncedLyrics"`
			Plain        string `json:"plainLyrics"`
			Instrumental bool   `json:"instrumental"`
		}
		var many []struct {
			Synced   string  `json:"syncedLyrics"`
			Plain    string  `json:"plainLyrics"`
			Duration float64 `json:"duration"`
		}
		dec := json.NewDecoder(resp.Body)
		if strings.Contains(u, "/api/search") {
			if dec.Decode(&many) != nil || len(many) == 0 {
				return Lyrics{}, false
			}
			// closest running time, synced first
			best := -1
			for i, m := range many {
				if m.Synced == "" && m.Plain == "" {
					continue
				}
				if dur > 0 && m.Duration > 0 && (m.Duration-dur > 8 || dur-m.Duration > 8) {
					continue
				}
				if best < 0 || (m.Synced != "" && many[best].Synced == "") {
					best = i
				}
			}
			if best < 0 {
				return Lyrics{}, false
			}
			return Lyrics{Synced: many[best].Synced, Plain: many[best].Plain, Source: "lrclib"}, true
		}
		if dec.Decode(&one) != nil || (one.Synced == "" && one.Plain == "") {
			return Lyrics{}, false
		}
		return Lyrics{Synced: one.Synced, Plain: one.Plain, Source: "lrclib"}, true
	}
	if l, ok := try(base + "/api/get?" + q.Encode()); ok {
		return l, true
	}
	// tags often differ a little (feat., remaster…): a search is more forgiving
	return try(base + "/api/search?" + url.Values{"track_name": {title}, "artist_name": {artist}}.Encode())
}

func lrcHasTimes(t string) bool {
	for _, ln := range strings.SplitN(t, "\n", 30) {
		ln = strings.TrimSpace(ln)
		if len(ln) > 6 && ln[0] == '[' && ln[1] >= '0' && ln[1] <= '9' && strings.Contains(ln[:min(len(ln), 12)], ":") {
			return true
		}
	}
	return false
}

// lrcPlain strips the [mm:ss] times and [ar:…] headers.
func lrcPlain(t string) string {
	var out []string
	for _, ln := range strings.Split(strings.ReplaceAll(t, "\r", ""), "\n") {
		for strings.HasPrefix(ln, "[") {
			i := strings.Index(ln, "]")
			if i < 0 {
				break
			}
			ln = ln[i+1:]
		}
		out = append(out, strings.TrimSpace(ln))
	}
	return strings.Trim(strings.Join(out, "\n"), "\n")
}

// ---- lyrics written in by hand (admins / editors): <data>/lyrics/<sha1(path)>.json. They come
// before the .lrc, the tags and LRCLIB, for everyone, and stay until removed (not in the media
// folders: nothing on the seedbox changes).

func (s *Server) manualLyricsFile(rel string) string {
	sum := sha1.Sum([]byte(rel))
	return filepath.Join(s.cfg.DataDir, "lyrics", hex.EncodeToString(sum[:12])+".json")
}

func (s *Server) manualLyrics(rel string) (Lyrics, bool) {
	b, err := os.ReadFile(s.manualLyricsFile(rel))
	if err != nil {
		return Lyrics{}, false
	}
	var l Lyrics
	if json.Unmarshal(b, &l) != nil || (l.Synced == "" && l.Plain == "") {
		return Lyrics{}, false
	}
	l.Source, l.Checked = "manual", time.Now().Unix()
	if l.Pick != "" {
		l.Source = "picked"
	}
	return l, true
}

// POST /api/lyrics/edit {"path", "text"} — LRC ("[01:02.30] line") or plain text; "" removes them
// (back to the .lrc / tags / LRCLIB).
func (s *Server) handleLyricsEdit(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Path string `json:"path"`
		Text string `json:"text"`
		Pick string `json:"pick"` // from the Find lyrics search: "Artist – Track"
	}
	if !decodeJSONMax(w, r, &b, 256<<10) {
		return
	}
	lib, _, _ := strings.Cut(b.Path, "/")
	l, ok := s.libs.Get(lib)
	if !ok || !s.canEditLib(r, l) {
		httpErr(w, 403, "only admins and editors can change lyrics")
		return
	}
	if _, _, err := s.resolveFor(r, b.Path); err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	f := s.manualLyricsFile(b.Path)
	t := strings.TrimSpace(strings.ReplaceAll(strings.TrimPrefix(b.Text, "\ufeff"), "\r\n", "\n"))
	if t == "" {
		os.Remove(f)
		log.Printf("lyrics: %s removed the hand-written lyrics of %s", userOf(r), b.Path)
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	out := Lyrics{Plain: t}
	if lrcHasTimes(t) {
		out = Lyrics{Synced: t, Plain: lrcPlain(t)}
	}
	out.Pick = strings.TrimSpace(b.Pick)
	if len(out.Pick) > 300 {
		out.Pick = out.Pick[:300]
	}
	os.MkdirAll(filepath.Dir(f), 0o700)
	data, _ := json.Marshal(struct {
		Lyrics
		Path string `json:"path"`
		By   string `json:"by"`
	}{out, b.Path, userOf(r)})
	if err := os.WriteFile(f+".tmp", data, 0o600); err != nil || os.Rename(f+".tmp", f) != nil {
		httpErr(w, 500, "couldn't save the lyrics")
		return
	}
	if out.Pick != "" {
		log.Printf("lyrics: %s picked %q for %s", userOf(r), out.Pick, b.Path)
	} else {
		log.Printf("lyrics: %s wrote the lyrics of %s", userOf(r), b.Path)
	}
	out.Source, out.Checked = "manual", time.Now().Unix()
	if out.Pick != "" {
		out.Source = "picked"
	}
	writeJSON(w, 200, out)
}

// GET /api/lyrics/search?path=<song>&title=&artist= — admins / editors look LRCLIB up by hand,
// for songs whose tags don't match (a Thai title, "Track 01", a typo…). One LRCLIB request per
// click; the lyrics come back whole, so picking one is just POST /api/lyrics/edit with "pick".
func (s *Server) handleLyricsSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rel := q.Get("path")
	lib, _, _ := strings.Cut(rel, "/")
	l, ok := s.libs.Get(lib)
	if !ok || !s.canEditLib(r, l) {
		httpErr(w, 403, "only admins and editors can look lyrics up")
		return
	}
	if s.settings.Get().LyricsOff {
		httpErr(w, 404, "lyrics are turned off on this server")
		return
	}
	base := s.lrclibBase()
	if base == "" {
		httpErr(w, 404, "looking lyrics up online is turned off (Settings → Lyrics)")
		return
	}
	title, artist := strings.TrimSpace(q.Get("title")), strings.TrimSpace(q.Get("artist"))
	if title == "" && artist == "" {
		httpErr(w, 400, "type a title or an artist")
		return
	}
	res, err := lrclibSearch(r.Context(), base, title, artist)
	if err != nil {
		httpErr(w, 502, "LRCLIB: "+err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"results": res})
}

type lyricsHit struct {
	ID           int64   `json:"id"`
	Track        string  `json:"track"`
	Artist       string  `json:"artist"`
	Album        string  `json:"album"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	Synced       string  `json:"synced,omitempty"`
	Plain        string  `json:"plain,omitempty"`
}

func lrclibSearch(ctx context.Context, base, title, artist string) ([]lyricsHit, error) {
	lyricsMu.Lock()
	defer lyricsMu.Unlock()
	v := url.Values{}
	if title != "" {
		v.Set("track_name", title)
		if artist != "" {
			v.Set("artist_name", artist)
		}
	} else {
		v.Set("q", artist) // artist alone: free text
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", base+"/api/search?"+v.Encode(), nil)
	req.Header.Set("User-Agent", "Delos/"+version+" (https://github.com/un4ckn0wl3z/delos)")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var raw []struct {
		ID           int64   `json:"id"`
		Track        string  `json:"trackName"`
		Artist       string  `json:"artistName"`
		Album        string  `json:"albumName"`
		Duration     float64 `json:"duration"`
		Instrumental bool    `json:"instrumental"`
		Synced       string  `json:"syncedLyrics"`
		Plain        string  `json:"plainLyrics"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&raw); err != nil {
		return nil, err
	}
	out := []lyricsHit{}
	for _, x := range raw {
		if x.Synced == "" && x.Plain == "" && !x.Instrumental {
			continue
		}
		out = append(out, lyricsHit(x))
		if len(out) == 25 {
			break
		}
	}
	return out, nil
}
