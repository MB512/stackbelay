package notify

import (
	"testing"

	"github.com/MB512/stackbelay/internal/jobs"
	"github.com/MB512/stackbelay/internal/store"
)

func TestClassify(t *testing.T) {
	job := func(typ jobs.Type, state jobs.State, res store.JobResult) store.Job {
		return store.Job{Type: typ, State: state, Result: res}
	}
	none := Key("")
	tests := []struct {
		name string
		job  store.Job
		want Key
	}{
		{"backup failed", job(jobs.TypeBackup, jobs.StateFailed, store.JobResult{}), KeyFailed},
		{"backup succeeded", job(jobs.TypeBackup, jobs.StateSucceeded, store.JobResult{}), none},
		{"backup cancelled", job(jobs.TypeBackup, jobs.StateCancelled, store.JobResult{}), none},
		{"backup running", job(jobs.TypeBackup, jobs.StateRunning, store.JobResult{}), none},
		{"backup left the stack down", job(jobs.TypeBackup, jobs.StateFailed, store.JobResult{ServicesDown: []string{"db"}}), KeyLeftDown},
		{"update applied", job(jobs.TypeUpdate, jobs.StateSucceeded, store.JobResult{ImagesChanged: []string{"app"}}), none},
		{"update failed", job(jobs.TypeUpdate, jobs.StateFailed, store.JobResult{}), KeyFailed},
		{"update rolled back", job(jobs.TypeUpdate, jobs.StateFailed, store.JobResult{RolledBack: true}), KeyRollback},
		{"rollback failed, stack down", job(jobs.TypeUpdate, jobs.StateFailed, store.JobResult{ServicesDown: []string{"app"}}), KeyLeftDown},
		{"compose change rolled back", job(jobs.TypeComposeApply, jobs.StateFailed, store.JobResult{RolledBack: true}), KeyRollback},
		{"restore failed", job(jobs.TypeRestore, jobs.StateFailed, store.JobResult{}), KeyFailed},
		{"stop failed", job(jobs.TypeStop, jobs.StateFailed, store.JobResult{}), KeyFailed},
		{"cleanup failed", job(jobs.TypeCleanup, jobs.StateFailed, store.JobResult{}), KeyFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Classify(tt.job)
			if got != tt.want || ok != (tt.want != none) {
				t.Errorf("got %q, %v; want %q", got, ok, tt.want)
			}
		})
	}
}
