package hudtext

import (
	"image"
	"testing"
	"time"

	"narutotimer/internal/detect"
)

func TestVSNameRegionsTeam3WidensRightStrip(t *testing.T) {
	ca := detect.ContentArea{X: 0, Y: 0, W: 1920, H: 1080}
	bounds := image.Rect(0, 0, 1920, 1080)
	std, ok := vsNameRegions(ca, bounds)
	if !ok {
		t.Fatal("standard VS regions rejected")
	}
	team, ok := vsNameRegionsTeam3(ca, bounds)
	if !ok {
		t.Fatal("team3 VS regions rejected")
	}
	if team[1].Dx() <= std[1].Dx() {
		t.Fatalf("team3 right strip %d not wider than standard %d", team[1].Dx(), std[1].Dx())
	}
	for i, r := range team {
		if r.Empty() || !r.In(bounds) {
			t.Fatalf("team3 region %d out of bounds: %v", i, r)
		}
	}
}

func TestVS3FallbackSwitchesAccountStrip(t *testing.T) {
	e, _, reader, img, _ := testVSFooter(t, 0)
	e.SetPreMatchSideRecognition(true)
	at := time.Unix(1700000000, 0)
	e.AnalyzeAt(img, at)
	awaitCall(t, reader)
	// No configured account in the standard strips: the next pass must retry
	// with the 3v3 team strips instead.
	reader.replies <- reply{}
	awaitResult(t, e)
	e.AnalyzeAt(img, at.Add(time.Millisecond)) // consume the empty result
	if e.vsProfile != "vs-team3" {
		t.Fatalf("vsProfile = %q, want vs-team3", e.vsProfile)
	}
	e.AnalyzeAt(img, at.Add(2*time.Millisecond))
	if e.key.profile != "vs-team3" {
		t.Fatalf("next OCR key profile = %q, want vs-team3", e.key.profile)
	}
}
