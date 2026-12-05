package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeSessionDir(t *testing.T, root, name string, steps []intervalStep) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(dir, "capture.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	enc := json.NewEncoder(file)
	for _, rec := range timeline(steps) {
		if err := enc.Encode(rec); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEvidenceMergesSessionsByNinja(t *testing.T) {
	root := t.TempDir()
	steps := []intervalStep{
		{at: 0, rec: intervalState(4, 4, "长门[秽土转生]", "")},
		{at: 100 * time.Millisecond, rec: intervalState(3, 4, "", "")},
		{at: 15100 * time.Millisecond, rec: intervalState(2, 4, "", "")},
	}
	writeSessionDir(t, root, "session-a", steps)
	writeSessionDir(t, root, "session-b", steps)
	report, _, err := analyzeEvidence(root, "both", time.Second, 5*time.Second, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if report.SessionsScanned != 2 {
		t.Fatalf("scanned = %d, want 2", report.SessionsScanned)
	}
	if len(report.Ninjas) != 1 {
		t.Fatalf("ninjas = %+v", report.Ninjas)
	}
	n := report.Ninjas[0]
	if n.Name != "长门[秽土转生]" || n.Drops != 4 || len(n.Intervals) != 2 || len(n.Sessions) != 2 {
		t.Fatalf("merged ninja = %+v", n)
	}
	if n.Min() != 15 || n.Max() != 15 {
		t.Fatalf("interval stats min=%v max=%v", n.Min(), n.Max())
	}
}

func TestEvidenceTagsShortSampleWithSession(t *testing.T) {
	root := t.TempDir()
	writeSessionDir(t, root, "session-a", []intervalStep{
		{at: 0, rec: intervalState(4, 4, "千手柱间[秽土转生]", "")},
		{at: 100 * time.Millisecond, rec: intervalState(3, 4, "", "")},
		{at: 14100 * time.Millisecond, rec: intervalState(2, 4, "", "")},
	})
	report, _, err := analyzeEvidence(root, "both", time.Second, 5*time.Second, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Short) != 1 {
		t.Fatalf("short = %+v", report.Short)
	}
	s := report.Short[0]
	if s.Session != "session-a" || s.Seconds != 14 || s.WithinTolerance {
		t.Fatalf("sample = %+v", s)
	}
}

func TestFindSessionFilesRequiresCapture(t *testing.T) {
	if _, err := findSessionFiles(t.TempDir()); err == nil {
		t.Fatal("empty root accepted")
	}
}
