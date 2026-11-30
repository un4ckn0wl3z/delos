package main

// Real (publicly trusted) certificates from Let's Encrypt, using the DNS-01 challenge.
//
// DNS-01 proves you own the domain by putting a TXT record in its DNS, so it needs neither
// port 80 nor 443 — it works on a seedbox that can only listen on a high port. The record is
// written through the Cloudflare API (an API token that may edit the zone's DNS).
//
// The certificate is served for its own names only (chosen by SNI); every other name/IP keeps
// using the built-in certificate, so devices that installed /tls/ca.crt keep working.
//
// Settings live in <data>/tls/acme.json (from the dashboard) and can be overridden with
// STREAMMKV_ACME_DOMAINS, STREAMMKV_ACME_EMAIL and STREAMMKV_CF_TOKEN.
// STREAMMKV_ACME_DIRECTORY picks another ACME server ("staging" = Let's Encrypt staging).
//
// The ACME client below is a small RFC 8555 implementation on the standard library only.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	letsEncryptURL        = "https://acme-v02.api.letsencrypt.org/directory"
	letsEncryptStagingURL = "https://acme-staging-v02.api.letsencrypt.org/directory"
)

// dnsProvider writes the _acme-challenge TXT record.
type dnsProvider interface {
	// Present creates a TXT record and returns a func that removes it, plus the name servers
	// that are authoritative for it (used to wait until the record is visible; may be empty).
	Present(ctx context.Context, fqdn, value string) (cleanup func(), nameservers []string, err error)
}

type acmeSettings struct {
	Domains []string `json:"domains"`
	Email   string   `json:"email,omitempty"`
	CFToken string   `json:"cfToken,omitempty"`
}

type ACME struct {
	dir       string
	directory string
	client    *http.Client
	dns       func(token string) dnsProvider // replaced in tests
	propagate time.Duration                  // longest wait for the TXT record to show up

	mu      sync.RWMutex
	saved   acmeSettings // acme.json
	env     acmeSettings // environment (wins over saved)
	cert    *tls.Certificate
	names   []string
	exp     time.Time
	life    time.Duration // the certificate's full validity
	busy    bool
	lastErr string
	lastTry time.Time
	step    string
}

func NewACME(dir string) *ACME {
	a := &ACME{dir: dir, directory: letsEncryptURL, propagate: 2 * time.Minute,
		client: &http.Client{Timeout: 60 * time.Second, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, TLSHandshakeTimeout: 20 * time.Second}},
		dns:    func(tok string) dnsProvider { return newCloudflare(tok) }}
	switch d := strings.TrimSpace(os.Getenv("STREAMMKV_ACME_DIRECTORY")); strings.ToLower(d) {
	case "":
	case "staging":
		a.directory = letsEncryptStagingURL
	default:
		a.directory = d
	}
	a.env.Domains = splitHosts(os.Getenv("STREAMMKV_ACME_DOMAINS"))
	a.env.Email = strings.TrimSpace(os.Getenv("STREAMMKV_ACME_EMAIL"))
	a.env.CFToken = strings.TrimSpace(os.Getenv("STREAMMKV_CF_TOKEN"))
	if b, err := os.ReadFile(filepath.Join(dir, "acme.json")); err == nil {
		json.Unmarshal(b, &a.saved)
	}
	if c, err := tls.LoadX509KeyPair(filepath.Join(dir, "acme.crt"), filepath.Join(dir, "acme.key")); err == nil {
		if leaf, err := x509.ParseCertificate(c.Certificate[0]); err == nil {
			c.Leaf = leaf
			a.cert, a.names, a.exp, a.life = &c, leaf.DNSNames, leaf.NotAfter, leaf.NotAfter.Sub(leaf.NotBefore)
		}
	}
	return a
}

func splitHosts(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, h := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
		wild := strings.HasPrefix(h, "*.")
		if wild {
			h = h[2:]
		}
		if h = cleanHost(h); h == "" || net.ParseIP(h) != nil || !strings.Contains(h, ".") {
			continue
		}
		if wild {
			h = "*." + h
		}
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	return out
}

