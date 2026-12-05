package main

import (
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The sign-in page of the web app: a logo, a motto, a notice from the admin for people who
// aren't signed in, the apps to download and the server's version. Everything but the version
// is set in Admin → Settings → Sign-in page; empty means Delos's own logo and motto, and the
// download links of the latest release.

const defaultMotto = "🌙 Artemis for films · ☀️ Apollo for music"

type LoginDownload struct {
	URL  string `json:"url,omitempty"`  // "" = the latest release's file
	Hide bool   `json:"hide,omitempty"` // don't offer this one
}

type loginPlatform struct {
	ID, Label, Icon, Asset, Hint string
}

// what the release has for each platform (file names without the version, see release.yml)
var loginPlatforms = []loginPlatform{
	{"android", "Android", "🤖", "streammkv-android-arm64-v8a.apk", "APK for most phones (arm64)"},
	{"ios", "iPhone / iPad", "📱", "streammkv-ios.ipa", "IPA to sideload (AltStore, Sideloadly)"},
	{"windows", "Windows", "🪟", "streammkv-windows-x64.zip", "zip — unpack and run Delos.exe"},
	{"macos", "macOS", "🍎", "streammkv-macos.zip", "zip — unpack and open the app"},
	{"linux", "Linux", "🐧", "streammkv-linux-x64.tar.gz", "tar.gz for x64"},
}

func releaseRepo() string {
	if repo := os.Getenv("STREAMMKV_UPDATE_REPO"); repo != "" {
		return repo
	}
	return "un4ckn0wl3z/delos"
}

func latestDownload(asset string) string {
	return "https://github.com/" + releaseRepo() + "/releases/latest/download/" + asset
}

func (s *Server) loginLogoPath() string { return filepath.Join(s.cfg.DataDir, "login-logo") }

func (s *Server) loginPageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/loginpage", s.handleLoginPage) // public: shown before signing in
	mux.HandleFunc("GET /api/loginpage/logo", s.handleLoginLogo)
	mux.HandleFunc("GET /api/admin/loginpage", s.adminOnly(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.loginPageAdmin()) }))
	mux.HandleFunc("POST /api/admin/loginpage", s.adminOnly(s.handleLoginPageSet))
	mux.HandleFunc("POST /api/admin/loginpage/logo", s.adminOnly(s.handleLoginLogoSet))
	mux.HandleFunc("DELETE /api/admin/loginpage/logo", s.adminOnly(s.handleLoginLogoDelete))
}

func (s *Server) loginLogoURL(st ServerSettings) string {
	if st.LoginLogo == 0 {
		return "icon-192.png"
	}
	return "api/loginpage/logo?v=" + strconv.FormatInt(st.LoginLogo, 10)
}

func (s *Server) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	st := s.settings.Get()
	downloads := []map[string]string{}
	for _, p := range loginPlatforms {
		d := st.LoginDownloads[p.ID]
		if d.Hide {
			continue
		}
		u := d.URL
		if u == "" {
			u = latestDownload(p.Asset)
		}
		downloads = append(downloads, map[string]string{"id": p.ID, "label": p.Label, "icon": p.Icon, "url": u, "hint": p.Hint})
	}
	motto := st.LoginMotto
	if motto == "" {
		motto = defaultMotto
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, 200, map[string]any{
		"version": version, "motto": motto, "notice": st.LoginNotice, "logo": s.loginLogoURL(st),
		"downloads": downloads, "releases": "https://github.com/" + releaseRepo() + "/releases/latest",
	})
}

func (s *Server) loginPageAdmin() map[string]any {
	st := s.settings.Get()
	plats := []map[string]any{}
	for _, p := range loginPlatforms {
		d := st.LoginDownloads[p.ID]
		plats = append(plats, map[string]any{"id": p.ID, "label": p.Label, "icon": p.Icon, "url": d.URL, "hide": d.Hide, "latest": latestDownload(p.Asset)})
	}
	return map[string]any{"motto": st.LoginMotto, "defaultMotto": defaultMotto, "notice": st.LoginNotice,
		"logo": s.loginLogoURL(st), "customLogo": st.LoginLogo != 0, "downloads": plats, "version": version}
}

func (s *Server) handleLoginPageSet(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Motto     *string                  `json:"motto"`
		Notice    *string                  `json:"notice"`
		Downloads map[string]LoginDownload `json:"downloads"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	st := s.settings.Get()
	if b.Motto != nil {
		m := strings.TrimSpace(*b.Motto)
		if utf8.RuneCountInString(m) > 200 {
			httpErr(w, 400, "the motto can be up to 200 characters")
			return
		}
		st.LoginMotto = m
	}
	if b.Notice != nil {
		n := strings.TrimSpace(*b.Notice)
		if utf8.RuneCountInString(n) > 2000 {
			httpErr(w, 400, "the notice can be up to 2000 characters")
			return
		}
		st.LoginNotice = n
	}
	if b.Downloads != nil {
		dl := map[string]LoginDownload{}
		for _, p := range loginPlatforms {
			d := b.Downloads[p.ID]
			d.URL = strings.TrimSpace(d.URL)
			if d.URL != "" {
				if u, err := url.Parse(d.URL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
					httpErr(w, 400, p.Label+": the link must start with https:// (or leave it empty for the latest release)")
					return
				}
			}
			if d.URL != "" || d.Hide {
				dl[p.ID] = d
			}
		}
		st.LoginDownloads = dl
	}
	if err := s.settings.Set(st); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, s.loginPageAdmin())
}

var logoTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

func (s *Server) handleLoginLogo(w http.ResponseWriter, r *http.Request) {
	st := s.settings.Get()
	if st.LoginLogo == 0 || !logoTypes[st.LoginLogoType] {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(s.loginLogoPath())
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	fi, _ := f.Stat()
	w.Header().Set("Content-Type", st.LoginLogoType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Query().Get("v") != "" { // URLs carry ?v=<when it was uploaded>
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

// POST /api/admin/loginpage/logo — a PNG, JPEG, GIF or WebP as the body (up to 2 MB)
func (s *Server) handleLoginLogoSet(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if err != nil {
		httpErr(w, 413, "the logo can be up to 2 MB")
		return
	}
	ct := http.DetectContentType(data)
	if !logoTypes[ct] {
		httpErr(w, 400, "the logo must be a PNG, JPEG, GIF or WebP picture")
		return
	}
	tmp := s.loginLogoPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	if err := os.Rename(tmp, s.loginLogoPath()); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	st := s.settings.Get()
	st.LoginLogo, st.LoginLogoType = time.Now().UnixMilli(), ct
	if err := s.settings.Set(st); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	log.Printf("sign-in page: %s set a new logo (%s, %d bytes)", userOf(r), ct, len(data))
	writeJSON(w, 200, s.loginPageAdmin())
}

func (s *Server) handleLoginLogoDelete(w http.ResponseWriter, r *http.Request) {
	st := s.settings.Get()
	st.LoginLogo, st.LoginLogoType = 0, ""
	if err := s.settings.Set(st); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	os.Remove(s.loginLogoPath())
	writeJSON(w, 200, s.loginPageAdmin())
}
