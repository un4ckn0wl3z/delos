package main

import (
	"bufio"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Self-update from GitHub releases.
//
// Releases carry streammkv-linux-<arch> binaries and a SHA256SUMS file. The updater
// downloads the binary for this platform, verifies the checksum, atomically replaces
// the running executable and re-execs it (same PID, so run.sh / cron keep working).

func releasesAPI() string {
	if u := os.Getenv("STREAMMKV_UPDATE_URL"); u != "" { // tests / forks
		return u
	}
	return "https://api.github.com/repos/" + releaseRepo() + "/releases/latest"
}

var version = "dev" // set with -ldflags "-X main.version=1.2.0"

type ReleaseInfo struct {
	Tag     string `json:"tag"`
	Version string `json:"version"`
	Notes   string `json:"notes"`
	URL     string `json:"url"`
	Date    string `json:"date"`
	assets  map[string]string
}

type UpdateStatus struct {
	Current    string       `json:"current"`
	Latest     *ReleaseInfo `json:"latest"`
	Available  bool         `json:"available"`
	AutoUpdate bool         `json:"autoUpdate"`
	LastCheck  int64        `json:"lastCheck"`
	Error      string       `json:"error,omitempty"`
	Installing bool         `json:"installing"`
	Supported  bool         `json:"supported"` // self-replace + re-exec works on this platform
	Docker     bool         `json:"docker,omitempty"`
}

type Updater struct {
	s          *Server
	mu         sync.Mutex
	latest     *ReleaseInfo
	lastCheck  time.Time
	lastErr    string
	installing bool
	settings   *SettingsStore
	client     *http.Client
}

func NewUpdater(s *Server, st *SettingsStore) *Updater {
	return &Updater{s: s, settings: st, client: &http.Client{Timeout: 10 * time.Minute}}
}

// semver-ish compare of "1.2.10" vs "1.2.9"; non-numeric parts compare as 0.
func newerThan(a, b string) bool {
	pa, pb := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < 3; i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(strings.SplitN(pa[i], "-", 2)[0])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(strings.SplitN(pb[i], "-", 2)[0])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func (u *Updater) Check() error {
	req, _ := http.NewRequest("GET", releasesAPI(), nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "streammkv/"+version)
	c := &http.Client{Timeout: 30 * time.Second}
	resp, err := c.Do(req)
	u.mu.Lock()
	defer u.mu.Unlock()
	u.lastCheck = time.Now()
	if err != nil {
		u.lastErr = err.Error()
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		u.lastErr = "GitHub API: " + resp.Status
		return errors.New(u.lastErr)
	}
	var r struct {
		TagName     string `json:"tag_name"`
		Body        string `json:"body"`
		HTMLURL     string `json:"html_url"`
		PublishedAt string `json:"published_at"`
		Assets      []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		u.lastErr = err.Error()
		return err
	}
	ri := &ReleaseInfo{Tag: r.TagName, Version: strings.TrimPrefix(r.TagName, "v"), Notes: r.Body,
		URL: r.HTMLURL, Date: r.PublishedAt, assets: map[string]string{}}
	for _, a := range r.Assets {
		ri.assets[a.Name] = a.URL
	}
	u.latest, u.lastErr = ri, ""
	return nil
}

func (u *Updater) Status() UpdateStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	st := UpdateStatus{Current: version, Latest: u.latest, AutoUpdate: u.settings.Get().AutoUpdate,
		Error: u.lastErr, Installing: u.installing, Supported: selfUpdateSupported(), Docker: os.Getenv("STREAMMKV_DOCKER") != ""}
	if !u.lastCheck.IsZero() {
		st.LastCheck = u.lastCheck.Unix()
	}
	st.Available = u.latest != nil && version != "dev" && newerThan(u.latest.Version, version)
	return st
}

func (u *Updater) assetName() string { return serverAsset() }

func (u *Updater) download(url string, w io.Writer) error {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "streammkv/"+version)
	resp, err := u.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download %s: %s", url, resp.Status)
	}
	_, err = io.Copy(w, resp.Body)
	return err
}

