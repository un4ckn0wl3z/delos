package main

// Cloudflare DNS for the ACME dns-01 challenge (see acme.go).
// The API token needs Zone → DNS → Edit and Zone → Zone → Read on the domain's zone.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type cloudflare struct {
	token  string
	base   string
	client *http.Client
}

func newCloudflare(token string) *cloudflare {
	return &cloudflare{token: token, base: envOr("STREAMMKV_CF_API", "https://api.cloudflare.com/client/v4"), // env: tests only
		client: &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}}}
}

type cfResponse struct {
	Success bool `json:"success"`
	Errors  []struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
	Result json.RawMessage `json:"result"`
}

func (c *cloudflare) call(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("Cloudflare: %w", err)
	}
	defer res.Body.Close()
	var r cfResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&r); err != nil {
		return fmt.Errorf("Cloudflare: %s", res.Status)
	}
	if !r.Success {
		var msgs []string
		for _, e := range r.Errors {
			msgs = append(msgs, e.Message)
		}
		msg := strings.Join(msgs, "; ")
		if msg == "" {
			msg = res.Status
		}
		if res.StatusCode == 401 || res.StatusCode == 403 {
			msg += " — check the API token (it needs Zone → DNS → Edit and Zone → Zone → Read for this domain)"
		}
		return errors.New("Cloudflare: " + msg)
	}
	if out != nil {
		return json.Unmarshal(r.Result, out)
	}
	return nil
}

type cfZone struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	NameServers []string `json:"name_servers"`
}

// zoneFor finds the zone holding fqdn by trying each parent name.
func (c *cloudflare) zoneFor(ctx context.Context, fqdn string) (*cfZone, error) {
	labels := strings.Split(strings.TrimSuffix(fqdn, "."), ".")
	for i := 0; i < len(labels)-1; i++ {
		name := strings.Join(labels[i:], ".")
		var zones []cfZone
		if err := c.call(ctx, "GET", "/zones?name="+url.QueryEscape(name), nil, &zones); err != nil {
			return nil, err
		}
		for _, z := range zones {
			if strings.EqualFold(z.Name, name) {
				return &z, nil
			}
		}
	}
	return nil, fmt.Errorf("Cloudflare: no zone for %s in this account (or the token can't read it — it needs Zone → Zone → Read)", fqdn)
}

func (c *cloudflare) Present(ctx context.Context, fqdn, value string) (func(), []string, error) {
	z, err := c.zoneFor(ctx, fqdn)
	if err != nil {
		return nil, nil, err
	}
	// leftovers from an attempt that was cut short
	var old []struct {
		ID string `json:"id"`
	}
	if err := c.call(ctx, "GET", "/zones/"+z.ID+"/dns_records?type=TXT&name="+url.QueryEscape(fqdn), nil, &old); err == nil {
		for _, r := range old {
			c.call(ctx, "DELETE", "/zones/"+z.ID+"/dns_records/"+r.ID, nil, nil)
		}
	}
	var rec struct {
		ID string `json:"id"`
	}
	err = c.call(ctx, "POST", "/zones/"+z.ID+"/dns_records", map[string]any{
		"type": "TXT", "name": fqdn, "content": value, "ttl": 60, "comment": "Delos: Let's Encrypt challenge (removed automatically)"}, &rec)
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := c.call(ctx, "DELETE", "/zones/"+z.ID+"/dns_records/"+rec.ID, nil, nil); err != nil {
			log.Printf("tls: remove %s: %v", fqdn, err)
		}
	}
	return cleanup, z.NameServers, nil
}
