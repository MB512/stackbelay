package web

import (
	"slices"
	"testing"
	"time"

	"github.com/MB512/stackbelay/internal/docker"
	"github.com/MB512/stackbelay/internal/jobs"
	"github.com/MB512/stackbelay/internal/store"
)

func TestBuildAttentionItems(t *testing.T) {
	now := time.Date(2026, 11, 25, 7, 0, 0, 0, time.UTC)
	healthy := func(name string) stackFacts {
		return stackFacts{Name: name, HasRepository: true, HasBackupSchedule: true,
			LastBackup: store.JobBrief{ID: "x", State: jobs.StateSucceeded}, LastGood: now.Add(-6 * time.Hour),
			Condition: docker.ConditionStarted}
	}
	with := func(name string, change func(*stackFacts)) stackFacts {
		f := healthy(name)
		change(&f)
		return f
	}
	stacks := []stackFacts{
		healthy("ok"),
		with("immich", func(f *stackFacts) {
			f.LastBackup.State, f.LastGood = jobs.StateFailed, now.Add(-72*time.Hour)
		}),
		with("paperless", func(f *stackFacts) { f.HasBackupSchedule = false }),
		with("norepo", func(f *stackFacts) { f.HasRepository = false }),
		with("stale", func(f *stackFacts) { f.LastGood = now.Add(-5 * 24 * time.Hour) }),
		with("never", func(f *stackFacts) { f.LastGood = time.Time{} }),
		with("nextcloud", func(f *stackFacts) {
			f.Condition, f.Problems = docker.ConditionDegraded, []string{"redis is not running"}
		}),
		with("crashed", func(f *stackFacts) { f.Condition = docker.ConditionStopped }),
		with("paused", func(f *stackFacts) { f.Condition, f.StoppedOnPurpose = docker.ConditionStopped, true }),
		with("busy", func(f *stackFacts) { f.Condition, f.Busy = docker.ConditionStopped, true }),
		with("halfway", func(f *stackFacts) { f.RestoreIncomplete = true }),
		with("gitea", func(f *stackFacts) { f.UpdatesAvailable = true }),
		with("vaultwarden", func(f *stackFacts) { f.UpdatesAvailable = true }),
		// Intent (issue #51).
		with("staging", func(f *stackFacts) {
			f.Backup, f.HasRepository, f.HasBackupSchedule, f.LastGood = store.BackupNotNeeded, false, false, time.Time{}
		}),
		with("test", func(f *stackFacts) {
			f.Backup, f.HasBackupSchedule, f.LastBackup.State = store.BackupNotNeeded, false, jobs.StateFailed
		}),
		with("adminer", func(f *stackFacts) { // on demand: old backup, no schedule, stopped: fine
			f.Run, f.Condition, f.HasBackupSchedule = store.RunOnDemand, docker.ConditionStopped, false
			f.LastGood = now.Add(-30 * 24 * time.Hour)
		}),
		with("wiki", func(f *stackFacts) { f.Run, f.HasBackupSchedule, f.LastGood = store.RunOnDemand, false, time.Time{} }),
		with("seafile", func(f *stackFacts) {
			f.Run, f.Condition, f.HasBackupSchedule, f.UpdatesAvailable = store.RunStandby, docker.ConditionStopped, false, true
		}),
	}
	a := buildAttentionItems(stacks, now, 48*time.Hour)
	var got []string
	for _, it := range a.Items {
		got = append(got, it.Stack+": "+it.Text)
	}
	want := []string{
		"immich: last backup failed, last good 3 d ago",
		"paperless: no backup schedule",
		"norepo: no repository",
		"stale: no backup for 5 d",
		"never: never backed up",
		"nextcloud: degraded (redis is not running)",
		"crashed: stopped",
		"halfway: restore incomplete",
		"test: last backup failed, last good 6 h ago",
		"wiki: never backed up",
	}
	if !slices.Equal(got, want) {
		t.Errorf("items:\n  got  %q\n  want %q", got, want)
	}
	if !slices.Equal(a.Updates, []string{"gitea", "vaultwarden"}) || a.count() != len(want)+1 {
		t.Errorf("updates %v, count %d", a.Updates, a.count())
	}
	if a.Stacks != len(stacks)-1 || !slices.Equal(a.Standby, []string{"seafile"}) {
		t.Errorf("stacks %d, standby %v", a.Stacks, a.Standby)
	}
	if a.Items[0].JobID != "x" || a.Items[1].JobID != "" {
		t.Errorf("job ids: %+v", a.Items[:2])
	}
	// A longer maximum age (e.g. weekly backups) clears "stale".
	if a := buildAttentionItems([]stackFacts{stacks[4]}, now, 8*24*time.Hour); len(a.Items) != 0 {
		t.Errorf("max age 8 d: %+v", a.Items)
	}
}
