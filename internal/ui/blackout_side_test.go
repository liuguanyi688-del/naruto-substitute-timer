package ui

import (
	"testing"
	"time"

	"narutotimer/internal/config"
	"narutotimer/internal/frame"
)

// sideSession builds a session in auto mode with one recognised side, ready for
// maybeAutoSide to be driven frame by frame.
func sideSession(t *testing.T) *session {
	t.Helper()
	cfg := config.Default()
	cfg.UI.PlayerSide = "auto"
	cfg.UI.PreMatchSideRecognition = true
	cfg.UI.PlayerNames = []string{"柳贯一亦贯一"}
	return &session{cfg: cfg, side: "right", myName: "柳贯一亦贯一"}
}

func darkFrame(at time.Time, scene string) frame.Frame {
	return frame.Frame{CapturedAt: at, Scene: scene, Hold: true}
}

func fightFrame(at time.Time) frame.Frame {
	return frame.Frame{CapturedAt: at, Scene: "fight", Fighting: true}
}

// A loading blackout between a VS page and the next fight is part of the same
// match, so the recognised side survives it for any length.
func TestBlackoutKeepsSide(t *testing.T) {
	at := time.Unix(1700000000, 0)
	s := sideSession(t)
	s.maybeAutoSide(darkFrame(at, "blank"))
	s.maybeAutoSide(darkFrame(at.Add(2*time.Second), "blank"))
	s.maybeAutoSide(darkFrame(at.Add(9*time.Second), "blank"))
	if s.side != "right" {
		t.Fatalf("side = %q after a long blackout, want right", s.side)
	}
	s.maybeAutoSide(fightFrame(at.Add(10 * time.Second)))
	if s.side != "right" {
		t.Fatalf("side = %q on entering the fight, want right", s.side)
	}
}

func TestLobbyAndResultClearImmediately(t *testing.T) {
	at := time.Unix(1700000000, 0)
	for _, scene := range []string{"lobby", "result"} {
		s := sideSession(t)
		s.maybeAutoSide(darkFrame(at, scene))
		if s.side != "" {
			t.Fatalf("%s did not clear the side: %q", scene, s.side)
		}
	}
}

// A queue, pick or ban page belongs to a match that has not started, so a side
// from the previous match must not survive it.
func TestQueuePickBanClearSide(t *testing.T) {
	at := time.Unix(1700000000, 0)
	for _, scene := range []string{"queue", "pick", "ban"} {
		s := sideSession(t)
		s.maybeAutoSide(darkFrame(at, scene))
		if s.side != "" {
			t.Fatalf("%s retained the previous side: %q", scene, s.side)
		}
	}
}

func TestFightSceneKeepsSide(t *testing.T) {
	at := time.Unix(1700000000, 0)
	s := sideSession(t)
	// scene=fight with fighting=false is an obscured HUD, not a blackout.
	s.maybeAutoSide(frame.Frame{CapturedAt: at, Scene: "fight", Hold: true})
	if s.side != "right" {
		t.Fatalf("an obscured fight HUD cleared the side: %q", s.side)
	}
}

// A new match's VS page must not inherit the previous match's side.
func TestNewMatchVSClearsPreviousSide(t *testing.T) {
	at := time.Unix(1700000000, 0)
	s := sideSession(t)
	s.autoIdentityFromVS = true
	s.autoScene = "fight"
	s.maybeAutoSide(frame.Frame{CapturedAt: at, Scene: "vs", Hold: true})
	if s.side != "" {
		t.Fatalf("a new match's VS page kept the previous side: %q", s.side)
	}
}

// A death-swap VS page inside the same match keeps the side.
func TestDeathSwapVSKeepsSide(t *testing.T) {
	at := time.Unix(1700000000, 0)
	s := sideSession(t)
	s.fighting = true
	s.autoIdentityFromVS = true
	s.autoScene = "fight"
	s.maybeAutoSide(frame.Frame{CapturedAt: at, Scene: "vs", Hold: true})
	if s.side != "right" {
		t.Fatalf("a death-swap VS page cleared the side: %q", s.side)
	}
}
