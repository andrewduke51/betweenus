package main

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"time"
)

// No request bodies, tokens, IPs, identities, or URLs are retained here.
// These counters reset when a process starts; they are not historical totals.
type usageMetrics struct {
	startedAt     int64
	created       atomic.Uint64
	revealed      atomic.Uint64
	unavailable   atomic.Uint64
	backendErrors atomic.Uint64
}

func newUsageMetrics() *usageMetrics { return &usageMetrics{startedAt: time.Now().Unix()} }

func (m *usageMetrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/metrics" || r.URL.RawQuery != "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]uint64{
		"started_at": uint64(m.startedAt), "created": m.created.Load(),
		"revealed": m.revealed.Load(), "unavailable": m.unavailable.Load(),
		"backend_errors": m.backendErrors.Load(),
	})
}

type observedBackend struct {
	backend
	metrics *usageMetrics
}

func (b observedBackend) wrap(ctx context.Context, c create) (ticket, int) {
	result, code := b.backend.wrap(ctx, c)
	if code == http.StatusOK {
		b.metrics.created.Add(1)
	} else if code >= 500 {
		b.metrics.backendErrors.Add(1)
	}
	return result, code
}

func (b observedBackend) unwrap(ctx context.Context, t ticket) (envelope, int) {
	result, code := b.backend.unwrap(ctx, t)
	if code == http.StatusOK {
		b.metrics.revealed.Add(1)
	} else if code == http.StatusGone {
		b.metrics.unavailable.Add(1)
	} else if code >= 500 {
		b.metrics.backendErrors.Add(1)
	}
	return result, code
}
