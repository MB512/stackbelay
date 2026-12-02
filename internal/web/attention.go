package web

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/MB512/stackbelay/internal/docker"
	"github.com/MB512/stackbelay/internal/jobs"
	"github.com/MB512/stackbelay/internal/store"
)

// What needs attention now (issues #52, #51): the rules of the overview's
// attention block, applied to stackFacts.

// attentionKind is what is wrong with a stack; the overview links each
// kind to where it is fixed.
type attentionKind string

const (
	attentionRestoreIncomplete attentionKind = "restore_incomplete"
	attentionNoRepository      attentionKind = "no_repository"
	attentionBackupFailed      attentionKind = "backup_failed"
	attentionNoSchedule        attentionKind = "no_schedule"
	attentionNeverBackedUp     attentionKind = "never_backed_up"
	attentionStale             attentionKind = "stale" // last backup too old
	attentionDegraded          attentionKind = "degraded"
	attentionStopped           attentionKind = "stopped"
)

// attentionItem is one problem of one stack.
type attentionItem struct {
	Stack string
	Kind  attentionKind
	Text  string // "no backup for 5 d"
	JobID string // attentionBackupFailed: the failed job
}

// attention is what needs attention, most important first per stack.
type attention struct {
	Stacks  int             // stacks covered (not in standby)
	Items   []attentionItem // in the order of the stacks
	Updates []string        // stacks with newer images; one item together
	Standby []string        // stacks in standby; not attention
}

// count is the number of items: the stacks with updates count as one.
func (a attention) count() int {
	n := len(a.Items)
	if len(a.Updates) > 0 {
		n++
	}
	return n
}

// stackFacts is what the attention rules look at for one stack.
type stackFacts struct {
	Name              string
	HasRepository     bool
	HasBackupSchedule bool
	LastBackup        store.JobBrief // newest backup job; zero if none
	LastGood          time.Time      // newest consistent snapshot; zero if none
	Busy              bool           // a job of the stack runs
	Condition         docker.Condition
	Problems          []string // of a degraded stack
	StoppedOnPurpose  bool     // the newest stop/start job stopped it
	RestoreIncomplete bool
	UpdatesAvailable  bool
	Backup            store.BackupIntent
	Run               store.RunIntent
}

// buildAttentionItems applies the rules at now: an incomplete restore, a
// failed or stale backup, a missing repository or schedule, a degraded or
// unexpectedly stopped stack; then the stacks with updates. Stacks in
// standby are only listed in Standby. The admin's intent (issue #51) drops
// what is intended.
func buildAttentionItems(stacks []stackFacts, now time.Time, maxAge time.Duration) attention {
	var a attention
	for _, st := range stacks {
		if st.Run == store.RunStandby {
			a.Standby = append(a.Standby, st.Name)
			continue
		}
		a.Stacks++
		add := func(kind attentionKind, text, jobID string) {
			a.Items = append(a.Items, attentionItem{Stack: st.Name, Kind: kind, Text: text, JobID: jobID})
		}
		if st.RestoreIncomplete {
			add(attentionRestoreIncomplete, "restore incomplete", "")
		}
		if kind, text := backupAttention(st, now, maxAge); kind == attentionBackupFailed {
			add(kind, text, st.LastBackup.ID)
		} else if kind != "" {
			add(kind, text, "")
		}
		if !st.Busy {
			switch {
			case st.Condition == docker.ConditionDegraded:
				add(attentionDegraded, fmt.Sprintf("degraded (%s)", strings.Join(st.Problems, "; ")), "")
			case st.Condition == docker.ConditionStopped && !st.StoppedOnPurpose && st.Run != store.RunOnDemand:
				add(attentionStopped, "stopped", "")
			}
		}
		if st.UpdatesAvailable {
			a.Updates = append(a.Updates, st.Name)
		}
	}
	return a
}

// backupAttention is the backup problem of a stack, "" if none. A stack
// that needs no backup only reports a failed backup (someone ran one); an
// on-demand stack needs no schedule and no recent backup, only one at all.
func backupAttention(st stackFacts, now time.Time, maxAge time.Duration) (attentionKind, string) {
	failed := st.LastBackup.State == jobs.StateFailed
	switch {
	case st.Backup == store.BackupNotNeeded:
		if failed && st.HasRepository {
			return attentionBackupFailed, "last backup failed, " + lastGood(st.LastGood, now)
		}
		return "", ""
	case !st.HasRepository:
		return attentionNoRepository, "no repository"
	case failed:
		return attentionBackupFailed, "last backup failed, " + lastGood(st.LastGood, now)
	case st.Run == store.RunOnDemand:
		if st.LastGood.IsZero() {
			return attentionNeverBackedUp, "never backed up"
		}
		return "", ""
	case !st.HasBackupSchedule:
		return attentionNoSchedule, "no backup schedule"
	case st.LastGood.IsZero():
		return attentionNeverBackedUp, "never backed up"
	case now.Sub(st.LastGood) > maxAge:
		return attentionStale, "no backup for " + formatAge(now.Sub(st.LastGood))
	}
	return "", ""
}

func lastGood(t, now time.Time) string {
	if t.IsZero() {
		return "never succeeded"
	}
	return "last good " + formatAge(now.Sub(t)) + " ago"
}

// stackRecords are the database facts of all stacks the rules need besides
// store.StackSummary. Load them once per page.
type stackRecords struct {
	scheduled, onPurpose, busy map[int64]bool
}

// loadStackRecords reads the records.
func (s *Server) loadStackRecords(ctx context.Context) (stackRecords, error) {
	var r stackRecords
	var err error
	if r.scheduled, err = s.Store.StacksWithBackupSchedule(ctx); err != nil {
		return r, err
	}
	if r.onPurpose, err = s.Store.StoppedOnPurpose(ctx); err != nil {
		return r, err
	}
	running, err := s.Store.JobsInState(ctx, jobs.StateRunning)
	if err != nil {
		return r, err
	}
	r.busy = map[int64]bool{}
	for _, j := range running {
		r.busy[j.StackID] = true
	}
	return r, nil
}

// facts returns what the database knows about a stack. The caller adds
// what only the stack directory and docker know.
func (r stackRecords) facts(sum store.StackSummary) stackFacts {
	return stackFacts{Name: sum.Name, HasRepository: sum.HasRepository, HasBackupSchedule: r.scheduled[sum.ID],
		LastBackup: sum.LastBackup, LastGood: sum.LastFinal.Time, Busy: r.busy[sum.ID],
		StoppedOnPurpose: r.onPurpose[sum.ID], Backup: sum.Backup, Run: sum.Run}
}
