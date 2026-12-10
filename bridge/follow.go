package main

// What the user plays on their other devices (the phone, a TV one of them drives, another
// computer) shows on Discord here too, when nothing plays on this computer: the paired page
// gives the bridge an address on its own server, with a token that can read only that
// (GET /api/presence/mine?discord=1&pt=…, see presence_mine.go on the server), and the bridge
// asks it every few seconds — so it keeps working with no Delos tab open.

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"
)

var followEvery = 15 * time.Second

func follow(st *Store, pres *Presence, stop <-chan struct{}) {
	hc := &http.Client{Timeout: 10 * time.Second}
	bad := map[string]bool{} // logged once
	var mu sync.Mutex
	tick := time.NewTicker(followEvery)
	defer tick.Stop()
	for {
		var wg sync.WaitGroup
		for o, f := range st.Follows() {
			wg.Add(1)
			go func(o string, f Follow) {
				defer wg.Done()
				act, err := readRemote(hc, f.URL)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					if !bad[o] {
						log.Printf("%s: what you play elsewhere: %v", o, err)
						bad[o] = true
					}
					if err == errSignedOut {
						st.SetFollow(o, Follow{})
						pres.SetRemote(o, "", nil)
					}
					return // a server that doesn't answer: what it said last fades out (sourceTTL)
				}
				bad[o] = false
				pres.SetRemote(o, f.ClientID, act)
			}(o, f)
		}
		wg.Wait()
		// sites no longer followed
		follows := st.Follows()
		pres.mu.Lock()
		var gone []string
		for o := range pres.remote {
			if _, ok := follows[o]; !ok {
				gone = append(gone, o)
			}
		}
		pres.mu.Unlock()
		for _, o := range gone {
			pres.SetRemote(o, "", nil)
		}
		select {
		case <-stop:
			return
		case <-tick.C:
		}
	}
}

type remoteErr string

func (e remoteErr) Error() string { return string(e) }

const errSignedOut = remoteErr("signed out (the password changed, or the token ran out) — open Delos in the browser again")

// readRemote: the Discord activity for what the user plays elsewhere (nil = nothing).
func readRemote(hc *http.Client, u string) (json.RawMessage, error) {
	// leave out this computer: the desktop app here shows what it plays itself
	if x, err := url.Parse(u); err == nil {
		if h, _ := os.Hostname(); h != "" {
			q := x.Query()
			q.Set("host", h)
			x.RawQuery = q.Encode()
			u = x.String()
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "delos-bridge/"+version)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 {
		return nil, errSignedOut
	}
	if resp.StatusCode != 200 {
		return nil, remoteErr("the server answered " + resp.Status)
	}
	var b struct {
		Discord    json.RawMessage `json:"discord"`
		DiscordOff bool            `json:"discordOff"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&b); err != nil {
		return nil, err
	}
	if b.DiscordOff || len(b.Discord) == 0 || string(b.Discord) == "null" || b.Discord[0] != '{' {
		return nil, nil
	}
	return b.Discord, nil
}