// settings is what is in effect (environment over saved).
func (a *ACME) settings() acmeSettings {
	a.mu.RLock()
	defer a.mu.RUnlock()
	s := a.saved
	if len(a.env.Domains) > 0 {
		s.Domains = a.env.Domains
	}
	if a.env.Email != "" {
		s.Email = a.env.Email
	}
	if a.env.CFToken != "" {
		s.CFToken = a.env.CFToken
	}
	return s
}

func (a *ACME) Configured() bool {
	s := a.settings()
	return len(s.Domains) > 0 && s.CFToken != ""
}

// Covers reports whether name is one of the configured domains (so the built-in CA leaves it alone).
func (a *ACME) Covers(name string) bool {
	for _, d := range a.settings().Domains {
		if matchName(d, name) {
			return true
		}
	}
	return false
}

func matchName(pattern, name string) bool {
	if pattern == name {
		return true
	}
	if rest, ok := strings.CutPrefix(pattern, "*."); ok {
		_, parent, ok := strings.Cut(name, ".")
		return ok && parent == rest
	}
	return false
}

// CertFor returns the Let's Encrypt certificate when it covers serverName.
func (a *ACME) CertFor(serverName string) *tls.Certificate {
	name := strings.TrimSuffix(strings.ToLower(serverName), ".")
	if name == "" {
		return nil
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.cert == nil || time.Now().After(a.exp) {
		return nil
	}
	for _, n := range a.names {
		if matchName(n, name) {
			return a.cert
		}
	}
	return nil
}

// needsCert: nothing yet, other names than configured, or less than a third of its life left
// (30 days for Let's Encrypt's usual 90-day certificates).
func (a *ACME) needsCert() bool {
	if !a.Configured() {
		return false
	}
	want := a.settings().Domains
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cert == nil || !sameNames(a.names, want) || time.Until(a.exp) < a.life/3
}

// Maybe gets or renews the certificate in the background when needed. After a failure it
// waits 6 hours (Let's Encrypt limits failed validations) unless retryNow is set.
func (a *ACME) Maybe(retryNow bool) { a.start(false, retryNow) }

// Renew gets a new certificate now, even if the current one is still good.
func (a *ACME) Renew() { a.start(true, true) }

func (a *ACME) start(reissue, retryNow bool) {
	if !a.Configured() || (!reissue && !a.needsCert()) {
		return
	}
	a.mu.Lock()
	if a.busy || (!retryNow && a.lastErr != "" && time.Since(a.lastTry) < 6*time.Hour) {
		a.mu.Unlock()
		return
	}
	a.busy, a.lastTry, a.lastErr = true, time.Now(), ""
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		err := a.obtain(ctx)
		a.mu.Lock()
		a.busy, a.step = false, ""
		if err != nil {
			a.lastErr = err.Error()
		}
		a.mu.Unlock()
		if err != nil {
			log.Printf("tls: Let's Encrypt: %v", err)
		}
	}()
}

func (a *ACME) setStep(s string) {
	a.mu.Lock()
	a.step = s
	a.mu.Unlock()
}

// Save stores dashboard settings. An empty token keeps the saved one.
func (a *ACME) Save(domains []string, email, token string) error {
	var clean []string
	for _, d := range domains {
		clean = append(clean, splitHosts(d)...)
	}
	if len(domains) > 0 && len(clean) == 0 {
		return errors.New("enter a domain name like media.example.com")
	}
	if len(clean) > 10 {
		return errors.New("at most 10 names")
	}
	email = strings.TrimSpace(email)
	if email != "" && !strings.Contains(email, "@") {
		return errors.New("that e-mail address doesn't look right")
	}
	a.mu.Lock()
	a.saved.Domains, a.saved.Email = clean, email
	if t := strings.TrimSpace(token); t != "" {
		a.saved.CFToken = t
	}
	if len(clean) == 0 { // turned off: forget the token and stop serving the certificate
		a.saved = acmeSettings{}
		a.lastErr = ""
		if len(a.env.Domains) == 0 {
			a.cert, a.names = nil, nil
			os.Remove(filepath.Join(a.dir, "acme.crt"))
			os.Remove(filepath.Join(a.dir, "acme.key"))
		}
	}
	s := a.saved
	a.mu.Unlock()
	b, _ := json.MarshalIndent(s, "", "  ")
	return os.WriteFile(filepath.Join(a.dir, "acme.json"), b, 0o600)
}

