package main

// Discord webhooks: Delos posts to channels of the community's Discord server — new films and
// episodes (gathered for a few minutes into one post), watch parties, requests, and admin
// notes (downloads, seeding rules, crashes, low disk). All set in the dashboard: named
// webhooks, and per event on/off, which webhook, a mention and its own text.

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// DiscordHook: a channel's webhook, by a name of the admin's choosing ("new-films", "admin").
type DiscordHook struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// DiscordEvent: what happens with one kind of event.
type DiscordEvent struct {
	On      bool   `json:"on"`
	Hook    string `json:"hook"`              // a DiscordHook's name
	Mention string `json:"mention,omitempty"` // "@here", "@everyone", "<@&role id>", "<@user id>"
	Text    string `json:"text,omitempty"`    // its own text with {placeholders}; "" = the built-in one
}

// discordEventInfo: the events, their built-in text and placeholders (the dashboard lists them).
type discordEventInfo struct {
	Key, Label, Text string
	Vars             []string
	Admin            bool // meant for an admins' channel
}

var discordEvents = []discordEventInfo{
	{"added", "New films & episodes", "🎬 New on {server}: {titles}", []string{"server", "count", "titles"}, false},
	{"music", "New music", "🎵 New music on {server}: {albums}", []string{"server", "count", "albums"}, false},
	{"party", "Watch party started", "🎉 **{user}** started a watch party: **{title}** — {what}", []string{"user", "title", "what", "link"}, false},
	{"request", "New request", "🙋 **{user}** asked for **{title}** ({year})", []string{"user", "title", "year"}, false},
	{"available", "Request available", "✅ **{title}** ({year}) is here — asked for by {users}", []string{"title", "year", "users", "link"}, false},
	{"announcement", "Announcement", "📣 **{title}**\n{body}", []string{"title", "body"}, false},
	{"download", "Download finished", "⬇️ {user}'s download finished: **{name}**", []string{"user", "name", "library"}, true},
	{"seeding", "Seeding rule stopped a torrent", "🌱 {name} — {why}, {action}", []string{"name", "why", "action"}, true},
	{"crash", "New crash in the apps", "💥 New crash: **{title}** ({platform} {version})", []string{"title", "platform", "version"}, true},
	{"disk", "Disk almost full", "💾 Only {free} free on {path} (of {total})", []string{"path", "free", "total"}, true},
}

func discordEventKnown(k string) bool {
	return slices.ContainsFunc(discordEvents, func(e discordEventInfo) bool { return e.Key == k })
}

var discordHookURL = regexp.MustCompile(`^https://(?:(?:ptb|canary)\.)?discord(?:app)?\.com/api/(?:v\d+/)?webhooks/\d{17,20}/[A-Za-z0-9_-]{30,100}$`)
var discordMentionRe = regexp.MustCompile(`^(|@here|@everyone|<@&?\d{17,20}>)$`)

// cleanDiscord checks the webhooks and events from the dashboard.
func cleanDiscord(hooks []DiscordHook, events map[string]DiscordEvent) ([]DiscordHook, map[string]DiscordEvent, error) {
	if len(hooks) > 20 {
		return nil, nil, fmt.Errorf("at most 20 webhooks")
	}
	names := map[string]bool{}
	outH := []DiscordHook{}
	for _, h := range hooks {
		h.Name, h.URL = strings.TrimSpace(h.Name), strings.TrimSpace(h.URL)
		if h.Name == "" || len(h.Name) > 40 {
			return nil, nil, fmt.Errorf("each webhook needs a name (up to 40 characters)")
		}
		if names[strings.ToLower(h.Name)] {
			return nil, nil, fmt.Errorf("two webhooks named %q", h.Name)
		}
		if !discordHookURL.MatchString(h.URL) {
			return nil, nil, fmt.Errorf("%s: that isn't a Discord webhook URL (Channel → Edit → Integrations → Webhooks → Copy Webhook URL)", h.Name)
		}
		names[strings.ToLower(h.Name)] = true
		outH = append(outH, h)
	}
	outE := map[string]DiscordEvent{}
	for k, e := range events {
		if !discordEventKnown(k) {
			return nil, nil, fmt.Errorf("unknown event %q", k)
		}
		e.Mention, e.Text = strings.TrimSpace(e.Mention), strings.TrimSpace(e.Text)
		if !discordMentionRe.MatchString(e.Mention) {
			return nil, nil, fmt.Errorf("%s: a mention is @here, @everyone, <@&role id> or <@user id>", k)
		}
		if len(e.Text) > 1500 {
			return nil, nil, fmt.Errorf("%s: the text is too long", k)
		}
		if e.On && !names[strings.ToLower(e.Hook)] {
			return nil, nil, fmt.Errorf("%s: pick a webhook for it", k)
		}
		outE[k] = e
	}
	return outH, outE, nil
}