// Install downloads, verifies and swaps the binary, then restarts. It only returns on error.
func (u *Updater) Install() error {
	if !selfUpdateSupported() {
		return errors.New("self-update is not supported on " + runtime.GOOS)
	}
	u.mu.Lock()
	if u.installing {
		u.mu.Unlock()
		return errors.New("update already in progress")
	}
	rel := u.latest
	u.installing = true
	u.mu.Unlock()
	defer func() { u.mu.Lock(); u.installing = false; u.mu.Unlock() }()

	if rel == nil {
		return errors.New("no release information; check first")
	}
	name := u.assetName()
	binURL, sumURL := rel.assets[name], rel.assets["SHA256SUMS"]
	if binURL == "" || sumURL == "" {
		return fmt.Errorf("release %s has no %s or SHA256SUMS", rel.Tag, name)
	}

	// expected checksum
	var sums strings.Builder
	if err := u.download(sumURL, &sums); err != nil {
		return err
	}
	want := ""
	sc := bufio.NewScanner(strings.NewReader(sums.String()))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			want = strings.ToLower(f[0])
		}
	}
	if want == "" {
		return fmt.Errorf("SHA256SUMS has no entry for %s", name)
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	tmp := exe + ".new"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return fmt.Errorf("cannot write next to the binary: %w", err)
	}
	h := sha256.New()
	err = u.download(binURL, io.MultiWriter(f, h))
	f.Close()
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		os.Remove(tmp)
		return fmt.Errorf("checksum mismatch for %s (got %s, want %s)", name, got, want)
	}
	os.Rename(exe, exe+".old") // keep one rollback copy
	if err := os.Rename(tmp, exe); err != nil {
		os.Rename(exe+".old", exe)
		return err
	}
	log.Printf("updated %s → %s, restarting", version, rel.Version)
	time.Sleep(300 * time.Millisecond) // let the HTTP response go out
	u.s.flushAll()                     // what is still waiting in memory goes to disk before the new binary starts
	return restartSelf(exe)
}

// Loop checks every 6h and installs automatically when enabled and nobody is watching.
func (u *Updater) Loop() {
	time.Sleep(time.Minute)
	for {
		if err := u.Check(); err != nil {
			log.Printf("update check: %v", err)
		}
		st := u.Status()
		if st.Available && st.AutoUpdate && st.Supported {
			if n := len(u.s.conns.List()); n > 0 {
				log.Printf("update %s available; waiting, %d active streams", st.Latest.Version, n)
			} else if err := u.Install(); err != nil {
				log.Printf("auto-update failed: %v", err)
			}
		}
		next := 6 * time.Hour
		if st.Available && st.AutoUpdate {
			next = 15 * time.Minute // retry soon when blocked by viewers
		}
		time.Sleep(next)
	}
}

// ---------------------------------------------------------------- settings.json

