package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/MB512/stackbelay/internal/notify"
)

type fakeSender struct {
	target notify.Target
	msg    notify.Message
	err    error
}

func (f *fakeSender) Send(_ context.Context, t notify.Target, m notify.Message) error {
	f.target, f.msg = t, m
	return f.err
}

func TestNotifyTest(t *testing.T) {
	env := map[string]string{"STACKS_ROOT": "/home/docker", "STACKBELAY_HOSTNAME": "nas01.lan",
		"STACKBELAY_NTFY_URL": "https://ntfy.example.org/backups", "STACKBELAY_NTFY_TOKEN": "tk_1"}
	getenv := func(k string) string { return env[k] }
	noFile := func(string) ([]byte, error) { return nil, errors.New("no file") }
	var out strings.Builder

	f := &fakeSender{}
	if code := notifyTest(context.Background(), getenv, noFile, f, &out); code != 0 {
		t.Fatalf("code %d: %s", code, out.String())
	}
	if f.target != (notify.Target{ServerURL: "https://ntfy.example.org", Topic: "backups", Token: "tk_1"}) ||
		f.msg.Title != "🔔 StackBelay test · nas01" || strings.Contains(out.String(), "tk_1") || strings.Contains(out.String(), "backups") {
		t.Errorf("target %+v, message %+v, output %q", f.target, f.msg, out.String())
	}

	f.err = errors.New("ntfy answered 401")
	if code := notifyTest(context.Background(), getenv, noFile, f, &out); code != 1 {
		t.Errorf("failed send: code %d", code)
	}

	delete(env, "STACKBELAY_NTFY_URL")
	delete(env, "STACKBELAY_NTFY_TOKEN")
	out.Reset()
	if code := notifyTest(context.Background(), getenv, noFile, f, &out); code != 2 || !strings.Contains(out.String(), "notifications are off") {
		t.Errorf("off: code %d, %q", code, out.String())
	}
}