// ---------------------------------------------------------------- sending

type discordEmbed struct {
	Title       string         `json:"title,omitempty"`
	URL         string         `json:"url,omitempty"`
	Description string         `json:"description,omitempty"`
	Color       int            `json:"color,omitempty"`
	Thumbnail   *discordImage  `json:"thumbnail,omitempty"`
	Footer      *discordFooter `json:"footer,omitempty"`
	Fields      []discordField `json:"fields,omitempty"`
}
type discordImage struct {
	URL string `json:"url"`
}
type discordFooter struct {
	Text string `json:"text"`
}
type discordField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline,omitempty"`
}

type discordMsg struct {
	hook    string         // URL
	Content string         `json:"content,omitempty"`
	Name    string         `json:"username,omitempty"`
	Embeds  []discordEmbed `json:"embeds,omitempty"`
	Allowed map[string]any `json:"allowed_mentions"`
}

// Discord posts in the background, one at a time; a full queue drops the newest.
type Discord struct {
	s      *Server
	q      chan discordMsg
	client *http.Client

	mu        sync.Mutex
	added     map[string]map[string]bool // lib → new item paths, waiting to be posted
	music     map[string]map[string]bool // …new songs (the "music" event)
	addedAt   time.Time                  // the last new item: post when it has been quiet a while
	diskLow   map[string]bool            // path → already told (until it has room again)
	lastError string
}

func NewDiscord(s *Server) *Discord {
	d := &Discord{s: s, q: make(chan discordMsg, 200), client: &http.Client{Timeout: 15 * time.Second},
		added: map[string]map[string]bool{}, music: map[string]map[string]bool{}, diskLow: map[string]bool{}}
	d.loadPending()
	go d.sendLoop()
	go d.tickLoop()
	return d
}

// New files waiting for their post are kept on disk too: a restart (an update) while it's
// waiting for things to go quiet used to lose them, and the post never came.
func (d *Discord) pendingFile() string { return filepath.Join(d.s.cfg.DataDir, "discord-pending.json") }

type discordPending struct {
	Added   map[string]map[string]bool `json:"added,omitempty"`
	Music   map[string]map[string]bool `json:"music,omitempty"`
	AddedAt int64                      `json:"addedAt,omitempty"`
}

func (d *Discord) loadPending() {
	b, err := os.ReadFile(d.pendingFile())
	if err != nil {
		return
	}
	var p discordPending
	if json.Unmarshal(b, &p) != nil {
		return
	}
	d.mu.Lock()
	for lib, m := range p.Added {
		d.added[lib] = m
	}
	for lib, m := range p.Music {
		d.music[lib] = m
	}
	if p.AddedAt > 0 {
		d.addedAt = time.Unix(p.AddedAt, 0)
	}
	d.mu.Unlock()
}

// savePending: locked by the caller.
func (d *Discord) savePending() {
	if d.s.cfg.DataDir == "" {
		return
	}
	f := d.pendingFile()
	if len(d.added) == 0 && len(d.music) == 0 {
		os.Remove(f)
		return
	}
	b, _ := json.Marshal(discordPending{d.added, d.music, d.addedAt.Unix()})
	if os.WriteFile(f+".tmp", b, 0o600) == nil {
		os.Rename(f+".tmp", f)
	}
}

// Pending: new files waiting to be posted, and when (if nothing else arrives) — for /admin.
func (d *Discord) Pending() map[string]any {
	if d == nil {
		return nil
	}
	set := d.s.settings.Get()
	wait := time.Duration(cmp.Or(set.DiscordAddedWait, 10)) * time.Minute
	d.mu.Lock()
	defer d.mu.Unlock()
	n, m := 0, 0
	for _, x := range d.added {
		n += len(x)
	}
	for _, x := range d.music {
		m += len(x)
	}
	if n+m == 0 {
		return nil
	}
	return map[string]any{"films": n, "songs": m, "at": d.addedAt.Add(wait).Unix()}
}

