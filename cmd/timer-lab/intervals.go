// intervals aggregates bean-drop intervals from a recorded session. A -1 drop
// is the substitute proxy the timer uses; the interval between two -1 drops on
// the same side is the observed substitute cooldown. This is evidence for the
// per-ninja 10 s/15 s policy, not a replacement for it: a -1 drop can also be a
// bean-spending skill, so short intervals are listed for review instead of
// being accepted as cooldown proof.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"narutotimer/internal/frame"
)

type intervalRecord struct {
	Type       string       `json:"type"`
	FrameID    uint64       `json:"frame_id"`
	CapturedAt time.Time    `json:"captured_at"`
	ReceivedAt time.Time    `json:"received_at"`
	Fighting   bool         `json:"fighting"`
	LeftNinja  string       `json:"left_ninja"`
	RightNinja string       `json:"right_ninja"`
	PlayerSide string       `json:"player_side"`
	Beads      []frame.Bead `json:"beads"`
}

type sideTrack struct {
	name     string
	expected int
	count    int
	known    bool
	at       time.Time
	lastDip  time.Time
	dipName  string
}

type intervalSample struct {
	Side      string  `json:"side"`
	Name      string  `json:"name"`
	Seconds   float64 `json:"seconds"`
	From      string  `json:"from"`
	To        string  `json:"to"`
	FromCount int     `json:"from_count"`
	ToCount   int     `json:"to_count"`
	// WithinTolerance marks 14.5-15.0 s, where the 10 Hz poll and the first
	// detected frame can shave a fraction of a second off the 15 s clock.
	WithinTolerance bool   `json:"within_tolerance"`
	Session         string `json:"session,omitempty"`
}

type intervalGroup struct {
	Side      string    `json:"side"`
	Name      string    `json:"name"`
	Drops     int       `json:"drops"`
	Intervals []float64 `json:"intervals"`
}

type intervalReport struct {
	Session      string           `json:"session"`
	UsableFrames int              `json:"usable_frames"`
	Segments     int              `json:"segments"`
	Drops        map[string]int   `json:"drops"`
	Gains        map[string]int   `json:"gains"`
	Groups       []intervalGroup  `json:"groups"`
	Short        []intervalSample `json:"short"`
}

func intervals(args []string) error {
	f := flag.NewFlagSet("intervals", flag.ContinueOnError)
	session := f.String("session", "", "session directory (or capture.jsonl) to analyze")
	root := f.String("root", "", "sessions root to scan and merge by ninja")
	side := f.String("side", "both", "both, opponent or player")
	maxGap := f.Duration("max-gap", time.Second, "longest sample gap that still yields a clean count transition")
	segmentGap := f.Duration("segment-gap", 5*time.Second, "record gap that starts a new fight segment")
	maxInterval := f.Duration("max-interval", 60*time.Second, "ignore intervals longer than this")
	asJSON := f.Bool("json", false, "print the report as JSON")
	if err := f.Parse(args); err != nil {
		return err
	}
	if (*session == "") == (*root == "") {
		return fmt.Errorf("exactly one of -session or -root is required")
	}
	if *side != "both" && *side != "opponent" && *side != "player" {
		return fmt.Errorf("-side must be both, opponent or player")
	}
	if *maxGap <= 0 || *segmentGap <= 0 || *maxInterval <= 0 {
		return fmt.Errorf("max-gap, segment-gap and max-interval must be positive")
	}
	if *root != "" {
		report, _, err := analyzeEvidence(*root, *side, *maxGap, *segmentGap, *maxInterval)
		if err != nil {
			return err
		}
		if *asJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(report)
		}
		printEvidence(os.Stdout, report)
		return nil
	}
	path := *session
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		path = filepath.Join(path, "capture.jsonl")
	}
	report, samples, err := analyzeIntervals(path, *side, *maxGap, *segmentGap, *maxInterval)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	}
	printIntervals(os.Stdout, report, samples)
	return nil
}

