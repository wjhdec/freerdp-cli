package desktop

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wjhdec/freerdp-cli/internal/model"
)

// openSessionLog shows what a client wrote to stdout and stderr, live while
// it runs and from the saved log once it ended.
func (a *App) openSessionLog(s model.Session) {
	a.logIsSession = true
	a.logSession = s
	a.logRunning = s.State.Active()
	a.logTitle = a.t("sessionLog") + " · " + s.Connection
	a.refreshLog()
	a.logOpen = true
	a.bump()
}

// openAppLog shows the tail of the application log.
func (a *App) openAppLog() {
	a.logIsSession = false
	a.logPath = filepath.Join(a.boot.Paths.LogDir, "freerdp-cli.log")
	a.logTitle = a.t("appLog")
	a.refreshLog()
	a.logOpen = true
	a.bump()
}

func (a *App) refreshLog() {
	if a.logIsSession {
		out, err := a.svc.SessionLog(a.logSession.ID)
		if err != nil {
			a.logText = err.Error()
			return
		}
		a.logText = out
		return
	}
	a.logText = tailFile(a.logPath, 128*1024)
}

func (a *App) sessionLogDialog() {
	c := ui.Current()
	size := c.Size()
	open := ui.NewSignal(a.logOpen)

	running := false
	if a.logIsSession && a.logOpen {
		for _, s := range a.sessions {
			if s.ID == a.logSession.ID {
				a.logSession = s
				break
			}
		}
		running = a.logSession.State.Active()
		if running || a.logRunning {
			// Session updates bump the view, which refreshes the log; no
			// per-frame polling is needed in the 1.0 engine.
			a.refreshLog()
		}
		a.logRunning = running
	}

	ui.Dialog(open, func(panel ui.Element) {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(a.logTitle).Style(style.FontSize(16), style.FontWeight(style.Bold), style.SingleLine(true), style.Grow(1))
			if a.logIsSession {
				if running {
					a.pill(a.t("running"), "ok")
				} else {
					a.pill(a.t("finished"), "")
				}
			}
		})
		if a.logIsSession {
			meta := fmt.Sprintf("PID %d · %s", a.logSession.PID, a.logSession.Binary)
			if a.logSession.Error != "" {
				meta = a.logSession.Error
			}
			ui.Text(meta).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
		} else {
			ui.Text(a.logPath).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).Selectable()
		}

		text := a.logText
		if text == "" {
			text = a.t("noLog")
		}
		ui.ScrollView().Style(style.Dynamic(func() style.Attr {
			// Size is in the window's content DIPs and follows zoom and
			// resizes. A fixed 760x400 box overflowed the window at high
			// zoom, so bound it by the room the header and buttons leave.
			room := size.Get()
			return style.Of(
				style.Width(min(float32(760), max(room.Width-64, 240))),
				style.Height(min(float32(400), max(room.Height-200, 120))),
			)
		}), style.Padding(10), style.Radius(8), style.Background(style.Palette.
			SurfacePressed), style.BorderWidth(1), style.BorderColor(style.Palette.
			Border)).Label("logContent").Children(func() {
			ui.Text(text).Style(style.Font("monospace"), style.FontSize(11), style.TextColor(style.Palette.Text)).Selectable()
		})

		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			if !a.logIsSession {
				ui.Button(a.t("openLogDir")).OnClick(func() {
					if err := mygo.Shell.OpenPath(a.boot.Paths.LogDir); err != nil {
						a.notify(err.Error(), "error")
					}
				})
			}
			ui.Button(a.t("reload")).OnClick(func() {
				a.refreshLog()
				a.bump()
			})
			ui.Button(a.t("copy")).Disabled(a.logText == "").OnClick(func() {
				c.WriteClipboard(a.logText)
				a.notify(a.t("copied"), "success")
			})
			ui.Button(a.t("close")).OnClick(func() {
				a.logOpen = false
				a.bump()
			})
		})
	})
}

// tailFile returns at most max bytes from the end of path.
func tailFile(path string, max int64) string {
	f, err := os.Open(path)
	if err != nil {
		return err.Error()
	}
	defer func() { _ = f.Close() }()

	st, err := f.Stat()
	if err != nil {
		return err.Error()
	}
	off := st.Size() - max
	if off < 0 {
		off = 0
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return err.Error()
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return err.Error()
	}
	return string(b)
}
