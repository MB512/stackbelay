package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/MB512/stackbelay/internal/store"
)

func TestStackIntent(t *testing.T) {
	e := newEnv(t, true, true)
	e.setupStacks()
	e.loginAdmin()
	token := e.csrf("/stacks/web/settings")
	ctx := context.Background()
	post := func(backup, run, note string) response {
		return e.post("/stacks/web/intent", url.Values{"csrf_token": {token}, "backup": {backup}, "run": {run},
			"standby_note": {note}})
	}

	expect(t, post("not_needed", "standby", "  waiting for DNS  "), http.StatusSeeOther, "/stacks/web/settings")
	st, err := e.st.StackByName(ctx, "web")
	if err != nil {
		t.Fatal(err)
	}
	if st.Backup != store.BackupNotNeeded || st.Run != store.RunStandby || st.StandbyNote != "waiting for DNS" {
		t.Fatalf("saved: %+v", st)
	}
	if r := e.get("/stacks/web/settings"); !strings.Contains(r.body, `value="standby" checked`) {
		t.Errorf("settings tab:\n%s", r.body)
	}
	if r := e.get("/"); !strings.Contains(r.body, ">standby</span>") || !strings.Contains(r.body, "waiting for DNS") ||
		!strings.Contains(r.body, ">not needed</span>") {
		t.Errorf("stack list:\n%s", r.body)
	}

	for _, bad := range []struct{ backup, run, note string }{
		{"maybe", "always", ""},
		{"required", "sometimes", ""},
		{"required", "standby", strings.Repeat("x", maxStandbyNote+1)},
		{"required", "standby", "two\nlines"},
	} {
		if r := post(bad.backup, bad.run, bad.note); r.status != http.StatusBadRequest {
			t.Errorf("%+v: status %d", bad, r.status)
		}
	}
	if st, _ := e.st.StackByName(ctx, "web"); st.Run != store.RunStandby {
		t.Errorf("rejected input changed the stack: %+v", st)
	}
	if auditActions(t, e.st)["stack.intent"] != 1 {
		t.Error("no audit entry")
	}

	alice, _ := e.createUser("alice")
	aliceToken := csrfOf(e, alice, "/")
	expect(t, e.do(alice, http.MethodPost, "/stacks/web/intent",
		url.Values{"csrf_token": {aliceToken}, "backup": {"required"}, "run": {"always"}}, nil), http.StatusForbidden, "")
}