type ServerSettings struct {
	AutoUpdate bool   `json:"autoUpdate"`
	TMDBKey    string `json:"tmdbKey,omitempty"`
	TMDBLang   string `json:"tmdbLang,omitempty"` // e.g. en-US, th-TH
	// RTorrent: rtorrent XML-RPC endpoint — SCGI socket path, host:port, or
	// http(s)://user:pass@host/RPC2 (ruTorrent). Empty = auto-detect.
	RTorrent string `json:"rtorrent,omitempty"`
	// UserLibRoot: where personal libraries are created (<root>/<user>/<name>).
	UserLibRoot string `json:"userLibRoot,omitempty"`
	// Stream limits (0 = default): remux = light ffmpeg work, transcode =
	// re-encoding, per user = videos one user may watch at once (0 = unlimited).
	MaxRemux     int `json:"maxRemux,omitempty"`
	MaxTranscode int `json:"maxTranscode,omitempty"`
	MaxPerUser   int `json:"maxPerUser,omitempty"`
	// Seeding rule for torrents added through StreamMKV (0 = no limit):
	// stop seeding at this ratio / after this many hours seeding.
	SeedRatio  float64 `json:"seedRatio,omitempty"`
	SeedHours  float64 `json:"seedHours,omitempty"`
	SeedAction string  `json:"seedAction,omitempty"` // "stop" (default) | "remove" (remove the torrent, keep the files)
	// SeedRules: limits for a tracker's torrents (hit-and-run rules), before the default above.
	SeedRules []SeedRule `json:"seedRules,omitempty"`
	// SeedOutside: torrents added straight into rtorrent / ruTorrent follow the rules too.
	SeedOutside bool `json:"seedOutside,omitempty"`
	// Chat attachments: largest file in MB (0 = attachments off) and how many days files are kept (0 = forever).
	ChatMaxMB    int `json:"chatMaxMB"`
	ChatKeepDays int `json:"chatKeepDays"`
	// Features an admin can switch off (zero value = on).
	LyricsOff    bool `json:"lyricsOff,omitempty"`
	TrickplayOff bool `json:"trickplayOff,omitempty"`
	RequestsOff  bool `json:"requestsOff,omitempty"`
	TrailersOff  bool `json:"trailersOff,omitempty"` // YouTube trailers (via TMDB)
	// Play on a TV straight from a phone / the web (tvcast.go): off = only through a PC at home.
	TVCastOff bool `json:"tvCastOff,omitempty"`
	// …and this server turning sound a TV can't play (DTS, TrueHD) into AC3 for it (light work).
	TVConvertOff bool `json:"tvConvertOff,omitempty"`
	// …and the link the TV gets is https like everything else (off = plain http on the same port:
	// many TVs' players can't open https). TVBase: the address TVs use instead (http://host:port).
	TVHTTPSOnly bool   `json:"tvHttpsOnly,omitempty"`
	TVBase      string `json:"tvBase,omitempty"`
	// Apps older than MinClient may not use this server (minclient.go) — while MinClientOn.
	MinClientOn bool `json:"minClientOn,omitempty"`
	// Users may make their playlists public (playlists.go).
	PublicPlaylistsOff bool `json:"publicPlaylistsOff,omitempty"`
	// Pictures behind each user's music player (playerlook.go).
	PlayerBgOff   bool `json:"playerBgOff,omitempty"`
	PlayerBgMaxMB int  `json:"playerBgMaxMB,omitempty"` // 0 = 8
	// Splash screen when Delos opens (splash.go).
	SplashOn      bool     `json:"splashOn,omitempty"`
	SplashWhere   string   `json:"splashWhere,omitempty"` // both / web / apps
	SplashFrom    string   `json:"splashFrom,omitempty"`  // all / list
	SplashList    []string `json:"splashList,omitempty"`  // "m:<lib>:<tmdb id>" / "s:<lib>:<show key>"
	SplashSecs    int      `json:"splashSecs,omitempty"`
	SplashEvery   string   `json:"splashEvery,omitempty"`   // open / session / day
	SplashNoFilms bool     `json:"splashNoFilms,omitempty"` // only the intros
	SplashIntros  []string `json:"splashIntros,omitempty"`  // splashIntroIDs that are on
	// Subtitle translation and .srt files next to videos (subtr.go, subfiles.go).
	SubTr SubTrSettings `json:"subtr"`
	// Seasonal decorations on the web app (decor.go).
	DecorOn     bool         `json:"decorOn,omitempty"`
	Decor       []Decoration `json:"decor,omitempty"`
	DecorAmount string       `json:"decorAmount,omitempty"` // light / normal / lots
	DecorWhere  string       `json:"decorWhere,omitempty"`  // both (default) / web / apps
	DecorAlways bool         `json:"decorAlways,omitempty"` // also on devices set to reduce motion
	// Days of server log files kept in <data>/logs (logs.go); 0 = 14.
	LogKeepDays int    `json:"logKeepDays,omitempty"`
	MinClient   string `json:"minClient,omitempty"`
	// Where lyrics are looked up online: "" = LRCLIB (lrclib.net), "off" = only
	// .lrc files and tags, or the address of another LRCLIB-compatible server
	// (LRCLIB is open source and can be self-hosted).
	LyricsSource string `json:"lyricsSource,omitempty"`
	// Full-screen lyrics on the web, with effect styles (all drawn in the browser): off, and which
	// styles listeners may pick (none listed = all of them).
	LyricsFullOff    bool     `json:"lyricsFullOff,omitempty"`
	LyricsFullStyles []string `json:"lyricsFullStyles,omitempty"`
	// Discord Rich Presence in the desktop app: "" = the built-in Delos application,
	// an Application ID of your own (its name and icon show on profiles), or "off".
	DiscordAppID string `json:"discordAppId,omitempty"`
	// Up to two buttons under the presence: "open" (this film / song on the web),
	// "web" (the web app), "get" (the project page to get Delos) or "none". Empty = open + get.
	DiscordButtons []string `json:"discordButtons,omitempty"`
	// The address the "open" / "web" buttons link to ("" = the address the app uses).
	DiscordURL string `json:"discordUrl,omitempty"`
	// Invite link to the community's Discord server, and whether users get a "Join" button.
	DiscordInvite   string `json:"discordInvite,omitempty"`
	DiscordInviteOn bool   `json:"discordInviteOn,omitempty"`
	// Discord webhooks (discord.go): named channel webhooks, and per event: on, which webhook,
	// a mention, its own text. New films: which libraries ("" = the shared ones that aren't
	// music) and how many quiet minutes before posting; disk: the free space that's "low".
	DiscordHooks     []DiscordHook           `json:"discordHooks,omitempty"`
	DiscordEvents    map[string]DiscordEvent `json:"discordEvents,omitempty"`
	DiscordAddedLibs []string                `json:"discordAddedLibs,omitempty"`
	DiscordMusicLibs []string                `json:"discordMusicLibs,omitempty"` // new songs from (none = main / shared music libraries)
	DiscordAddedWait int                     `json:"discordAddedWait,omitempty"`
	DiscordDiskGB    float64                 `json:"discordDiskGB,omitempty"`
	// FTP / FTPS (ftp.go): port (0 = off), passive port range "26490-26499" ("" = any),
	// address for PASV replies ("" = the one the client reached), clear-text FTP allowed.
	FTPPort     int    `json:"ftpPort,omitempty"`
	FTPPassive  string `json:"ftpPassive,omitempty"`
	FTPPublicIP string `json:"ftpPublicIp,omitempty"`
	FTPPlain    bool   `json:"ftpPlain,omitempty"`
	// uploading in the browser (upload.go), for admins and users with FTP "upload"; the largest file
	UploadOff   bool `json:"uploadOff,omitempty"`
	UploadMaxMB int  `json:"uploadMaxMB,omitempty"` // 0 = any size
	// Open house (guest.go): visitors who aren't signed in use the web app as GuestUser
	// (never an admin), until GuestUntil (unix seconds, 0 = until switched off).
	GuestOn    bool   `json:"guestOn,omitempty"`
	GuestUser  string `json:"guestUser,omitempty"`
	GuestUntil int64  `json:"guestUntil,omitempty"`
	// The web app's sign-in page (loginpage.go): empty = Delos's own motto / logo, latest-release links.
	LoginMotto     string                   `json:"loginMotto,omitempty"`
	LoginNotice    string                   `json:"loginNotice,omitempty"`
	LoginLogo      int64                    `json:"loginLogo,omitempty"` // when the admin's logo was uploaded (ms), 0 = none
	LoginLogoType  string                   `json:"loginLogoType,omitempty"`
	LoginDownloads map[string]LoginDownload `json:"loginDownloads,omitempty"`
	// Snapshots (backup.go): every N hours (0 = off), keep the newest N, where, with artwork.
	BackupEvery   int    `json:"backupEvery,omitempty"`
	BackupKeep    int    `json:"backupKeep,omitempty"`
	BackupDir     string `json:"backupDir,omitempty"`
	BackupArtwork bool   `json:"backupArtwork,omitempty"`
}