func (a *ACME) Status() map[string]any {
	s := a.settings()
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := map[string]any{
		"domains": s.Domains, "email": s.Email, "hasToken": s.CFToken != "",
		"busy": a.busy, "step": a.step, "error": a.lastErr,
		"env":     map[string]bool{"domains": len(a.env.Domains) > 0, "email": a.env.Email != "", "token": a.env.CFToken != ""},
		"staging": a.directory == letsEncryptStagingURL,
	}
	if a.directory != letsEncryptURL && a.directory != letsEncryptStagingURL {
		out["directory"] = a.directory
	}
	if !a.lastTry.IsZero() {
		out["lastTry"] = a.lastTry
	}
	if a.cert != nil {
		out["names"], out["expires"] = a.names, a.exp
		if a.cert.Leaf != nil {
			out["issuer"] = a.cert.Leaf.Issuer.CommonName
		}
	}
	return out
}

// ---------------------------------------------------------------- getting a certificate

func (a *ACME) obtain(ctx context.Context) error {
	s := a.settings()
	if len(s.Domains) == 0 || s.CFToken == "" {
		return errors.New("set a domain and a Cloudflare API token first")
	}
	key, err := a.accountKey()
	if err != nil {
		return err
	}
	c := &acmeClient{http: a.client, key: key}
	a.setStep("contacting Let's Encrypt")
	if err := c.discover(ctx, a.directory); err != nil {
		return err
	}
	if err := c.register(ctx, s.Email); err != nil {
		return fmt.Errorf("account: %w", err)
	}
	a.setStep("ordering a certificate for " + strings.Join(s.Domains, ", "))
	order, orderURL, err := c.newOrder(ctx, s.Domains)
	if err != nil {
		return fmt.Errorf("order: %w", err)
	}
	dns := a.dns(s.CFToken)
	for _, authzURL := range order.Authorizations {
		if err := a.authorize(ctx, c, dns, authzURL); err != nil {
			return err
		}
	}
	a.setStep("finalizing")
	certKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: s.Domains[0]}, DNSNames: s.Domains}, certKey)
	if err != nil {
		return err
	}
	order, err = c.finalize(ctx, order, orderURL, csr)
	if err != nil {
		return fmt.Errorf("finalize: %w", err)
	}
	chainPEM, err := c.download(ctx, order.Certificate)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	kb, _ := x509.MarshalECPrivateKey(certKey)
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb})
	cert, err := tls.X509KeyPair(chainPEM, keyPEM)
	if err != nil {
		return fmt.Errorf("certificate: %w", err)
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return err
	}
	cert.Leaf = leaf
	if err := os.WriteFile(filepath.Join(a.dir, "acme.key"), keyPEM, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(a.dir, "acme.crt"), chainPEM, 0o644); err != nil {
		return err
	}
	a.mu.Lock()
	a.cert, a.names, a.exp, a.life = &cert, leaf.DNSNames, leaf.NotAfter, leaf.NotAfter.Sub(leaf.NotBefore)
	a.mu.Unlock()
	log.Printf("tls: Let's Encrypt certificate for %s (until %s)", strings.Join(leaf.DNSNames, ", "), leaf.NotAfter.Format("2006-01-02"))
	return nil
}

