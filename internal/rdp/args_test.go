package rdp

import (
	"slices"
	"strings"
	"testing"

	"github.com/wjhdec/freerdp-cli/internal/config"
	"github.com/wjhdec/freerdp-cli/internal/model"
)

func baseEff() config.Effective {
	return config.Defaults()
}

func freerdp3() Capabilities {
	return Capabilities{Path: "/usr/bin/xfreerdp3", Kind: "freerdp", Version: "3.32.1", Major: 3, SupportsProxy: true, SupportsStdinArgs: true, SupportsArgsFile: true, SupportsServerName: true}
}

func mustContain(t *testing.T, args []string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !slices.Contains(args, w) {
			t.Fatalf("args %v missing %q", args, w)
		}
	}
}

func mustNotContainPrefix(t *testing.T, args []string, prefix string) {
	t.Helper()
	for _, a := range args {
		if strings.HasPrefix(a, prefix) {
			t.Fatalf("args %v should not contain %q", args, prefix)
		}
	}
}

func TestBuildArgsBasic(t *testing.T) {
	eff := baseEff()
	args, err := BuildArgs(Spec{
		ConnectionID: "conn-1",
		Host:         "10.0.0.10",
		Effective:    eff,
		Password:     "p@ss",
		Caps:         freerdp3(),
	})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, args,
		"/v:10.0.0.10",
		"/p:p@ss",
		"/size:1280x800",
		"/bpp:32",
		"+clipboard",
		"/cert:tofu",
		"/timeout:15000",
		"+auto-reconnect",
		"/t:rdp-cli:conn-1",
		"/wm-class:rdp-cli",
	)
	if slices.Contains(args, "/f") {
		t.Fatal("default resolution must not be fullscreen")
	}
}

func TestBuildArgsUserDomainPort(t *testing.T) {
	eff := baseEff()
	user, domain := "alice", "CORP"
	port := 13389
	eff.Username = user
	eff.Domain = domain
	eff.Port = port
	args, err := BuildArgs(Spec{Host: "rdp.example.com", Effective: eff, Caps: freerdp3()})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, args, "/u:alice", "/d:CORP", "/v:rdp.example.com:13389")
}

func TestBuildArgsIPv6(t *testing.T) {
	eff := baseEff()
	eff.Port = 3390
	args, err := BuildArgs(Spec{Host: "fd00::1", Effective: eff, Caps: freerdp3()})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, args, "/v:[fd00::1]:3390")
}

func TestBuildArgsProxy(t *testing.T) {
	eff := baseEff()
	eff.Proxy = model.ProxyRef{Mode: model.ProxyUse, ID: "p1"}
	proxy := &model.Proxy{ID: "p1", Type: "socks5", Host: "1.2.3.4", Port: 1080, Username: "u"}
	args, err := BuildArgs(Spec{Host: "h", Effective: eff, Proxy: proxy, ProxyPassword: "pw", Caps: freerdp3()})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, args, "/proxy:socks5://u:pw@1.2.3.4:1080")
}

func TestBuildArgsProxyUnsupportedClient(t *testing.T) {
	eff := baseEff()
	eff.Proxy = model.ProxyRef{Mode: model.ProxyUse, ID: "p1"}
	caps := freerdp3()
	caps.SupportsProxy = false
	_, err := BuildArgs(Spec{Host: "h", Effective: eff, Proxy: &model.Proxy{ID: "p1", Host: "p", Port: 1}, Caps: caps})
	if err == nil {
		t.Fatal("expected error for client without proxy support")
	}
}

