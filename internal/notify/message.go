package notify

import (
	"fmt"
	"strings"
	"time"

	"github.com/MB512/stackbelay/internal/jobs"
	"github.com/MB512/stackbelay/internal/store"
)

// Message is one push notification.
type Message struct {
	Title    string
	Body     string
	Priority int
}

// maxBodyBytes keeps a message below ntfy's limit of 4096 bytes (longer
// messages become attachments, which a phone does not show inline).
const maxBodyBytes = 3900

// Event is a failed job with the kind of its failure.
type Event struct {
	Key Key
	Job store.Job
}

// ShortHost returns host up to its first dot: messages name the host, not
// its domain (issue #47).
func ShortHost(host string) string {
	short, _, _ := strings.Cut(host, ".")
	return short
}

// Format builds the message for events (at least one): a detailed one for
// a single event, a combined one with a line per event otherwise. Times
// are shown in loc. Messages contain no links, user names, image tags or
// raw errors (see docs/security.md).
func Format(host string, events []Event, loc *time.Location) Message {
	if len(events) == 1 {
		return formatOne(host, events[0], loc)
	}
	return formatMany(host, events)
}

func formatOne(host string, ev Event, loc *time.Location) Message {
	j := ev.Job
	title := fmt.Sprintf("%s %s · %s", ev.Key.emoji(), label(ev), subject(j))
	trigger := "manual"
	if j.Trigger == store.TriggerSchedule {
		trigger = "scheduled"
	}
	lines := []string{strings.Join(nonEmpty(host, trigger, timeRange(j, loc)), " · ")}
	if s := stateLine(ev); s != "" {
		lines = append(lines, s)
	}
	lines = append(lines, "Reason: "+Reason(j.Error))
	return Message{Title: title, Body: limitBody(lines), Priority: ev.Key.priority()}
}

func formatMany(host string, events []Event) Message {
	prio, same := 0, true
	for _, ev := range events {
		prio = max(prio, ev.Key.priority())
		same = same && ev.Key == events[0].Key && label(ev) == label(events[0])
	}
	title := fmt.Sprintf("%s %d jobs failed · %s", emojiOf(prio), len(events), host)
	if same {
		title = fmt.Sprintf("%s %d× %s · %s", events[0].Key.emoji(), len(events), label(events[0]), host)
	}
	lines := make([]string, 0, len(events))
	for _, ev := range events {
		line := fmt.Sprintf("%s %s: %s", ev.Key.emoji(), subject(ev.Job), lowerFirst(label(ev)))
		if ev.Key == KeyLeftDown {
			line += " (DOWN: " + strings.Join(ev.Job.Result.ServicesDown, ", ") + ")"
		} else {
			line += " (" + Reason(ev.Job.Error) + ")"
		}
		lines = append(lines, line)
	}
	return Message{Title: title, Body: limitBody(lines), Priority: prio}
}

// label names what happened: "Backup failed", "Update rolled back".
func label(ev Event) string {
	if ev.Key == KeyRollback {
		return typeName(ev.Job.Type) + " rolled back"
	}
	return typeName(ev.Job.Type) + " failed"
}

// typeName is the job type as a word at the start of a label.
func typeName(t jobs.Type) string {
	switch t {
	case jobs.TypeComposeApply:
		return "Compose change"
	case jobs.TypeCleanup:
		return "Host cleanup"
	}
	s := string(t)
	if s == "" {
		return "Job"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// subject is the stack, or "host" for a host job.
func subject(j store.Job) string {
	if j.StackName == "" {
		return "host"
	}
	return j.StackName
}

// stateLine says what state the job left the stack in.
func stateLine(ev Event) string {
	j := ev.Job
	switch {
	case ev.Key == KeyLeftDown:
		return "Stack is DOWN. Not running: " + strings.Join(j.Result.ServicesDown, ", ")
	case ev.Key == KeyRollback:
		return "Stack runs the previous version."
	case restarts(j) && Reason(j.Error) != "worker lost":
		// The worker found no service down that ran before the job.
		return "Services that ran before are running."
	}
	return ""
}

// restarts reports whether the job type stops a running stack and starts
// it again (the worker checks those for services left down).
func restarts(j store.Job) bool {
	switch j.Type {
	case jobs.TypeBackup, jobs.TypeUpdate, jobs.TypeComposeApply:
		return true
	case jobs.TypeRestore:
		return !j.Options.NoStart
	}
	return false
}

// timeRange is "03:00–03:14" in loc; with the date if the job did not
// start and finish on the same day.
func timeRange(j store.Job, loc *time.Location) string {
	if j.FinishedAt.IsZero() {
		return ""
	}
	end := j.FinishedAt.In(loc)
	if j.StartedAt.IsZero() {
		return end.Format("2 Jan 15:04")
	}
	start := j.StartedAt.In(loc)
	if start.YearDay() != end.YearDay() || start.Year() != end.Year() {
		return start.Format("2 Jan 15:04") + "–" + end.Format("2 Jan 15:04")
	}
	return start.Format("2 Jan 15:04") + "–" + end.Format("15:04")
}

func emojiOf(priority int) string {
	if priority >= PriorityUrgent {
		return "🚨"
	}
	return "❌"
}

// limitBody joins lines, cut to maxBodyBytes: lines that do not fit are
// replaced by "… and N more".
func limitBody(lines []string) string { return limitBodyTo(lines, maxBodyBytes) }

// limitBodyTo is limitBody with another limit.
func limitBodyTo(lines []string, limit int) string {
	const markerRoom = 32 // enough for "… and N more"
	var b strings.Builder
	for i, line := range lines {
		if b.Len()+len(line)+markerRoom > limit {
			fmt.Fprintf(&b, "… and %d more", len(lines)-i)
			return b.String()
		}
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(line)
	}
	return b.String()
}

func nonEmpty(parts ...string) []string {
	out := parts[:0]
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// lowerFirst lowercases the first letter of a label ("Backup failed" ->
// "backup failed"), keeping names like StackBelay.
func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
