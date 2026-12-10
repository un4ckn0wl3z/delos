package main

// Splash screen: on opening Delos (the web app and/or the apps), a film or series from the
// library fills the screen for a moment — its backdrop, title, year and tagline — or one of
// Delos's own little intros (a ship's computer booting, a jump to hyperspace, an action-movie
// title, a horror glitch), then the app carries on. /admin picks where, how long, how often, and from what: every film and series,
// or only the titles chosen (your Alien, Star Wars, Rambo…). The server only picks one (from
// what that user may see) and sends it with /api/me; pictures are the server's own copies.

import (
	"encoding/json"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type splashPick struct {
	Kind     string   `json:"kind"` // movie / show
	Lib      string   `json:"lib"`
	Key      string   `json:"key"` // movie: TMDB id; show: the show's key
	Title    string   `json:"title"`
	Year     int      `json:"year,omitempty"`
	Genres   []string `json:"genres,omitempty"`
	Tagline  string   `json:"tagline,omitempty"`
	Director string   `json:"director,omitempty"`
	Backdrop string   `json:"backdrop"`
	Poster   string   `json:"poster,omitempty"`
	tmdb     int      // to look up a missing tagline
}

// splashID: how the admin's list names a title — "m:<lib>:<tmdb id>" or "s:<lib>:<show key>".
func (p splashPick) id() string {
	return p.Kind[:1] + ":" + p.Lib + ":" + p.Key
}

// splashPool: the films and series of one library that have a backdrop.
func (ix *Indexer) splashPool(lib string) []splashPick {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	li := ix.libs[lib]
	if li == nil {
		return nil
	}
	movies, shows := map[int]bool{}, map[string]bool{}
	for _, it := range li.Items {
		if it.Show != "" {
			shows[it.Show] = true
		} else if it.MovieID > 0 {
			movies[it.MovieID] = true
		}
	}
	var out []splashPick
	for id := range movies {
		if m := li.Movies[id]; m != nil && m.Backdrop != "" {
			out = append(out, splashPick{Kind: "movie", Lib: lib, Key: strconv.Itoa(id), Title: m.Title, Year: m.Year, Genres: m.Genres, Tagline: m.Tagline, Director: m.Director, Backdrop: m.Backdrop, Poster: m.Poster, tmdb: id})
		}
	}
	for k := range shows {
		if sh := li.Shows[k]; sh != nil && sh.Backdrop != "" {
			out = append(out, splashPick{Kind: "show", Lib: lib, Key: k, Title: sh.Title, Year: sh.Year, Genres: sh.Genres, Tagline: sh.Tagline, Backdrop: sh.Backdrop, Poster: sh.Poster, tmdb: sh.TMDBID})
		}
	}
	return out
}

// splashPools: every film and series this user may see, in the films / series libraries.
func (s *Server) splashPools(user string, admin bool) []splashPick {
	var out []splashPick
	for _, l := range s.libs.List() {
		if (l.Type == LibMovies || l.Type == LibTV) && s.userCanAccess(user, admin, l.ID) {
			out = append(out, s.index.splashPool(l.ID)...)
		}
	}
	return out
}

// The intros the clients draw (web/app.js and app/lib/screens/splash.dart know them too).
var splashIntroIDs = []string{"terminal", "hyperspace", "action", "horror"}

func cleanIntros(in []string) []string {
	var out []string
	for _, id := range splashIntroIDs {
		for _, x := range in {
			if x == id {
				out = append(out, id)
				break
			}
		}
	}
	return out
}

// splashFor /api/me: the settings the clients need, and today's pick for this user.
func (s *Server) splashFor(r *http.Request) map[string]any {
	st := s.settings.Get()
	if !st.SplashOn {
		return nil
	}
	var pool []splashPick
	if !st.SplashNoFilms {
		pool = s.splashPools(userOf(r), isAdmin(r))
	}
	if !st.SplashNoFilms && st.SplashFrom == "list" {
		want := map[string]bool{}
		for _, k := range st.SplashList {
			want[k] = true
		}
		var mine []splashPick
		for _, p := range pool {
			if want[p.id()] {
				mine = append(mine, p)
			}
		}
		pool = mine
	}
	intros := cleanIntros(st.SplashIntros)
	if len(pool) == 0 && len(intros) == 0 {
		return nil
	}
	out := map[string]any{"web": st.SplashWhere != "apps", "apps": st.SplashWhere != "web", "secs": splashSecs(st.SplashSecs), "every": splashEvery(st.SplashEvery), "user": userOf(r)}
	// films and intros take turns about evenly; with a film, the clients fall back to an intro
	// when its picture is slow to come (so there's always something)
	if len(intros) > 0 {
		out["intro"] = intros[rand.Intn(len(intros))]
	}
	if len(pool) > 0 && (len(intros) == 0 || rand.Intn(2) == 0) {
		pick := pool[rand.Intn(len(pool))]
		if pick.Tagline == "" {
			pick.Tagline = s.taglines.get(pick, s)
		}
		out["pick"] = pick
	}
	return out
}

// splashWhere: both / web / apps (the splash screen and the decorations).
func splashWhere(w string) string {
	if w == "web" || w == "apps" {
		return w
	}
	return "both"
}

func splashSecs(n int) int {
	if n < 1 || n > 10 {
		return 3
	}
	return n
}

func splashEvery(e string) string {
	if e == "day" || e == "session" {
		return e
	}
	return "open"
}

// splashAdmin for /admin: the settings, with the chosen titles' names.
func (s *Server) splashAdmin() map[string]any {
	st := s.settings.Get()
	names := map[string]splashPick{}
	if len(st.SplashList) > 0 {
		for _, p := range s.splashPools("", true) {
			names[p.id()] = p
		}
	}
	list := []map[string]any{}
	for _, k := range st.SplashList {
		p, ok := names[k]
		list = append(list, map[string]any{"id": k, "title": p.Title, "year": p.Year, "lib": p.Lib, "kind": p.Kind, "missing": !ok})
	}
	where := splashWhere(st.SplashWhere)
	from := "all"
	if st.SplashFrom == "list" {
		from = "list"
	}
	return map[string]any{"on": st.SplashOn, "where": where, "from": from, "secs": splashSecs(st.SplashSecs), "every": splashEvery(st.SplashEvery), "list": list,
		"films": !st.SplashNoFilms, "intros": cleanIntros(st.SplashIntros), "introIds": splashIntroIDs}
}

// GET /api/admin/splash/search?q= — films and series with a backdrop, to add to the list.
func (s *Server) handleSplashSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	var out []map[string]any
	pool := s.splashPools("", true)
	sort.Slice(pool, func(i, j int) bool { return strings.ToLower(pool[i].Title) < strings.ToLower(pool[j].Title) })
	for _, p := range pool {
		if q != "" && !strings.Contains(strings.ToLower(p.Title), q) {
			continue
		}
		out = append(out, map[string]any{"id": p.id(), "title": p.Title, "year": p.Year, "lib": p.Lib, "kind": p.Kind, "backdrop": p.Backdrop})
		if len(out) >= 40 {
			break
		}
	}
	writeJSON(w, 200, map[string]any{"results": out, "total": len(pool)})
}