func TestBuildArgsClipboardModes(t *testing.T) {
	cases := []struct {
		mode model.ClipboardMode
		want []string
		deny []string
	}{
		{model.ClipboardOff, []string{"-clipboard"}, []string{"+clipboard", "/clipboard:direction-to:remote,files-to:remote"}},
		{model.ClipboardToRemote, []string{"+clipboard", "/clipboard:direction-to:remote,files-to:remote"}, []string{"-clipboard"}},
		{model.ClipboardFromRemote, []string{"+clipboard", "/clipboard:direction-to:local,files-to:local"}, []string{"-clipboard"}},
		{model.ClipboardBoth, []string{"+clipboard"}, []string{"-clipboard"}},
	}
	for _, tc := range cases {
		eff := baseEff()
		eff.Clipboard = tc.mode
		args, err := BuildArgs(Spec{Host: "h", Effective: eff, Caps: freerdp3()})
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, args, tc.want...)
		for _, d := range tc.deny {
			if slices.Contains(args, d) {
				t.Fatalf("%s: args %v should not contain %q", tc.mode, args, d)
			}
		}
	}
}

func TestBuildArgsDisplayModes(t *testing.T) {
	eff := baseEff()
	eff.Resolution = model.Resolution{Mode: model.ResolutionFullscreen}
	args, _ := BuildArgs(Spec{Host: "h", Effective: eff, Caps: freerdp3()})
	mustContain(t, args, "/f")

	eff = baseEff()
	eff.Resolution = model.Resolution{Mode: model.ResolutionPercent, Percent: 80}
	args, _ = BuildArgs(Spec{Host: "h", Effective: eff, Caps: freerdp3()})
	mustContain(t, args, "/size:80%w")

	eff = baseEff()
	eff.Resolution = model.Resolution{Mode: model.ResolutionDynamic, Width: 1600, Height: 900}
	args, _ = BuildArgs(Spec{Host: "h", Effective: eff, Caps: freerdp3()})
	mustContain(t, args, "/size:1600x900", "+dynamic-resolution")
}

func TestBuildArgsSmartSizing(t *testing.T) {
	cases := []struct {
		name    string
		mode    model.ResolutionMode
		smart   bool
		dynamic bool
		want    []string
		deny    []string
	}{
		{"fixed uses local scaling", model.ResolutionFixed, true, false, []string{"/size:1600x900", "+smart-sizing"}, []string{"+dynamic-resolution"}},
		{"local scaling wins over sync resize", model.ResolutionFixed, true, true, []string{"+smart-sizing"}, []string{"+dynamic-resolution"}},
		{"percent uses local scaling", model.ResolutionPercent, true, false, []string{"/size:80%w", "+smart-sizing"}, nil},
		{"dynamic mode keeps server resize", model.ResolutionDynamic, true, false, []string{"/size:1600x900", "+dynamic-resolution"}, []string{"+smart-sizing"}},
		{"fullscreen ignores local scaling", model.ResolutionFullscreen, true, false, []string{"/f"}, []string{"+smart-sizing", "+dynamic-resolution"}},
		{"sync resize without local scaling", model.ResolutionFixed, false, true, []string{"+dynamic-resolution"}, []string{"+smart-sizing"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			eff := baseEff()
			eff.Resolution = model.Resolution{Mode: tc.mode, Width: 1600, Height: 900, Percent: 80}
			eff.SmartSizing = tc.smart
			eff.DynamicResize = tc.dynamic
			args, err := BuildArgs(Spec{Host: "h", Effective: eff, Caps: freerdp3()})
			if err != nil {
				t.Fatal(err)
			}
			mustContain(t, args, tc.want...)
			for _, d := range tc.deny {
				if slices.Contains(args, d) {
					t.Fatalf("args %v should not contain %q", args, d)
				}
			}
		})
	}
}

func TestBuildArgsMultiMonitorDrivesAudio(t *testing.T) {
	eff := baseEff()
	eff.MultiMonitor = true
	eff.Drives = []model.DriveMap{{Name: "share", Path: "/tmp/data"}}
	eff.Audio = model.AudioOff
	args, err := BuildArgs(Spec{Host: "h", Effective: eff, Caps: freerdp3()})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, args, "/multimon:on", "/drive:share,/tmp/data", "-sound")
}