func (d *Discord) sendLoop() {
	for m := range d.q {
		for try := 0; try < 3; try++ {
			wait, err := d.post(m)
			if err == nil {
				break
			}
			d.mu.Lock()
			d.lastError = time.Now().Format("Jan 2 15:04") + ": " + err.Error()
			d.mu.Unlock()
			if wait <= 0 {
				log.Printf("discord: %v", err)
				break
			}
			time.Sleep(wait)
		}
		time.Sleep(1200 * time.Millisecond) // under Discord's 30 a minute per webhook
	}
}

// post sends one message; on 429 it says how long to wait.
func (d *Discord) post(m discordMsg) (time.Duration, error) {
	body, _ := json.Marshal(m)
	resp, err := d.client.Post(m.hook, "application/json", bytes.NewReader(body))
	if err != nil {
		if ue, ok := err.(*url.Error); ok { // without the webhook's address: its token is a secret
			err = fmt.Errorf("can't reach Discord: %v", ue.Err)
		}
		return 5 * time.Second, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode == 429:
		var x struct {
			RetryAfter float64 `json:"retry_after"`
		}
		json.Unmarshal(raw, &x)
		return time.Duration(max(x.RetryAfter, 1)*1000) * time.Millisecond, fmt.Errorf("Discord: too many posts, waiting")
	case resp.StatusCode >= 300:
		var x struct {
			Message string `json:"message"`
		}
		json.Unmarshal(raw, &x)
		return 0, fmt.Errorf("Discord answered %s %s", resp.Status, x.Message)
	}
	return 0, nil
}

// fill puts values into a text's {placeholders}.
func fillText(t string, vars map[string]string) string {
	return regexp.MustCompile(`\{([a-z]+)\}`).ReplaceAllStringFunc(t, func(m string) string {
		if v, ok := vars[m[1:len(m)-1]]; ok {
			return v
		}
		return m
	})
}

// Notify posts an event (if it's turned on): its text with the values, a mention, embeds.
func (d *Discord) Notify(key string, vars map[string]string, embeds []discordEmbed) {
	if d == nil {
		return
	}
	set := d.s.settings.Get()
	e, ok := set.DiscordEvents[key]
	if !ok || !e.On {
		return
	}
	hook := ""
	for _, h := range set.DiscordHooks {
		if strings.EqualFold(h.Name, e.Hook) {
			hook = h.URL
		}
	}
	if hook == "" {
		return
	}
	d.enqueue(hook, key, e, vars, embeds)
}

func (d *Discord) enqueue(hook, key string, e DiscordEvent, vars map[string]string, embeds []discordEmbed) {
	text := e.Text
	if text == "" {
		for _, x := range discordEvents {
			if x.Key == key {
				text = x.Text
			}
		}
	}
	if vars == nil {
		vars = map[string]string{}
	}
	vars["server"] = cmp.Or(vars["server"], d.serverName())
	content := strings.TrimSpace(fillText(text, vars))
	// only the mention set for the event pings anyone, never a name or title in the text
	allowed := map[string]any{"parse": []string{}}
	if e.Mention != "" {
		content = e.Mention + " " + content
		switch {
		case e.Mention == "@here" || e.Mention == "@everyone":
			allowed = map[string]any{"parse": []string{"everyone"}}
		case strings.HasPrefix(e.Mention, "<@&"):
			allowed = map[string]any{"roles": []string{strings.Trim(e.Mention, "<@&>")}}
		default:
			allowed = map[string]any{"users": []string{strings.Trim(e.Mention, "<@>")}}
		}
	}
	if len([]rune(content)) > 1990 {
		content = string([]rune(content)[:1990]) + "…"
	}
	if len(embeds) > 10 {
		embeds = embeds[:10]
	}
	select {
	case d.q <- discordMsg{hook: hook, Content: content, Name: "Delos", Embeds: embeds, Allowed: allowed}:
	default:
		log.Printf("discord: too many posts waiting; dropped one (%s)", key)
	}
}

func (d *Discord) serverName() string {
	if u := d.link(""); u != "" {
		if pu, err := url.Parse(u); err == nil && pu.Host != "" {
			return pu.Hostname()
		}
	}
	return "Delos"
}

// link: an address in the web app ("" when no public address is set).
func (d *Discord) link(hash string) string {
	base := strings.TrimRight(d.s.settings.Get().DiscordURL, "/")
	if base == "" {
		return ""
	}
	return base + "/" + hash
}

// Test posts a short message to one webhook now and says what Discord answered.
func (d *Discord) Test(u string) error {
	_, err := d.post(discordMsg{hook: u, Content: "✅ Delos is connected to this channel.", Name: "Delos", Allowed: map[string]any{"parse": []string{}}})
	return err
}

