package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/MB512/stackbelay/internal/config"
	"github.com/MB512/stackbelay/internal/notify"
)

// notifyTest implements "manager notify-test" (issue #56): it sends a test
// message with the notification settings of the environment, e.g.
// "docker exec stackbelay /app/manager notify-test". Exit codes: 0 sent,
// 1 sending failed, 2 configuration error or notifications off.
func notifyTest(ctx context.Context, getenv func(string) string, readFile func(string) ([]byte, error),
	sender notify.Sender, out io.Writer) int {
	cfg, err := config.LoadManager(getenv, readFile)
	if err != nil {
		fmt.Fprintf(out, "configuration error:\n%v\n", err)
		return 2
	}
	if cfg.NtfyTopic == "" {
		fmt.Fprintln(out, "notifications are off: set STACKBELAY_NTFY_URL (e.g. https://ntfy.sh/my-topic)")
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	host := notify.ShortHost(cfg.Hostname)
	msg := notify.Message{Title: "🔔 StackBelay test · " + host,
		Body: "Notifications work. StackBelay reports failed jobs here.", Priority: notify.PriorityHigh}
	target := notify.Target{ServerURL: cfg.NtfyServer, Topic: cfg.NtfyTopic, Token: cfg.NtfyToken}
	if err := sender.Send(ctx, target, msg); err != nil {
		fmt.Fprintf(out, "sending failed: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "test message sent to %s\n", cfg.NtfyServer)
	return 0
}
