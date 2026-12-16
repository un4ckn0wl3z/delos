package main

// Play on a TV straight from a phone (or from the web through Delos Bridge), with no PC at
// home: the phone tells the TV's DLNA player to fetch a file from this server. The TV doesn't
// get the user's session but a TV token (?tvt=…):
//
//   - one file only (the path it was made for), for a few hours;
//   - read-only: the file as it is (/api/raw), or the light stream that only turns sound the TV
//     can't play into AC3 (/api/stream with v=copy) — never re-encoding or subtitle burn-in;
//   - void as soon as the user changes password / is signed out everywhere.
//
// Admins can switch it off (Play on… then only goes through a PC at home), and separately
// switch off the AC3 stream for it (then only files a TV plays as they are can be sent).

import (
	"crypto/hmac"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const tvTokenTTL = 12 * time.Hour

func (s *Server) tvCastRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/tvtoken", s.auth(s.handleTVToken))
}

// makeTVToken signs "tv|exp|gen|user|path".
func (s *Server) makeTVToken(user string, gen int, path string, exp time.Time) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte("tv|" + strconv.FormatInt(exp.Unix(), 10) + "|" + strconv.Itoa(gen) + "|" + user + "|" + path))
	return payload + "." + s.sign(payload)
}

// parseTVToken returns the user and file of a valid, unexpired TV token.
func (s *Server) parseTVToken(tok string) (user, path string, ok bool) {
	payload, sig, found := strings.Cut(tok, ".")
	if !found || !hmac.Equal([]byte(sig), []byte(s.sign(payload))) {
		return "", "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", "", false
	}
	parts := strings.SplitN(string(raw), "|", 5) // the path may hold '|'
	if len(parts) != 5 || parts[0] != "tv" {
		return "", "", false
	}
	exp, err1 := strconv.ParseInt(parts[1], 10, 64)
	gen, err2 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || time.Now().Unix() >= exp {
		return "", "", false
	}
	if _, valid := s.users.Valid(parts[3], gen); !valid {
		return "", "", false
	}
	return parts[3], parts[4], true
}

// tvTokenUser: the user a TV plays for, when this request is one a TV token allows.
func (s *Server) tvTokenUser(r *http.Request, tok string) (string, bool) {
	st := s.settings.Get()
	if st.TVCastOff {
		return "", false
	}
	q := r.URL.Query()
	switch r.URL.Path {
	case "/api/raw":
	case "/api/stream":
		// only the light stream: video copied, sound to AC3
		if st.TVConvertOff || q.Get("v") != "copy" || q.Has("burn") || q.Has("maxh") {
			return "", false
		}
	default:
		return "", false
	}
	user, path, ok := s.parseTVToken(tok)
	if !ok || q.Get("path") != path || !s.canOpen(user, path) {
		return "", false
	}
	return user, true
}

// POST /api/tvtoken {path} → {token, exp} — for the TV the user plays [path] on.
// {paths: [...]} → {tokens: {path: token}, exp}: the songs a TV plays one after the other
// (Delos Bridge moves on by itself); files the user can't open are left out.
func (s *Server) handleTVToken(w http.ResponseWriter, r *http.Request) {
	st := s.settings.Get()
	if st.TVCastOff {
		httpErr(w, http.StatusForbidden, "playing on a TV straight from a phone is off on this server — use a PC at home")
		return
	}
	var b struct {
		Path  string
		Paths []string
	}
	if !decodeJSONMax(w, r, &b, 512<<10) {
		return
	}
	me := userOf(r)
	if len(b.Paths) > 0 {
		if len(b.Paths) > 500 {
			httpErr(w, 400, "at most 500 files")
			return
		}
		gen, ok := s.users.GenOf(me)
		if !ok {
			httpErr(w, http.StatusForbidden, "no such user")
			return
		}
		exp := time.Now().Add(tvTokenTTL)
		out := map[string]string{}
		for _, p := range b.Paths {
			if p != "" && out[p] == "" && s.canOpen(me, p) {
				out[p] = s.makeTVToken(me, gen, p, exp)
			}
		}
		writeJSON(w, 200, map[string]any{"tokens": out, "exp": exp.Unix(), "convert": !st.TVConvertOff, "base": s.tvBase(r)})
		return
	}
	if b.Path == "" || !s.canOpen(me, b.Path) {
		httpErr(w, http.StatusForbidden, "can't open that file")
		return
	}
	gen, ok := s.users.GenOf(me)
	if !ok {
		httpErr(w, http.StatusForbidden, "no such user")
		return
	}
	exp := time.Now().Add(tvTokenTTL)
	writeJSON(w, 200, map[string]any{"token": s.makeTVToken(me, gen, b.Path, exp), "exp": exp.Unix(), "convert": !st.TVConvertOff, "base": s.tvBase(r)})
}

// tvBase: where the TV fetches the file from, when it isn't where the phone talks to the server.
// Many TVs' players (LG's among them) can't open https links — "716 Resource not found" — so with
// https on, TVs get plain http on the same port (served there too, tls.go), unless an admin says
// otherwise. "" = the phone's own address.
func (s *Server) tvBase(r *http.Request) string {
	st := s.settings.Get()
	if st.TVBase != "" {
		return st.TVBase
	}
	if st.TVHTTPSOnly || !secureReq(r) || r.Host == "" {
		return ""
	}
	return "http://" + r.Host
}
