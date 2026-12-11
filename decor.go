package main

// Seasonal decorations on the web app (web/app.js: DECOR) and the apps (app/lib/decor.dart):
// snow at Christmas, fireworks at New Year, ghosts at Halloween… and the logo dressed to match.
// /admin turns each one on, sets its dates and where; the browser / app draws it (nothing on
// the server), never over the player, and each viewer can hide it.

import (
	"errors"
	"regexp"
)

type Decoration struct {
	ID   string `json:"id"`
	On   bool   `json:"on"`
	From string `json:"from"` // "MM-DD" every year, or "YYYY-MM-DD" once
	To   string `json:"to"`
}

type decorTheme struct {
	ID, Name, From, To string
}

// The themes the web app knows, with their usual dates (moving feasts have none: an admin sets
// them each year).
var decorThemes = []decorTheme{
	{"newyear", "New Year — fireworks", "12-31", "01-02"},
	{"cny", "Chinese New Year — lanterns & red envelopes", "", ""},
	{"valentine", "Valentine's Day — hearts", "02-13", "02-15"},
	{"songkran", "Songkran — water", "04-12", "04-16"},
	{"halloween", "Halloween — ghosts & bats", "10-25", "11-01"},
	{"horror", "Halloween, gory — blood drips & splatter", "10-25", "11-01"},
	{"loykrathong", "Loy Krathong — floating lanterns", "", ""},
	{"xmas", "Christmas — snow", "12-20", "12-26"},
}

var reDecorDate = regexp.MustCompile(`^(\d{4}-)?(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$`)

// checkDecor: known themes, and dates the web app can read (both, for one that's on).
func checkDecor(list []Decoration) ([]Decoration, error) {
	known := map[string]bool{}
	for _, t := range decorThemes {
		known[t.ID] = true
	}
	var out []Decoration
	seen := map[string]bool{}
	for _, d := range list {
		if !known[d.ID] || seen[d.ID] {
			continue
		}
		seen[d.ID] = true
		for _, v := range []string{d.From, d.To} {
			if v != "" && !reDecorDate.MatchString(v) {
				return nil, errors.New("decoration dates look like 12-20 (every year) or 2027-02-17 (once)")
			}
		}
		if d.On && (d.From == "" || d.To == "") {
			return nil, errors.New("give the dates of every decoration that's on")
		}
		if (len(d.From) == 10) != (len(d.To) == 10) {
			return nil, errors.New("give both dates with a year, or both without")
		}
		out = append(out, d)
	}
	return out, nil
}

// decorFor the web app (/api/me): the decorations that are on, with their dates; it picks the
// one for today itself (the viewer's own date).
func (s *Server) decorFor() map[string]any {
	st := s.settings.Get()
	if !st.DecorOn {
		return nil
	}
	var on []Decoration
	for _, d := range st.Decor {
		if d.On && d.From != "" && d.To != "" {
			on = append(on, d)
		}
	}
	w := splashWhere(st.DecorWhere)
	return map[string]any{"themes": on, "amount": decorAmount(st.DecorAmount), "web": w != "apps", "apps": w != "web", "always": st.DecorAlways}
}

func decorAmount(a string) string {
	switch a {
	case "light", "lots":
		return a
	}
	return "normal"
}

// decorAdmin for /admin: every theme, its setting (or its usual dates), and the switch.
func (s *Server) decorAdmin() map[string]any {
	st := s.settings.Get()
	cur := map[string]Decoration{}
	for _, d := range st.Decor {
		cur[d.ID] = d
	}
	var list []map[string]any
	for _, t := range decorThemes {
		d, set := cur[t.ID]
		if !set {
			d = Decoration{ID: t.ID, From: t.From, To: t.To}
		}
		list = append(list, map[string]any{"id": t.ID, "name": t.Name, "on": d.On, "from": d.From, "to": d.To, "usualFrom": t.From, "usualTo": t.To})
	}
	return map[string]any{"on": st.DecorOn, "amount": decorAmount(st.DecorAmount), "where": splashWhere(st.DecorWhere), "always": st.DecorAlways, "themes": list}
}
