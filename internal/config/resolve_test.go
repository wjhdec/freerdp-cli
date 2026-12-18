package config

import (
	"testing"

	"github.com/wjhdec/freerdp-cli/internal/model"
)

func sp(s string) *string                             { return &s }
func ip(i int) *int                                   { return &i }
func bp(b bool) *bool                                 { return &b }
func clip(c model.ClipboardMode) *model.ClipboardMode { return &c }
func cert(c model.CertPolicy) *model.CertPolicy       { return &c }

func TestResolveDefaults(t *testing.T) {
	eff, prov := Resolve(nil)
	if eff.Port != 3389 {
		t.Fatalf("port = %d, want 3389", eff.Port)
	}
	if eff.Resolution.Mode != model.ResolutionFixed || eff.Resolution.Width != 1280 {
		t.Fatalf("resolution = %+v", eff.Resolution)
	}
	if eff.Proxy.Mode != model.ProxyInherit {
		t.Fatalf("proxy mode = %q", eff.Proxy.Mode)
	}
	if !eff.AutoEnglishIME {
		t.Fatal("auto English IME should default to on")
	}
	if len(prov) != 0 {
		t.Fatalf("provenance should be empty for defaults, got %v", prov)
	}
}

func TestResolveLeafWins(t *testing.T) {
	layers := []Layer{
		{Source: "全局", Settings: model.Settings{Port: ip(13389), Domain: sp("CORP")}},
		{Source: "环境A", Settings: model.Settings{Port: ip(23389), Username: sp("alice")}},
		{Source: "本连接", Settings: model.Settings{Username: sp("bob")}},
	}
	eff, prov := Resolve(layers)

	if eff.Port != 23389 {
		t.Fatalf("port = %d, want 23389 (group wins over global)", eff.Port)
	}
	if prov[FieldPort] != "环境A" {
		t.Fatalf("port provenance = %q", prov[FieldPort])
	}
	if eff.Username != "bob" || prov[FieldUsername] != "本连接" {
		t.Fatalf("username = %q from %q", eff.Username, prov[FieldUsername])
	}
	if eff.Domain != "CORP" || prov[FieldDomain] != "全局" {
		t.Fatalf("domain = %q from %q", eff.Domain, prov[FieldDomain])
	}
}

func TestResolveExplicitFalseOverridesTrue(t *testing.T) {
	layers := []Layer{
		{Source: "全局", Settings: model.Settings{MultiMonitor: bp(true), Clipboard: clip(model.ClipboardBoth)}},
		{Source: "本连接", Settings: model.Settings{MultiMonitor: bp(false), AutoEnglishIME: bp(false)}},
	}
	eff, prov := Resolve(layers)
	if eff.MultiMonitor {
		t.Fatal("explicit false must override inherited true")
	}
	if eff.AutoEnglishIME {
		t.Fatal("explicit false must disable the default on auto English IME")
	}
	if prov[FieldAutoEnglishIME] != "本连接" {
		t.Fatalf("auto English IME provenance = %q", prov[FieldAutoEnglishIME])
	}
	if prov[FieldMultiMonitor] != "本连接" {
		t.Fatalf("provenance = %q", prov[FieldMultiMonitor])
	}
	if eff.Clipboard != model.ClipboardBoth {
		t.Fatalf("clipboard = %q", eff.Clipboard)
	}
}

func TestResolveProxyNoneBreaksInheritance(t *testing.T) {
	layers := []Layer{
		{Source: "全局", Settings: model.Settings{Proxy: &model.ProxyRef{Mode: model.ProxyUse, ID: "p1"}}},
		{Source: "本连接", Settings: model.Settings{Proxy: &model.ProxyRef{Mode: model.ProxyNone}}},
	}
	eff, prov := Resolve(layers)
	if eff.Proxy.Mode != model.ProxyNone {
		t.Fatalf("proxy mode = %q, want none", eff.Proxy.Mode)
	}
	if prov[FieldProxy] != "本连接" {
		t.Fatalf("provenance = %q", prov[FieldProxy])
	}
}

func TestResolveEnvMerges(t *testing.T) {
	layers := []Layer{
		{Source: "全局", Settings: model.Settings{Env: map[string]string{"A": "1", "B": "1"}}},
		{Source: "环境A", Settings: model.Settings{Env: map[string]string{"B": "2"}}},
	}
	eff, _ := Resolve(layers)
	if eff.Env["A"] != "1" || eff.Env["B"] != "2" {
		t.Fatalf("env = %v", eff.Env)
	}
}

func TestResolveExtraArgsDoNotLeakFromEmptyLeaf(t *testing.T) {
	layers := []Layer{
		{Source: "全局", Settings: model.Settings{ExtraArgs: []string{"/network:lan"}}},
		{Source: "本连接", Settings: model.Settings{}},
	}
	eff, prov := Resolve(layers)
	if len(eff.ExtraArgs) != 1 || eff.ExtraArgs[0] != "/network:lan" {
		t.Fatalf("extra args = %v", eff.ExtraArgs)
	}
	if prov[FieldExtraArgs] != "全局" {
		t.Fatalf("provenance = %q", prov[FieldExtraArgs])
	}
}

func TestResolveResolutionAndCertPolicy(t *testing.T) {
	layers := []Layer{
		{Source: "环境A", Settings: model.Settings{
			Resolution: &model.Resolution{Mode: model.ResolutionFullscreen},
			CertPolicy: cert(model.CertIgnore),
		}},
	}
	eff, _ := Resolve(layers)
	if eff.Resolution.Mode != model.ResolutionFullscreen {
		t.Fatalf("resolution = %+v", eff.Resolution)
	}
	if eff.CertPolicy != model.CertIgnore {
		t.Fatalf("cert policy = %q", eff.CertPolicy)
	}
}

func TestResolveSmartSizing(t *testing.T) {
	layers := []Layer{
		{Source: "全局", Settings: model.Settings{SmartSizing: bp(true)}},
		{Source: "环境A", Settings: model.Settings{}},
	}
	eff, prov := Resolve(layers)
	if !eff.SmartSizing {
		t.Fatal("smart sizing should be inherited from the global layer")
	}
	if prov[FieldSmartSizing] != "全局" {
		t.Fatalf("provenance = %q", prov[FieldSmartSizing])
	}

	layers = append(layers, Layer{Source: "本连接", Settings: model.Settings{SmartSizing: bp(false)}})
	eff, prov = Resolve(layers)
	if eff.SmartSizing {
		t.Fatal("explicit false must override inherited true")
	}
	if prov[FieldSmartSizing] != "本连接" {
		t.Fatalf("provenance = %q", prov[FieldSmartSizing])
	}
}

func TestValidate(t *testing.T) {
	eff, _ := Resolve(nil)
	if err := Validate(eff, "host"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := Validate(eff, ""); err == nil {
		t.Fatal("empty host should fail")
	}
	bad := eff
	bad.Port = 70000
	if err := Validate(bad, "host"); err == nil {
		t.Fatal("bad port should fail")
	}
	badProxy := eff
	badProxy.Proxy = model.ProxyRef{Mode: model.ProxyUse}
	if err := Validate(badProxy, "host"); err == nil {
		t.Fatal("proxy with empty id should fail")
	}
}

func TestResolveNilSlicesNotShared(t *testing.T) {
	src := []model.DriveMap{{Name: "share", Path: "/tmp"}}
	layers := []Layer{{Source: "全局", Settings: model.Settings{Drives: &src}}}
	eff, _ := Resolve(layers)
	eff.Drives[0].Name = "changed"
	if src[0].Name != "share" {
		t.Fatal("resolved drives must not alias the source slice")
	}
}
