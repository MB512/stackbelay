package main

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MB512/stackbelay/internal/secrets"
	"github.com/MB512/stackbelay/internal/store"
)

func TestRediscoverOnce(t *testing.T) {
	ctx := context.Background()
	box, err := secrets.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "db.sqlite"), box)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	root := t.TempDir()
	mkStack := func(name string) {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "compose.yml"), []byte("services: {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	present := func() []string {
		list, err := st.ListStacks(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range list {
			if s.Present {
				out = append(out, s.Name)
			}
		}
		return out
	}
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))

	mkStack("web")
	mkStack("db")
	last := rediscoverOnce(ctx, root, st, log, nil)
	if !slices.Equal(last, []string{"db", "web"}) || !slices.Equal(present(), []string{"db", "web"}) {
		t.Fatalf("first: %v, present %v", last, present())
	}

	// db is deleted, wiki added while the manager runs.
	if err := os.RemoveAll(filepath.Join(root, "db")); err != nil {
		t.Fatal(err)
	}
	mkStack("wiki")
	logs.Reset()
	last = rediscoverOnce(ctx, root, st, log, last)
	if !slices.Equal(present(), []string{"web", "wiki"}) || !strings.Contains(logs.String(), "added=[wiki] removed=[db]") {
		t.Fatalf("after change: present %v, log %s", present(), logs.String())
	}

	// No change: nothing logged.
	logs.Reset()
	last = rediscoverOnce(ctx, root, st, log, last)
	if logs.Len() != 0 {
		t.Errorf("logged without change: %s", logs.String())
	}

	// An unreadable root changes nothing.
	got := rediscoverOnce(ctx, filepath.Join(root, "gone"), st, log, last)
	if !slices.Equal(got, last) || !slices.Equal(present(), []string{"web", "wiki"}) {
		t.Errorf("failed scan: %v, present %v", got, present())
	}
}
