package notify

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/MB512/stackbelay/internal/docker"
	"github.com/MB512/stackbelay/internal/jobs"
	"github.com/MB512/stackbelay/internal/store"
)

// What needs attention now (issues #48, #51, #52). The summary and the
// overview page build it with the same rules from StackFacts.

// AttentionKind is what is wrong with a stack. The overview page links
// each kind to where it is fixed.
type AttentionKind string

// Attention kinds.
const (
	AttentionRestoreIncomplete AttentionKind = "restore_incomplete"
	AttentionNoRepository      AttentionKind = "no_repository"
	AttentionBackupFailed      AttentionKind = "backup_failed"
	AttentionNoSchedule        AttentionKind = "no_schedule"
	AttentionNeverBackedUp     AttentionKind = "never_backed_up"
	AttentionStale             AttentionKind = "stale"   // last backup too old
	AttentionChanged           AttentionKind = "changed" // on demand: ran since the last backup
	AttentionDegraded          AttentionKind = "degraded"
	AttentionStopped           AttentionKind = "stopped"
)

// AttentionItem is one problem of one stack.
type AttentionItem struct {
	Stack string
	Kind  AttentionKind
	Text  string // "no backup for 5 d"
	JobID string // AttentionBackupFailed: the failed job
}

// Attention is what needs attention, most important first per stack.
type Attention struct {
	Stacks  int             // stacks covered (present, not muted, not in standby)
	Items   []AttentionItem // in the order of the stacks
	Updates []string        // stacks with newer images; one item together
	Standby []string        // stacks in standby (issue #51); not attention
}

// Count is the number of items: the stacks with updates count as one.
func (a Attention) Count() int {
	n := len(a.Items)
	if len(a.Updates) > 0 {
		n++
	}
	return n
}

// Lines are the items as text: "immich: no backup schedule", then
// "updates available: a, b".
func (a Attention) Lines() []string {
	var lines []string
	for _, it := range a.Items {
		lines = append(lines, it.Stack+": "+it.Text)
	}
	if len(a.Updates) > 0 {
		lines = append(lines, "updates available: "+strings.Join(a.Updates, ", "))
	}
	return lines
}

// BuildAttention lists what needs attention at now, per stack: an
// incomplete restore, a failed or stale backup, a missing repository or
// schedule, a degraded or unexpectedly stopped stack; then the stacks
// with updates. Muted stacks are left out, stacks in standby are only
// listed in Standby. The admin's intent (issue #51) drops what is
// intended.
func BuildAttention(stacks []StackFacts, now time.Time, staleAfter time.Duration) Attention {
	var a Attention
	for _, st := range stacks {
		if st.Muted {
			continue
		}
		if st.Run == store.RunStandby {
			a.Standby = append(a.Standby, st.Name)
			continue
		}
		a.Stacks++
		add := func(kind AttentionKind, text string) {
			a.Items = append(a.Items, AttentionItem{Stack: st.Name, Kind: kind, Text: text})
		}
		if st.RestoreIncomplete {
			add(AttentionRestoreIncomplete, "restore incomplete")
		}
		if kind, text := backupAttention(st, now, staleAfter); kind != "" {
			add(kind, text)
			if kind == AttentionBackupFailed {
				a.Items[len(a.Items)-1].JobID = st.LastBackup.ID
			}
		}
		if !st.Busy {
			switch {
			case st.Condition == docker.ConditionDegraded:
				add(AttentionDegraded, fmt.Sprintf("degraded (%s)", strings.Join(st.Problems, "; ")))
			case st.Condition == docker.ConditionStopped && !st.StoppedOnPurpose && st.Run != store.RunOnDemand:
				add(AttentionStopped, "stopped")
			}
		}
		if st.UpdatesAvailable > 0 {
			a.Updates = append(a.Updates, st.Name)
		}
	}
	return a
}