// ---------------------------------------------------------------- events

// Added: new files in a library (from a scan). They're posted together once no new
// ones have come for a few minutes, so a season arriving file by file is one post.
func (d *Discord) Added(lib string, paths []string) {
	if d == nil || len(paths) == 0 {
		return
	}
	set := d.s.settings.Get()
	l, ok := d.s.libs.Get(lib)
	if !ok {
		return
	}
	music := l.Type == LibMusic
	ev, picked := "added", set.DiscordAddedLibs
	if music {
		ev, picked = "music", set.DiscordMusicLibs
	}
	if e := set.DiscordEvents[ev]; !e.On {
		return
	}
	if len(picked) > 0 {
		if !slices.Contains(picked, lib) {
			return
		}
	} else if l.Owner != "" && !l.Shared {
		return // someone's own library: not unless the admin picks it
	}
	d.mu.Lock()
	m := d.added
	if music {
		m = d.music
	}
	if m[lib] == nil {
		m[lib] = map[string]bool{}
	}
	for _, p := range paths {
		m[lib][p] = true
	}
	d.addedAt = time.Now()
	d.savePending()
	d.mu.Unlock()
	log.Printf("discord: %d new in %s — posted after %d quiet minutes", len(paths), l.Name, cmp.Or(set.DiscordAddedWait, 10))
}

func (d *Discord) tickLoop() {
	t := time.NewTicker(30 * time.Second)
	lastDisk := time.Time{}
	for range t.C {
		set := d.s.settings.Get()
		wait := time.Duration(cmp.Or(set.DiscordAddedWait, 10)) * time.Minute
		d.mu.Lock()
		var batch, songs map[string]map[string]bool
		if (len(d.added) > 0 || len(d.music) > 0) && time.Since(d.addedAt) >= wait {
			batch, d.added = d.added, map[string]map[string]bool{}
			songs, d.music = d.music, map[string]map[string]bool{}
			d.savePending()
		}
		d.mu.Unlock()
		if len(batch) > 0 {
			d.postAdded(batch)
		}
		if len(songs) > 0 {
			d.postMusic(songs)
		}
		if time.Since(lastDisk) >= 10*time.Minute {
			lastDisk = time.Now()
			d.checkDisk()
		}
	}
}

// postAdded: one post per library — films one by one, episodes by series.
func (d *Discord) postAdded(batch map[string]map[string]bool) {
	for lib, paths := range batch {
		snap := d.s.index.Snapshot(lib)
		type group struct {
			title, url, poster, desc, sortKey string
			eps                               []string
		}
		groups := map[string]*group{}
		byPath := make(map[string]*Item, len(snap.Items))
		for i := range snap.Items {
			byPath[snap.Items[i].Path] = &snap.Items[i]
		}
		for p := range paths {
			it := byPath[p]
			if it == nil {
				continue // gone again (a renamed or moved file)
			}
			if it.Show != "" {
				g := groups["s:"+it.Show]
				if g == nil {
					g = &group{title: it.Show, url: d.link("#/show/" + url.PathEscape(lib) + "/" + url.PathEscape(it.Show)), sortKey: it.Show}
					if sh := snap.Shows[it.Show]; sh != nil {
						g.title = cmp.Or(sh.Title, g.title)
						g.poster, g.desc = publicPic(sh.Poster), clipText(sh.Overview, 200)
					}
					groups["s:"+it.Show] = g
				}
				ep := it.Name
				if it.Episode > 0 {
					ep = fmt.Sprintf("S%02dE%02d", it.Season, it.Episode)
					if it.EpisodeTitle != "" {
						ep += " · " + it.EpisodeTitle
					}
				}
				g.eps = append(g.eps, ep)
				continue
			}
			g := &group{title: it.Name, url: d.link("#/open/" + pathEscapeAll(p)), sortKey: it.Name}
			if m := snap.Movies[it.MovieID]; m != nil {
				g.title = m.Title
				if m.Year > 0 {
					g.title += fmt.Sprintf(" (%d)", m.Year)
				}
				g.poster, g.desc = publicPic(m.Poster), clipText(m.Overview, 200)
			} else if it.Title != "" {
				g.title = it.Title
			}
			groups["m:"+p] = g
		}
		if len(groups) == 0 {
			continue
		}
		list := make([]*group, 0, len(groups))
		for _, g := range groups {
			sort.Strings(g.eps)
			list = append(list, g)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].sortKey < list[j].sortKey })
		var embeds []discordEmbed
		var names []string
		for i, g := range list {
			names = append(names, g.title)
			if i >= 10 {
				continue
			}
			e := discordEmbed{Title: clipText(g.title, 250), URL: g.url, Description: g.desc, Color: 0x5b8def}
			if len(g.eps) > 0 {
				shown := g.eps
				if len(shown) > 8 {
					shown = append(slices.Clone(shown[:8]), fmt.Sprintf("… and %d more", len(g.eps)-8))
				}
				e.Fields = []discordField{{Name: fmt.Sprintf("%d new episode%s", len(g.eps), map[bool]string{true: "s"}[len(g.eps) > 1]), Value: clipText(strings.Join(shown, "\n"), 1000)}}
			}
			if g.poster != "" {
				e.Thumbnail = &discordImage{URL: g.poster}
			}
			embeds = append(embeds, e)
		}
		titles := strings.Join(names, ", ")
		if len(names) > 10 {
			titles = strings.Join(names[:10], ", ") + fmt.Sprintf(" and %d more", len(names)-10)
		}
		d.Notify("added", map[string]string{"count": fmt.Sprint(len(paths)), "titles": clipText(titles, 1500)}, embeds)
	}
}

