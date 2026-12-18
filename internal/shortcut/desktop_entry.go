package shortcut

import "strings"

// desktopEntryContent builds a freedesktop .desktop entry. Kept free of
// platform build tags so its escaping is tested everywhere.
func desktopEntryContent(opts Options, exec, icon string) string {
	var b strings.Builder
	b.WriteString("[Desktop Entry]\n")
	b.WriteString("Type=Application\n")
	b.WriteString("Version=1.0\n")
	b.WriteString("Name=" + desktopValue(opts.Name) + "\n")
	if opts.Comment != "" {
		b.WriteString("Comment=" + desktopValue(opts.Comment) + "\n")
	}
	b.WriteString("Exec=" + desktopExec(exec) + " --connect " + desktopExec(opts.ConnectionID) + "\n")
	if icon != "" {
		b.WriteString("Icon=" + desktopValue(icon) + "\n")
	}
	b.WriteString("Terminal=false\n")
	b.WriteString("Categories=Network;RemoteAccess;\n")
	b.WriteString("StartupWMClass=freerdp-cli\n")
	return b.String()
}

// desktopValue escapes a value for a key such as Name or Comment.
func desktopValue(s string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		"\n", `\n`,
		"\r", `\r`,
		"\t", `\t`,
	)
	return replacer.Replace(s)
}

// desktopExec quotes one Exec token as the Desktop Entry spec requires.
func desktopExec(s string) string {
	// A literal percent starts a field code, so it must be doubled.
	s = strings.ReplaceAll(s, "%", "%%")
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '`', '$', '\\':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
	return b.String()
}
