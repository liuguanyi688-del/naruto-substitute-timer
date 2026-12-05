package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"narutotimer/internal/frame"
)

var intervalBase = time.Date(2026, 11, 29, 19, 0, 0, 0, time.Local)

func beadRow(side byte, lit, slots int) []frame.Bead {
	var beads []frame.Bead
	for i := 1; i <= slots; i++ {
		b := frame.Bead{Label: fmt.Sprintf("%c%d", side, i)}
		if i <= lit {
			b.Lit = true
		} else {
			b.Dark = true
		}
		beads = append(beads, b)
	}
	return beads
}

func intervalBeads(litL, litR, slots int) []frame.Bead {
	beads := beadRow('L', litL, slots)
	return append(beads, beadRow('R', litR, slots)...)
}

func intervalState(litL, litR int, nameL, nameR string) intervalRecord {
	return intervalRecord{
		Type: "capture", Fighting: true,
		LeftNinja: nameL, RightNinja: nameR,
		Beads: intervalBeads(litL, litR, 4),
	}
}

type intervalStep struct {
	at        time.Duration
	gapBefore bool // emit no filler frames between the previous step and this one
	rec       intervalRecord
}

// timeline emits each state once and repeats it every 500 ms until the next
// step, the way a 10 Hz capture keeps sampling while no bean changes.
func timeline(steps []intervalStep) []intervalRecord {
	var out []intervalRecord
	for i, s := range steps {
		rec := s.rec
		rec.CapturedAt = intervalBase.Add(s.at)
		out = append(out, rec)
		if i+1 >= len(steps) || steps[i+1].gapBefore {
			continue
		}
		for t := s.at + 500*time.Millisecond; t < steps[i+1].at; t += 500 * time.Millisecond {
			rec := s.rec
			rec.CapturedAt = intervalBase.Add(t)
			out = append(out, rec)
		}
	}
	return out
}

