package shortcut

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"path/filepath"
	"strings"
)

// darwinBundleID derives a stable identifier for the shortcut bundle.
func darwinBundleID(connectionID string) string {
	sum := sha256.Sum256([]byte(connectionID))
	return "com.wjhdec.freerdpcli.shortcut." + hex.EncodeToString(sum[:6])
}

// darwinLaunchScript launches the manager with the connection ID. When the
// executable lives in a .app bundle, `open -n` starts a fresh process that
// forwards its arguments through the single instance lock and activates the
// existing app; otherwise the binary is executed directly.
func darwinLaunchScript(exe, bundle, connectionID string) string {
	if bundle != "" {
		return "#!/bin/sh\nexec /usr/bin/open -n -a " + shellQuote(bundle) + " --args --connect " + shellQuote(connectionID) + "\n"
	}
	return "#!/bin/sh\nexec " + shellQuote(exe) + " --connect " + shellQuote(connectionID) + "\n"
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// macBundlePath returns the .app containing exe, or "" when exe is a plain
// binary such as `mygo dev` builds or `go run`.
func macBundlePath(exe string) string {
	macos := filepath.Dir(exe)
	if filepath.Base(macos) != "MacOS" {
		return ""
	}
	contents := filepath.Dir(macos)
	if filepath.Base(contents) != "Contents" {
		return ""
	}
	bundle := filepath.Dir(contents)
	if filepath.Ext(bundle) != ".app" {
		return ""
	}
	return bundle
}

// infoPlist builds the minimal bundle description of the shortcut app.
func infoPlist(name, bundleID, iconFile string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString("<plist version=\"1.0\">\n<dict>\n")
	b.WriteString("<key>CFBundleExecutable</key><string>launch</string>\n")
	b.WriteString("<key>CFBundlePackageType</key><string>APPL</string>\n")
	b.WriteString("<key>CFBundleName</key><string>" + plistEscape(name) + "</string>\n")
	b.WriteString("<key>CFBundleDisplayName</key><string>" + plistEscape(name) + "</string>\n")
	b.WriteString("<key>CFBundleIdentifier</key><string>" + plistEscape(bundleID) + "</string>\n")
	b.WriteString("<key>CFBundleShortVersionString</key><string>1.0</string>\n")
	b.WriteString("<key>CFBundleVersion</key><string>1</string>\n")
	b.WriteString("<key>NSHighResolutionCapable</key><true/>\n")
	if iconFile != "" {
		b.WriteString("<key>CFBundleIconFile</key><string>" + plistEscape(iconFile) + "</string>\n")
	}
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

func plistEscape(s string) string {
	var b strings.Builder
	if err := xml.EscapeText(&b, []byte(s)); err != nil {
		return s
	}
	return b.String()
}