func TestBuildArgsSecurityAndGateway(t *testing.T) {
	eff := baseEff()
	eff.Security = model.SecurityNLA
	eff.CertPolicy = model.CertIgnore
	eff.Gateway = &model.Gateway{Host: "gw.example.com", Port: 443, Username: "gu", Domain: "G"}
	eff.AdminSession = true
	args, err := BuildArgs(Spec{Host: "h", Effective: eff, Caps: freerdp3()})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, args, "/sec:nla", "/cert:ignore", "/gateway:g:gw.example.com:443,u:gu,d:G", "/admin")
}

func TestBuildArgsExtraArgsAppended(t *testing.T) {
	eff := baseEff()
	eff.ExtraArgs = []string{"/network:lan", "+window-drag"}
	args, _ := BuildArgs(Spec{Host: "h", Effective: eff, Caps: freerdp3()})
	mustContain(t, args, "/network:lan", "+window-drag")
}

func TestBuildArgsRejectsNewlines(t *testing.T) {
	eff := baseEff()
	eff.ExtraArgs = []string{"/shell:cmd\n/v:evil"}
	if _, err := BuildArgs(Spec{Host: "h", Effective: eff, Caps: freerdp3()}); err == nil {
		t.Fatal("newline injection must be rejected")
	}
}

func TestBuildArgsMstsc(t *testing.T) {
	eff := baseEff()
	eff.Resolution = model.Resolution{Mode: model.ResolutionFixed, Width: 1600, Height: 900}
	eff.AdminSession = true
	eff.SmartSizing = true
	args, err := BuildArgs(Spec{Host: "10.0.0.1", Effective: eff, Caps: Capabilities{Kind: "mstsc", Path: "mstsc.exe"}})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, args, "/v:10.0.0.1", "/w:1600", "/h:900", "/admin")
	mustNotContainPrefix(t, args, "/size")
	if slices.Contains(args, "+smart-sizing") {
		t.Fatal("mstsc has no smart sizing option")
	}
}

func TestRedactArgs(t *testing.T) {
	in := []string{"/p:secret", "/proxy:socks5://user:pass@1.2.3.4:1080", "/v:host"}
	got := RedactArgs(in)
	if got[0] != "/p:***" {
		t.Fatalf("password not redacted: %q", got[0])
	}
	if got[1] != "/proxy:socks5://user:***@1.2.3.4:1080" {
		t.Fatalf("proxy not redacted: %q", got[1])
	}
	if got[2] != "/v:host" {
		t.Fatalf("host should be untouched: %q", got[2])
	}
}

func TestEnvList(t *testing.T) {
	base := []string{"PATH=/bin", "FREERDP_LOG=old"}
	out := EnvList(base, map[string]string{"FREERDP_LOG": "new", "EXTRA": "1"})
	if !slices.Contains(out, "FREERDP_LOG=new") || slices.Contains(out, "FREERDP_LOG=old") {
		t.Fatalf("env override failed: %v", out)
	}
	if !slices.Contains(out, "EXTRA=1") || !slices.Contains(out, "PATH=/bin") {
		t.Fatalf("env merge failed: %v", out)
	}
}

func TestExplainExit(t *testing.T) {
	cases := map[string]string{
		"ERRCONNECT_AUTHENTICATION_FAILED":    "身份验证失败",
		"ERRCONNECT_CONNECT_TRANSPORT_FAILED": "无法连接到目标主机",
		"certificate verify failed":           "证书",
		"getaddrinfo failed":                  "域名解析失败",
		"connection timeout reached":          "超时",
	}
	for stderr, want := range cases {
		got := ExplainExit(1, stderr)
		if !strings.Contains(got, want) {
			t.Fatalf("ExplainExit(%q) = %q, want contains %q", stderr, got, want)
		}
	}
	if ExplainExit(0, "") != "" {
		t.Fatal("exit code 0 should have no message")
	}
}

func TestRedactText(t *testing.T) {
	in := "args /p:hunter2 /proxy:socks5://user:pw@10.0.0.1:1080 /v:host"
	got := RedactText(in)
	if strings.Contains(got, "hunter2") || strings.Contains(got, "user:pw@") {
		t.Fatalf("not redacted: %q", got)
	}
}
