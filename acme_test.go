package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// A fake Cloudflare API: one zone "example.com", records kept in memory.
func fakeCloudflare(t *testing.T) (*httptest.Server, map[string]string, *sync.Mutex) {
	recs := map[string]string{"old1": "_acme-challenge.media.example.com"} // a leftover to clean up
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good" {
			w.WriteHeader(403)
			io.WriteString(w, `{"success":false,"errors":[{"code":9109,"message":"Invalid access token"}]}`)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		ok := func(v any) {
			b, _ := json.Marshal(v)
			w.Write([]byte(`{"success":true,"errors":[],"result":` + string(b) + `}`))
		}
		switch {
		case r.Method == "GET" && r.URL.Path == "/zones":
			if r.URL.Query().Get("name") == "example.com" {
				ok([]cfZone{{ID: "z1", Name: "example.com", NameServers: []string{"ns1.example.net"}}})
			} else {
				ok([]cfZone{})
			}
		case r.Method == "GET" && r.URL.Path == "/zones/z1/dns_records":
			var out []map[string]string
			for id, name := range recs {
				if name == r.URL.Query().Get("name") {
					out = append(out, map[string]string{"id": id})
				}
			}
			ok(out)
		case r.Method == "POST" && r.URL.Path == "/zones/z1/dns_records":
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			if body["type"] != "TXT" || body["content"] != "VALUE" {
				t.Errorf("bad record %v", body)
			}
			recs["new1"] = body["name"].(string)
			ok(map[string]string{"id": "new1"})
		case r.Method == "DELETE" && strings.HasPrefix(r.URL.Path, "/zones/z1/dns_records/"):
			delete(recs, strings.TrimPrefix(r.URL.Path, "/zones/z1/dns_records/"))
			ok(map[string]string{})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(404)
		}
	}))
	return srv, recs, &mu
}

func TestCloudflarePresent(t *testing.T) {
	srv, recs, mu := fakeCloudflare(t)
	defer srv.Close()
	cf := newCloudflare("good")
	cf.base = srv.URL
	cleanup, ns, err := cf.Present(context.Background(), "_acme-challenge.media.example.com", "VALUE")
	if err != nil {
		t.Fatal(err)
	}
	if len(ns) != 1 || ns[0] != "ns1.example.net" {
		t.Errorf("name servers %v", ns)
	}
	mu.Lock()
	if _, ok := recs["old1"]; ok || recs["new1"] != "_acme-challenge.media.example.com" || len(recs) != 1 {
		t.Errorf("records after Present: %v", recs)
	}
	mu.Unlock()
	cleanup()
	if len(recs) != 0 {
		t.Errorf("records after cleanup: %v", recs)
	}

	cf.token = "bad"
	if _, _, err := cf.Present(context.Background(), "_acme-challenge.media.example.com", "VALUE"); err == nil || !strings.Contains(err.Error(), "DNS → Edit") {
		t.Errorf("bad token error: %v", err)
	}
	cf.token = "good"
	if _, _, err := cf.Present(context.Background(), "_acme-challenge.other.org", "VALUE"); err == nil || !strings.Contains(err.Error(), "no zone") {
		t.Errorf("missing zone error: %v", err)
	}
}

