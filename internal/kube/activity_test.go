package kube

import (
	"strings"
	"testing"
)

func TestActivityFoldsIdenticalEntries(t *testing.T) {
	var notified []ActivityEntry
	l := NewActivityLog(func(e ActivityEntry) { notified = append(notified, e) })

	same := ActivityEntry{Command: "kubectl get namespaces", OK: true, Summary: "3 namespaces", Output: "default"}
	l.Add(same)
	l.Add(same)
	l.Add(same)

	got := l.Entries()
	if len(got) != 1 {
		t.Fatalf("want 1 folded entry, got %d", len(got))
	}
	if got[0].Count != 3 {
		t.Errorf("want Count 3, got %d", got[0].Count)
	}
	if len(notified) != 3 {
		t.Errorf("want a notification per Add, got %d", len(notified))
	}
	if notified[2].Count != 3 || notified[2].ID != got[0].ID {
		t.Errorf("last notification should be the updated folded entry, got %+v", notified[2])
	}
}

func TestActivityKeepsDifferentEntries(t *testing.T) {
	l := NewActivityLog(nil)
	l.Add(ActivityEntry{Command: "kubectl get namespaces", OK: true, Summary: "3 namespaces"})
	l.Add(ActivityEntry{Command: "kubectl get namespaces", OK: false, Summary: "3 namespaces"})
	l.Add(ActivityEntry{Command: "kubectl get namespaces", OK: false, Summary: "2 namespaces"})

	if got := l.Entries(); len(got) != 3 {
		t.Fatalf("want 3 entries, got %d", len(got))
	}
}

func TestActivityLimitKeepsNewest(t *testing.T) {
	l := NewActivityLog(nil)
	for i := 0; i < activityMax+10; i++ {
		l.Add(ActivityEntry{Command: "kubectl get pods", OK: true, Summary: strings.Repeat("x", i)})
	}

	got := l.Entries()
	if len(got) != activityMax {
		t.Fatalf("want %d entries, got %d", activityMax, len(got))
	}
	if got[0].ID != 11 {
		t.Errorf("oldest kept entry should have ID 11, got %d", got[0].ID)
	}
	if got[len(got)-1].ID != activityMax+10 {
		t.Errorf("newest entry should have ID %d, got %d", activityMax+10, got[len(got)-1].ID)
	}
}

func TestActivityClear(t *testing.T) {
	l := NewActivityLog(nil)
	l.Add(ActivityEntry{Command: "kubectl config use-context kind-kind", OK: true, Summary: "Connected"})
	l.Clear()

	if got := l.Entries(); len(got) != 0 {
		t.Fatalf("want empty log after Clear, got %d entries", len(got))
	}
}

func TestActivityTruncatesLargeOutput(t *testing.T) {
	l := NewActivityLog(nil)
	l.Add(ActivityEntry{Command: "kubectl get pod/x -o yaml", OK: true, Summary: "YAML", Output: strings.Repeat("é", activityOutputMax)})

	got := l.Entries()[0].Output
	if len(got) > activityOutputMax+len("\n… (output truncated)") {
		t.Errorf("output not truncated: %d bytes", len(got))
	}
	if !strings.HasSuffix(got, "(output truncated)") {
		t.Errorf("truncated output should say so, got suffix %q", got[len(got)-20:])
	}
}
