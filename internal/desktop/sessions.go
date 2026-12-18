package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wjhdec/freerdp-cli/internal/model"
)

func (a *App) sessionsBar() {
	running, finished := 0, 0
	for _, s := range a.sessions {
		switch s.State {
		case model.SessionRunning, model.SessionStarting:
			running++
		case model.SessionExited, model.SessionFailed:
			finished++
		}
	}
	ui.Column().Style(style.BorderColor(style.Palette.Border), style.Background(style.Palette.
		Surface), style.BorderWidth(1, 0, 0, 0)).Children(func() {
		header := ui.Row().Style(style.Height(32), style.Padding(0, 12), style.Gap(8), style.Align(style.Center), style.Cursor(style.CursorPointer),
			style.Hover(style.Background(style.Palette.SurfaceHover)))
		header.OnClick(func() {
			a.sessionsOpen = !a.sessionsOpen
			a.bump()
		})
		header.Children(func() {
			arrow := "▶"
			if a.sessionsOpen {
				arrow = "▼"
			}
			ui.Text(arrow).Style(style.FontSize(9), style.TextColor(style.Palette.TextMuted))
			ui.Text(a.t("sessions")).Style(style.FontSize(11), style.FontWeight(style.Bold))
			if running > 0 {
				a.pill(fmt.Sprintf("%d %s", running, a.t("running")), "ok")
			}
			ui.Spacer()
			ui.Text(fmt.Sprint(len(a.sessions))).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
		})
		if !a.sessionsOpen {
			return
		}
		// Durations and states refresh when session updates bump the view.
		ui.Column().Style(style.Height(200), style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			if finished > 0 {
				ui.Row().Style(style.Padding(2, 10), style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Textf(a.t("finishedCount"), finished).
						Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
					ui.Spacer()
					ui.Button(a.t("clearFinished")).Style(style.Padding(1, 7), style.Radius(5), style.FontSize(10)).OnClick(func() {
						a.confirmClearSessions()
					})
				})
			}
			if len(a.sessions) == 0 {
				ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Text(a.t("noSessions")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
				return
			}
			ui.ScrollView().Style(style.Grow(1), style.Padding(2, 10)).Children(func() {
				for _, s := range a.sessions {
					session := s
					isRunning := session.State.Active()
					ui.Row().Style(style.Height(30), style.Gap(10), style.Align(style.Center)).Children(func() {
						ui.Text(session.Connection).Style(style.FontSize(11), style.Width(170), style.SingleLine(true))
						tone, label := "danger", a.t("failed")
						switch {
						case isRunning:
							tone, label = "ok", a.t("running")
						case session.State == model.SessionExited:
							tone, label = "", a.t("finished")
						}
						a.pill(label, tone)
						ui.Text(time.UnixMilli(session.StartedAt).Format("01-02 15:04:05")).
							Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
						end := session.EndedAt
						if end == 0 {
							end = time.Now().UnixMilli()
						}
						seconds := (end - session.StartedAt) / 1000
						if seconds < 0 {
							seconds = 0
						}
						ui.Textf("%ds", seconds).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.Width(60))
						if isRunning {
							ui.Text("-").Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.Width(50))
						} else {
							ui.Text(fmt.Sprint(session.ExitCode)).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.Width(50))
						}
						ui.Spacer()
						ui.Button(a.t("logs")).Style(style.Padding(1, 8), style.Radius(5), style.FontSize(10)).OnClick(func() {
							a.openSessionLog(session)
						})
						if isRunning {
							ui.Button(a.t("disconnect")).Style(style.Padding(1, 8), style.Radius(5), style.FontSize(10)).OnClick(func() {
								if err := a.svc.Disconnect(session.ID); err != nil {
									a.notify(err.Error(), "error")
								}
							})
						} else {
							ui.Button(a.t("reconnect")).Style(style.Padding(1, 8), style.Radius(5), style.FontSize(10)).OnClick(func() {
								if conn := a.findConnection(session.ConnectionID); conn.found() {
									a.startConnect(conn.value)
								}
							})
						}
					})
				}
			})
		})
	})
}

func (a *App) confirmClearSessions() {
	a.confirm(a.t("clearFinished"), a.t("confirmClearFinished"), a.t("clearFinished"), func() {
		n, err := a.svc.ClearFinishedSessions()
		if err != nil {
			a.notify(err.Error(), "error")
			return
		}
		a.refresh()
		a.notify(fmt.Sprintf(a.t("clearedSessions"), n), "success")
	})
}
