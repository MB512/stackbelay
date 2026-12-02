package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

// heartbeatInterval is how often the heartbeat URL is requested.
const heartbeatInterval = time.Minute

// heartbeat requests a URL with GET once a minute while the manager works
// (issue #57): a dead man's switch such as Healthchecks.io alerts when the
// requests stop. The URL is a secret and never logged. There are no
// retries: the next beat is the retry.
type heartbeat struct {
	URL string
	// Check reports whether the manager works (the database answers);
	// no request is sent while it fails.
	Check  func(ctx context.Context) error
	Client *http.Client // default: 10 s timeout
	Logger *slog.Logger

	failing bool // the last beat failed; only changes are logged
}

// run beats at once and then every interval until ctx is cancelled.
func (h *heartbeat) run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		h.step(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// step sends one beat and logs when the outcome changes.
func (h *heartbeat) step(ctx context.Context) {
	err := h.beat(ctx)
	switch {
	case ctx.Err() != nil:
	case err != nil && !h.failing:
		h.Logger.Warn("heartbeat failed; logged again when it works", "error", err)
	case err == nil && h.failing:
		h.Logger.Info("heartbeat works again")
	}
	h.failing = err != nil
}

// beat checks the manager and sends the request.
func (h *heartbeat) beat(ctx context.Context) error {
	if err := h.Check(ctx); err != nil {
		return fmt.Errorf("not sent, the manager does not work: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.URL, nil)
	if err != nil {
		return errors.New("invalid URL")
	}
	client := h.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req) //nolint:gosec // G704: the URL comes from the configuration and is validated
	if err != nil {
		// *url.Error repeats the URL, which holds the secret: keep only
		// the cause.
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10)) // lets the connection be reused
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("answered %s", resp.Status)
	}
	return nil
}