func TestACMESettings(t *testing.T) {
	if got := splitHosts("Media.Example.com, *.example.com 1.2.3.4 localhost media.example.com"); strings.Join(got, ",") != "media.example.com,*.example.com" {
		t.Errorf("splitHosts = %v", got)
	}
	for _, c := range []struct {
		p, n string
		ok   bool
	}{{"a.b.c", "a.b.c", true}, {"*.b.c", "a.b.c", true}, {"*.b.c", "x.a.b.c", false}, {"*.b.c", "b.c", false}} {
		if matchName(c.p, c.n) != c.ok {
			t.Errorf("matchName(%q,%q) != %v", c.p, c.n, c.ok)
		}
	}
	dir := t.TempDir()
	a := NewACME(dir)
	if a.Configured() {
		t.Fatal("configured with nothing set")
	}
	if err := a.Save([]string{"media.example.com"}, "", "tok"); err != nil {
		t.Fatal(err)
	}
	if !a.Configured() || !a.Covers("media.example.com") || a.Covers("example.com") {
		t.Error("after save")
	}
	if err := a.Save([]string{"media.example.com"}, "", ""); err != nil || a.settings().CFToken != "tok" {
		t.Error("empty token should keep the saved one")
	}
	if NewACME(dir).settings().CFToken != "tok" {
		t.Error("not persisted")
	}
	if st := a.Status(); st["hasToken"] != true || st["cfToken"] != nil {
		t.Errorf("status leaks or misses the token: %v", st)
	}
	if err := a.Save(nil, "", ""); err != nil || a.Configured() || NewACME(dir).settings().CFToken != "" {
		t.Error("clearing")
	}
	if err := a.Save([]string{"localhost"}, "", "x"); err == nil {
		t.Error("accepted a bare name")
	}
}

// End to end against Pebble (https://github.com/letsencrypt/pebble) with pebble-challtestsrv
// as its DNS server. Run them first and set:
//
//	PEBBLE_DIR=https://localhost:14000/dir PEBBLE_CA=test/certs/pebble.minica.pem
//	CHALLTESTSRV=http://localhost:8055 CHALLTESTSRV_DNS=127.0.0.1:8053
type challtestsrv struct{ url, dns string }

func (c challtestsrv) Present(ctx context.Context, fqdn, value string) (func(), []string, error) {
	post := func(path string, v any) error {
		b, _ := json.Marshal(v)
		res, err := http.Post(c.url+path, "application/json", bytes.NewReader(b))
		if err == nil {
			res.Body.Close()
		}
		return err
	}
	if err := post("/set-txt", map[string]string{"host": fqdn + ".", "value": value}); err != nil {
		return nil, nil, err
	}
	return func() { post("/clear-txt", map[string]string{"host": fqdn + "."}) }, []string{c.dns}, nil
}

func TestACMEPebble(t *testing.T) {
	dirURL, caFile := os.Getenv("PEBBLE_DIR"), os.Getenv("PEBBLE_CA")
	if dirURL == "" {
		t.Skip("PEBBLE_DIR not set")
	}
	ca, err := os.ReadFile(caFile)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(ca)
	dir := t.TempDir()
	a := NewACME(dir)
	a.directory = dirURL
	a.client = &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	a.dns = func(string) dnsProvider {
		return challtestsrv{os.Getenv("CHALLTESTSRV"), os.Getenv("CHALLTESTSRV_DNS")}
	}
	a.propagate = 10 * time.Second
	if err := a.Save([]string{"delos.example.com, *.media.example.com"}, "admin@example.com", "tok"); err != nil {
		t.Fatal(err)
	}
	a.Maybe(true)
	for i := 0; ; i++ {
		st := a.Status()
		if st["busy"] == false {
			if e := st["error"]; e != "" {
				t.Fatalf("error: %v", e)
			}
			break
		}
		if i > 300 {
			t.Fatal("timed out")
		}
		time.Sleep(200 * time.Millisecond)
	}
	for _, n := range []string{"delos.example.com", "x.media.example.com"} {
		if a.CertFor(n) == nil {
			t.Errorf("no certificate for %s", n)
		}
	}
	if a.CertFor("other.example.com") != nil || a.CertFor("") != nil {
		t.Error("certificate served for a name it doesn't cover")
	}
	if a.needsCert() {
		t.Error("still wants a certificate")
	}
	// survives a restart
	b := NewACME(dir)
	if b.CertFor("delos.example.com") == nil || b.needsCert() {
		t.Error("certificate not reloaded from disk")
	}
	// and the account is reused for a forced renewal
	first := a.Status()["expires"]
	a.Renew()
	for a.Status()["busy"] == true {
		time.Sleep(200 * time.Millisecond)
	}
	if e := a.Status()["error"]; e != "" {
		t.Fatalf("renew error: %v", e)
	}
	t.Logf("issued by %v, expires %v (was %v)", a.Status()["issuer"], a.Status()["expires"], first)
}
