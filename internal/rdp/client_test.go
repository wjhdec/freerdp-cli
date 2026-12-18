package rdp

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDetectWithFakeClient(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "xfreerdp3")
	script := "#!/bin/sh\necho 'This is FreeRDP version 3.32.1 (abc)'\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	caps, err := Detect(path)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if caps.Kind != "freerdp" {
		t.Fatalf("kind = %q", caps.Kind)
	}
	if caps.Version != "3.32.1" {
		t.Fatalf("version = %q", caps.Version)
	}
	if !caps.SupportsProxy || !caps.SupportsStdinArgs || !caps.SupportsServerName {
		t.Fatalf("caps = %+v", caps)
	}
}

func TestDetectOldClient(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "xfreerdp")
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho 'FreeRDP version 2.11.7'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	caps, err := Detect(path)
	if err != nil {
		t.Fatal(err)
	}
	if caps.Major != 2 {
		t.Fatalf("major = %d", caps.Major)
	}
	if caps.SupportsProxy {
		t.Fatal("FreeRDP 2.x must not report proxy support")
	}
	if caps.Warning == "" {
		t.Fatal("old client should carry a warning")
	}
}

func TestParseVersionVariants(t *testing.T) {
	cases := map[string]string{
		"This is FreeRDP version 3.5.1 (build)":     "3.5.1",
		"FreeRDP version 2.11.7":                    "2.11.7",
		"xfreerdp 3.0.0":                            "",
		"This is FreeRDP version 3.34.2-dev0 (n/a)": "3.34.2",
		"FreeRDP version 3.33.0-rc1":                "3.33.0",
		"FreeRDP version 3.32.1+g1a2b3c":            "3.32.1",
	}
	for input, want := range cases {
		if got := parseVersion(input); got != want {
			t.Fatalf("parseVersion(%q) = %q, want %q", input, got, want)
		}
	}
}

// Dev builds report a prerelease suffix (3.34.2-dev0). They used to parse to
// an empty version, which marked the client as major 0 and silently disabled
// native proxy support.
func TestDetectDevVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "sdl-freerdp")
	script := "#!/bin/sh\necho 'This is FreeRDP version 3.34.2-dev0 (n/a)'\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	caps, err := Detect(path)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if caps.Version != "3.34.2" || caps.Major != 3 {
		t.Fatalf("version = %q major = %d", caps.Version, caps.Major)
	}
	if !caps.SupportsProxy {
		t.Fatalf("dev build must keep proxy support: %+v", caps)
	}
}

func TestDetectFindsSDLFREERDP3OnPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "sdl-freerdp3")
	script := "#!/bin/sh\necho 'This is FreeRDP version 3.15.0 (n/a)'\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("WAYLAND_DISPLAY", "")

	caps, err := Detect("")
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if filepath.Base(caps.Path) != "sdl-freerdp3" {
		t.Fatalf("path = %q", caps.Path)
	}
	if caps.Version != "3.15.0" || caps.Major != 3 {
		t.Fatalf("version = %q major = %d", caps.Version, caps.Major)
	}
}

func TestVersionAtLeast(t *testing.T) {
	cases := []struct {
		v                   string
		major, minor, patch int
		want                bool
	}{
		{"3.33.1", 3, 33, 1, true},
		{"3.33.0", 3, 33, 1, false},
		{"3.15.0", 3, 33, 1, false},
		{"3.34", 3, 33, 1, true},
		{"4.0.0", 3, 33, 1, true},
		{"", 3, 33, 1, false},
		{"garbage", 3, 33, 1, false},
	}
	for _, tc := range cases {
		if got := versionAtLeast(tc.v, tc.major, tc.minor, tc.patch); got != tc.want {
			t.Fatalf("versionAtLeast(%q) = %v, want %v", tc.v, got, tc.want)
		}
	}
}

func TestClipboardWarning(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	if clipboardWarning("/usr/bin/sdl-freerdp3", "3.15.0") == "" {
		t.Fatal("old SDL client on Wayland must warn")
	}
	if clipboardWarning("/usr/bin/sdl-freerdp", "3.33.1") != "" {
		t.Fatal("fixed SDL client must not warn")
	}
	if clipboardWarning("/usr/bin/xfreerdp3", "3.15.0") != "" {
		t.Fatal("X11 client must not get the SDL warning")
	}

	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "x11")
	if clipboardWarning("/usr/bin/sdl-freerdp3", "3.15.0") != "" {
		t.Fatal("no SDL warning on X11 sessions")
	}
}

func TestIsFreeRDPBinary(t *testing.T) {
	yes := []string{"xfreerdp", "xfreerdp3", "sdl-freerdp", "sdl-freerdp3", "sdl-freerdp2", "wlfreerdp3", "wfreerdp.exe", "Wfreerdp3.EXE"}
	no := []string{"freerdp-proxy", "freerdp-shadow-cli", "xfreerdp-helper", "mstsc", "sdl-freerdp3-wrapper"}
	for _, name := range yes {
		if !isFreeRDPBinary(name) {
			t.Fatalf("%q should be a FreeRDP client", name)
		}
	}
	for _, name := range no {
		if isFreeRDPBinary(name) {
			t.Fatalf("%q should not be a FreeRDP client", name)
		}
	}
}
