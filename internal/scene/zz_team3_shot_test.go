package scene

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"
	"time"

	"narutotimer/internal/config"
)

// The user's six-ninja VS screenshot, cropped to the game client below the
// MuMu title bar. Skips when the private screenshot is not present.
func TestTeam3VSFromUserScreenshot(t *testing.T) {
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
	crop := image.Rect(b.Min.X, b.Min.Y+71, b.Max.X, b.Max.Y)
	img := image.NewRGBA(crop)
	draw.Draw(img, crop, src, crop.Min, draw.Src)

	c, err := Load(config.Default())
	if err != nil {
		t.Fatal(err)
	}
	got := c.DecideAt(img, time.Unix(100, 0))
	t.Logf("frame=%v decision=%+v", img.Bounds(), got)
	if got.SceneID != "vs" {
		t.Fatalf("six-ninja VS not recognised as vs: %+v", got)
	}
	if got.Kind != 2 { // GateUncertain: hold, never reset
		t.Fatalf("VS must hold, got kind %d: %+v", got.Kind, got)
	}
}
