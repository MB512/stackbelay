package store

import (
	"context"
	"fmt"

	"github.com/MB512/stackbelay/internal/jobs"
)

// Facts of the overview's attention block (issue #52).

// StacksWithBackupSchedule returns the ids of the stacks that have an
// enabled backup schedule.
func (s *Store) StacksWithBackupSchedule(ctx context.Context) (map[int64]bool, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT stack_id FROM schedules WHERE enabled = 1 AND job_type = ? AND stack_id IS NOT NULL`, jobs.TypeBackup)
	if err != nil {
		return nil, fmt.Errorf("listing backup schedules: %w", err)
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("listing backup schedules: %w", err)
		}
		out[id] = true
	}
	return out, rows.Err()
}

// StoppedOnPurpose returns the ids of the stacks whose newest stop, start,
// restart, up or down job is a succeeded stop or down: a user stopped them
// on purpose.
func (s *Store) StoppedOnPurpose(ctx context.Context) (map[int64]bool, error) {
	ops := []any{jobs.TypeStop, jobs.TypeStart, jobs.TypeRestart, jobs.TypeUp, jobs.TypeDown}
	rows, err := s.db.QueryContext(ctx,
		`SELECT stack_id, type, state FROM jobs
		 WHERE id IN (SELECT MAX(id) FROM jobs WHERE type IN (?, ?, ?, ?, ?) AND state IN (?, ?, ?) GROUP BY stack_id)`,
		append(ops, jobs.StateSucceeded, jobs.StateFailed, jobs.StateCancelled)...)
	if err != nil {
		return nil, fmt.Errorf("listing stack operations: %w", err)
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		var typ jobs.Type
		var state jobs.State
		if err := rows.Scan(&id, &typ, &state); err != nil {
			return nil, fmt.Errorf("listing stack operations: %w", err)
		}
		if state == jobs.StateSucceeded && (typ == jobs.TypeStop || typ == jobs.TypeDown) {
			out[id] = true
		}
	}
	return out, rows.Err()
}
