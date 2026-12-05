package hudtext

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"
	"time"

	"narutotimer/internal/config"
	"narutotimer/internal/engine"
	"narutotimer/internal/ocr"
)

// The real screenshot through the live engine: the standard footer strip is
// tried first, the 3v3 strip is used when that yields no configured account.
// This is the path the overlay actually runs, not the offline Diagnose helper.
func TestTeam3FallbackOnUserScreenshot(t *testing.T) {
	f, err := os.Open("C:/Users/19723/Pictures/Screenshots/屏幕截图 2026-12-02 220926.png")
	if err != nil {
		t.Skip("private user screenshot not present")
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	b := src.Bounds()
	img := image.NewRGBA(b)
	draw.Draw(img, b, src, b.Min, draw.Src)

	cfg := config.Default()
	cfg.UI.AutoTextRecognition = false
	cfg.UI.PreMatchSideRecognition = true
	cfg.UI.PlayerNames = []string{"柳贯一亦贯一"}
	inner := &fakeEngine{result: engine.Result{Scene: "vs", Uncertain: true, LayoutProfile: "camp"}}
	reader := ocr.NewLocal()
	defer reader.Close()
	e := New(inner, cfg, reader, nil)
	defer e.Close()

	at := time.Unix(1700000000, 0)
	var got engine.Result
	// The OCR helper is a real subprocess, so wait for it like the live capture
	// loop does instead of racing the fake clock past resultMaxAge.
	for i := 0; i < 12; i++ {
		got = e.AnalyzeAt(img, at)
		at = at.Add(400 * time.Millisecond)
		if got.PlayerSide != "" {
			break
		}
		time.Sleep(600 * time.Millisecond)
	}
	t.Logf("profile=%q side=%q mine=%q opp=%q", e.vsProfile, got.PlayerSide, got.PlayerName, got.OppName)
	if got.PlayerSide == "" {
		t.Fatalf("no side recognised from the six-ninja VS: profile=%q", e.vsProfile)
	}
	if e.vsProfile != "vs-team3" {
		t.Fatalf("vsProfile = %q, want vs-team3", e.vsProfile)
	}
}