// Taglines for titles matched before Delos kept them: looked up once, when one is picked, and
// kept in <data>/splash-taglines.json (not in the library data, so no page reloads for it).
type taglineCache struct {
	mu    sync.Mutex
	file  string
	m     map[string]string // "movie:<tmdb id>" / "show:<tmdb id>" → tagline ("" = it has none)
	asked map[string]bool
}

func (t *taglineCache) get(p splashPick, s *Server) string {
	if p.tmdb <= 0 {
		return ""
	}
	k := p.Kind + ":" + strconv.Itoa(p.tmdb)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.m == nil {
		t.m, t.asked = map[string]string{}, map[string]bool{}
		t.file = filepath.Join(s.cfg.DataDir, "splash-taglines.json")
		if b, err := os.ReadFile(t.file); err == nil {
			json.Unmarshal(b, &t.m)
		}
	}
	if v, ok := t.m[k]; ok || t.asked[k] {
		return v
	}
	t.asked[k] = true
	go func() { // this time without; next time with it
		tm := s.index.tmdb()
		if tm == nil {
			return
		}
		var tag string
		if p.Kind == "movie" {
			m, err := tm.Movie(p.tmdb)
			if err != nil {
				return
			}
			tag = m.Tagline
		} else {
			sh, err := tm.TV(p.tmdb)
			if err != nil {
				return
			}
			tag = sh.Tagline
		}
		t.mu.Lock()
		t.m[k] = tag
		b, _ := json.Marshal(t.m)
		t.mu.Unlock()
		if os.WriteFile(t.file+".tmp", b, 0o600) == nil {
			os.Rename(t.file+".tmp", t.file)
		}
	}()
	return ""
}
