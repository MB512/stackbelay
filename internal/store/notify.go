package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// NotifyEvent is a row of the notification outbox: a job that finished.
// The notifier decides whether it becomes a message (failed jobs only).
type NotifyEvent struct {
	ID        int64
	CreatedAt time.Time
	Job       Job
}

// addNotifyEvent writes the outbox row of a finished job. It runs in the
// transaction that records the job's result, so no finished job is missed.
func addNotifyEvent(ctx context.Context, tx *sql.Tx, jobID string, at time.Time) error {
	if at.IsZero() {
		at = time.Now()
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO notify_events (created_at, job_id) VALUES (?, ?)`,
		formatTime(at), jobID); err != nil {
		return fmt.Errorf("writing notification event of job %s: %w", jobID, err)
	}
	return nil
}

// NotifyEvents returns the outbox, oldest first.
func (s *Store) NotifyEvents(ctx context.Context) ([]NotifyEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT e.id, e.created_at, `+jobColumns+jobFrom+
		`JOIN notify_events e ON e.job_id = j.id ORDER BY e.id`)
	if err != nil {
		return nil, fmt.Errorf("listing notification events: %w", err)
	}
	defer rows.Close()
	var out []NotifyEvent
	for rows.Next() {
		var ev NotifyEvent
		var created string
		// scanJob reads the job columns; the event's own columns come first.
		if ev.Job, err = scanJob(prefixScanner{rows, []any{&ev.ID, &created}}); err != nil {
			return nil, fmt.Errorf("listing notification events: %w", err)
		}
		if ev.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// prefixScanner scans extra leading columns before the ones its caller
// passes, so scanJob can be reused for queries with additional columns.
type prefixScanner struct {
	row    interface{ Scan(...any) error }
	prefix []any
}

func (p prefixScanner) Scan(dest ...any) error {
	return p.row.Scan(append(append([]any{}, p.prefix...), dest...)...)
}

// DeleteNotifyEvents removes sent or dropped events from the outbox.
func (s *Store) DeleteNotifyEvents(ctx context.Context, ids []int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, `DELETE FROM notify_events WHERE id = ?`, id); err != nil {
				return fmt.Errorf("deleting notification event %d: %w", id, err)
			}
		}
		return nil
	})
}