// backupAttention is the backup problem of a stack, "" if none. A stack
// that needs no backup only reports a failed backup (someone ran one); an
// on-demand stack needs no schedule, only a backup after each run.
func backupAttention(st StackFacts, now time.Time, staleAfter time.Duration) (AttentionKind, string) {
	failed := st.LastBackup.State == jobs.StateFailed
	switch {
	case st.Backup == store.BackupNotNeeded:
		if failed && st.HasRepository {
			return AttentionBackupFailed, "last backup failed, " + lastGood(st.LastGood, now)
		}
		return "", ""
	case !st.HasRepository:
		return AttentionNoRepository, "no repository"
	case failed:
		return AttentionBackupFailed, "last backup failed, " + lastGood(st.LastGood, now)
	case st.Run == store.RunOnDemand:
		switch {
		case st.LastGood.IsZero():
			return AttentionNeverBackedUp, "never backed up"
		case st.RanSinceBackup:
			return AttentionChanged, "changed since last backup"
		}
		return "", ""
	case !st.HasBackupSchedule:
		return AttentionNoSchedule, "no backup schedule"
	case st.LastGood.IsZero():
		return AttentionNeverBackedUp, "never backed up"
	case now.Sub(st.LastGood) > staleAfter:
		return AttentionStale, "no backup for " + formatAge(now.Sub(st.LastGood))
	}
	return "", ""
}

// RecordsStore is what StackRecords are loaded from (*store.Store).
type RecordsStore interface {
	MutedStacks(ctx context.Context) (map[int64]bool, error)
	StacksWithBackupSchedule(ctx context.Context) (map[int64]bool, error)
	StoppedOnPurpose(ctx context.Context) (map[int64]bool, error)
	StackHealths(ctx context.Context) (map[int64]store.StackHealth, error)
	JobsInState(ctx context.Context, state jobs.State) ([]store.Job, error)
}

// StackRecords are the database facts of all stacks that attention needs
// besides store.StackSummary. Load them once per summary or page.
type StackRecords struct {
	muted, scheduled, onPurpose, busy map[int64]bool
	healths                           map[int64]store.StackHealth
}

// LoadStackRecords reads the records.
func LoadStackRecords(ctx context.Context, st RecordsStore) (StackRecords, error) {
	var r StackRecords
	var err error
	if r.muted, err = st.MutedStacks(ctx); err != nil {
		return r, err
	}
	if r.scheduled, err = st.StacksWithBackupSchedule(ctx); err != nil {
		return r, err
	}
	if r.onPurpose, err = st.StoppedOnPurpose(ctx); err != nil {
		return r, err
	}
	if r.healths, err = st.StackHealths(ctx); err != nil {
		return r, err
	}
	running, err := st.JobsInState(ctx, jobs.StateRunning)
	if err != nil {
		return r, err
	}
	r.busy = map[int64]bool{}
	for _, j := range running {
		r.busy[j.StackID] = true
	}
	return r, nil
}

// Facts returns what the database knows about a stack. The caller adds
// what only the stack directory and docker know (RestoreIncomplete,
// Condition, Problems, UpdatesAvailable).
func (r StackRecords) Facts(sum store.StackSummary) StackFacts {
	f := StackFacts{Name: sum.Name, Muted: r.muted[sum.ID], HasRepository: sum.HasRepository,
		HasBackupSchedule: r.scheduled[sum.ID], LastBackup: sum.LastBackup, LastGood: sum.LastFinal.Time,
		Busy: r.busy[sum.ID], StoppedOnPurpose: r.onPurpose[sum.ID], Backup: sum.Backup, Run: sum.Run}
	if h, ok := r.healths[sum.ID]; ok {
		f.RanSinceBackup = ranSince(h, f.LastGood)
	}
	return f
}

// ranSince reports whether the stack monitor saw the stack run after t:
// it runs now, or it stopped after t. A backup of a stopped stack leaves
// it stopped, so "use, stop, back up" does not count as a run.
func ranSince(h store.StackHealth, t time.Time) bool {
	switch h.State {
	case stateStarted, stateDegraded:
		return true
	case stateStopped, stateUnknown:
		return h.Since.After(t)
	}
	return false
}
