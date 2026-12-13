package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// The quick start is shown once, the first time a user opens the timer. It is
// fixed text compiled into the binary, so it works offline and cannot be
// spoofed. Unlike the launch notice it is not repeated on every start.
var quickStartAccent = color.NRGBA{R: 92, G: 225, B: 255, A: 255}

type quickStartStep struct {
	title string
	body  string
}

// quickStartSteps is the minimum a new user needs: where to put their account
// names, how the side is decided, and what the overlay states mean.
var quickStartSteps = []quickStartStep{
	{
		title: "① 先启动模拟器和游戏",
		body:  "需要已安装并正在运行的 MuMu 或雷电，然后打开计时器。它只读取屏幕画面，不读内存、不注入、不联网。",
	},
	{
		title: "② 填一次账号名，之后换号不用改",
		body:  "「设置 → 常规 → 我的账号」里输入游戏账号名后点「添加」，可以加多个。程序靠它自动判断我方在左边还是右边。",
	},
	{
		title: "③ 认边：自动或手动",
		body:  "选「自动认边」后，进对局或 VS 画面会自动认出我方；也可以直接选「左边 / 右边」，立即生效。",
	},
	{
		title: "④ 浮窗上两行字的意思",
		body:  "上面小字是「我方在左 / 右」，整局不变。下面大字是状态：待替身＝等对面用替身，待识别＝画面被遮挡看不清，数字＝对面替身冷却倒计时。",
	},
	{
		title: "⑤ 默认 15 秒，个别忍者不同",
		body:  "倒计时按 15 秒走；实战确认过是 10 秒的忍者会另外显示。个别忍者的真实冷却请结合实际观察判断。",
	},
}

// quickStartContent builds the first-run guide; onClose dismisses it.
func quickStartContent(onClose func()) fyne.CanvasObject {
	icon := widget.NewIcon(theme.InfoIcon())
	title := canvas.NewText("快速上手", quickStartAccent)
	title.TextSize = 20
	title.TextStyle.Bold = true
	header := container.NewHBox(icon, title)

	items := container.NewVBox()
	for i, step := range quickStartSteps {
		head := widget.NewLabel(step.title)
		head.TextStyle.Bold = true
		body := widget.NewLabel(step.body)
		body.Wrapping = fyne.TextWrapWord
		body.Importance = widget.LowImportance
		items.Add(container.NewVBox(head, body))
		if i < len(quickStartSteps)-1 {
			items.Add(widget.NewSeparator())
		}
	}

	ok := widget.NewButtonWithIcon("开始使用", theme.ConfirmIcon(), onClose)
	ok.Importance = widget.HighImportance
	footer := container.NewHBox(layout.NewSpacer(), ok)

	return container.NewPadded(container.NewVBox(header, widget.NewSeparator(), items, widget.NewSeparator(), footer))
}

// showQuickStart opens the first-run guide in its own small window on top of
// the overlay. It is informational only and never blocks the timer loop.
func (s *session) showQuickStart() {
	w := fyne.CurrentApp().NewWindow("替身计时器 · 快速上手")
	w.SetContent(quickStartContent(w.Close))
	w.Resize(fyne.NewSize(460, 0))
	w.SetFixedSize(true)
	w.CenterOnScreen()
	w.Show()
	w.RequestFocus()
}

// markQuickStartSeen persists that the guide was shown, so it never repeats.
func (s *session) markQuickStartSeen() error {
	s.mu.Lock()
	if s.cfg.UI.QuickStartSeen {
		s.mu.Unlock()
		return nil
	}
	s.cfg.UI.QuickStartSeen = true
	snapshot := s.settingsSnapshotLocked()
	s.mu.Unlock()
	return snapshot.Save()
}