func (a *ACME) authorize(ctx context.Context, c *acmeClient, dns dnsProvider, authzURL string) error {
	var z acmeAuthz
	if _, err := c.postJSON(ctx, authzURL, nil, &z); err != nil {
		return fmt.Errorf("authorization: %w", err)
	}
	if z.Status == "valid" {
		return nil
	}
	var ch *acmeChallenge
	for i := range z.Challenges {
		if z.Challenges[i].Type == "dns-01" {
			ch = &z.Challenges[i]
		}
	}
	if ch == nil {
		return fmt.Errorf("%s: the ACME server offered no dns-01 challenge", z.Identifier.Value)
	}
	fqdn := "_acme-challenge." + z.Identifier.Value // a wildcard's identifier comes without "*."
	value := c.dns01(ch.Token)
	a.setStep("writing the TXT record " + fqdn + " on Cloudflare")
	cleanup, ns, err := dns.Present(ctx, fqdn, value)
	if err != nil {
		return err
	}
	defer cleanup()
	a.setStep("waiting for " + fqdn + " to show up in DNS")
	if !waitTXT(ctx, fqdn, value, ns, a.propagate) {
		log.Printf("tls: %s not visible yet after %s — trying anyway", fqdn, a.propagate)
	}
	a.setStep("Let's Encrypt is checking " + z.Identifier.Value)
	if _, err := c.postJSON(ctx, ch.URL, struct{}{}, nil); err != nil {
		return fmt.Errorf("challenge: %w", err)
	}
	for start := time.Now(); ; {
		if _, err := c.postJSON(ctx, authzURL, nil, &z); err != nil {
			return fmt.Errorf("authorization: %w", err)
		}
		switch z.Status {
		case "valid":
			return nil
		case "invalid", "deactivated", "expired", "revoked":
			for _, x := range z.Challenges {
				if x.Error != nil {
					return fmt.Errorf("%s: %s", z.Identifier.Value, x.Error.Detail)
				}
			}
			return fmt.Errorf("%s: authorization %s", z.Identifier.Value, z.Status)
		}
		if time.Since(start) > 3*time.Minute {
			return fmt.Errorf("%s: timed out waiting for validation", z.Identifier.Value)
		}
		if err := sleepCtx(ctx, 2*time.Second); err != nil {
			return err
		}
	}
}

func (a *ACME) accountKey() (*ecdsa.PrivateKey, error) {
	path := filepath.Join(a.dir, "acme-account.key")
	if b, err := os.ReadFile(path); err == nil {
		if p, _ := pem.Decode(b); p != nil {
			if k, err := x509.ParseECPrivateKey(p.Bytes); err == nil {
				return k, nil
			}
		}
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	kb, _ := x509.MarshalECPrivateKey(k)
	return k, writePEM(path, "EC PRIVATE KEY", kb)
}

// waitTXT polls the authoritative name servers (or the system resolver) until the record is there.
func waitTXT(ctx context.Context, fqdn, value string, servers []string, max time.Duration) bool {
	deadline := time.Now().Add(max)
	for {
		if txtVisible(ctx, fqdn, value, servers) {
			sleepCtx(ctx, 3*time.Second) // let the other anycast nodes catch up
			return true
		}
		if time.Now().After(deadline) || sleepCtx(ctx, 4*time.Second) != nil {
			return false
		}
	}
}

func txtVisible(ctx context.Context, fqdn, value string, servers []string) bool {
	resolvers := []*net.Resolver{}
	for _, ns := range servers {
		addr := ns
		if _, _, err := net.SplitHostPort(addr); err != nil {
			addr = net.JoinHostPort(ns, "53")
		}
		resolvers = append(resolvers, &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		}})
	}
	if len(resolvers) == 0 {
		resolvers = append(resolvers, net.DefaultResolver)
	}
	for _, r := range resolvers {
		qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		txts, err := r.LookupTXT(qctx, fqdn)
		cancel()
		if err != nil {
			continue
		}
		for _, t := range txts {
			if t == value {
				return true
			}
		}
	}
	return false
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ---------------------------------------------------------------- RFC 8555 client

type acmeClient struct {
	http   *http.Client
	key    *ecdsa.PrivateKey
	kid    string
	dir    struct{ NewNonce, NewAccount, NewOrder string }
	nonces []string
}

