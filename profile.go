package main

// Profiles and watchlists.
//
// Everyone signed in can open anyone's profile (#/u/<name> on the web, the app's Profile
// screen): avatar, badges, all-time totals, what they're watching now, what they've watched
// (from the stats' "watched to the end" list) and their watchlist. Someone who hides their
// activity (Settings → Privacy) shows only their name and avatar. Titles in libraries the
// viewer can't open are left out.

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// WatchItem: a film or a series someone wants to watch.
type WatchItem struct {
	Lib   string `json:"lib"`
	Movie int    `json:"movie,omitempty"` // TMDB id (key of the library's movies)
	Show  string `json:"show,omitempty"`  // series key
	Added int64  `json:"added"`
}

func (w WatchItem) key() string {
	if w.Show != "" {
		return w.Lib + "/s/" + w.Show
	}
	return w.Lib + "/m/" + strconv.Itoa(w.Movie)
}

type Watchlists struct {
	mu   sync.Mutex
	file string
	m    map[string][]WatchItem // user → newest first
}

func NewWatchlists(dir string) *Watchlists {
	w := &Watchlists{file: filepath.Join(dir, "watchlists.json"), m: map[string][]WatchItem{}}
	if b, err := os.ReadFile(w.file); err == nil {
		if err := json.Unmarshal(b, &w.m); err != nil {
			log.Printf("watchlists: %v", err)
		}
	}
	return w
}

func (w *Watchlists) saveLocked() {
	b, err := json.Marshal(w.m)
	if err == nil && os.WriteFile(w.file+".tmp", b, 0o600) == nil {
		os.Rename(w.file+".tmp", w.file)
	}
}

func (w *Watchlists) List(user string) []WatchItem {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]WatchItem(nil), w.m[user]...)
}

// Set adds (on) or removes x from user's watchlist.
func (w *Watchlists) Set(user string, x WatchItem, on bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	l := w.m[user][:0:0]
	for _, y := range w.m[user] {
		if y.key() != x.key() {
			l = append(l, y)
		}
	}
	if on {
		x.Added = time.Now().Unix()
		l = append([]WatchItem{x}, l...)
		if len(l) > 500 {
			l = l[:500]
		}
	}
	if len(l) == 0 {
		delete(w.m, user)
	} else {
		w.m[user] = l
	}
	w.saveLocked()
}

// Delete: the user was deleted.
func (w *Watchlists) Delete(user string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, ok := w.m[user]; ok {
		delete(w.m, user)
		w.saveLocked()
	}
}

// ---------------------------------------------------------------- cards

// Card: one title on a profile.
type Card struct {
	Kind     string  `json:"kind"` // movie | show | album | song | artist
	Lib      string  `json:"lib"`
	Movie    int     `json:"movie,omitempty"`
	Show     string  `json:"show,omitempty"`
	Path     string  `json:"path,omitempty"` // the file (a film without TMDB match, or the episode being watched)
	Title    string  `json:"title"`
	Sub      string  `json:"sub,omitempty"` // year, or "S02E05 · Title", or "12 episodes"
	Poster   string  `json:"poster,omitempty"`
	At       int64   `json:"at"`
	Pos      float64 `json:"pos,omitempty"`
	Duration float64 `json:"duration,omitempty"`
	// music
	Cover string `json:"cover,omitempty"` // cover key (/api/cover/<key>)
	Album string `json:"album,omitempty"` // album key (album artist \x01 album), to open it
	Plays int    `json:"plays,omitempty"`
}

// cardMaker resolves paths and watchlist entries for one viewer (only libraries they can open).
type cardMaker struct {
	s      *Server
	viewer string
	admin  bool
	snaps  map[string]*LibSnapshot
	byPath map[string]map[string]*Item
	msnaps map[string]bool // music libraries looked at (true: the viewer can open it)
}

func (s *Server) cards(r *http.Request) *cardMaker {
	return &cardMaker{s: s, viewer: userOf(r), admin: isAdmin(r), snaps: map[string]*LibSnapshot{}, byPath: map[string]map[string]*Item{},
		msnaps: map[string]bool{}}
}