type SettingsStore struct {
	mu   sync.Mutex
	file string
	v    ServerSettings
}

func NewSettingsStore(dir string) *SettingsStore {
	st := &SettingsStore{file: filepath.Join(dir, "settings.json"), v: ServerSettings{AutoUpdate: true, ChatMaxMB: 25, ChatKeepDays: 30}}
	if b, err := os.ReadFile(st.file); err == nil {
		json.Unmarshal(b, &st.v)
	}
	return st
}

func (st *SettingsStore) Get() ServerSettings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.v
}

func (st *SettingsStore) Set(v ServerSettings) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.v = v
	b, _ := json.MarshalIndent(v, "", "  ")
	return os.WriteFile(st.file, b, 0o600)
}

// ---------------------------------------------------------------- admin API

func (s *Server) handleUpdateStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.updater.Status())
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if err := s.updater.Check(); err != nil {
		httpErr(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, s.updater.Status())
}

func (s *Server) handleUpdateInstall(w http.ResponseWriter, r *http.Request) {
	st := s.updater.Status()
	if !st.Available {
		httpErr(w, 400, "already up to date")
		return
	}
	errc := make(chan error, 1)
	go func() { errc <- s.updater.Install() }()
	select {
	case err := <-errc: // failed before restarting
		httpErr(w, 500, err.Error())
	case <-time.After(250 * time.Millisecond):
		// still downloading: report that it started; the dashboard polls /api/me until the new version answers
		writeJSON(w, 202, map[string]any{"ok": true, "installing": st.Latest.Version})
		go func() {
			if err := <-errc; err != nil {
				log.Printf("update failed: %v", err)
				s.updater.mu.Lock()
				s.updater.lastErr = err.Error()
				s.updater.mu.Unlock()
			}
		}()
	}
}

