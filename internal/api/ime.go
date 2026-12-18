package api

import (
	"github.com/wjhdec/freerdp-cli/internal/platform"
)

// switchToEnglishIME is a variable so tests can exercise the hold/release
// bookkeeping without touching the real desktop input method.
var switchToEnglishIME = platform.SwitchToEnglish

// holdEnglishIME keeps the local input method in English for the lifetime of
// sessionID. The SDL client cannot sync IME state with the remote side, so a
// local CJK IME would swallow the keys it needs to forward. The first holder
// performs the switch and later sessions share it.
//
// A non-empty return value is a user-facing warning; switching the input
// method must never block a connection.
func (s *Service) holdEnglishIME(sessionID string, enabled bool) string {
	if !enabled {
		return ""
	}

	s.imeMu.Lock()
	defer s.imeMu.Unlock()
	if s.imeSessions == nil {
		s.imeSessions = map[string]struct{}{}
	}
	if s.imeRestore != nil {
		s.imeSessions[sessionID] = struct{}{}
		return ""
	}
	restore, err := switchToEnglishIME()
	if err != nil {
		return "切换本地输入法到英文失败: " + err.Error()
	}
	s.imeRestore = restore
	s.imeSessions[sessionID] = struct{}{}
	return ""
}

// releaseEnglishIME drops one session's hold and restores the original layout
// when the last session ends.
func (s *Service) releaseEnglishIME(sessionID string) {
	s.imeMu.Lock()
	defer s.imeMu.Unlock()
	delete(s.imeSessions, sessionID)
	if len(s.imeSessions) > 0 || s.imeRestore == nil {
		return
	}
	s.imeRestore()
	s.imeRestore = nil
}

// releaseAllEnglishIME restores the layout on shutdown, including sessions
// whose exit event never reached the service.
func (s *Service) releaseAllEnglishIME() {
	s.imeMu.Lock()
	defer s.imeMu.Unlock()
	s.imeSessions = map[string]struct{}{}
	if s.imeRestore != nil {
		s.imeRestore()
		s.imeRestore = nil
	}
}
