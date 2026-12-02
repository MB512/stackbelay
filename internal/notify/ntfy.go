package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Target is where messages go: an ntfy server, a topic and an optional
// access token (STACKBELAY_NTFY_URL, STACKBELAY_NTFY_TOKEN).
type Target struct {
	ServerURL string
	Topic     string
	Token     string
}

// NTFY sends messages to an ntfy server with its JSON publishing API, which
// carries UTF-8 titles (HTTP headers would not).
type NTFY struct {
	// Client defaults to one with a 15 s timeout.
	Client *http.Client
}

// Send publishes m to t.
func (n *NTFY) Send(ctx context.Context, t Target, m Message) error {
	body, err := json.Marshal(struct {
		Topic    string `json:"topic"`
		Title    string `json:"title"`
		Message  string `json:"message"`
		Priority int    `json:"priority"`
	}{t.Topic, m.Title, m.Body, m.Priority})
	if err != nil {
		return fmt.Errorf("encoding message: %w", err)
	}
	// JSON is posted to the server's root, the topic is in the body.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(t.ServerURL, "/")+"/", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("building ntfy request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if t.Token != "" {
		req.Header.Set("Authorization", "Bearer "+t.Token)
	}
	client := n.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req) //nolint:gosec // G704: the server URL comes from the configuration and is validated
	if err != nil {
		// *url.Error names the URL, which holds no credentials (refused by
		// the configuration).
		return fmt.Errorf("sending to ntfy: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		// ntfy explains errors in a short JSON body, e.g. {"error":"unauthorized"}.
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("ntfy answered %s: %s", resp.Status, strings.TrimSpace(string(snippet)))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10)) // lets the connection be reused
	return nil
}