type acmeProblem struct {
	Type   string `json:"type"`
	Detail string `json:"detail"`
	Status int    `json:"status"`
}

func (p *acmeProblem) Error() string {
	t := strings.TrimPrefix(p.Type, "urn:ietf:params:acme:error:")
	if p.Detail == "" {
		return t
	}
	return p.Detail + " (" + t + ")"
}

type acmeOrder struct {
	Status         string       `json:"status"`
	Authorizations []string     `json:"authorizations"`
	Finalize       string       `json:"finalize"`
	Certificate    string       `json:"certificate"`
	Error          *acmeProblem `json:"error"`
}

type acmeChallenge struct {
	Type   string       `json:"type"`
	URL    string       `json:"url"`
	Token  string       `json:"token"`
	Status string       `json:"status"`
	Error  *acmeProblem `json:"error"`
}

type acmeAuthz struct {
	Status     string `json:"status"`
	Identifier struct {
		Value string `json:"value"`
	} `json:"identifier"`
	Challenges []acmeChallenge `json:"challenges"`
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (c *acmeClient) jwk() map[string]string {
	size := (c.key.Curve.Params().BitSize + 7) / 8
	return map[string]string{"crv": "P-256", "kty": "EC",
		"x": b64(c.key.X.FillBytes(make([]byte, size))), "y": b64(c.key.Y.FillBytes(make([]byte, size)))}
}

// thumbprint per RFC 7638: members in lexicographic order, no spaces.
func (c *acmeClient) thumbprint() string {
	j := c.jwk()
	h := sha256.Sum256([]byte(`{"crv":"` + j["crv"] + `","kty":"` + j["kty"] + `","x":"` + j["x"] + `","y":"` + j["y"] + `"}`))
	return b64(h[:])
}

func (c *acmeClient) dns01(token string) string {
	h := sha256.Sum256([]byte(token + "." + c.thumbprint()))
	return b64(h[:])
}

func (c *acmeClient) discover(ctx context.Context, url string) error {
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("ACME directory %s: %s", url, res.Status)
	}
	var d struct{ NewNonce, NewAccount, NewOrder string }
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&d); err != nil {
		return err
	}
	if d.NewNonce == "" || d.NewAccount == "" || d.NewOrder == "" {
		return errors.New("bad ACME directory")
	}
	c.dir = d
	return nil
}

func (c *acmeClient) nonce(ctx context.Context) (string, error) {
	if n := len(c.nonces); n > 0 {
		v := c.nonces[n-1]
		c.nonces = c.nonces[:n-1]
		return v, nil
	}
	req, _ := http.NewRequestWithContext(ctx, "HEAD", c.dir.NewNonce, nil)
	res, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	res.Body.Close()
	if v := res.Header.Get("Replay-Nonce"); v != "" {
		return v, nil
	}
	return "", errors.New("no nonce from the ACME server")
}

// post sends a JWS. payload nil = POST-as-GET (empty payload).
func (c *acmeClient) post(ctx context.Context, url string, payload any, accept string) (*http.Response, []byte, error) {
	for attempt := 0; ; attempt++ {
		nonce, err := c.nonce(ctx)
		if err != nil {
			return nil, nil, err
		}
		prot := map[string]any{"alg": "ES256", "nonce": nonce, "url": url}
		if c.kid != "" {
			prot["kid"] = c.kid
		} else {
			prot["jwk"] = c.jwk()
		}
		pb, _ := json.Marshal(prot)
		body := ""
		if payload != nil {
			b, _ := json.Marshal(payload)
			body = b64(b)
		}
		signing := b64(pb) + "." + body
		h := sha256.Sum256([]byte(signing))
		r, s, err := ecdsa.Sign(rand.Reader, c.key, h[:])
		if err != nil {
			return nil, nil, err
		}
		sig := append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
		jws, _ := json.Marshal(map[string]string{"protected": b64(pb), "payload": body, "signature": b64(sig)})
		req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(jws))
		req.Header.Set("Content-Type", "application/jose+json")
		req.Header.Set("User-Agent", "Delos/"+version)
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		res, err := c.http.Do(req)
		if err != nil {
			return nil, nil, err
		}
		rb, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
		res.Body.Close()
		if err != nil {
			return nil, nil, err
		}
		if n := res.Header.Get("Replay-Nonce"); n != "" {
			c.nonces = append(c.nonces, n)
		}
		if res.StatusCode >= 400 {
			p := &acmeProblem{Status: res.StatusCode}
			if json.Unmarshal(rb, p) != nil || p.Type == "" {
				p.Detail = res.Status
			}
			if strings.HasSuffix(p.Type, ":badNonce") && attempt < 3 {
				continue
			}
			if strings.HasSuffix(p.Type, ":rateLimited") || res.StatusCode == 503 {
				if ra := retryAfter(res); ra > 0 && ra <= 30*time.Second && attempt < 3 {
					if err := sleepCtx(ctx, ra); err != nil {
						return nil, nil, err
					}
					continue
				}
			}
			return nil, nil, p
		}
		return res, rb, nil
	}
}

