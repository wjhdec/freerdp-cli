package shortcut

import (
	"encoding/base64"
	"strings"
	"unicode/utf16"
)

// powershellShortcutScript builds the WScript.Shell script that writes a .lnk.
// Values are single-quoted, where PowerShell escapes a quote by doubling it.
func powershellShortcutScript(lnk, target, args, workdir, icon, description string) string {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	lines := []string{
		"$ErrorActionPreference = 'Stop'",
		"try {",
		"  $shell = New-Object -ComObject WScript.Shell",
		"  $shortcut = $shell.CreateShortcut(" + quote(lnk) + ")",
		"  $shortcut.TargetPath = " + quote(target),
		"  $shortcut.Arguments = " + quote(args),
		"  $shortcut.WorkingDirectory = " + quote(workdir),
		"  $shortcut.IconLocation = " + quote(icon+",0"),
		"  $shortcut.Description = " + quote(description),
		"  $shortcut.Save()",
		"} catch {",
		"  [Console]::Error.WriteLine($_.Exception.Message)",
		"  exit 1",
		"}",
		"",
	}
	return strings.Join(lines, "\n")
}

// encodePowerShell encodes a script for -EncodedCommand, which expects UTF-16LE
// in base64 and keeps every quote out of the process command line.
func encodePowerShell(script string) string {
	units := utf16.Encode([]rune(script))
	buf := make([]byte, len(units)*2)
	for i, unit := range units {
		buf[i*2] = byte(unit)
		buf[i*2+1] = byte(unit >> 8)
	}
	return base64.StdEncoding.EncodeToString(buf)
}