// song: a music file as a song card (kind "song"), or nil (gone, or a library the viewer can't open).
func (c *cardMaker) song(path string) (*Card, *Item) {
	lib, _, ok := strings.Cut(path, "/")
	if !ok {
		return nil, nil
	}
	if _, done := c.msnaps[lib]; !done {
		c.msnaps[lib] = false
		if l, ok := c.s.libs.Get(lib); ok && l.Type == LibMusic && c.s.userCanAccess(c.viewer, c.admin, lib) {
			x := c.s.index.Snapshot(lib)
			m := map[string]*Item{}
			for i := range x.Items {
				m[x.Items[i].Path] = &x.Items[i]
			}
			c.byPath[lib] = m
			c.msnaps[lib] = true
		}
	}
	if !c.msnaps[lib] {
		return nil, nil
	}
	it := c.byPath[lib][path]
	if it == nil {
		return nil, nil
	}
	artist := cmpOr(it.AlbumArtist, it.Artist)
	album := cmpOr(it.Album, it.Dir)
	return &Card{Kind: "song", Lib: lib, Path: path, Title: cmpOr(it.Title, strings.TrimSuffix(it.Name, filepath.Ext(it.Name))),
		Sub: cmpOr(it.Artist, artist), Cover: it.Cover, Album: artist + "\x01" + album}, it
}

func (c *cardMaker) snap(lib string) *LibSnapshot {
	if sn, ok := c.snaps[lib]; ok {
		return sn
	}
	var sn *LibSnapshot
	if l, ok := c.s.libs.Get(lib); ok && l.Type != LibMusic && c.s.userCanAccess(c.viewer, c.admin, lib) {
		x := c.s.index.Snapshot(lib)
		sn = &x
		m := map[string]*Item{}
		for i := range x.Items {
			m[x.Items[i].Path] = &x.Items[i]
		}
		c.byPath[lib] = m
	}
	c.snaps[lib] = sn
	return sn
}