func retryAfter(res *http.Response) time.Duration {
	if n, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil {
		return time.Duration(n) * time.Second
	}
	return 0
}

func (c *acmeClient) postJSON(ctx context.Context, url string, payload, out any) (*http.Response, error) {
	res, b, err := c.post(ctx, url, payload, "")
	if err != nil {
		return nil, err
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			return nil, fmt.Errorf("bad reply from the ACME server: %w", err)
		}
	}
	return res, nil
}

func (c *acmeClient) register(ctx context.Context, email string) error {
	acct := map[string]any{"termsOfServiceAgreed": true}
	if email != "" {
		acct["contact"] = []string{"mailto:" + email}
	}
	res, err := c.postJSON(ctx, c.dir.NewAccount, acct, nil)
	if err != nil {
		return err
	}
	c.kid = res.Header.Get("Location")
	if c.kid == "" {
		return errors.New("no account URL from the ACME server")
	}
	return nil
}

func (c *acmeClient) newOrder(ctx context.Context, domains []string) (*acmeOrder, string, error) {
	var ids []map[string]string
	for _, d := range domains {
		ids = append(ids, map[string]string{"type": "dns", "value": d})
	}
	var o acmeOrder
	res, err := c.postJSON(ctx, c.dir.NewOrder, map[string]any{"identifiers": ids}, &o)
	if err != nil {
		return nil, "", err
	}
	return &o, res.Header.Get("Location"), nil
}

func (c *acmeClient) finalize(ctx context.Context, o *acmeOrder, orderURL string, csr []byte) (*acmeOrder, error) {
	if o.Status == "ready" || o.Status == "pending" {
		if _, err := c.postJSON(ctx, o.Finalize, map[string]string{"csr": b64(csr)}, o); err != nil {
			return nil, err
		}
	}
	for start := time.Now(); ; {
		switch o.Status {
		case "valid":
			if o.Certificate == "" {
				return nil, errors.New("order is valid but has no certificate URL")
			}
			return o, nil
		case "invalid":
			if o.Error != nil {
				return nil, o.Error
			}
			return nil, errors.New("order invalid")
		}
		if time.Since(start) > 3*time.Minute {
			return nil, errors.New("timed out waiting for the certificate")
		}
		if err := sleepCtx(ctx, 2*time.Second); err != nil {
			return nil, err
		}
		if orderURL == "" {
			return nil, errors.New("no order URL")
		}
		if _, err := c.postJSON(ctx, orderURL, nil, o); err != nil {
			return nil, err
		}
	}
}

func (c *acmeClient) download(ctx context.Context, url string) ([]byte, error) {
	_, b, err := c.post(ctx, url, nil, "application/pem-certificate-chain")
	if err != nil {
		return nil, err
	}
	if p, _ := pem.Decode(b); p == nil || p.Type != "CERTIFICATE" {
		return nil, errors.New("the ACME server didn't send a PEM certificate")
	}
	return b, nil
}
