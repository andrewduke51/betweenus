package main

import (
	"context"
	"embed"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sync"
	"time"
)

//go:embed web/*
var web embed.FS

type envelope struct {
	Ciphertext []byte `json:"ciphertext"`
	Nonce      []byte `json:"nonce"`
}

func (e envelope) valid() bool {
	return len(e.Ciphertext) > 16 && len(e.Ciphertext) <= 4112 && len(e.Nonce) == 12
}

type create struct {
	envelope
	TTL int `json:"ttl"`
}
type ticket struct {
	Token string `json:"token"`
}

var validToken = regexp.MustCompile("^[a-zA-Z0-9_.-]{16,512}$")

type backend interface {
	wrap(context.Context, create) (ticket, int)
	unwrap(context.Context, ticket) (envelope, int)
}

func decode(r *http.Request, v any) bool {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
}
func handler(origin string, b backend) http.Handler {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.User != nil || origin != u.Scheme+"://"+u.Host || (u.Scheme != "https" && origin != "http://127.0.0.1:8080") {
		panic("invalid origin")
	}
	var mu sync.Mutex
	counts := map[string]int{}
	reset := time.Now().Add(time.Minute)
	allowed := func(addr string) bool {
		mu.Lock()
		defer mu.Unlock()
		if time.Now().After(reset) {
			clear(counts)
			reset = time.Now().Add(time.Minute)
		}
		ip, _, e := net.SplitHostPort(addr)
		if e != nil {
			return false
		}
		if counts[ip] == 0 && len(counts) >= 4096 {
			return false
		}
		counts[ip]++
		return counts[ip] <= 30
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if r.URL.Path == "/healthz" {
			w.WriteHeader(204)
			return
		}
		if r.Host != u.Host || r.URL.RawQuery != "" {
			w.WriteHeader(400)
			return
		}
		switch r.URL.Path {
		case "/", "/app.js", "/style.css":
			if r.Method != "GET" && r.Method != "HEAD" {
				w.WriteHeader(405)
				return
			}
			path := r.URL.Path
			if path == "/" {
				path = "/index.html"
			}
			data, _ := web.ReadFile("web" + path)
			h.Set("Content-Type", map[string]string{"/index.html": "text/html; charset=utf-8", "/app.js": "text/javascript", "/style.css": "text/css"}[path])
			w.Write(data)
			return
		case "/wrap", "/reveal":
		default:
			w.WriteHeader(404)
			return
		}
		if r.Method != "POST" {
			w.WriteHeader(405)
			return
		}
		if r.Header.Get("Origin") != origin || r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(403)
			return
		}
		if !allowed(r.RemoteAddr) {
			w.WriteHeader(429)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 6144)
		ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
		defer cancel()
		var result any
		var code int
		if r.URL.Path == "/wrap" {
			var c create
			if !decode(r, &c) || !c.valid() || c.TTL < 60 || c.TTL > 3600 {
				w.WriteHeader(400)
				return
			}
			result, code = b.wrap(ctx, c)
		} else {
			var t ticket
			if !decode(r, &t) || !validToken.MatchString(t.Token) {
				w.WriteHeader(400)
				return
			}
			result, code = b.unwrap(ctx, t)
		}
		h.Set("Content-Type", "application/json")
		w.WriteHeader(code)
		if code == 200 {
			json.NewEncoder(w).Encode(result)
		}
	})
}
func main() {
	v := newVault()
	s := http.Server{Addr: ":8080", Handler: handler(os.Getenv("ORIGIN"), v), ReadTimeout: 5 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192, ErrorLog: log.New(io.Discard, "", 0)}
	if s.ListenAndServe() != nil {
		os.Exit(1)
	}
}