func writeIntervalSession(t *testing.T, records []intervalRecord) string {
	t.Helper()
	dir := t.TempDir()
	file, err := os.Create(filepath.Join(dir, "capture.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	enc := json.NewEncoder(file)
	for _, rec := range records {
		if err := enc.Encode(rec); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "capture.jsonl")
}

func analyzeTestSession(t *testing.T, steps []intervalStep, side string) (intervalReport, []intervalSample) {
	t.Helper()
	path := writeIntervalSession(t, timeline(steps))
	report, samples, err := analyzeIntervals(path, side, time.Second, 5*time.Second, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return report, samples
}

func TestIntervalsAggregatesFifteenSecondDrop(t *testing.T) {
	report, samples := analyzeTestSession(t, []intervalStep{
		{at: 0, rec: intervalState(4, 4, "长门[秽土转生]", "")},
		{at: 100 * time.Millisecond, rec: intervalState(3, 4, "", "")},
		{at: 15100 * time.Millisecond, rec: intervalState(2, 4, "", "")},
	}, "both")
	if report.Drops["L"] != 2 {
		t.Fatalf("drops L = %d, want 2", report.Drops["L"])
	}
	if len(report.Groups) != 1 {
		t.Fatalf("groups = %d, want 1: %+v", len(report.Groups), report.Groups)
	}
	g := report.Groups[0]
	if g.Name != "长门[秽土转生]" || g.Side != "L" || g.Drops != 2 {
		t.Fatalf("unexpected group: %+v", g)
	}
	if len(g.Intervals) != 1 || math.Abs(g.Intervals[0]-15) > 1e-9 {
		t.Fatalf("intervals = %v, want [15]", g.Intervals)
	}
	if len(samples) != 0 {
		t.Fatalf("short samples = %+v, want none", samples)
	}
}

func TestIntervalsIgnoresUltimateDrops(t *testing.T) {
	report, _ := analyzeTestSession(t, []intervalStep{
		{at: 0, rec: intervalState(4, 4, "宇智波鼬", "")},
		{at: 100 * time.Millisecond, rec: intervalState(0, 4, "", "")},
		{at: 2 * time.Second, rec: intervalState(4, 4, "", "")},
		{at: 2100 * time.Millisecond, rec: intervalState(3, 4, "", "")},
	}, "both")
	if report.Drops["L"] != 5 {
		t.Fatalf("drops L = %d, want 5 (4 for the ultimate plus 1)", report.Drops["L"])
	}
	if len(report.Groups) != 1 || report.Groups[0].Drops != 1 || len(report.Groups[0].Intervals) != 0 {
		t.Fatalf("unexpected groups: %+v", report.Groups)
	}
}

func TestIntervalsRejectsCharacterSwitch(t *testing.T) {
	report, _ := analyzeTestSession(t, []intervalStep{
		{at: 0, rec: intervalState(4, 4, "宇智波佐助", "")},
		{at: 100 * time.Millisecond, rec: intervalState(3, 4, "", "")},
		{at: time.Second, rec: intervalState(3, 4, "漩涡鸣人", "")},
		{at: 15100 * time.Millisecond, rec: intervalState(2, 4, "", "")},
	}, "both")
	if len(report.Groups) != 2 {
		t.Fatalf("groups = %+v, want one per ninja", report.Groups)
	}
	for _, g := range report.Groups {
		if len(g.Intervals) != 0 {
			t.Fatalf("interval across a switch: %+v", g)
		}
	}
}

func TestIntervalsResyncsAfterOcclusion(t *testing.T) {
	occluded := intervalState(3, 4, "长门[秽土转生]", "")
	occluded.Beads[2].Unknown = true // L3 unreadable
	report, samples := analyzeTestSession(t, []intervalStep{
		{at: 0, rec: intervalState(4, 4, "长门[秽土转生]", "")},
		{at: 100 * time.Millisecond, rec: intervalState(3, 4, "", "")},
		{at: 1500 * time.Millisecond, rec: occluded},
		{at: 2600 * time.Millisecond, rec: intervalState(2, 4, "", "")},
		{at: 17600 * time.Millisecond, rec: intervalState(1, 4, "", "")},
	}, "both")
	if len(report.Groups) != 1 {
		t.Fatalf("groups = %+v", report.Groups)
	}
	if n := len(report.Groups[0].Intervals); n != 0 {
		t.Fatalf("intervals = %v, want none: a drop may hide in the occlusion", report.Groups[0].Intervals)
	}
	if len(samples) != 0 {
		t.Fatalf("samples = %+v, want none", samples)
	}
}

func TestIntervalsSegmentGapResets(t *testing.T) {
	report, _ := analyzeTestSession(t, []intervalStep{
		{at: 0, rec: intervalState(4, 4, "长门[秽土转生]", "")},
		{at: 100 * time.Millisecond, rec: intervalState(3, 4, "", "")},
		{at: 20 * time.Second, gapBefore: true, rec: intervalState(2, 4, "长门[秽土转生]", "")},
		{at: 35100 * time.Millisecond, rec: intervalState(1, 4, "", "")},
	}, "both")
	if report.Segments < 2 {
		t.Fatalf("segments = %d, want >= 2", report.Segments)
	}
	if len(report.Groups) != 1 || len(report.Groups[0].Intervals) != 0 {
		t.Fatalf("interval across a segment: %+v", report.Groups)
	}
}

func TestIntervalsSideFilter(t *testing.T) {
	steps := []intervalStep{
		{at: 0, rec: intervalState(4, 4, "长门[秽土转生]", "宇智波鼬")},
		{at: 100 * time.Millisecond, rec: intervalState(3, 3, "", "")},
		{at: 15100 * time.Millisecond, rec: intervalState(2, 2, "", "")},
	}
	for i := range steps {
		steps[i].rec.PlayerSide = "left"
	}
	report, _ := analyzeTestSession(t, steps, "opponent")
	if report.Drops["L"] != 0 {
		t.Fatalf("player-side drops counted: %+v", report.Drops)
	}
	if len(report.Groups) != 1 || report.Groups[0].Side != "R" || len(report.Groups[0].Intervals) != 1 {
		t.Fatalf("opponent groups = %+v", report.Groups)
	}
}

func TestIntervalsGaugeChangeResyncs(t *testing.T) {
	six := intervalState(5, 4, "千手柱间[木叶创立]", "")
	six.Beads = append(beadRow('L', 5, 6), beadRow('R', 4, 4)...)
	report, samples := analyzeTestSession(t, []intervalStep{
		{at: 0, rec: intervalState(4, 4, "千手柱间[木叶创立]", "")},
		{at: 100 * time.Millisecond, rec: six},
		{at: 16 * time.Second, rec: intervalState(4, 4, "", "")},
	}, "both")
	if len(report.Groups) != 0 || len(samples) != 0 {
		t.Fatalf("gauge change produced intervals: groups=%+v samples=%+v", report.Groups, samples)
	}
}