// postMusic: one post per library — the new songs by album (an album arriving song by song is
// one entry). Covers need a sign-in on this server, so the posts come without them.
func (d *Discord) postMusic(batch map[string]map[string]bool) {
	for lib, paths := range batch {
		snap := d.s.index.Snapshot(lib)
		type album struct {
			title, artist, url, sortKey string
			year                        int
			songs                       []*Item
		}
		albums := map[string]*album{}
		byPath := make(map[string]*Item, len(snap.Items))
		for i := range snap.Items {
			byPath[snap.Items[i].Path] = &snap.Items[i]
		}
		n := 0
		for p := range paths {
			it := byPath[p]
			if it == nil {
				continue // gone again
			}
			n++
			artist := cmp.Or(it.AlbumArtist, it.Artist)
			name := cmp.Or(it.Album, it.Dir)
			key := artist + "\x01" + name // as the web app makes it (albumKey)
			a := albums[key]
			if a == nil {
				a = &album{title: cmp.Or(it.Album, path.Base(cmp.Or(it.Dir, "."))), artist: artist, year: it.Year, sortKey: strings.ToLower(artist + " " + name),
					url: d.link("#/album/" + url.PathEscape(lib) + "/" + url.PathEscape(key))}
				albums[key] = a
			}
			if a.year == 0 {
				a.year = it.Year
			}
			a.songs = append(a.songs, it)
		}
		if len(albums) == 0 {
			continue
		}
		list := make([]*album, 0, len(albums))
		for _, a := range albums {
			sort.Slice(a.songs, func(i, j int) bool {
				x, y := a.songs[i], a.songs[j]
				if x.Disc != y.Disc {
					return x.Disc < y.Disc
				}
				if x.Track != y.Track {
					return x.Track < y.Track
				}
				return x.Name < y.Name
			})
			list = append(list, a)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].sortKey < list[j].sortKey })
		var embeds []discordEmbed
		var names []string
		for i, a := range list {
			name := a.title
			if a.artist != "" {
				name = a.artist + " — " + a.title
			}
			names = append(names, name)
			if i >= 10 {
				continue
			}
			var lines []string
			for k, s := range a.songs {
				if k == 8 {
					lines = append(lines, fmt.Sprintf("… and %d more", len(a.songs)-8))
					break
				}
				t := cmp.Or(s.Title, strings.TrimSuffix(s.Name, path.Ext(s.Name)))
				if s.Track > 0 {
					t = fmt.Sprintf("%d. %s", s.Track, t)
				}
				if s.Artist != "" && s.Artist != a.artist {
					t += " — " + s.Artist
				}
				lines = append(lines, t)
			}
			title := a.title
			if a.year > 0 {
				title += fmt.Sprintf(" (%d)", a.year)
			}
			e := discordEmbed{Title: clipText(title, 250), URL: a.url, Description: clipText(a.artist, 200), Color: 0xe0559b,
				Fields: []discordField{{Name: fmt.Sprintf("%d new song%s", len(a.songs), map[bool]string{true: "s"}[len(a.songs) > 1]), Value: clipText(strings.Join(lines, "\n"), 1000)}}}
			embeds = append(embeds, e)
		}
		all := strings.Join(names, ", ")
		if len(names) > 10 {
			all = strings.Join(names[:10], ", ") + fmt.Sprintf(" and %d more", len(names)-10)
		}
		d.Notify("music", map[string]string{"count": fmt.Sprint(n), "albums": clipText(all, 1500)}, embeds)
	}
}

