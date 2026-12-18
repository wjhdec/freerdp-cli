//go:build !windows

package platform

// SwitchToEnglish is a no-op outside Windows. The SDL client only loses keys
// to a local IME on Windows; other platforms are handled by the desktop's own
// input method stack.
func SwitchToEnglish() (restore func(), err error) {
	return func() {}, nil
}
