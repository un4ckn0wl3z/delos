package main

// What the user plays on their other devices, for their own Discord status: the desktop app
// shows it when nothing plays on that computer, and so does Delos Bridge (which has no session,
// so it gets a presence token: it can read this and nothing else).

import (
	"crypto/hmac"
	"encoding/base64"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const presenceTokenTTL = 90 * 24 * time.Hour

// GET /api/presence/mine?device=<id>&host=<computer> → {activity, client} — what the user
// plays now on any device but that one / that computer (null = nothing). Also with ?pt=<presence token>.
func (s *Server) handlePresenceMine(w http.ResponseWriter, r *http.Request) {
	me := userOf(r)
	c := s.chat
	c.pmu.Lock()
	var act *Activity
	client := ""
	if p := c.pres[me]; p != nil && c.online(me) {
		if a, cl, _ := p.pick(r.URL.Query().Get("device"), r.URL.Query().Get("host"), time.Now().Unix()); a != nil {
			x := *a
			act, client = &x, cl
		}
	}
	c.pmu.Unlock()
	out := map[string]any{"activity": act, "client": client}
	// ?discord=1: also as a Discord activity, ready to show (Delos Bridge passes it on as it is)
	if r.URL.Query().Get("discord") == "1" {
		cfg := s.discordConfig()
		out["discordOff"] = cfg["appId"] == "off"
		if act != nil {
			out["discord"] = s.discordActivity(act, r.URL.Query().Get("web"))
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, out)
}

const discordLogo = "https://raw.githubusercontent.com/un4ckn0wl3z/delos/main/app/assets/icon.png"

// discordActivity: a as Discord shows it — the same as the apps make (app/lib/discord.dart,
// web/app.js discordActivity). web: the address of the web app, for the "open" button.
func (s *Server) discordActivity(a *Activity, web string) map[string]any {
	music := a.Kind == "music"
	playing := a.Playing == nil || *a.Playing
	text := func(v, fb string) string {
		v = strings.TrimSpace(v)
		if len([]rune(v)) < 2 {
			if len(fb) >= 2 {
				v = fb
			} else {
				v += "  "
			}
		}
		if r := []rune(v); len(r) > 128 {
			v = string(r[:127]) + "…"
		}
		return v
	}
	title := text(a.Title, map[bool]string{true: "Music", false: "A film"}[music])
	o := map[string]any{"type": map[bool]int{true: 2, false: 3}[music], "status_display_type": 2, "details": title}
	var state []string
	if a.Sub != "" {
		state = append(state, a.Sub)
	}
	if !playing {
		state = append(state, "Paused")
	}
	if len(state) > 0 {
		o["state"] = text(strings.Join(state, " · "), "")
	}
	if playing && a.At > 0 {
		start := (a.At - int64(a.Pos)) * 1000
		ts := map[string]any{"start": start}
		if a.Dur > 0 {
			ts["end"] = start + int64(a.Dur*1000)
		}
		o["timestamps"] = ts
	}
	if strings.HasPrefix(a.Image, "https://") { // covers on this server need a login
		o["assets"] = map[string]any{"large_image": a.Image, "large_text": text(title, "Delos"), "small_image": discordLogo, "small_text": "Delos"}
	} else {
		o["assets"] = map[string]any{"large_image": discordLogo, "large_text": "Delos"}
	}
	cfg := s.discordConfig()
	if u, _ := cfg["url"].(string); u != "" {
		web = u
	}
	if web != "" && !strings.HasSuffix(web, "/") {
		web += "/"
	}
	var buttons []map[string]string
	add := func(label, u string) {
		if len(buttons) >= 2 || len(u) > 512 || !(strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")) {
			return
		}
		for _, b := range buttons {
			if b["url"] == u {
				return
			}
		}
		buttons = append(buttons, map[string]string{"label": label, "url": u})
	}
	bs, _ := cfg["buttons"].([]string)
	for _, b := range bs {
		switch b {
		case "open":
			if a.Path != "" && web != "" {
				add(map[bool]string{true: "Listen on Delos", false: "Watch on Delos"}[music], web+"#/open/"+strings.ReplaceAll(url.QueryEscape(a.Path), "+", "%20"))
			} else if web != "" {
				add("Visit Delos", web)
			}
		case "web":
			if web != "" {
				add("Visit Delos", web)
			}
		case "get":
			u, _ := cfg["getUrl"].(string)
			add("Get Delos", u)
		case "join":
			if s.discordInvite() != "" {
				add("Join our Discord", s.discordInvite())
			}
		}
	}
	if len(buttons) > 0 {
		o["buttons"] = buttons
	}
	return o
}

// POST /api/presence/token → {token, exp}: lets Delos Bridge read /api/presence/mine (only that),
// for 90 days or until the password changes / the user is signed out everywhere.
func (s *Server) handlePresenceToken(w http.ResponseWriter, r *http.Request) {
	me := userOf(r)
	gen, ok := s.users.GenOf(me)
	if !ok {
		httpErr(w, http.StatusForbidden, "no such user")
		return
	}
	exp := time.Now().Add(presenceTokenTTL)
	writeJSON(w, 200, map[string]any{"token": s.makePresenceToken(me, gen, exp), "exp": exp.Unix()})
}

// makePresenceToken signs "pt|exp|gen|user".
func (s *Server) makePresenceToken(user string, gen int, exp time.Time) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte("pt|" + strconv.FormatInt(exp.Unix(), 10) + "|" + strconv.Itoa(gen) + "|" + user))
	return payload + "." + s.sign(payload)
}

// presenceTokenUser: the user of a valid presence token, for GET /api/presence/mine only.
func (s *Server) presenceTokenUser(r *http.Request, tok string) (string, bool) {
	if r.Method != "GET" || r.URL.Path != "/api/presence/mine" {
		return "", false
	}
	payload, sig, found := strings.Cut(tok, ".")
	if !found || !hmac.Equal([]byte(sig), []byte(s.sign(payload))) {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", false
	}
	parts := strings.SplitN(string(raw), "|", 4)
	if len(parts) != 4 || parts[0] != "pt" {
		return "", false
	}
	exp, err1 := strconv.ParseInt(parts[1], 10, 64)
	gen, err2 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || time.Now().Unix() >= exp {
		return "", false
	}
	if _, valid := s.users.Valid(parts[3], gen); !valid {
		return "", false
	}
	return parts[3], true
}
