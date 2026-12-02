package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHeartbeat(t *testing.T) {
	var hits atomic.Int32
	var status atomic.Int32
	status.Store(http.StatusOK)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/ping/secret-uuid" {
			t.Errorf("request %s %s", r.Method, r.URL.Path)
		}
		hits.Add(1)
		w.WriteHeader(int(status.Load()))
	}))
	defer srv.Close()

	var logs bytes.Buffer
	dbErr := error(nil)
	h := &heartbeat{URL: srv.URL + "/ping/secret-uuid", Client: srv.Client(),
		Check:  func(context.Context) error { return dbErr },
		Logger: slog.New(slog.NewTextHandler(&logs, nil))}
	ctx := context.Background()

	h.step(ctx)
	if hits.Load() != 1 || logs.Len() != 0 {
		t.Fatalf("first beat: %d hits, log %q", hits.Load(), logs.String())
	}

	// Database down: no request; the failure is logged once.
	dbErr = errors.New("database is locked")
	h.step(ctx)
	h.step(ctx)
	if hits.Load() != 1 || strings.Count(logs.String(), "heartbeat failed") != 1 {
		t.Fatalf("db down: %d hits, log %q", hits.Load(), logs.String())
	}
	dbErr = nil
	h.step(ctx)
	if hits.Load() != 2 || !strings.Contains(logs.String(), "heartbeat works again") {
		t.Fatalf("recovered: %d hits, log %q", hits.Load(), logs.String())
	}

	// A non-2xx answer is a failure.
	status.Store(http.StatusNotFound)
	if err := h.beat(ctx); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("404: %v", err)
	}

	// The URL (with its secret) never appears in errors or logs.
	h.URL = "http://127.0.0.1:1/ping/secret-uuid" // nothing listens there
	h.step(ctx)
	if err := h.beat(ctx); err == nil || strings.Contains(err.Error(), "secret-uuid") {
		t.Errorf("unreachable: %v", err)
	}
	if strings.Contains(logs.String(), "secret-uuid") {
		t.Errorf("log contains the URL: %q", logs.String())
	}
}

func TestHeartbeatRunStops(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer srv.Close()
	h := &heartbeat{URL: srv.URL, Client: srv.Client(), Check: func(context.Context) error { return nil },
		Logger: slog.New(slog.DiscardHandler)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.run(ctx, 10*time.Millisecond); close(done) }()
	time.Sleep(55 * time.Millisecond)
	cancel()
	<-done
	if n := hits.Load(); n < 3 {
		t.Errorf("%d beats in 55 ms at 10 ms", n)
	}
}
