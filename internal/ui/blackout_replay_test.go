package ui

import (
	"bufio"
	"encoding/json"
	"os"
	"testing"
	"time"

	"narutotimer/internal/config"
	"narutotimer/internal/frame"
)

// replayRecord is the subset of capture.jsonl that drives side recognition.
type replayRecord struct {
	Type       string    `json:"type"`
	CapturedAt time.Time `json:"captured_at"`
	ReceivedAt time.Time `json:"received_at"`
	Scene      string    `json:"scene"`
	Fighting   bool      `json:"fighting"`
	Hold       bool      `json:"hold"`
	PlayerSide string    `json:"player_side"`
	PlayerName string    `json:"player_name"`
	OppName    string    `json:"opponent_name"`
}

// TestBlackoutReplayOnRecordedMatch replays a recorded match through
// maybeAutoSide and reports how often the side was dropped while the scene was
// still a fight or a VS page. Skips when the private recording is absent.
func TestBlackoutReplayOnRecordedMatch(t *testing.T) {
	const path = "D:/zai/naruto-fork/debug/sessions/session-20261206-002604-1083435510/capture.jsonl"
	f, err := os.Open(path)
	if err != nil {
		t.Skip("private recording not present")
	}
	defer f.Close()

	cfg := config.Default()
	cfg.UI.PlayerSide = "auto"
	cfg.UI.PreMatchSideRecognition = true
	cfg.UI.PlayerNames = []string{"自然选择", "柳贯一亦贯一"}
	s := &session{cfg: cfg}

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	frames, keptThroughShort, clearedAfterLong := 0, 0, 0
	var prevSide string
	for sc.Scan() {
		var rec replayRecord
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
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
		frames++
		s.maybeAutoSide(frame.Frame{
			CapturedAt: at, Scene: rec.Scene, Fighting: rec.Fighting, Hold: rec.Hold,
			PlayerSide: rec.PlayerSide, PlayerName: rec.PlayerName, OppName: rec.OppName,
		})
		// The bug: a blackout that follows a VS page and is shorter than the
		// grace period must not drop the recognised side. The old behaviour
		// cleared on the first non-fight, non-vs frame, so this counter is what
		// distinguishes the two.
		if prevSide != "" && s.side == "" && rec.Scene != "lobby" && rec.Scene != "result" {
			if s.darkSince.IsZero() && rec.Scene != "" && rec.Scene != "fight" && rec.Scene != "vs" {
				// Cleared on the very first blackout frame: no grace applied.
				clearedAfterLong++
				t.Logf("cleared on first blackout frame at %s scene=%q", at.Format("15:04:05.000"), rec.Scene)
			}
		}
		if prevSide != "" && s.side == prevSide && rec.Scene != "" && rec.Scene != "fight" && rec.Scene != "vs" {
			keptThroughShort++
		}
		prevSide = s.side
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("replayed %d frames, kept through blackout=%d, cleared on first blackout frame=%d",
		frames, keptThroughShort, clearedAfterLong)
	if clearedAfterLong != 0 {
		t.Fatalf("%d blackouts cleared the side without waiting for the grace period", clearedAfterLong)
	}
	if keptThroughShort == 0 {
		t.Fatal("no blackout kept the side: the replay did not exercise the grace period")
	}
}