func epCode(season, episode int) string {
	return "S" + pad2(season) + "E" + pad2(episode)
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// file: the card for a watched / watching file (nil = gone, or not for this viewer).
func (c *cardMaker) file(path string) *Card {
	lib, _, ok := strings.Cut(path, "/")
	if !ok {
		return nil
	}
	sn := c.snap(lib)
	if sn == nil {
		return nil
	}
	it := c.byPath[lib][path]
	if it == nil {
		return nil
	}
	if it.Episode > 0 && it.Show != "" {
		card := &Card{Kind: "show", Lib: lib, Show: it.Show, Path: path, Title: it.Show, Sub: epCode(it.Season, it.Episode)}
		if sh := sn.Shows[it.Show]; sh != nil {
			card.Title, card.Poster = cmpOr(sh.Title, it.Show), sh.Poster
		}
		if it.EpisodeTitle != "" {
			card.Sub += " · " + it.EpisodeTitle
		}
		return card
	}
	card := &Card{Kind: "movie", Lib: lib, Movie: it.MovieID, Path: path, Title: cmpOr(it.Title, strings.TrimSuffix(it.Name, filepath.Ext(it.Name)))}
	if it.Year > 0 {
		card.Sub = strconv.Itoa(it.Year)
	}
	if m := sn.Movies[it.MovieID]; it.MovieID != 0 && m != nil {
		card.Title, card.Poster = cmpOr(m.Title, card.Title), m.Poster
		if m.Year > 0 {
			card.Sub = strconv.Itoa(m.Year)
		}
	}
	return card
}

// wanted: the card for a watchlist entry.
func (c *cardMaker) wanted(w WatchItem) *Card {
	sn := c.snap(w.Lib)
	if sn == nil {
		return nil
	}
	if w.Show != "" {
		sh := sn.Shows[w.Show]
		if sh == nil {
			return nil
		}
		card := &Card{Kind: "show", Lib: w.Lib, Show: w.Show, Title: cmpOr(sh.Title, w.Show), Poster: sh.Poster, At: w.Added}
		if sh.Year > 0 {
			card.Sub = strconv.Itoa(sh.Year)
		}
		return card
	}
	m := sn.Movies[w.Movie]
	if m == nil {
		return nil
	}
	card := &Card{Kind: "movie", Lib: w.Lib, Movie: w.Movie, Title: m.Title, Poster: m.Poster, At: w.Added}
	if m.Year > 0 {
		card.Sub = strconv.Itoa(m.Year)
	}
	return card
}

// watchlistCards: user's watchlist as viewer sees it (also tells which entries exist, for the buttons).
func (c *cardMaker) watchlistCards(user string) []*Card {
	out := []*Card{}
	for _, w := range c.s.watchlists.List(user) {
		if card := c.wanted(w); card != nil {
			out = append(out, card)
		}
	}
	return out
}

// ---------------------------------------------------------------- routes

func (s *Server) profileRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/watchlist", s.auth(func(w http.ResponseWriter, r *http.Request) {
		keys := []string{}
		for _, x := range s.watchlists.List(userOf(r)) {
			keys = append(keys, x.key())
		}
		writeJSON(w, 200, map[string]any{"items": s.cards(r).watchlistCards(userOf(r)), "keys": keys})
	}))
	// {lib, movie | show, on}
	mux.HandleFunc("POST /api/watchlist", s.auth(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Lib   string
			Movie int
			Show  string
			On    bool
		}
		if !decodeJSON(w, r, &b) {
			return
		}
		x := WatchItem{Lib: b.Lib, Movie: b.Movie, Show: b.Show}
		if b.On {
			// only titles that exist, in a library this user can open
			if s.cards(r).wanted(x) == nil {
				httpErr(w, 404, "that title isn't in a library you can open")
				return
			}
		} else if b.Movie == 0 && b.Show == "" {
			httpErr(w, 400, "which title?")
			return
		}
		s.watchlists.Set(userOf(r), x, b.On)
		writeJSON(w, 200, map[string]bool{"on": b.On})
	}))
	mux.HandleFunc("GET /api/profile/{name}", s.auth(s.handleProfile))
}

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !s.users.Exists(name) {
		httpErr(w, 404, "no such user")
		return
	}
	me := userOf(r) == name
	out := map[string]any{"user": name, "admin": s.users.IsAdmin(name), "me": me}
	if s.users.HidesActivity(name) && !me {
		out["private"] = true
		writeJSON(w, 200, out)
		return
	}
	now := time.Now()
	st := s.stats
	st.mu.Lock()
	tot := st.totalsLocked("")[name]
	streak := st.streakLocked(name, now)
	badges := st.badgesLocked(now, s.users.HidesActivity)[name]
	done := map[string]int64{}
	for p, t := range st.Done[name] {
		done[p] = t
	}
	st.mu.Unlock()
	for p, t := range s.progress.DoneOf(name) { // marked watched by hand
		if done[p] == 0 {
			done[p] = t
		}
	}
	st.mu.Lock()
	first := ""
	for d := range st.Days[name] {
		if first == "" || d < first {
			first = d
		}
	}
	st.mu.Unlock()
	if tot == nil {
		tot = &RankRow{User: name}
	}
	out["totals"] = tot
	out["streak"] = streak
	out["badges"] = badges
	out["since"] = first
	c := s.cards(r)

	// watching: started, not finished, touched in the last 60 days — one card per film / series
	type pr struct {
		path string
		p    *Progress
	}
	var prog []pr
	for p, x := range s.progress.All(name) {
		if x.Pos < 60 || done[p] != 0 || (x.Duration > 0 && x.Pos > x.Duration*0.9) || now.Sub(time.Unix(x.Updated, 0)) > 60*24*time.Hour {
			continue
		}
		prog = append(prog, pr{p, &x})
	}
	sort.Slice(prog, func(i, j int) bool { return prog[i].p.Updated > prog[j].p.Updated })
	watching := []*Card{}
	seen := map[string]bool{}
	for _, x := range prog {
		card := c.file(x.path)
		if card == nil {
			continue
		}
		k := card.Lib + "/" + card.Show
		if card.Kind == "show" && seen[k] {
			continue
		}
		seen[k] = true
		card.At, card.Pos, card.Duration = x.p.Updated, x.p.Pos, x.p.Duration
		watching = append(watching, card)
		if len(watching) == 20 {
			break
		}
	}
	out["watching"] = watching

	// watched to the end, newest first; a series' episodes become one card ("12 episodes")
	type dn struct {
		path string
		at   int64
	}
	var ds []dn
	for p, t := range done {
		ds = append(ds, dn{p, t})
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i].at > ds[j].at })
	watched := []*Card{}
	shows := map[string]*Card{}
	count := map[string]int{}
	films, episodes := 0, 0
	for _, x := range ds {
		card := c.file(x.path)
		if card == nil {
			continue
		}
		card.At = x.at
		if card.Kind == "show" {
			episodes++
			k := card.Lib + "/" + card.Show
			count[k]++
			if shows[k] == nil {
				shows[k] = card
				card.Path = "" // the series, not one episode
				watched = append(watched, card)
			}
			continue
		}
		films++
		watched = append(watched, card)
	}
	for k, card := range shows {
		if n := count[k]; n > 1 {
			card.Sub = strconv.Itoa(n) + " episodes"
		}
	}
	if len(watched) > 120 {
		watched = watched[:120]
	}
	out["watched"] = watched
	out["counts"] = map[string]int{"films": films, "episodes": episodes, "series": len(shows)}
	out["watchlist"] = c.watchlistCards(name)
	s.profileMusic(out, c, name, now)
	writeJSON(w, 200, out)
}

