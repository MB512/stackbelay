package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"sync"
	"time"

	"github.com/MB512/stackbelay/internal/auth"
	"github.com/MB512/stackbelay/internal/docker"
	"github.com/MB512/stackbelay/internal/notify"
	"github.com/MB512/stackbelay/internal/stacks"
	"github.com/MB512/stackbelay/internal/store"
)

// The "needs attention" block of the overview page (issue #52): the
// summary's attention rules (notify.BuildAttention) applied to the stacks
// the user may view, now.

// attentionView is the data of the "attention" fragment.
type attentionView struct {
	CSRF    string
	Stacks  int // stacks covered
	Count   int // items, the stacks with updates count as one
	Items   []attentionLink
	Updates []attentionLink // Text is empty
	Standby []standbyLink
	// CheckedAt is the oldest registry check among the stacks that have
	// one; zero if none was checked since the manager started.
	CheckedAt time.Time
	// CanCheck: the user may check at least one stack for updates.
	CanCheck bool
	Message  string // result of "Check now"
}

// attentionLink is one item with the page where it is fixed.
type attentionLink struct {
	Stack, Text, URL string
}

// standbyLink is a stack in standby with its note.
type standbyLink struct {
	Stack, Note, URL string
}

// overviewStack is a stack the user may view, with the user's grant.
type overviewStack struct {
	sum  store.StackSummary
	perm store.Permission
}

// visibleStacks returns the present stacks the user may view whose
// directory exists.
func (s *Server) visibleStacks(ctx context.Context) ([]overviewStack, error) {
	a := authFrom(ctx)
	sums, err := s.Store.StackSummaries(ctx)
	if err != nil {
		return nil, err
	}
	var perms map[int64]store.Permission
	if !a.User.IsAdmin {
		if perms, err = s.Store.PermissionsForUser(ctx, a.User.ID); err != nil {
			return nil, err
		}
	}
	var out []overviewStack
	for _, sum := range sums {
		p := perms[sum.ID] // zero Permission (no grant) if missing, also for admins
		// A directory removed since the last discovery (issue #53) is
		// left out at once, like one discovery already marked missing.
		if _, found := s.stackDir(sum.Stack); sum.Present && found && auth.Allowed(a.User, p, auth.ActionView) {
			out = append(out, overviewStack{sum: sum, perm: p})
		}
	}
	return out, nil
}

// buildAttention collects the facts of the visible stacks and applies the
// attention rules. Stack states come from the state cache, loaded in
// parallel (the cache bounds the docker calls).
func (s *Server) buildAttention(ctx context.Context, list []overviewStack) (attentionView, error) {
	a := authFrom(ctx)
	view := attentionView{CSRF: a.Session.CSRFToken}
	records, err := notify.LoadStackRecords(ctx, s.Store)
	if err != nil {
		return view, err
	}
	settings, err := s.Store.NotifySettings(ctx)
	if err != nil {
		return view, err
	}
	facts := make([]notify.StackFacts, len(list))
	var wg sync.WaitGroup
	for i, os := range list {
		facts[i] = records.Facts(os.sum)
		f := &facts[i]
		if f.Muted || f.Run == store.RunStandby {
			continue
		}
		if s.StacksRoot != "" {
			f.RestoreIncomplete = stacks.RestoreIncomplete(filepath.Join(s.StacksRoot, os.sum.Name))
		}
		if check := s.lastCheckOf(os.sum); check.UpdateAvailable() {
			f.UpdatesAvailable = 1
		}
		if res := s.updateResults.get(os.sum.ID); res != nil && (view.CheckedAt.IsZero() || res.At.Before(view.CheckedAt)) {
			view.CheckedAt = res.At
		}
		if auth.Allowed(a.User, os.perm, auth.ActionUpdate) {
			view.CanCheck = true
		}
		if f.Busy {
			continue
		}
		// wg.Go starts a goroutine and counts it, like collecting
		// Task.Run calls for Task.WhenAll in C#; wg.Wait below waits for
		// all of them.
		wg.Go(func() {
			state, err := s.stackStateOf(ctx, os.sum.Stack)
			if err == nil {
				f.Condition, f.Problems = state.Cond, state.Problems
			}
		})
	}
	wg.Wait()

	att := notify.BuildAttention(facts, s.now(), time.Duration(max(settings.StaleDays, 1))*24*time.Hour)
	view.Stacks, view.Count = att.Stacks, att.Count()
	byName := map[string]overviewStack{}
	for _, os := range list {
		byName[os.sum.Name] = os
	}
	for _, it := range att.Items {
		view.Items = append(view.Items, attentionLink{Stack: it.Stack, Text: it.Text,
			URL: attentionURL(a.User, byName[it.Stack], it)})
	}
	for _, name := range att.Updates {
		u := stackURL(name, "")
		if auth.Allowed(a.User, byName[name].perm, auth.ActionUpdate) {
			u = stackURL(name, "update")
		}
		view.Updates = append(view.Updates, attentionLink{Stack: name, URL: u})
	}
	for _, name := range att.Standby {
		view.Standby = append(view.Standby, standbyLink{Stack: name, Note: byName[name].sum.StandbyNote,
			URL: stackURL(name, "")})
	}
	return view, nil
}