func analyzeIntervals(path, side string, maxGap, segmentGap, maxInterval time.Duration) (intervalReport, []intervalSample, error) {
	file, err := os.Open(path)
	if err != nil {
		return intervalReport{}, nil, err
	}
	defer file.Close()

	report := intervalReport{
		Session: path,
		Drops:   map[string]int{},
		Gains:   map[string]int{},
	}
	drops := map[string]*intervalGroup{}
	var samples []intervalSample
	track := map[byte]*sideTrack{'L': {}, 'R': {}}
	var lastFighting time.Time
	var playerSide string
	segments := 1

	reset := func() {
		for _, s := range track {
			*s = sideTrack{}
		}
		playerSide = ""
	}

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		var rec intervalRecord
		if err := json.Unmarshal(scanner.Bytes(), &rec); err != nil {
			continue
		}
		if rec.Type != "capture" {
			continue
		}
		at := rec.CapturedAt
		if at.IsZero() {
			at = rec.ReceivedAt
		}
		if at.IsZero() {
			continue
		}
		if !rec.Fighting {
			continue
		}
		if !lastFighting.IsZero() && at.Sub(lastFighting) > segmentGap {
			reset()
			segments++
		}
		lastFighting = at
		if rec.PlayerSide != "" {
			playerSide = rec.PlayerSide
		}
		if len(rec.Beads) == 0 {
			continue
		}
		report.UsableFrames++

		for _, s := range []byte{'L', 'R'} {
			if !sideAllowed(side, s, playerSide) {
				continue
			}
			st := track[s]
			if name := sideName(rec, s); name != "" {
				st.name = name
			}
			expected := 0
			for _, b := range rec.Beads {
				if len(b.Label) > 0 && b.Label[0] == s {
					expected++
				}
			}
			if expected < 4 {
				continue // incomplete HUD row; not comparable
			}
			if st.expected != 0 && st.expected != expected {
				st.known = false // gauge changed (e.g. a six-bead ninja)
				st.lastDip = time.Time{}
			}
			st.expected = expected
			count := knownCount(rec.Beads, s, expected)
			if count == nil {
				continue // ambiguity; the next clean sample resynchronizes
			}
			if !st.known {
				st.count, st.at, st.known = *count, at, true
				continue
			}
			if at.Sub(st.at) > maxGap {
				st.count, st.at = *count, at
				st.lastDip = time.Time{} // an unseen drop may sit in the gap
				continue
			}
			delta := *count - st.count
			fromCount := st.count
			st.count, st.at = *count, at
			switch {
			case delta > 0:
				report.Gains[string(s)] += delta
			case delta < 0:
				report.Drops[string(s)] += -delta
				if delta != -1 {
					continue // ultimate (usually -4) or a multi-bean spend
				}
				name := st.name
				if name == "" {
					name = "(unknown)"
				}
				key := string(s) + "\x00" + name
				g := drops[key]
				if g == nil {
					g = &intervalGroup{Side: string(s), Name: name}
					drops[key] = g
				}
				g.Drops++
				if !st.lastDip.IsZero() && compatibleDipNames(st.dipName, name) {
					gap := at.Sub(st.lastDip)
					if gap > 0 && gap <= maxInterval {
						secs := gap.Seconds()
						g.Intervals = append(g.Intervals, secs)
						if secs < 15 {
							samples = append(samples, intervalSample{
								Side: string(s), Name: name, Seconds: secs,
								From: st.lastDip.Format("15:04:05.000"), To: at.Format("15:04:05.000"),
								FromCount: fromCount, ToCount: *count,
								WithinTolerance: secs >= 14.5,
							})
						}
					}
				}
				st.lastDip, st.dipName = at, name
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return intervalReport{}, nil, err
	}
	report.Segments = segments

	keys := make([]string, 0, len(drops))
	for k := range drops {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := drops[keys[i]], drops[keys[j]]
		if a.Side != b.Side {
			return a.Side < b.Side
		}
		return a.Name < b.Name
	})
	for _, k := range keys {
		g := drops[k]
		sort.Float64s(g.Intervals)
		report.Groups = append(report.Groups, *g)
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i].Seconds < samples[j].Seconds })
	report.Short = samples
	return report, samples, nil
}