// profileMusic: listening now, recently played albums, and this month's top artists / albums / songs
// (counted from when plays were first recorded, 2.8.54).
func (s *Server) profileMusic(out map[string]any, c *cardMaker, name string, now time.Time) {
	// now: the "now listening" heartbeat, while it's fresh and playing
	s.chat.pmu.Lock()
	var act *Activity
	if p := s.chat.pres[name]; p != nil && p.activity != nil && p.activity.Kind == "music" && now.Unix()-p.activity.At < 90 &&
		(p.activity.Playing == nil || *p.activity.Playing) && s.chat.online(name) {
		a := *p.activity
		act = &a
	}
	s.chat.pmu.Unlock()
	if act != nil && act.Path != "" {
		if card, _ := c.song(act.Path); card != nil {
			card.At = act.At
			out["nowPlaying"] = card
		}
	}

	plays := s.stats.PlaysOf(name)
	type pl struct {
		path string
		p    Play
	}
	list := make([]pl, 0, len(plays))
	for k, v := range plays {
		list = append(list, pl{k, v})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].p.Last > list[j].p.Last })

	// recently played: one card per album
	recent := []*Card{}
	seen := map[string]bool{}
	for _, x := range list {
		card, it := c.song(x.path)
		if card == nil || seen[card.Lib+"/"+card.Album] {
			continue
		}
		seen[card.Lib+"/"+card.Album] = true
		card.Kind, card.Title, card.Sub, card.At = "album", albumTitle(it), cmpOr(it.AlbumArtist, it.Artist), x.p.Last
		recent = append(recent, card)
		if len(recent) == 20 {
			break
		}
	}
	out["listening"] = recent

	// this month
	mon := now.Format("2006-01")
	songs := []*Card{}
	albums := map[string]*Card{}
	artists := map[string]*Card{}
	for _, x := range list {
		if x.p.Month != mon || x.p.MonthN == 0 {
			continue
		}
		card, it := c.song(x.path)
		if card == nil {
			continue
		}
		card.Plays = x.p.MonthN
		songs = append(songs, card)
		ak := card.Lib + "/" + card.Album
		if albums[ak] == nil {
			albums[ak] = &Card{Kind: "album", Lib: card.Lib, Path: card.Path, Title: albumTitle(it), Sub: cmpOr(it.AlbumArtist, it.Artist), Cover: card.Cover, Album: card.Album}
		}
		albums[ak].Plays += x.p.MonthN
		name := cmpOr(it.AlbumArtist, it.Artist)
		if name == "" {
			continue
		}
		if artists[name] == nil {
			artists[name] = &Card{Kind: "artist", Lib: card.Lib, Path: card.Path, Title: name, Cover: card.Cover, Album: card.Album}
		}
		artists[name].Plays += x.p.MonthN
	}
	top := func(m map[string]*Card, n int) []*Card {
		l := make([]*Card, 0, len(m))
		for _, v := range m {
			l = append(l, v)
		}
		sort.Slice(l, func(i, j int) bool {
			if l[i].Plays != l[j].Plays {
				return l[i].Plays > l[j].Plays
			}
			return l[i].Title < l[j].Title
		})
		if len(l) > n {
			l = l[:n]
		}
		return l
	}
	sort.SliceStable(songs, func(i, j int) bool { return songs[i].Plays > songs[j].Plays })
	if len(songs) > 10 {
		songs = songs[:10]
	}
	out["topMusic"] = map[string]any{"month": mon, "artists": top(artists, 5), "albums": top(albums, 5), "songs": songs}
}

// albumTitle: the album tag, else its folder's name (as the apps title an untagged album).
func albumTitle(it *Item) string {
	if it.Album != "" {
		return it.Album
	}
	if it.Dir == "" {
		return "(no album)"
	}
	return filepath.Base(it.Dir)
}
