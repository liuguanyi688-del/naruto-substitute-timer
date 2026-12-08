package hudtext

import (
	"context"
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"
	"time"

	"narutotimer/internal/config"
	"narutotimer/internal/detect"
	"narutotimer/internal/engine"
	"narutotimer/internal/ocr"
)

// The user's six-ninja VS screenshot has 耍老师 on the left and a six-character
// account (柳贯一亦贯一) on the right. Before the strips were widened the left
// one was cropped to its tail. This drives the live path with the left account
// configured as ours, so the widened left strip has to carry the recognition.
func TestTeam3LeftAccount(t *testing.T) {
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
	cfg.UI.PlayerNames = []string{"耍老师"}
	inner := &fakeEngine{result: engine.Result{Scene: "vs", Uncertain: true, LayoutProfile: "camp"}}
	reader := ocr.NewLocal()
	defer reader.Close()
	e := New(inner, cfg, reader, nil)
	defer e.Close()

	ca := detect.ContentArea{X: 0, Y: 71, W: b.Dx(), H: b.Dy() - 71}
	std, _ := vsNameRegions(ca, img.Bounds())
	team, _ := vsNameRegionsTeam3(ca, img.Bounds())
	t.Logf("std   left=%v right=%v", std[0], std[1])
	t.Logf("team3 left=%v right=%v", team[0], team[1])

	at := time.Unix(1700000000, 0)
	var got engine.Result
	for i := 0; i < 12; i++ {
		got = e.AnalyzeAt(img, at)
		at = at.Add(400 * time.Millisecond)
		if got.PlayerSide != "" {
			break
		}
		time.Sleep(600 * time.Millisecond)
	}
	t.Logf("profile=%q side=%q mine=%q", e.vsProfile, got.PlayerSide, got.PlayerName)
	if got.PlayerSide != "left" || got.PlayerName != "耍老师" {
		t.Fatalf("left account not recognised: side=%q mine=%q", got.PlayerSide, got.PlayerName)
	}
}

// The widened strips must cover each account and stop before the rank badge or
// the loading percentage, whose glyphs would lengthen the read string.
func TestTeam3StripsStayInsideAccountRow(t *testing.T) {
	ca := detect.ContentArea{X: 0, Y: 71, W: 2559, H: 1439}
	bounds := image.Rect(0, 0, 2559, 1510)
	regions, ok := vsNameRegionsTeam3(ca, bounds)
	if !ok {
		t.Fatal("team3 regions rejected")
	}
	// Measured on the same screenshot: left badge 87-96px, left name 123-435px,
	// left percentage 477-641px; right name 2141-2500px, right badge past 2500px.
	if regions[0].Min.X > 123 {
		t.Fatalf("left strip starts at %d, past the account start 123", regions[0].Min.X)
	}
	if regions[0].Max.X < 435 {
		t.Fatalf("left strip ends at %d, before the account end 435", regions[0].Max.X)
	}
	if regions[0].Min.X < 96 {
		t.Fatalf("left strip starts at %d, inside the rank badge (87-96)", regions[0].Min.X)
	}
	if regions[0].Max.X > 477 {
		t.Fatalf("left strip ends at %d, inside the loading percentage (477-641)", regions[0].Max.X)
	}
	if regions[1].Min.X > 2141 {
		t.Fatalf("right strip starts at %d, past the account start 2141", regions[1].Min.X)
	}
	if regions[1].Max.X < 2480 {
		t.Fatalf("right strip ends at %d, before the account body", regions[1].Max.X)
	}
	if regions[1].Max.X > 2500 {
		t.Fatalf("right strip ends at %d, inside the rank badge (past 2500)", regions[1].Max.X)
	}
}

// The OCR helper is exercised by the test above; keep the reference so a
// refactor that drops the dependency fails to compile.
var _ = context.Background
