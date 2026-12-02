// Package notify sends push notifications through ntfy for failed jobs
// (issues #47, #56): one message per failed job, or one combined message
// when several fail within a short window.
package notify

import (
	"github.com/MB512/stackbelay/internal/jobs"
	"github.com/MB512/stackbelay/internal/store"
)

// Key identifies the kind of failure a message reports.
type Key string

// The kinds of failure: KeyFailed for every failed job, unless it left
// services down that ran before it (KeyLeftDown) or was an update or
// compose change that was rolled back (KeyRollback).
const (
	KeyFailed   Key = "failed"
	KeyRollback Key = "rollback"
	KeyLeftDown Key = "left_down"
)

// ntfy priorities (1 = min ... 5 = urgent). Urgent breaks through Do Not
// Disturb on Android, so only a stack left down uses it.
const (
	PriorityHigh   = 4
	PriorityUrgent = 5
)

// priority and emoji of each key.
func (k Key) priority() int {
	if k == KeyLeftDown {
		return PriorityUrgent
	}
	return PriorityHigh
}

func (k Key) emoji() string {
	switch k {
	case KeyLeftDown:
		return "🚨"
	case KeyRollback:
		return "↩️"
	}
	return "❌"
}

// Classify returns the kind of a finished job's failure. ok is false for
// every job that did not fail (cancelled jobs were cancelled on purpose).
func Classify(j store.Job) (key Key, ok bool) {
	switch {
	case j.State != jobs.StateFailed:
		return "", false
	case len(j.Result.ServicesDown) > 0:
		return KeyLeftDown, true
	case j.Result.RolledBack:
		return KeyRollback, true
	}
	return KeyFailed, true
}
