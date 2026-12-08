//go:build windows

package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"narutotimer/assets"
)

func newFyneApp() fyne.App { return app.NewWithID("narutotimer.app") }

// appIconResource is the embedded original icon (a log on a red countdown
// ring). A missing icon only costs the window its picture, so it never blocks
// startup.
func appIconResource() fyne.Resource {
	if len(assets.AppIcon) == 0 {
		return nil
	}
	return fyne.NewStaticResource("icon.png", assets.AppIcon)
}
