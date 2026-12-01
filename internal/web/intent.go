package web

import (
	"fmt"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/MB512/stackbelay/internal/auth"
	"github.com/MB512/stackbelay/internal/store"
)

// maxStandbyNote is the longest standby note, in characters.
const maxStandbyNote = 200

// setStackIntent saves what the admin expects of a stack (issue #51):
// whether it needs backups and whether it is expected to run. Admin only,
// Settings tab.
func (s *Server) setStackIntent(w http.ResponseWriter, r *http.Request) {
	st, _, ok := s.loadStack(w, r, auth.ActionView)
	if !ok {
		return
	}
	ctx := r.Context()
	backup := store.BackupIntent(r.PostFormValue("backup"))
	run := store.RunIntent(r.PostFormValue("run"))
	note := strings.TrimSpace(r.PostFormValue("standby_note"))
	switch {
	case !backup.Valid() || !run.Valid():
		s.renderSettings(w, r, st, settingsView{Status: http.StatusBadRequest, Error: "Unknown intent."})
		return
	case utf8.RuneCountInString(note) > maxStandbyNote:
		s.renderSettings(w, r, st, settingsView{Status: http.StatusBadRequest,
			Error: fmt.Sprintf("The standby note is longer than %d characters.", maxStandbyNote)})
		return
	case strings.ContainsFunc(note, unicode.IsControl):
		s.renderSettings(w, r, st, settingsView{Status: http.StatusBadRequest, Error: "The standby note must be a single line."})
		return
	}
	if err := s.Store.SetStackIntent(ctx, st.ID, backup, run, note); err != nil {
		s.internalError(w, r, "saving the stack intent", err)
		return
	}
	s.audit(r, store.AuditEntry{UserID: authFrom(ctx).User.ID, Action: "stack.intent", StackID: st.ID,
		Detail: fmt.Sprintf("backup: %s, run: %s", backup, run)})
	http.Redirect(w, r, settingsURL(st), http.StatusSeeOther) //nolint:gosec // G710: same-site path, see settingsURL
}
