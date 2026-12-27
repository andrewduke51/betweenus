package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"sync"
	"time"
)

type vault struct {
	base, jwt string
	client    *http.Client
	mu        sync.Mutex
	token     string
	refresh   time.Time
}

func newVault() *vault {
	addr := os.Getenv("VAULT_ADDR")
	u, e := url.Parse(addr)
	ca, err := os.ReadFile("/trust/ca.crt")
	roots := x509.NewCertPool()
	if e != nil || u.Scheme != "https" || u.Host == "" || addr != "https://"+u.Host || err != nil || !roots.AppendCertsFromPEM(ca) {
		panic("invalid Vault TLS configuration")
	}
	return &vault{base: addr, jwt: "/identity/token", client: &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}}}
}

type reply struct {
	Auth struct {
		Token string `json:"client_token"`
		Lease int    `json:"lease_duration"`
	} `json:"auth"`
	Wrap struct {
		ticket
		TTL int `json:"ttl"`
	} `json:"wrap_info"`
	Data   envelope `json:"data"`
	Errors []string `json:"errors"`
}

func (v *vault) post(ctx context.Context, path, token string, ttl int, payload any) (reply, int) {
	var out reply
	raw, _ := json.Marshal(payload)
	req, e := http.NewRequestWithContext(ctx, "POST", v.base+"/v1/"+path, bytes.NewReader(raw))
	if e != nil {
		return out, 503
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("X-Vault-Token", token)
	}
	if ttl > 0 {
		req.Header.Set("X-Vault-Wrap-TTL", strconv.Itoa(ttl)+"s")
	}
	resp, e := v.client.Do(req)
	if e != nil {
		return out, 503
	}
	defer resp.Body.Close()
	if json.NewDecoder(io.LimitReader(resp.Body, 32768)).Decode(&out) != nil {
		return reply{}, 503
	}
	return out, resp.StatusCode
}

// Read the projected JWT again on each login so Kubernetes can rotate it.
func (v *vault) login(ctx context.Context) string {
	v.mu.Lock()
	defer v.mu.Unlock()
	if time.Now().Before(v.refresh) {
		return v.token
	}
	jwt, e := os.ReadFile(v.jwt)
	if e != nil {
		return ""
	}
	r, status := v.post(ctx, "auth/betweenus/login", "", 0, map[string]string{"role": "betweenus", "jwt": string(jwt)})
	if status != 200 || r.Auth.Lease <= 0 {
		return ""
	}
	v.token = r.Auth.Token
	v.refresh = time.Now().Add(time.Duration(r.Auth.Lease) * time.Second * 3 / 4)
	return v.token
}
func (v *vault) wrap(ctx context.Context, c create) (ticket, int) {
	token := v.login(ctx)
	if token == "" {
		return ticket{}, 503
	}
	r, status := v.post(ctx, "sys/wrapping/wrap", token, c.TTL, c.envelope)
	if status == 403 {
		v.mu.Lock()
		if v.token == token {
			v.refresh = time.Time{}
		}
		v.mu.Unlock()
	}
	if status != 200 || r.Wrap.TTL != c.TTL || !validToken.MatchString(r.Wrap.Token) {
		return ticket{}, 503
	}
	return r.Wrap.ticket, 200
}
func (v *vault) unwrap(ctx context.Context, t ticket) (envelope, int) {
	// Never retry a single-use operation or use the application token to unwrap.
	r, status := v.post(ctx, "sys/wrapping/unwrap", t.Token, 0, struct{}{})
	if status == 400 || status == 403 {
		for _, msg := range r.Errors {
			if msg == "wrapping token is not valid or does not exist" || msg == "invalid token" {
				return envelope{}, 410
			}
		}
	}
	if status != 200 || !r.Data.valid() {
		return envelope{}, 503
	}
	return r.Data, 200
}
