package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type evidenceNinja struct {
	Name      string    `json:"name"`
	Sides     []string  `json:"sides"`
	Sessions  []string  `json:"sessions"`
	Drops     int       `json:"drops"`
	Intervals []float64 `json:"intervals"`
}

type evidenceReport struct {
	Root            string           `json:"root"`
	SessionsScanned int              `json:"sessions_scanned"`
	UsableFrames    int              `json:"usable_frames"`
	Ninjas          []evidenceNinja  `json:"ninjas"`
	Short           []intervalSample `json:"short"`
}

// analyzeEvidence merges the per-session interval reports by ninja name, so a
// few short matches still add up to a usable per-ninja cooldown sample.
func analyzeEvidence(root, side string, maxGap, segmentGap, maxInterval time.Duration) (evidenceReport, []intervalSample, error) {
	files, err := findSessionFiles(root)
	if err != nil {
		return evidenceReport{}, nil, err
	}
	report := evidenceReport{Root: root}
	byName := map[string]*evidenceNinja{}
	sides := map[string]map[string]bool{}
	sessionSets := map[string]map[string]bool{}
	var samples []intervalSample

	for _, file := range files {
		rep, short, err := analyzeIntervals(file, side, maxGap, segmentGap, maxInterval)
		if err != nil {
			return evidenceReport{}, nil, err
		}
		report.SessionsScanned++
		report.UsableFrames += rep.UsableFrames
		session := filepath.Base(filepath.Dir(file))
		for _, g := range rep.Groups {
			n := byName[g.Name]
			if n == nil {
				n = &evidenceNinja{Name: g.Name}
				byName[g.Name] = n
				sides[g.Name] = map[string]bool{}
				sessionSets[g.Name] = map[string]bool{}
			}
			n.Drops += g.Drops
			n.Intervals = append(n.Intervals, g.Intervals...)
			sides[g.Name][g.Side] = true
			sessionSets[g.Name][session] = true
		}
		for _, s := range short {
			s.Session = session
			samples = append(samples, s)
		}
	}
	for name, n := range byName {
		n.Sides = sortedKeys(sides[name])
		n.Sessions = sortedKeys(sessionSets[name])
		sort.Float64s(n.Intervals)
		report.Ninjas = append(report.Ninjas, *n)
	}
	sort.Slice(report.Ninjas, func(i, j int) bool { return report.Ninjas[i].Name < report.Ninjas[j].Name })
	sort.Slice(samples, func(i, j int) bool {
		if samples[i].Seconds != samples[j].Seconds {
			return samples[i].Seconds < samples[j].Seconds
		}
		return samples[i].Session < samples[j].Session
	})
	report.Short = samples
	return report, samples, nil
}

func findSessionFiles(root string) ([]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []string{root}, nil
	}
	var files []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != "capture.jsonl" {
			return nil
		}
		if rel, err := filepath.Rel(root, path); err == nil && strings.Count(rel, string(filepath.Separator)) > 3 {
			return nil // session-*/capture.jsonl or one deeper
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no capture.jsonl under %s", root)
	}
	sort.Strings(files)
	return files, nil
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func printEvidence(out *os.File, report evidenceReport) {
	fmt.Fprintf(out, "sessions root %s\n", report.Root)
	fmt.Fprintf(out, "scanned %d sessions, usable frames %d\n", report.SessionsScanned, report.UsableFrames)
	if len(report.Ninjas) == 0 {
		fmt.Fprintln(out, "no -1 drops found")
		return
	}
	fmt.Fprintf(out, "\n%-24s %3s %8s %6s %6s %7s %7s %7s %7s  %6s %6s\n",
		"ninja", "ses", "sides", "drops", "n", "min", "p50", "p90", "max", "<14.5s", "<15.0s")
	for _, n := range report.Ninjas {
		short, near := 0, 0
		for _, v := range n.Intervals {
			if v < 14.5 {
				short++
			}
			if v < 15 {
				near++
			}
		}
		fmt.Fprintf(out, "%-24s %3d %8s %6d %6d %7.2f %7.2f %7.2f %7.2f  %6d %6d\n",
			n.Name, len(n.Sessions), strings.Join(n.Sides, ""), n.Drops, len(n.Intervals),
			n.Min(), n.Percentile(0.5), n.Percentile(0.9), n.Max(), short, near)
	}
	if len(report.Short) > 0 {
		fmt.Fprintf(out, "\nintervals under 15.0 s (14.5-15.0 s is detection timing; below 14.5 s needs review)\n")
		for _, s := range report.Short {
			flag := ""
			if !s.WithinTolerance {
				flag = "  <-- review"
			}
			fmt.Fprintf(out, "  %-32s %s  side %s  %-24s %6.2fs%s\n",
				s.Session, s.To, s.Side, s.Name, s.Seconds, flag)
		}
	}
}

func (n evidenceNinja) Min() float64 {
	if len(n.Intervals) == 0 {
		return 0
	}
	return n.Intervals[0]
}

func (n evidenceNinja) Max() float64 {
	if len(n.Intervals) == 0 {
		return 0
	}
	return n.Intervals[len(n.Intervals)-1]
}

func (n evidenceNinja) Percentile(p float64) float64 {
	if len(n.Intervals) == 0 {
		return 0
	}
	idx := int(p*float64(len(n.Intervals)-1) + 0.5)
	if idx < 0 {
		idx = 0
	}
	if idx >= len(n.Intervals) {
		idx = len(n.Intervals) - 1
	}
	return n.Intervals[idx]
}
