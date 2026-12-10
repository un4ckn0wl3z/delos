package main

// The oldest app this server talks to (/admin → Settings → Oldest app allowed). An older app
// gets 426 Upgrade Required with a message saying what to do — apps from before this feature
// show that message as it is; newer ones put up an "Update Delos" screen. A web page reports the
// server's version from when it was loaded, so an old open tab is just told to reload.
// Requests that don't say what they are (players, TVs, Delos Bridge, scripts) aren't affected.

import (
	"errors"
	"net/http"
	"regexp"
	"sort"
	"time"
)

var reMinClient = regexp.MustCompile(`^\d{1,4}(\.\d{1,4}){0,2}$`)

// checkMinClient: v can be turned on (a version no newer than this server's: apps that new exist).
func checkMinClient(v string, on bool) error {
	if v == "" {
		if on {
			return errors.New("give the oldest app version allowed, like 2.9.0")
		}
		return nil
	}
	if !reMinClient.MatchString(v) {
		return errors.New("the oldest app version looks like 2.9.0")
	}
	if version != "dev" && newerThan(v, version) {
		return errors.New("that's newer than this server (" + version + ") — no app that new exists yet")
	}
	return nil
}

// refuseOldClient answers 426 (and true) when r comes from an app or page older than allowed.
func (s *Server) refuseOldClient(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("X-Delos-Client") == "" {
		return false
	}
	st := s.settings.Get()
	if !st.MinClientOn || st.MinClient == "" {
		return false
	}
	ci := clientOf(r)
	if ci.Version == "" || ci.Version == "dev" || !newerThan(st.MinClient, ci.Version) {
		return false
	}
	msg := "This Delos server needs the app " + st.MinClient + " or newer — you have " + ci.Version +
		". Update the app (Settings → Check for app updates, or get it from github.com/un4ckn0wl3z/delos/releases)."
	if ci.Kind == "web" {
		msg = "Delos was updated — reload this page."
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusUpgradeRequired, map[string]any{"error": msg, "minVersion": st.MinClient, "yourVersion": ci.Version, "kind": ci.Kind})
	return true
}

// minClientStatus for /admin: the setting, and the apps used lately (to see who an oldest
// version would leave out).
func (s *Server) minClientStatus() map[string]any {
	st := s.settings.Get()
	type app struct {
		User    string `json:"user"`
		Label   string `json:"label"`
		Version string `json:"version"`
		Last    int64  `json:"last"`
	}
	var apps []app
	since := time.Now().Add(-60 * 24 * time.Hour).Unix()
	s.clients.mu.Lock()
	for user, m := range s.clients.by {
		for _, c := range m {
			if c.Kind == "app" && c.Version != "" && c.Version != "dev" && c.Last >= since {
				apps = append(apps, app{user, c.Label(), c.Version, c.Last})
			}
		}
	}
	s.clients.mu.Unlock()
	sort.Slice(apps, func(i, j int) bool {
		if apps[i].Version != apps[j].Version {
			return newerThan(apps[j].Version, apps[i].Version)
		}
		return apps[i].Last > apps[j].Last
	})
	return map[string]any{"on": st.MinClientOn, "version": st.MinClient, "server": version, "apps": apps}
}
