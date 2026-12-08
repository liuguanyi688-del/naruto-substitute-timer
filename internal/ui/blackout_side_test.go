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

func TestBlackoutShorterThanGraceKeepsSide(t *testing.T) {
	at := time.Unix(1700000000, 0)
	s := sideSession(t)
	// A VS page was recognised, then a 1.86 s loading blackout, then the fight.
	s.maybeAutoSide(darkFrame(at, "blank"))
	s.maybeAutoSide(darkFrame(at.Add(900*time.Millisecond), "blank"))
	s.maybeAutoSide(darkFrame(at.Add(1860*time.Millisecond), "blank"))
	if s.side != "right" {
		t.Fatalf("side = %q after a 1.86s blackout, want right", s.side)
	}
	s.maybeAutoSide(fightFrame(at.Add(1900 * time.Millisecond)))
	if s.side != "right" {
		t.Fatalf("side = %q on entering the fight, want right", s.side)
	}
	if !s.darkSince.IsZero() {
		t.Fatalf("darkSince not reset on a fight frame: %v", s.darkSince)
	}
}

func TestBlackoutLongerThanGraceClearsSide(t *testing.T) {
	at := time.Unix(1700000000, 0)
	s := sideSession(t)
	// A finished match that never reaches a lobby or result page: the next VS
	// page arrives 2.8 s later, so the side must already be gone.
	s.maybeAutoSide(darkFrame(at, "blank"))
	s.maybeAutoSide(darkFrame(at.Add(1900*time.Millisecond), "blank"))
	if s.side != "right" {
		t.Fatalf("side cleared too early at 1.9s: %q", s.side)
	}
	s.maybeAutoSide(darkFrame(at.Add(2000*time.Millisecond), "blank"))
	if s.side != "" {
		t.Fatalf("side = %q after a 2.0s blackout, want cleared", s.side)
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

func TestFightSceneKeepsSideWithoutBlackout(t *testing.T) {
	at := time.Unix(1700000000, 0)
	s := sideSession(t)
	// scene=fight with fighting=false is an obscured HUD, not a blackout.
	s.maybeAutoSide(frame.Frame{CapturedAt: at, Scene: "fight", Hold: true})
	if s.side != "right" {
		t.Fatalf("an obscured fight HUD cleared the side: %q", s.side)
	}
	if !s.darkSince.IsZero() {
		t.Fatalf("an obscured fight HUD started a blackout timer: %v", s.darkSince)
	}
}

func TestVSSceneResetsBlackoutTimer(t *testing.T) {
	at := time.Unix(1700000000, 0)
	s := sideSession(t)
	s.maybeAutoSide(darkFrame(at, "blank"))
	if s.darkSince.IsZero() {
		t.Fatal("blackout timer not started")
	}
	s.maybeAutoSide(frame.Frame{CapturedAt: at.Add(time.Second), Scene: "vs", Hold: true})
	if !s.darkSince.IsZero() {
		t.Fatalf("VS page did not reset the blackout timer: %v", s.darkSince)
	}
	if s.side != "right" {
		t.Fatalf("VS page cleared the side: %q", s.side)
	}
}