// stackURL is the path of a stack page ("" = Status tab).
func stackURL(name, tab string) string {
	u := "/stacks/" + url.PathEscape(name)
	if tab != "" {
		u += "/" + tab
	}
	return u
}

// attentionURL is where an item is fixed. The Settings tab is for admins
// only; other users get the stack's Status tab.
func attentionURL(user store.User, os overviewStack, it notify.AttentionItem) string {
	switch it.Kind {
	case notify.AttentionNoRepository, notify.AttentionNoSchedule:
		if user.IsAdmin {
			return stackURL(it.Stack, tabSettings)
		}
	case notify.AttentionBackupFailed:
		if it.JobID != "" {
			return "/jobs/" + url.PathEscape(it.JobID)
		}
	case notify.AttentionNeverBackedUp, notify.AttentionStale, notify.AttentionChanged:
		return stackURL(it.Stack, tabBackups)
	}
	return stackURL(it.Stack, "")
}

// overviewAttention answers the lazily loaded attention block
// (GET /overview/attention, HTMX fragment).
func (s *Server) overviewAttention(w http.ResponseWriter, r *http.Request) {
	s.renderAttention(w, r, "")
}

func (s *Server) renderAttention(w http.ResponseWriter, r *http.Request, message string) {
	list, err := s.visibleStacks(r.Context())
	if err != nil {
		s.internalError(w, r, "listing stacks", err)
		return
	}
	view, err := s.buildAttention(r.Context(), list)
	if err != nil {
		s.internalError(w, r, "collecting what needs attention", err)
		return
	}
	view.Message = message
	s.renderPartial(w, "stacks.html", "attention", view)
}

// overviewCheckUpdates runs the update check of every running stack the
// user may update ("Check now", POST /overview/check-updates), one after
// the other within the usual limits, then answers the attention block
// (HTMX) or redirects to the overview. Muted stacks and stacks in standby
// are skipped: they are not listed anyway.
func (s *Server) overviewCheckUpdates(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a := authFrom(ctx)
	list, err := s.visibleStacks(ctx)
	if err != nil {
		s.internalError(w, r, "listing stacks", err)
		return
	}
	muted, err := s.Store.MutedStacks(ctx)
	if err != nil {
		s.internalError(w, r, "listing muted stacks", err)
		return
	}
	checked, failed := 0, 0
	var refused string
	for _, os := range list {
		st := os.sum.Stack
		if muted[st.ID] || st.Standby() || !auth.Allowed(a.User, os.perm, auth.ActionUpdate) {
			continue
		}
		state, err := s.stackStateOf(ctx, st)
		if err != nil || (state.Cond != docker.ConditionStarted && state.Cond != docker.ConditionDegraded) {
			continue // nothing running to check, or busy
		}
		if msg, _ := s.runUpdateCheck(r, st); msg != "" {
			refused = msg
			break
		}
		checked++
		if res := s.updateResults.get(st.ID); res != nil && res.Error != "" {
			failed++
		}
	}
	s.audit(r, store.AuditEntry{UserID: a.User.ID, Action: "updates.check",
		Detail: fmt.Sprintf("stacks checked: %d, failed: %d", checked, failed)})
	message := "Checked " + plural(checked, "stack") + " for updates."
	switch {
	case refused != "":
		message = refused
	case failed > 0:
		message += " " + plural(failed, "check") + " failed; see the Status tab of the stack."
	}
	if !isHTMX(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.renderAttention(w, r, message)
}
