package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type countedBackend struct{ wrapCode, unwrapCode int }

func (b countedBackend) wrap(context.Context, create) (ticket, int) {
	return ticket{Token: "fixture-do-not-expose"}, b.wrapCode
}
func (b countedBackend) unwrap(context.Context, ticket) (envelope, int) {
	return envelope{Ciphertext: []byte("fixture-do-not-expose")}, b.unwrapCode
}

func TestMetricsAggregateOnly(t *testing.T) {
	m := newUsageMetrics()
	for _, b := range []countedBackend{{200, 200}, {503, 410}, {200, 503}} {
		o := observedBackend{b, m}
		o.wrap(context.Background(), create{})
		o.unwrap(context.Background(), ticket{Token: "fixture-do-not-expose"})
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	var got map[string]uint64
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got) != 5 || got["created"] != 2 || got["revealed"] != 1 || got["unavailable"] != 1 || got["backend_errors"] != 2 || got["started_at"] == 0 {
		t.Fatal("unexpected aggregate response")
	}
	w = httptest.NewRecorder()
	handler(origin, countedBackend{200, 200}).ServeHTTP(w, httptest.NewRequest("GET", origin+"/metrics", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("public metrics exposed: %d", w.Code)
	}
}
