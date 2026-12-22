package kube

import (
	"sync"
	"time"
	"unicode/utf8"

	"kubescope/internal/i18n"
)

// activityMax is how many entries the activity log keeps; the oldest go first.
const activityMax = 500

// activityOutputMax bounds the output of one entry (a large YAML or diff).
const activityOutputMax = 20000

// ActivityEntry is one action Kubescope performed, with the kubectl command
// that does the same and what came back.
type ActivityEntry struct {
	ID         int64     `json:"id"`
	Time       time.Time `json:"time"`
	Command    string    `json:"command"`
	OK         bool      `json:"ok"`
	Summary    string    `json:"summary"`
	Output     string    `json:"output"`
	DurationMs int64     `json:"durationMs"`
	// Count is how many identical actions in a row were folded into this entry.
	Count int `json:"count"`
}

// ActivityLog keeps the most recent actions. It is safe for concurrent use.
type ActivityLog struct {
	mu      sync.Mutex
	nextID  int64
	entries []ActivityEntry
	onAdd   func(ActivityEntry)
}

// NewActivityLog creates an empty log. onAdd is called with every new or
// updated entry, outside the lock.
func NewActivityLog(onAdd func(ActivityEntry)) *ActivityLog {
	return &ActivityLog{onAdd: onAdd}
}

// Add records an action. If the last entry has the same command, outcome,
// summary and output, it is folded into that entry (Count++), so periodic
// graph refreshes do not flood the log.
func (l *ActivityLog) Add(e ActivityEntry) {
	e.Output = truncateOutput(e.Output)
	e.Count = 1
	if e.Time.IsZero() {
		e.Time = time.Now()
	}

	l.mu.Lock()
	if n := len(l.entries); n > 0 {
		last := &l.entries[n-1]
		if last.Command == e.Command && last.OK == e.OK && last.Summary == e.Summary && last.Output == e.Output {
			last.Count++
			last.Time = e.Time
			last.DurationMs = e.DurationMs
			updated := *last
			l.mu.Unlock()
			l.notify(updated)
			return
		}
	}
	l.nextID++
	e.ID = l.nextID
	l.entries = append(l.entries, e)
	if len(l.entries) > activityMax {
		l.entries = append([]ActivityEntry(nil), l.entries[len(l.entries)-activityMax:]...)
	}
	l.mu.Unlock()
	l.notify(e)
}

// Entries returns a copy of the log, oldest first.
func (l *ActivityLog) Entries() []ActivityEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]ActivityEntry{}, l.entries...)
}

// Clear removes all entries.
func (l *ActivityLog) Clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = nil
}

func (l *ActivityLog) notify(e ActivityEntry) {
	if l.onAdd != nil {
		l.onAdd(e)
	}
}

func truncateOutput(s string) string {
	if len(s) <= activityOutputMax {
		return s
	}
	cut := activityOutputMax
	for !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + i18n.T("\n… (output truncated)")
}