// checkDisk: once per path when free space falls under the limit (again after it recovers).
func (d *Discord) checkDisk() {
	set := d.s.settings.Get()
	if e := set.DiscordEvents["disk"]; !e.On {
		return
	}
	limit := cmp.Or(set.DiscordDiskGB, 20) * 1e9
	seen := map[string]bool{}
	paths := []string{d.s.cfg.DataDir}
	for _, l := range d.s.libs.List() {
		paths = append(paths, l.Path)
	}
	for _, p := range paths {
		total, free, ok := diskUsage(p)
		if !ok || total == 0 {
			continue
		}
		key := fmt.Sprintf("%d", total) // one note per disk (several folders share one)
		if seen[key] {
			continue
		}
		seen[key] = true
		d.mu.Lock()
		told := d.diskLow[key]
		low := float64(free) < limit
		switch {
		case low && !told:
			d.diskLow[key] = true
		case !low && float64(free) > limit*1.1:
			delete(d.diskLow, key)
		}
		d.mu.Unlock()
		if low && !told {
			d.Notify("disk", map[string]string{"path": p, "free": fmtBytesGB(free), "total": fmtBytesGB(total)}, nil)
		}
	}
}

func fmtBytesGB(b uint64) string {
	if b >= 1e12 {
		return fmt.Sprintf("%.1f TB", float64(b)/1e12)
	}
	return fmt.Sprintf("%.1f GB", float64(b)/1e9)
}

// publicPic: a picture Discord can fetch by itself (TMDB's); the server's own copies need a sign-in.
func publicPic(u string) string {
	if strings.HasPrefix(u, tmdbImg) {
		return u
	}
	return ""
}

func clipText(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

func pathEscapeAll(p string) string {
	parts := strings.Split(p, "/")
	for i, x := range parts {
		parts[i] = url.PathEscape(x)
	}
	return strings.Join(parts, "/")
}

// ---------------------------------------------------------------- dashboard

func (s *Server) discordRoutes(mux *http.ServeMux) {
	// GET: the events with their built-in texts (settings themselves come with /api/admin/settings)
	mux.HandleFunc("GET /api/admin/discord/events", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		s.discord.mu.Lock()
		last := s.discord.lastError
		s.discord.mu.Unlock()
		writeJSON(w, 200, map[string]any{"events": discordEvents, "lastError": last, "pending": s.discord.Pending()})
	}))
	// POST {url} or {name}: a test post now
	mux.HandleFunc("POST /api/admin/discord/test", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ URL, Name string }
		if !decodeJSON(w, r, &b) {
			return
		}
		u := strings.TrimSpace(b.URL)
		if u == "" {
			for _, h := range s.settings.Get().DiscordHooks {
				if strings.EqualFold(h.Name, b.Name) {
					u = h.URL
				}
			}
		}
		if !discordHookURL.MatchString(u) {
			httpErr(w, 400, "that isn't a Discord webhook URL")
			return
		}
		if err := s.discord.Test(u); err != nil {
			httpErr(w, 502, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
}

// webhookSettings: for the dashboard (admins only; never in /api/me: the URLs are secrets).
func (s *Server) webhookSettings() map[string]any {
	cur := s.settings.Get()
	hooks, events, libs, mlibs := cur.DiscordHooks, cur.DiscordEvents, cur.DiscordAddedLibs, cur.DiscordMusicLibs
	if mlibs == nil {
		mlibs = []string{}
	}
	if hooks == nil {
		hooks = []DiscordHook{}
	}
	if events == nil {
		events = map[string]DiscordEvent{}
	}
	if libs == nil {
		libs = []string{}
	}
	return map[string]any{"hooks": hooks, "events": events, "addedLibs": libs, "musicLibs": mlibs,
		"addedWait": cmp.Or(cur.DiscordAddedWait, 10), "diskGB": cmp.Or(cur.DiscordDiskGB, 20), "link": cur.DiscordURL}
}

// downloadDone: a download finished (called with the downloads' lock held: only queues).
func (d *Discord) downloadDone(j *DownloadJob) {
	if d == nil {
		return
	}
	lib := j.Lib
	if l, ok := d.s.libs.Get(j.Lib); ok {
		lib = l.Name
	}
	d.Notify("download", map[string]string{"user": j.User, "name": cmp.Or(j.Name, j.Source), "library": lib}, nil)
}