func sideAllowed(choice string, side byte, playerSide string) bool {
	switch choice {
	case "both":
		return true
	case "player":
		return playerSide != "" && ((playerSide == "left" && side == 'L') || (playerSide == "right" && side == 'R'))
	case "opponent":
		return playerSide != "" && ((playerSide == "left" && side == 'R') || (playerSide == "right" && side == 'L'))
	}
	return true
}

func sideName(rec intervalRecord, side byte) string {
	if side == 'L' {
		return strings.TrimSpace(rec.LeftNinja)
	}
	return strings.TrimSpace(rec.RightNinja)
}

// compatibleDipNames rejects an interval that spans a character switch. An
// unknown name on either side is allowed: the recorder samples identity less
// often than beans.
func compatibleDipNames(a, b string) bool {
	return a == "" || a == "(unknown)" || b == "" || b == "(unknown)" || a == b
}

func printIntervals(out *os.File, report intervalReport, samples []intervalSample) {
	fmt.Fprintf(out, "session %s\n", report.Session)
	fmt.Fprintf(out, "usable frames %d, fight segments %d\n", report.UsableFrames, report.Segments)
	for _, s := range []string{"L", "R"} {
		fmt.Fprintf(out, "side %s: bean drops %d, gains %d\n", s, report.Drops[s], report.Gains[s])
	}
	if len(report.Groups) == 0 {
		fmt.Fprintln(out, "no -1 drops found")
		return
	}
	fmt.Fprintf(out, "\n%-4s %-24s %6s %7s %7s %7s %7s %7s  %6s %6s\n",
		"side", "ninja", "drops", "n", "min", "p50", "p90", "max", "<14.5s", "<15.0s")
	for _, g := range report.Groups {
		short, near := 0, 0
		for _, v := range g.Intervals {
			if v < 14.5 {
				short++
			}
			if v < 15 {
				near++
			}
		}
		fmt.Fprintf(out, "%-4s %-24s %6d %7d %7.2f %7.2f %7.2f %7.2f  %6d %6d\n",
			g.Side, g.Name, g.Drops, len(g.Intervals), g.Min(), g.Percentile(0.5), g.Percentile(0.9), g.Max(), short, near)
	}
	if len(samples) > 0 {
		fmt.Fprintf(out, "\nintervals under 15.0 s (14.5-15.0 s is detection timing; below 14.5 s needs review)\n")
		for _, s := range samples {
			flag := ""
			if !s.WithinTolerance {
				flag = "  <-- review"
			}
			fmt.Fprintf(out, "  %s  side %s  %-24s %6.2fs  %s -> %s  (%d -> %d beans)%s\n",
				s.To, s.Side, s.Name, s.Seconds, s.From, s.To, s.FromCount, s.ToCount, flag)
		}
	}
}

func (g intervalGroup) Min() float64 {
	if len(g.Intervals) == 0 {
		return 0
	}
	return g.Intervals[0]
}

func (g intervalGroup) Max() float64 {
	if len(g.Intervals) == 0 {
		return 0
	}
	return g.Intervals[len(g.Intervals)-1]
}

func (g intervalGroup) Percentile(p float64) float64 {
	if len(g.Intervals) == 0 {
		return 0
	}
	idx := int(p*float64(len(g.Intervals)-1) + 0.5)
	if idx < 0 {
		idx = 0
	}
	if idx >= len(g.Intervals) {
		idx = len(g.Intervals) - 1
	}
	return g.Intervals[idx]
}
