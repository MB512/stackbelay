package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MB512/stackbelay/internal/docker"
	"github.com/MB512/stackbelay/internal/store"
)

func TestOverviewAttention(t *testing.T) {
	e, alice, _ := setupJobsEnv(t) // web has a repository, db not; alice may back up web
	e.setupStatus()                // stack directories; every stack runs
	ctx := context.Background()
	webID, _ := e.st.StackByName(ctx, "web")
	dbID, _ := e.st.StackByName(ctx, "db")

	r := e.get("/overview/attention")
	expect(t, r, http.StatusOK, "")
	for _, want := range []string{
		"2 items need attention:",
		`<a href="/stacks/web/settings">web</a>: no backup schedule`,
		`<a href="/stacks/db/settings">db</a>: no repository`,
		"no registry check since the manager started",
		`action="/overview/check-updates"`,
	} {
		if !strings.Contains(r.body, want) {
			t.Errorf("admin lacks %q:\n%s", want, r.body)
		}
	}

	// alice sees only web, linked to its Status tab (Settings is admin only),
	// and cannot check for updates (no update right).
	r = e.do(alice, http.MethodGet, "/overview/attention", nil, nil)
	if !strings.Contains(r.body, "1 item needs attention:") || !strings.Contains(r.body, `<a href="/stacks/web">web</a>: no backup schedule`) ||
		strings.Contains(r.body, "db") || strings.Contains(r.body, "check-updates") {
		t.Errorf("alice:\n%s", r.body)
	}

	// The intent clears both (issue #51); standby is listed with its note.
	if err := e.st.SetStackIntent(ctx, dbID.ID, store.BackupNotNeeded, store.RunAlways, ""); err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetStackIntent(ctx, webID.ID, store.BackupRequired, store.RunStandby, "waiting for DNS"); err != nil {
		t.Fatal(err)
	}
	r = e.get("/overview/attention")
	if !strings.Contains(r.body, "All 1 stack OK.") ||
		!strings.Contains(r.body, `In standby: <a href="/stacks/web">web</a> (waiting for DNS)`) {
		t.Errorf("after intent:\n%s", r.body)
	}
}

func TestOverviewCheckUpdates(t *testing.T) {
	e, alice, _ := setupJobsEnv(t)
	e.setupStatus()
	u := &fakeUpdates{checks: []docker.ImageCheck{{Service: "app", Image: "nginx:1", Running: true, Status: docker.UpdateAvailable}}}
	e.server.Updates = u
	token := e.csrf("/")

	r := e.do(e.client, http.MethodPost, "/overview/check-updates", url.Values{"csrf_token": {token}},
		map[string]string{"HX-Request": "true"})
	expect(t, r, http.StatusOK, "")
	if len(u.dirs) != 2 || !strings.Contains(r.body, "Checked 2 stacks for updates.") ||
		!strings.Contains(r.body, `updates available: <a href="/stacks/db/update">db</a>, <a href="/stacks/web/update">web</a>`) ||
		!strings.Contains(r.body, "checked <span") {
		t.Errorf("check now (%d checks):\n%s", len(u.dirs), r.body)
	}
	if auditActions(t, e.st)["updates.check"] != 1 {
		t.Error("no audit entry")
	}

	// Without JavaScript: a redirect to the overview.
	expect(t, e.post("/overview/check-updates", url.Values{"csrf_token": {token}}), http.StatusSeeOther, "/")

	// alice has no update right: nothing is checked.
	u.dirs = nil
	aliceToken := csrfOf(e, alice, "/")
	r = e.do(alice, http.MethodPost, "/overview/check-updates", url.Values{"csrf_token": {aliceToken}},
		map[string]string{"HX-Request": "true"})
	if len(u.dirs) != 0 || !strings.Contains(r.body, "Checked 0 stacks") {
		t.Errorf("alice (%d checks):\n%s", len(u.dirs), r.body)
	}

	// A CSRF token is required.
	if r := e.post("/overview/check-updates", nil); r.status != http.StatusForbidden {
		t.Errorf("without token: %d", r.status)
	}
}

func TestRecordUpdateCheck(t *testing.T) {
	e, _, _ := setupJobsEnv(t)
	e.setupStatus()
	web, _ := e.st.StackByName(context.Background(), "web")
	db, _ := e.st.StackByName(context.Background(), "db")

	// Checks of the summary show up like manual ones; a failed one is no update.
	e.server.RecordUpdateCheck(web.ID, e.clock(), []docker.ImageCheck{{Service: "app", Running: true, Status: docker.UpdateAvailable}}, nil)
	e.server.RecordUpdateCheck(db.ID, e.clock(), nil, errors.New("registry down"))
	r := e.get("/overview/attention")
	if !strings.Contains(r.body, `updates available: <a href="/stacks/web/update">web</a></li>`) {
		t.Errorf("attention:\n%s", r.body)
	}
	if res := e.server.updateResults.get(db.ID); res == nil || !strings.Contains(res.Error, "registry down") {
		t.Errorf("failed check: %+v", res)
	}
}

func TestOverviewSkipsRemovedDirectory(t *testing.T) {
	e, _, _ := setupJobsEnv(t)
	e.setupStatus()
	// db's directory is removed while the manager runs: the database still
	// says present until the next discovery (issue #53).
	if err := os.RemoveAll(filepath.Join(e.server.StacksRoot, "db")); err != nil {
		t.Fatal(err)
	}
	r := e.get("/overview/attention")
	if strings.Contains(r.body, "db") || !strings.Contains(r.body, "1 item needs attention:") {
		t.Errorf("attention:\n%s", r.body)
	}
}