// POST /api/admin/settings — partial update: {"autoUpdate"?, "tmdbKey"?, "tmdbLang"?}
func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var b struct {
		AutoUpdate       *bool                    `json:"autoUpdate"`
		TMDBKey          *string                  `json:"tmdbKey"`
		TMDBLang         *string                  `json:"tmdbLang"`
		RTorrent         *string                  `json:"rtorrent"`
		UserLibRoot      *string                  `json:"userLibRoot"`
		MaxRemux         *int                     `json:"maxRemux"`
		MaxTranscode     *int                     `json:"maxTranscode"`
		MaxPerUser       *int                     `json:"maxPerUser"`
		SeedRatio        *float64                 `json:"seedRatio"`
		SeedHours        *float64                 `json:"seedHours"`
		SeedAction       *string                  `json:"seedAction"`
		SeedRules        *[]SeedRule              `json:"seedRules"`
		SeedOutside      *bool                    `json:"seedOutside"`
		ChatMaxMB        *int                     `json:"chatMaxMB"`
		ChatKeepDays     *int                     `json:"chatKeepDays"`
		Lyrics           *bool                    `json:"lyrics"`
		LyricsSource     *string                  `json:"lyricsSource"`
		LyricsFull       *bool                    `json:"lyricsFull"`
		LyricsFullStyles *[]string                `json:"lyricsFullStyles"`
		Trickplay        *bool                    `json:"trickplay"`
		Requests         *bool                    `json:"requests"`
		Trailers         *bool                    `json:"trailers"`
		TVCast           *bool                    `json:"tvCast"`
		TVConvert        *bool                    `json:"tvConvert"`
		TVHTTP           *bool                    `json:"tvHttp"`
		TVBase           *string                  `json:"tvBase"`
		MinClientOn      *bool                    `json:"minClientOn"`
		LogKeepDays      *int                     `json:"logKeepDays"`
		DecorOn          *bool                    `json:"decorOn"`
		SplashOn         *bool                    `json:"splashOn"`
		PlayerBgOn       *bool                    `json:"playerBgOn"`
		PublicPlaylists  *bool                    `json:"publicPlaylists"`
		PlayerBgMaxMB    *int                     `json:"playerBgMaxMB"`
		SplashWhere      *string                  `json:"splashWhere"`
		SplashFrom       *string                  `json:"splashFrom"`
		SplashList       *[]string                `json:"splashList"`
		SplashSecs       *int                     `json:"splashSecs"`
		SplashEvery      *string                  `json:"splashEvery"`
		SplashFilms      *bool                    `json:"splashFilms"`
		SplashIntros     *[]string                `json:"splashIntros"`
		Decor            *[]Decoration            `json:"decor"`
		DecorAmount      *string                  `json:"decorAmount"`
		DecorWhere       *string                  `json:"decorWhere"`
		DecorAlways      *bool                    `json:"decorAlways"`
		MinClient        *string                  `json:"minClient"`
		DiscordAppID     *string                  `json:"discordAppId"`
		DiscordButtons   *[]string                `json:"discordButtons"`
		DiscordURL       *string                  `json:"discordUrl"`
		DiscordInvite    *string                  `json:"discordInvite"`
		DiscordHooks     *[]DiscordHook           `json:"discordHooks"`
		DiscordEvents    *map[string]DiscordEvent `json:"discordEvents"`
		DiscordAddedLibs *[]string                `json:"discordAddedLibs"`
		DiscordMusicLibs *[]string                `json:"discordMusicLibs"`
		DiscordAddedWait *int                     `json:"discordAddedWait"`
		DiscordDiskGB    *float64                 `json:"discordDiskGB"`
		DiscordInviteOn  *bool                    `json:"discordInviteOn"`
		FTPPort          *int                     `json:"ftpPort"`
		FTPPassive       *string                  `json:"ftpPassive"`
		FTPPublicIP      *string                  `json:"ftpPublicIp"`
		FTPPlain         *bool                    `json:"ftpPlain"`
		UploadOn         *bool                    `json:"uploadOn"`
		UploadMaxMB      *int                     `json:"uploadMaxMB"`
		GuestOn          *bool                    `json:"guestOn"`
		GuestUser        *string                  `json:"guestUser"`
		GuestUntil       *int64                   `json:"guestUntil"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	cur := s.settings.Get()
	metaChanged := false
	if b.AutoUpdate != nil {
		cur.AutoUpdate = *b.AutoUpdate
	}
	if b.TMDBKey != nil && strings.TrimSpace(*b.TMDBKey) != cur.TMDBKey {
		cur.TMDBKey = strings.TrimSpace(*b.TMDBKey)
		metaChanged = true
	}
	if b.TMDBLang != nil && *b.TMDBLang != cur.TMDBLang {
		cur.TMDBLang = *b.TMDBLang
		metaChanged = true
	}
	if b.RTorrent != nil {
		cur.RTorrent = strings.TrimSpace(*b.RTorrent)
	}
	for _, v := range []struct {
		in  *int
		out *int
	}{{b.MaxRemux, &cur.MaxRemux}, {b.MaxTranscode, &cur.MaxTranscode}, {b.MaxPerUser, &cur.MaxPerUser}} {
		if v.in != nil {
			if *v.in < 0 || *v.in > 100 {
				httpErr(w, 400, "limits must be between 0 and 100")
				return
			}
			*v.out = *v.in
		}
	}
	if b.SeedRatio != nil {
		if *b.SeedRatio < 0 || *b.SeedRatio > 1000 {
			httpErr(w, 400, "seed ratio must be between 0 and 1000")
			return
		}
		cur.SeedRatio = *b.SeedRatio
	}
	if b.SeedHours != nil {
		if *b.SeedHours < 0 || *b.SeedHours > 24*365 {
			httpErr(w, 400, "seed time must be between 0 and 8760 hours")
			return
		}
		cur.SeedHours = *b.SeedHours
	}
	if b.SeedAction != nil {
		if *b.SeedAction != "" && *b.SeedAction != "stop" && *b.SeedAction != "remove" {
			httpErr(w, 400, `seed action must be "stop" or "remove"`)
			return
		}
		cur.SeedAction = *b.SeedAction
	}
	if b.SeedRules != nil {
		rules, err := cleanSeedRules(*b.SeedRules)
		if err != nil {
			httpErr(w, 400, err.Error())
			return
		}
		cur.SeedRules = rules
	}
	if b.SeedOutside != nil {
		cur.SeedOutside = *b.SeedOutside
	}
	if b.ChatMaxMB != nil {
		if *b.ChatMaxMB < 0 || *b.ChatMaxMB > 4096 {
			httpErr(w, 400, "attachment size must be between 0 and 4096 MB")
			return
		}
		cur.ChatMaxMB = *b.ChatMaxMB
	}
	if b.ChatKeepDays != nil {
		if *b.ChatKeepDays < 0 || *b.ChatKeepDays > 3650 {
			httpErr(w, 400, "days must be between 0 and 3650")
			return
		}
		cur.ChatKeepDays = *b.ChatKeepDays
	}
	if b.Lyrics != nil {
		cur.LyricsOff = !*b.Lyrics
	}
	if b.Trickplay != nil {
		cur.TrickplayOff = !*b.Trickplay
	}
	if b.Requests != nil {
		cur.RequestsOff = !*b.Requests
	}
	if b.Trailers != nil {
		cur.TrailersOff = !*b.Trailers
	}
	if b.TVCast != nil {
		cur.TVCastOff = !*b.TVCast
	}
	if b.TVConvert != nil {
		cur.TVConvertOff = !*b.TVConvert
	}
	if b.TVHTTP != nil {
		cur.TVHTTPSOnly = !*b.TVHTTP
	}
	if b.TVBase != nil {
		v := strings.TrimRight(strings.TrimSpace(*b.TVBase), "/")
		if v != "" && !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") {
			v = "http://" + v
		}
		cur.TVBase = v
	}
	if b.PublicPlaylists != nil {
		cur.PublicPlaylistsOff = !*b.PublicPlaylists
	}
	if b.PlayerBgOn != nil {
		cur.PlayerBgOff = !*b.PlayerBgOn
	}
	if b.PlayerBgMaxMB != nil {
		cur.PlayerBgMaxMB = playerBgMaxMB(*b.PlayerBgMaxMB)
	}
	if b.SplashOn != nil {
		cur.SplashOn = *b.SplashOn
	}
	if b.SplashWhere != nil {
		cur.SplashWhere = *b.SplashWhere
	}
	if b.SplashFrom != nil {
		cur.SplashFrom = *b.SplashFrom
	}
	if b.SplashList != nil {
		var keep []string
		seen := map[string]bool{}
		for _, k := range *b.SplashList {
			if strings.Count(k, ":") >= 2 && (k[0] == 'm' || k[0] == 's') && len(k) < 300 && !seen[k] && len(keep) < 500 {
				seen[k] = true
				keep = append(keep, k)
			}
		}
		cur.SplashList = keep
	}
	if b.SplashSecs != nil {
		cur.SplashSecs = splashSecs(*b.SplashSecs)
	}
	if b.SplashFilms != nil {
		cur.SplashNoFilms = !*b.SplashFilms
	}
	if b.SplashIntros != nil {
		cur.SplashIntros = cleanIntros(*b.SplashIntros)
	}
	if b.SplashEvery != nil {
		cur.SplashEvery = splashEvery(*b.SplashEvery)
	}
	if b.Decor != nil {
		list, err := checkDecor(*b.Decor)
		if err != nil {
			httpErr(w, 400, err.Error())
			return
		}
		cur.Decor = list
	}
	if b.DecorOn != nil {
		cur.DecorOn = *b.DecorOn
	}
	if b.DecorAlways != nil {
		cur.DecorAlways = *b.DecorAlways
	}
	if b.DecorWhere != nil {
		cur.DecorWhere = splashWhere(*b.DecorWhere)
	}
	if b.DecorAmount != nil {
		cur.DecorAmount = decorAmount(*b.DecorAmount)
	}
	if b.LogKeepDays != nil {
		if *b.LogKeepDays < 1 || *b.LogKeepDays > 3650 {
			httpErr(w, 400, "keep the logs 1–3650 days")
			return
		}
		cur.LogKeepDays = *b.LogKeepDays
	}
	if b.MinClient != nil || b.MinClientOn != nil {
		v, on := cur.MinClient, cur.MinClientOn
		if b.MinClient != nil {
			v = strings.TrimPrefix(strings.TrimSpace(*b.MinClient), "v")
		}
		if b.MinClientOn != nil {
			on = *b.MinClientOn
		}
		if err := checkMinClient(v, on); err != nil {
			httpErr(w, 400, err.Error())
			return
		}
		cur.MinClient, cur.MinClientOn = v, on
	}
	if b.LyricsFull != nil {
		cur.LyricsFullOff = !*b.LyricsFull
	}
	if b.LyricsFullStyles != nil {
		var ok []string
		for _, v := range *b.LyricsFullStyles {
			if lyricStyles[v] {
				ok = append(ok, v)
			}
		}
		cur.LyricsFullStyles = ok
	}
	if b.LyricsSource != nil {
		v := strings.TrimRight(strings.TrimSpace(*b.LyricsSource), "/")
		if strings.EqualFold(v, "https://lrclib.net") || strings.EqualFold(v, "lrclib") {
			v = ""
		}
		if v != "" && v != "off" && !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") {
			httpErr(w, 400, `lyrics source must be empty (LRCLIB), "off" or an http(s) address`)
			return
		}
		cur.LyricsSource = v
	}
	if b.DiscordAppID != nil {
		v := strings.ToLower(strings.TrimSpace(*b.DiscordAppID))
		if !discordAppIDRe.MatchString(v) {
			httpErr(w, 400, `Discord Application ID: the number from the Developer Portal (17–20 digits), empty for Delos, or "off"`)
			return
		}
		cur.DiscordAppID = v
	}
	if b.DiscordButtons != nil {
		bs := *b.DiscordButtons
		if len(bs) > 2 {
			httpErr(w, 400, "Discord shows at most two buttons")
			return
		}
		for _, x := range bs {
			if x != "open" && x != "web" && x != "get" && x != "join" && x != "none" {
				httpErr(w, 400, `a Discord button is "open", "web", "get", "join" or "none"`)
				return
			}
		}
		cur.DiscordButtons = bs
	}
	if b.DiscordURL != nil {
		v := strings.TrimSpace(*b.DiscordURL)
		if v != "" {
			u, err := url.Parse(v)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(v) > 300 {
				httpErr(w, 400, "the link address must be like https://media.example.com:26480/")
				return
			}
			if !strings.HasSuffix(v, "/") {
				v += "/"
			}
		}
		cur.DiscordURL = v
	}
	if b.DiscordHooks != nil || b.DiscordEvents != nil {
		hooks, events := cur.DiscordHooks, cur.DiscordEvents
		if b.DiscordHooks != nil {
			hooks = *b.DiscordHooks
		}
		if b.DiscordEvents != nil {
			events = *b.DiscordEvents
		}
		h, e, err := cleanDiscord(hooks, events)
		if err != nil {
			httpErr(w, 400, err.Error())
			return
		}
		cur.DiscordHooks, cur.DiscordEvents = h, e
	}
	if b.DiscordAddedLibs != nil {
		ids := []string{}
		for _, id := range *b.DiscordAddedLibs {
			if _, ok := s.libs.Get(id); ok {
				ids = append(ids, id)
			}
		}
		cur.DiscordAddedLibs = ids
	}
	if b.DiscordMusicLibs != nil {
		ids := []string{}
		for _, id := range *b.DiscordMusicLibs {
			if _, ok := s.libs.Get(id); ok {
				ids = append(ids, id)
			}
		}
		cur.DiscordMusicLibs = ids
	}
	if b.DiscordAddedWait != nil {
		if *b.DiscordAddedWait < 0 || *b.DiscordAddedWait > 24*60 {
			httpErr(w, 400, "wait 0–1440 minutes")
			return
		}
		cur.DiscordAddedWait = *b.DiscordAddedWait
	}
	if b.DiscordDiskGB != nil {
		if *b.DiscordDiskGB < 0 || *b.DiscordDiskGB > 100000 {
			httpErr(w, 400, "disk: 0–100000 GB")
			return
		}
		cur.DiscordDiskGB = *b.DiscordDiskGB
	}
	if b.DiscordInvite != nil {
		v := strings.TrimSpace(*b.DiscordInvite)
		if v != "" && !discordInviteRe.MatchString(v) {
			httpErr(w, 400, "invite link: like https://discord.gg/abc123 (Server settings → Invites in Discord)")
			return
		}
		cur.DiscordInvite = v
	}
	if b.DiscordInviteOn != nil {
		cur.DiscordInviteOn = *b.DiscordInviteOn
	}
	if cur.DiscordInviteOn && cur.DiscordInvite == "" {
		httpErr(w, 400, "add the invite link first")
		return
	}
	if b.UploadOn != nil {
		cur.UploadOff = !*b.UploadOn
	}
	if b.UploadMaxMB != nil {
		cur.UploadMaxMB = max(0, *b.UploadMaxMB)
	}
	if b.FTPPort != nil {
		if p := *b.FTPPort; p != 0 && (p < 1024 || p > 65535) {
			httpErr(w, 400, "FTP port: 1024–65535, or 0 to turn FTP off")
			return
		}
		cur.FTPPort = *b.FTPPort
	}
	if b.FTPPassive != nil {
		v := strings.ReplaceAll(strings.TrimSpace(*b.FTPPassive), " ", "")
		if lo, _ := parsePortRange(v); v != "" && lo == 0 {
			httpErr(w, 400, "passive ports: a range like 26490-26499 (1024–65535, at most 1000 ports), or empty for any")
			return
		}
		cur.FTPPassive = v
	}
	if b.FTPPublicIP != nil {
		v := strings.TrimSpace(*b.FTPPublicIP)
		if v != "" && net.ParseIP(v).To4() == nil {
			httpErr(w, 400, "public IP: an IPv4 address like 203.0.113.5, or empty")
			return
		}
		cur.FTPPublicIP = v
	}
	if b.FTPPlain != nil {
		cur.FTPPlain = *b.FTPPlain
	}
	if b.GuestUser != nil {
		v := strings.TrimSpace(*b.GuestUser)
		if v != "" && !s.users.Exists(v) {
			httpErr(w, 400, "no account named "+v)
			return
		}
		if v != "" && s.users.IsAdmin(v) {
			httpErr(w, 400, "guests can't use an admin account — pick or add an ordinary one")
			return
		}
		cur.GuestUser = v
	}
	if b.GuestUntil != nil {
		if *b.GuestUntil < 0 {
			httpErr(w, 400, "bad end time")
			return
		}
		if *b.GuestUntil > 0 && *b.GuestUntil <= time.Now().Unix() {
			httpErr(w, 400, "the end time has already passed")
			return
		}
		cur.GuestUntil = *b.GuestUntil
	}
	if b.GuestOn != nil {
		cur.GuestOn = *b.GuestOn
	}
	if cur.GuestOn && cur.GuestUser == "" {
		httpErr(w, 400, "pick the account guests use first")
		return
	}
	if b.UserLibRoot != nil {
		v := strings.TrimSpace(*b.UserLibRoot)
		if v != "" {
			abs, err := filepath.Abs(expandHome(v))
			if err != nil {
				httpErr(w, 400, "invalid folder")
				return
			}
			if err := os.MkdirAll(abs, 0o755); err != nil {
				httpErr(w, 400, "cannot create "+abs+": "+err.Error())
				return
			}
			v = abs
		}
		cur.UserLibRoot = v
	}
	if err := s.settings.Set(cur); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	if metaChanged {
		go s.index.RefreshAllMetadata(b.TMDBLang != nil)
	}
	if b.FTPPort != nil {
		s.ftp.Apply()
	}
	writeJSON(w, 200, s.adminSettings())
}

func (s *Server) adminSettings() map[string]any {
	cur := s.settings.Get()
	return map[string]any{"autoUpdate": cur.AutoUpdate, "tmdbKeySet": cur.TMDBKey != "", "tmdbLang": cur.TMDBLang, "rtorrent": cur.RTorrent, "userLibRoot": s.userLibRoot(),
		"seed": s.seedSettings(),
		"features": map[string]any{"lyrics": !cur.LyricsOff, "lyricsSource": cur.LyricsSource, "lyricsFull": !cur.LyricsFullOff, "lyricsFullStyles": cur.LyricsFullStyles, "trickplay": !cur.TrickplayOff, "requests": !cur.RequestsOff, "trailers": !cur.TrailersOff,
			"tvCast": !cur.TVCastOff, "tvConvert": !cur.TVConvertOff, "tvHttp": !cur.TVHTTPSOnly, "tvBase": cur.TVBase, "publicPlaylists": !cur.PublicPlaylistsOff},
		"chat": map[string]any{"maxMB": cur.ChatMaxMB, "keepDays": cur.ChatKeepDays, "usedBytes": s.chat.filesSize()}, "streams": s.streamUsage(), "update": s.updater.Status(),
		"discord": s.discordConfig(), "ftp": s.ftp.Status(), "upload": map[string]any{"on": !cur.UploadOff, "maxMB": cur.UploadMaxMB}, "guest": s.guestStatus(), "minClient": s.minClientStatus(), "decor": s.decorAdmin(), "splash": s.splashAdmin(), "playerBg": map[string]any{"on": !cur.PlayerBgOff, "maxMB": playerBgMaxMB(cur.PlayerBgMaxMB)},
		"webhooks": s.webhookSettings()}
}

// discordConfig: what the desktop app needs for Rich Presence (also in /api/me).
func (s *Server) discordConfig() map[string]any {
	cur := s.settings.Get()
	buttons := cur.DiscordButtons
	if len(buttons) == 0 {
		buttons = []string{"open", "get"}
	}
	if cur.DiscordInvite == "" { // "Join our Discord" needs a link
		for i, b := range buttons {
			if b == "join" {
				buttons[i] = "none"
			}
		}
	}
	repo := cmp.Or(os.Getenv("STREAMMKV_UPDATE_REPO"), "un4ckn0wl3z/delos")
	return map[string]any{"appId": cur.DiscordAppID, "buttons": buttons, "url": cur.DiscordURL, "getUrl": "https://github.com/" + repo,
		"invite": cur.DiscordInvite, "inviteOn": cur.DiscordInviteOn}
}

var discordInviteRe = regexp.MustCompile(`^https://(discord\.gg/|(www\.)?discord(app)?\.com/invite/)[A-Za-z0-9-]{2,64}/?$`)

// discordInvite: the link for the "Join our Discord" button ("" = no button).
func (s *Server) discordInvite() string {
	if st := s.settings.Get(); st.DiscordInviteOn {
		return st.DiscordInvite
	}
	return ""
}

var discordAppIDRe = regexp.MustCompile(`^(|off|[0-9]{17,20})$`)

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.adminSettings())
}
