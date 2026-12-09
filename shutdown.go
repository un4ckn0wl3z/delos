package main

// When is data written to disk? Most stores write their JSON file right away on a change
// (users, libraries, settings, playlists, chat, requests…). The busy ones batch writes:
// progress every 2 s, music state 10 s, parties 20 s, stats and clients every minute.
// flushAll writes those batches now: before the server restarts itself after an update,
// and when it is stopped (Ctrl+C, kill, docker stop), so nothing waiting is lost.

import (
	"log"
	"os"
	"os/signal"
	"syscall"
)

func (s *Server) flushAll() {
	s.progress.flush()
	s.stats.save()
	s.clients.flush()
	s.parties.flush()
	s.musicStates.flush()
	s.trafficHist.save()
	s.seeds.flush()
}

func (s *Server) flushOnExit() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	go func() {
		sig := <-ch
		log.Printf("%v: saving and stopping", sig)
		s.flushAll()
		os.Exit(0)
	}()
}
