package main

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestPrivateHTTPS(t *testing.T) {
	const host = "betweenus.uneat.space"
	t.Setenv("TRUSTED_PROXY", "127.0.0.1/32")
	h := handler("https://"+host, nil)
	ts := httptest.NewTLSServer(h)
	defer ts.Close()
	call := func(addr, site, path string) int {
		r, _ := http.NewRequest("POST", ts.URL+path, strings.NewReader("{}"))
		r.Host = host
		r.Header.Set("X-Real-IP", addr)
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set("Origin", site)
		r.Header.Set("Content-Type", "application/json")
		res, e := ts.Client().Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		if res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("Strict-Transport-Security") == "" {
			t.Fatal("headers")
		}
		return res.StatusCode
	}
	site := "https://" + host
	if call("192.0.2.1", "https://example.org", "/wrap") != 403 {
		t.Fatal("origin")
	}
	for i := 0; i < 10; i++ {
		if call("192.0.2.1", site, "/wrap") != 400 {
			t.Fatal("budget")
		}
	}
	if call("192.0.2.1", site, "/wrap") != 429 || call("192.0.2.1", site, "/reveal") != 400 || call("192.0.2.2", site, "/wrap") != 400 {
		t.Fatal("separation")
	}
	r := httptest.NewRequest("GET", "http://"+host+"/", nil)
	r.Header.Set("X-Forwarded-Proto", "https")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("untrusted")
	}
	limit := budget(1, 2)
	ip := netip.MustParseAddr("192.0.2.1")
	if !limit(ip) || !limit(ip.Next()) || limit(ip.Next().Next()) {
		t.Fatal("aggregate")
	}
}
