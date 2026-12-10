package main

// Songs on a TV, one after the other: the page sends the whole list (each with its own TV
// token), and the bridge moves on to the next one itself when the TV finishes a song — so a
// playlist keeps going with no Delos tab open. The page follows along with "qi" in the state.

import (
	"context"
	"log"
	"sync"
	"time"
)

type tvQueue struct {
	items  []Media
	i      int
	played bool    // the current one reached PLAYING
	pos    float64 // where it was last seen
	dur    float64
	at     time.Time // when the current one was started
}

type tvQueues struct {
	mu      sync.Mutex
	m       map[string]*tvQueue // TV id → its list
	running bool
}

var queueEvery = 2 * time.Second

// set: r plays q from now on (nil = no list any more).
func (s *Server) setQueue(id string, q *tvQueue) {
	s.q.mu.Lock()
	defer s.q.mu.Unlock()
	if s.q.m == nil {
		s.q.m = map[string]*tvQueue{}
	}
	if q == nil {
		delete(s.q.m, id)
		return
	}
	q.at = time.Now()
	s.q.m[id] = q
	if !s.q.running {
		s.q.running = true
		go s.watchQueues()
	}
}

// queueAt: the position in r's list (ok = it has one).
func (s *Server) queueAt(id string) (i, n int, ok bool) {
	s.q.mu.Lock()
	defer s.q.mu.Unlock()
	q := s.q.m[id]
	if q == nil {
		return 0, 0, false
	}
	return q.i, len(q.items), true
}

// step: play the song [by] away in r's list (+1 next, -1 previous).
func (s *Server) step(ctx context.Context, tv *Renderer, by int) error {
	s.q.mu.Lock()
	q := s.q.m[tv.ID]
	if q == nil || q.i+by < 0 || q.i+by >= len(q.items) {
		s.q.mu.Unlock()
		return nil
	}
	q.i += by
	q.played, q.pos, q.dur, q.at = false, 0, 0, time.Now()
	m := q.items[q.i]
	s.q.mu.Unlock()
	return s.tv.Play(ctx, tv, m)
}

// watchQueues: every couple of seconds, a TV that finished its song gets the next one.
func (s *Server) watchQueues() {
	for {
		time.Sleep(queueEvery)
		s.q.mu.Lock()
		if len(s.q.m) == 0 {
			s.q.running = false
			s.q.mu.Unlock()
			return
		}
		ids := make([]string, 0, len(s.q.m))
		for id := range s.q.m {
			ids = append(ids, id)
		}
		s.q.mu.Unlock()
		for _, id := range ids {
			s.checkQueue(id)
		}
	}
}

func (s *Server) checkQueue(id string) {
	tv, ok := s.tv.Get(id)
	if !ok {
		s.setQueue(id, nil)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	st, err := s.tv.State(ctx, tv)
	if err != nil {
		return // switched off for a moment, or busy
	}
	s.q.mu.Lock()
	q := s.q.m[id]
	if q == nil {
		s.q.mu.Unlock()
		return
	}
	cur := q.items[q.i]
	switch {
	case st.URI != "" && st.URI != cur.URI && q.played:
		// something else plays there now (the TV's own remote, another app): the list is done
		delete(s.q.m, id)
		s.q.mu.Unlock()
		return
	case st.State == "PLAYING":
		q.played = true
		if st.Pos > 0 {
			q.pos = st.Pos
		}
		if st.Duration > 0 {
			q.dur = st.Duration
		}
		s.q.mu.Unlock()
		return
	case (st.State == "STOPPED" || st.State == "NO_MEDIA_PRESENT") && q.played:
		// it ended by itself (near the end; or a TV that doesn't say how long): the next one.
		// Stopped half way through: someone stopped it — the list is done.
		if (q.dur <= 0 || q.pos >= q.dur-15) && q.i+1 < len(q.items) {
			s.q.mu.Unlock()
			if err := s.step(ctx, tv, 1); err != nil {
				log.Printf("%s: next song: %v", tv.Name, err)
			}
			return
		}
		delete(s.q.m, id)
	case !q.played && time.Since(q.at) > 2*time.Minute:
		delete(s.q.m, id) // never started
	}
	s.q.mu.Unlock()
}
