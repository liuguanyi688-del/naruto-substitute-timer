package diagnostics

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// writeSession creates a session directory whose name carries the same
// timestamp layout New uses, so ordering follows the name rather than mtime.
func writeSession(t *testing.T, root, name string, bytes int, started time.Time) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := make([]byte, bytes)
	for i := range payload {
		payload[i] = 'x'
	}
	file := filepath.Join(dir, "capture.jsonl")
	if err := os.WriteFile(file, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	// An old session must look old to the active check as well.
	if !started.IsZero() {
		if err := os.Chtimes(dir, started, started); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, started, started); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func namedSession(t *testing.T, root string, started time.Time, bytes int) string {
	t.Helper()
	name := sessionPrefix + started.Format("20060102-150405") + "-123456789"
	return writeSession(t, root, name, bytes, started)
}

func countSessions(t *testing.T, root string) int {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if e.IsDir() && len(e.Name()) > len(sessionPrefix) && e.Name()[:len(sessionPrefix)] == sessionPrefix {
			n++
		}
	}
	return n
}

func TestPruneSessionsKeepsNewestByCount(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	var names []string
	for i, age := range []time.Duration{5 * time.Hour, 4 * time.Hour, 3 * time.Hour, 2 * time.Hour} {
		dir := namedSession(t, root, now.Add(-age), 1024)
		names = append(names, filepath.Base(dir))
		_ = i
	}
	removed, freed := PruneSessions(root, SessionRetention{KeepSessions: 2})
	if removed != 2 {
		t.Fatalf("removed %d, want 2", removed)
	}
	if freed != 2048 {
		t.Fatalf("freed %d, want 2048", freed)
	}
	if got := countSessions(t, root); got != 2 {
		t.Fatalf("kept %d, want 2", got)
	}
	// The two newest (3h and 2h ago) must survive; the two oldest must not.
	for i, want := range []bool{false, false, true, true} {
		_, err := os.Stat(filepath.Join(root, names[i]))
		if want && err != nil {
			t.Fatalf("session %s should have survived: %v", names[i], err)
		}
		if !want && !os.IsNotExist(err) {
			t.Fatalf("session %s should have been removed", names[i])
		}
	}
}

func TestPruneSessionsEnforcesByteLimit(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	oldest := namedSession(t, root, now.Add(-3*time.Hour), 4096)
	namedSession(t, root, now.Add(-2*time.Hour), 4096)
	newest := namedSession(t, root, now.Add(-time.Hour), 4096)
	removed, _ := PruneSessions(root, SessionRetention{MaxBytes: 9000})
	if removed != 1 {
		t.Fatalf("removed %d, want 1", removed)
	}
	if _, err := os.Stat(oldest); !os.IsNotExist(err) {
		t.Fatalf("oldest session survived: %v", err)
	}
	if _, err := os.Stat(newest); err != nil {
		t.Fatalf("newest session removed: %v", err)
	}
}

func TestPruneSessionsNeverTouchesActiveOrForeignEntries(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	active := namedSession(t, root, now, 4096)
	old := namedSession(t, root, now.Add(-5*time.Hour), 4096)
	foreign := filepath.Join(root, "notes")
	if err := os.MkdirAll(foreign, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(foreign, "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	PruneSessions(root, SessionRetention{KeepSessions: 1})
	if _, err := os.Stat(active); err != nil {
		t.Fatalf("active session removed: %v", err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatalf("foreign directory removed: %v", err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old session survived: %v", err)
	}
}

func TestPruneSessionsZeroPolicyKeepsEverything(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	namedSession(t, root, now.Add(-5*time.Hour), 1024)
	namedSession(t, root, now.Add(-4*time.Hour), 1024)
	removed, freed := PruneSessions(root, SessionRetention{})
	if removed != 0 || freed != 0 {
		t.Fatalf("zero policy removed %d (%d bytes)", removed, freed)
	}
	if got := countSessions(t, root); got != 2 {
		t.Fatalf("kept %d, want 2", got)
	}
}

func TestPruneSessionsMissingRootIsNotAnError(t *testing.T) {
	removed, freed := PruneSessions(filepath.Join(t.TempDir(), "absent"), SessionRetention{KeepSessions: 1})
	if removed != 0 || freed != 0 {
		t.Fatalf("missing root removed %d (%d bytes)", removed, freed)
	}
}

func TestSessionStartFallsBackToModTime(t *testing.T) {
	fallback := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	if got := sessionStart("session-not-a-timestamp", fallback); !got.Equal(fallback) {
		t.Fatalf("fallback = %v, want %v", got, fallback)
	}
	want := time.Date(2026, 12, 5, 21, 44, 24, 0, time.Local)
	if got := sessionStart("session-20261205-214424-3013827152", fallback); !got.Equal(want) {
		t.Fatalf("parsed = %v, want %v", got, want)
	}
}
