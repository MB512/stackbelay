package store

import (
	"context"
	"testing"
	"time"

	"github.com/MB512/stackbelay/internal/jobs"
)

func TestAttentionFacts(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	web, db := stackID(t, s, "web"), stackID(t, s, "db")
	t0 := time.Date(2026, 11, 18, 7, 0, 0, 0, time.UTC)
	finish := func(id string, stack int64, typ jobs.Type, state jobs.State, at time.Time) {
		t.Helper()
		newJob(t, s, id, stack, typ, at.Add(-time.Minute))
		if err := s.FinishJob(ctx, id, state, "", "", JobResult{}, at); err != nil {
			t.Fatal(err)
		}
	}

	// Stopped on purpose: db's newest operation is a succeeded stop.
	finish("01AAAAAAAAAAAAAAAAAAAAAAA1", web, jobs.TypeBackup, jobs.StateSucceeded, t0)
	finish("01AAAAAAAAAAAAAAAAAAAAAAA2", db, jobs.TypeStop, jobs.StateSucceeded, t0.Add(time.Hour))
	if m, err := s.StoppedOnPurpose(ctx); err != nil || !m[db] || m[web] {
		t.Fatalf("stopped on purpose: %v, %v", m, err)
	}
	finish("01AAAAAAAAAAAAAAAAAAAAAAA3", db, jobs.TypeStart, jobs.StateSucceeded, t0.Add(2*time.Hour))
	if m, _ := s.StoppedOnPurpose(ctx); m[db] {
		t.Fatal("started again: not stopped on purpose")
	}

	// Backup schedules: only enabled backup schedules count.
	if _, err := s.CreateSchedule(ctx, Schedule{StackID: web, CronExpr: "0 3 * * *", Type: jobs.TypeBackup, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateSchedule(ctx, Schedule{StackID: db, CronExpr: "0 4 * * *", Type: jobs.TypeUpdate, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if m, err := s.StacksWithBackupSchedule(ctx); err != nil || !m[web] || m[db] {
		t.Fatalf("schedules: %v, %v", m, err)
	}
}
