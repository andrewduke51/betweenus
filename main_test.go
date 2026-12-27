package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const origin = "http://127.0.0.1:8080"

type fixture struct {
	sync.Mutex
	next, logins int
	sealed       bool
	now          time.Time
	items        map[string]create
}

func (f *fixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.Lock()
	defer f.Unlock()
	if f.sealed {
		w.WriteHeader(503)
		return
	}
	token := r.Header.Get("X-Vault-Token")
	switch r.URL.Path {
	case "/v1/auth/betweenus/login":
		var login map[string]string
		if !decode(r, &login) || login["jwt"] != "test-identity" || login["role"] != "betweenus" {
			w.WriteHeader(403)
			return
		}
		f.logins++
		fmt.Fprint(w, `{"auth":{"client_token":"fixture-only","lease_duration":60}}`)
	case "/v1/sys/wrapping/wrap":
		var e envelope
		if token != "fixture-only" || !decode(r, &e) || !e.valid() {
			w.WriteHeader(403)
			return
		}
		ttl, _ := strconv.Atoi(strings.TrimSuffix(r.Header.Get("X-Vault-Wrap-TTL"), "s"))
		f.next++
		key := fmt.Sprintf("fixture-%016d", f.next)
		f.items[key] = create{e, ttl}
		json.NewEncoder(w).Encode(map[string]any{"wrap_info": map[string]any{"token": key, "ttl": ttl}})
	case "/v1/sys/wrapping/unwrap":
		c, ok := f.items[token]
		delete(f.items, token)
		if !ok || int(f.now.Unix()) >= c.TTL {
			w.WriteHeader(400)
			fmt.Fprint(w, `{"errors":["wrapping token is not valid or does not exist"]}`)
			return
		}
		json.NewEncoder(w).Encode(map[string]envelope{"data": c.envelope})
	default:
		w.WriteHeader(404)
	}
}
func setup(t *testing.T) (*fixture, http.Handler) {
	f := &fixture{items: make(map[string]create), now: time.Unix(0, 0)}
	ts := httptest.NewTLSServer(f)
	t.Cleanup(ts.Close)
	file := t.TempDir() + "/identity"
	if os.WriteFile(file, []byte("test-identity"), 0600) != nil {
		t.Fatal("identity")
	}
	return f, handler(origin, &vault{base: ts.URL, client: ts.Client(), jwt: file})
}
func TestFlow(t *testing.T) {
	f, h := setup(t)
	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(old)
	call := func(method, path, body, site string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, origin+path, strings.NewReader(body))
		r.Header.Set("Origin", site)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	raw, _ := json.Marshal(create{envelope{bytes.Repeat([]byte{1}, 30), make([]byte, 12)}, 3600})
	issue := func() string {
		w := call("POST", "/wrap", string(raw), origin)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		return w.Body.String()
	}
	first := issue()
	if call("GET", "/", "", origin).Header().Get("Cache-Control") != "no-store" || call("GET", "/reveal", first, origin).Code != 405 {
		t.Fatal("preview")
	}
	results := make(chan int, 8)
	for i := 0; i < 8; i++ {
		go func() { results <- call("POST", "/reveal", first, origin).Code }()
	}
	counts := map[int]int{}
	for i := 0; i < 8; i++ {
		counts[<-results]++
	}
	if counts[200] != 1 || counts[410] != 7 {
		t.Fatal(counts)
	}
	second := issue()
	f.Lock()
	f.now = time.Unix(3601, 0)
	f.Unlock()
	if call("POST", "/reveal", second, origin).Code != 410 {
		t.Fatal("expiry")
	}
	for _, body := range []string{"{}", string(raw) + "{}", strings.Replace(string(raw), "3600}", "3601}", 1), strings.Repeat("x", 7000), `{"key":"private-canary"}`} {
		if call("POST", "/wrap", body, origin).Code != 400 {
			t.Fatal("invalid payload")
		}
	}
	if call("POST", "/wrap", string(raw), "https://example.org").Code != 403 {
		t.Fatal("origin")
	}
	f.Lock()
	f.sealed = true
	f.Unlock()
	if call("POST", "/wrap", string(raw), origin).Code != 503 || call("POST", "/reveal", second, origin).Code != 503 {
		t.Fatal("unavailable")
	}
	if logs.Len() != 0 {
		t.Fatal("unexpected logging")
	}
	for i := 0; i < 30; i++ {
		call("POST", "/wrap", "{}", origin)
	}
	if call("POST", "/wrap", "{}", origin).Code != 429 {
		t.Fatal("rate limit")
	}
}
func TestBrowser(t *testing.T) {
	if os.Getenv("BROWSER_TEST") != "1" {
		t.Skip("set BROWSER_TEST=1 with Playwright installed")
	}
	_, h := setup(t)
	listener, err := net.Listen("tcp", "127.0.0.1:8080")
	if err != nil {
		t.Fatal(err)
	}
	server := http.Server{Handler: h}
	go server.Serve(listener)
	defer server.Close()
	cmd := exec.Command("python3", "browser_test.py", origin)
	cmd.Stderr = os.Stderr
	if cmd.Run() != nil {
		t.Fatal("browser check failed")
	}
}

func TestExpiryOptions(t *testing.T) {
	_, h := setup(t)
	call := func(method, path, body, site string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, origin+path, strings.NewReader(body))
		r.Header.Set("Origin", site)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	raw, _ := json.Marshal(create{envelope{bytes.Repeat([]byte{1}, 30), make([]byte, 12)}, 3600})
	for _, v := range []string{"86400", "604800", "60", "600", "601", "599", "604799", "604801"} {
		want := 400
		if v == "600" || v == "86400" || v == "604800" {
			want = 200
		}
		if got := call("POST", "/wrap", strings.Replace(string(raw), "3600}", v+"}", 1), origin).Code; got != want {
			t.Fatalf("ttl %s got %d", v, got)
		}
	}
}
