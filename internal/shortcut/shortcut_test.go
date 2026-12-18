package shortcut

import (
	"encoding/base64"
	"runtime"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestSafeFileName(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "plain", in: "办公室", want: "办公室"},
		{name: "path separators", in: "a/b\\c", want: "a-b-c"},
		{name: "windows characters", in: `a:b*c?"d"<e>|f`, want: "a-b-c--d--e--f"},
		{name: "control characters", in: "a\nb\tc", want: "a-b-c"},
		{name: "leading dot", in: ".hidden", want: "hidden"},
		{name: "trailing dot and spaces", in: "name . ", want: "name"},
		{name: "collapsed spaces", in: "a   b", want: "a b"},
		{name: "empty", in: " ", want: "RDP"},
		{name: "reserved", in: "CON", want: "RDP CON"},
		{name: "reserved with extension", in: "lpt1.txt", want: "RDP lpt1.txt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := safeFileName(tt.in); got != tt.want {
				t.Fatalf("safeFileName(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestCreateValidates(t *testing.T) {
	bad := []Options{
		{Name: " ", ConnectionID: "conn_abc", Location: Desktop},
		{Name: "x", ConnectionID: "conn_abc;rm", Location: Desktop},
		{Name: "x", ConnectionID: "conn_abc", Location: "elsewhere"},
	}
	for _, opts := range bad {
		if _, err := Create(opts); err == nil {
			t.Errorf("Create(%+v) succeeded, want an error", opts)
		}
	}
}

func TestValidConnectionID(t *testing.T) {
	for _, id := range []string{"conn_abc", "conn_0123456789abcdef", "a-b_c"} {
		if !validConnectionID(id) {
			t.Errorf("validConnectionID(%q) = false", id)
		}
	}
	for _, id := range []string{"", "conn abc", "conn_abc;rm", "conn_abc\nnext", strings.Repeat("a", 129)} {
		if validConnectionID(id) {
			t.Errorf("validConnectionID(%q) = true", id)
		}
	}
}

func TestDesktopEntryContent(t *testing.T) {
	opts := Options{
		Name:         `工作 "A" 100%`,
		Comment:      "10.0.0.1:3389",
		ConnectionID: "conn_abc",
	}
	got := desktopEntryContent(opts, "/opt/Free RDP/freerdp-cli", "/opt/Free RDP/icon.png")
	want := `[Desktop Entry]
Type=Application
Version=1.0
Name=工作 "A" 100%
Comment=10.0.0.1:3389
Exec="/opt/Free RDP/freerdp-cli" --connect "conn_abc"
Icon=/opt/Free RDP/icon.png
Terminal=false
Categories=Network;RemoteAccess;
StartupWMClass=freerdp-cli
`
	if got != want {
		t.Fatalf("desktop entry:\n%s\nwant:\n%s", got, want)
	}
}

func TestDesktopExecQuoting(t *testing.T) {
	got := desktopExec(`/tmp/100%/$HOME/` + "`x`" + `/"q"\z`)
	want := "\"/tmp/100%%/\\$HOME/\\" + "`" + "x\\" + "`" + "/\\\"q\\\"\\\\z\""
	if got != want {
		t.Fatalf("desktopExec = %s, want %s", got, want)
	}
}

func TestPowerShellScriptQuoting(t *testing.T) {
	script := powershellShortcutScript(
		`C:\Users\A\Desktop\it's.lnk`,
		`C:\Program Files\FreeRDP\freerdp-cli.exe`,
		`--connect "conn_abc"`,
		`C:\Program Files\FreeRDP`,
		`C:\Program Files\FreeRDP\freerdp-cli.exe`,
		`it's a "connection"`,
	)
	for _, want := range []string{
		`$shell.CreateShortcut('C:\Users\A\Desktop\it''s.lnk')`,
		`$shortcut.TargetPath = 'C:\Program Files\FreeRDP\freerdp-cli.exe'`,
		`$shortcut.Arguments = '--connect "conn_abc"'`,
		`$shortcut.Description = 'it''s a "connection"'`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("script missing %q:\n%s", want, script)
		}
	}
}

func TestEncodePowerShell(t *testing.T) {
	script := "Write-Output '你好'"
	decoded, err := base64.StdEncoding.DecodeString(encodePowerShell(script))
	if err != nil {
		t.Fatal(err)
	}
	units := make([]uint16, len(decoded)/2)
	for i := range units {
		units[i] = uint16(decoded[i*2]) | uint16(decoded[i*2+1])<<8
	}
	if got := string(utf16.Decode(units)); got != script {
		t.Fatalf("decoded = %q, want %q", got, script)
	}
}

func TestMacBundlePath(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS bundle paths use POSIX separators")
	}
	tests := []struct {
		exe  string
		want string
	}{
		{exe: "/Applications/FreeRDP CLI.app/Contents/MacOS/freerdp-cli", want: "/Applications/FreeRDP CLI.app"},
		{exe: "/tmp/build/freerdp-cli", want: ""},
		{exe: "/tmp/NotAnApp/Contents/MacOS/freerdp-cli", want: ""},
	}
	for _, tt := range tests {
		if got := macBundlePath(tt.exe); got != tt.want {
			t.Errorf("macBundlePath(%q) = %q, want %q", tt.exe, got, tt.want)
		}
	}
}

func TestDarwinLaunchScript(t *testing.T) {
	got := darwinLaunchScript("/Applications/FreeRDP CLI.app/Contents/MacOS/freerdp-cli", "/Applications/FreeRDP CLI.app", "conn_abc")
	want := "#!/bin/sh\nexec /usr/bin/open -n -a '/Applications/FreeRDP CLI.app' --args --connect 'conn_abc'\n"
	if got != want {
		t.Fatalf("script = %q, want %q", got, want)
	}
	if got := darwinLaunchScript("/tmp/it's", "", "conn_abc"); !strings.Contains(got, `'/tmp/it'\''s'`) {
		t.Fatalf("plain binary script not quoted: %q", got)
	}
}

func TestInfoPlistEscaping(t *testing.T) {
	plist := infoPlist(`A & B <x>`, darwinBundleID("conn_abc"), "app.icns")
	for _, want := range []string{
		`<string>A &amp; B &lt;x&gt;</string>`,
		`<key>CFBundleIconFile</key><string>app.icns</string>`,
		`<key>CFBundleExecutable</key><string>launch</string>`,
	} {
		if !strings.Contains(plist, want) {
			t.Errorf("plist missing %q:\n%s", want, plist)
		}
	}
	if a, b := darwinBundleID("conn_abc"), darwinBundleID("conn_abc"); a != b {
		t.Fatalf("bundle ID not stable: %q != %q", a, b)
	}
	if darwinBundleID("conn_abc") == darwinBundleID("conn_def") {
		t.Fatal("bundle IDs should differ per connection")
	}
}
