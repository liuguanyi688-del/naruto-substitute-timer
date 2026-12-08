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

// TestSideReplayOnRecordedMatch replays a recorded match through maybeAutoSide
// and requires that a blackout inside a match never drops the recognised side.
// Skips when the private recording is absent.
func TestSideReplayOnRecordedMatch(t *testing.T) {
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
	frames, keptThroughBlackout, droppedInBlackout := 0, 0, 0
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
		if rec.Scene == "blank" {
			if prevSide != "" && s.side == prevSide {
				keptThroughBlackout++
			} else if prevSide != "" && s.side == "" {
				droppedInBlackout++
				t.Logf("blackout dropped the side at %s", at.Format("15:04:05.000"))
			}
		}
		prevSide = s.side
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("replayed %d frames, kept through blackout=%d, dropped in blackout=%d",
		frames, keptThroughBlackout, droppedInBlackout)
	if droppedInBlackout != 0 {
		t.Fatalf("%d blackouts dropped the recognised side", droppedInBlackout)
	}
	if keptThroughBlackout == 0 {
		t.Fatal("no blackout kept the side: the replay did not exercise the path")
	}
}
