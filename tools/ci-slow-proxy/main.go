// ci-slow-proxy sits between the emulator and the CI server and can make GET /api/me slow,
// the way a busy seedbox or a phone that lost its network in the background answers it.
// Used by tools/android-queue-test.sh.
//
//	ci-slow-proxy -listen :8091 -to http://127.0.0.1:8090
//	GET /__slow?me=60   → every /api/me waits 60 s before it is passed on (0 = off)
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"sync/atomic"
	"time"
)

func main() {
	listen := flag.String("listen", ":8091", "address to listen on")
	to := flag.String("to", "http://127.0.0.1:8090", "server to pass requests on to")
	flag.Parse()
	target, err := url.Parse(*to)
	if err != nil {
		log.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.FlushInterval = -1 // stream songs as they come
	var meDelay atomic.Int64 // seconds
	http.HandleFunc("/__slow", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("me"))
		meDelay.Store(int64(n))
		log.Printf("slow: /api/me now waits %d s", n)
		fmt.Fprintf(w, "me=%d\n", n)
	})
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/me" {
			if d := meDelay.Load(); d > 0 {
				log.Printf("slow: holding %s %s for %d s", r.Method, r.URL.Path, d)
				select {
				case <-time.After(time.Duration(d) * time.Second):
				case <-r.Context().Done():
					log.Printf("slow: client gave up on %s", r.URL.Path)
					return
				}
			}
		}
		log.Printf("%s %s", r.Method, r.URL.Path)
		proxy.ServeHTTP(w, r)
	})
	log.Printf("ci-slow-proxy on %s → %s", *listen, target)
	log.Fatal(http.ListenAndServe(*listen, nil))
}
