// Package config implements layered configuration inheritance.
//
// Layers are ordered from the most general to the most specific:
//
//	workspace defaults -> root group -> ... -> leaf group -> connection
//
// For every field the most specific non-nil value wins. The returned
// Provenance map records which layer supplied each value so the UI can show
// "inherited from <name>" badges.
package config

import (
	"fmt"

	"github.com/wjhdec/freerdp-cli/internal/model"
)

// Layer is one level of configuration with a human readable source name.
type Layer struct {
	Source   string
	Settings model.Settings
}

// Effective is the fully resolved configuration: every field has a concrete
// value and no nil pointers remain.
type Effective struct {
	Proxy          model.ProxyRef      `json:"proxy"`
	Domain         string              `json:"domain"`
	Username       string              `json:"username"`
	PasswordRef    string              `json:"passwordRef"`
	Port           int                 `json:"port"`
	Resolution     model.Resolution    `json:"resolution"`
	SmartSizing    bool                `json:"smartSizing"`
	DynamicResize  bool                `json:"dynamicResize"`
	MultiMonitor   bool                `json:"multiMonitor"`
	Clipboard      model.ClipboardMode `json:"clipboard"`
	Drives         []model.DriveMap    `json:"drives"`
	Audio          model.AudioMode     `json:"audio"`
	ColorDepth     int                 `json:"colorDepth"`
	Security       model.SecurityMode  `json:"security"`
	CertPolicy     model.CertPolicy    `json:"certPolicy"`
	Gateway        *model.Gateway      `json:"gateway,omitempty"`
	TimeoutMS      int                 `json:"timeoutMs"`
	AutoReconnect  bool                `json:"autoReconnect"`
	AutoEnglishIME bool                `json:"autoEnglishIME"`
	NetworkType    string              `json:"networkType"`
	AdminSession   bool                `json:"adminSession"`
	ExtraArgs      []string            `json:"extraArgs"`
	Env            map[string]string   `json:"env"`
}

// Provenance maps a field name to the layer that supplied its value.
type Provenance map[string]string

// Field names used as Provenance keys. They match the JSON field names used by
// the UI.
const (
	FieldProxy          = "proxy"
	FieldDomain         = "domain"
	FieldUsername       = "username"
	FieldPasswordRef    = "passwordRef"
	FieldPort           = "port"
	FieldResolution     = "resolution"
	FieldSmartSizing    = "smartSizing"
	FieldDynamicResize  = "dynamicResize"
	FieldMultiMonitor   = "multiMonitor"
	FieldClipboard      = "clipboard"
	FieldDrives         = "drives"
	FieldAudio          = "audio"
	FieldColorDepth     = "colorDepth"
	FieldSecurity       = "security"
	FieldCertPolicy     = "certPolicy"
	FieldGateway        = "gateway"
	FieldTimeoutMS      = "timeoutMs"
	FieldAutoReconnect  = "autoReconnect"
	FieldAutoEnglishIME = "autoEnglishIME"
	FieldNetworkType    = "networkType"
	FieldAdminSession   = "adminSession"
	FieldExtraArgs      = "extraArgs"
	FieldEnv            = "env"
)

// Defaults returns the built-in fallbacks used when no layer sets a field.
func Defaults() Effective {
	return Effective{
		Proxy:         model.ProxyRef{Mode: model.ProxyInherit},
		Port:          3389,
		Resolution:    model.Resolution{Mode: model.ResolutionFixed, Width: 1280, Height: 800},
		Clipboard:     model.ClipboardBoth,
		Audio:         model.AudioLocal,
		ColorDepth:    32,
		Security:      model.SecurityAuto,
		CertPolicy:    model.CertTOFU,
		TimeoutMS:     15000,
		AutoReconnect: true,
		// The SDL client loses keys to a local CJK IME, so English is the only
		// layout that lets the remote side handle input method switching.
		AutoEnglishIME: true,
		NetworkType:    "auto",
		Env:            map[string]string{},
	}
}

// Resolve walks the layers from most specific to most general and returns the
// effective configuration plus provenance information.
func Resolve(layers []Layer) (Effective, Provenance) {
	eff := Defaults()
	prov := Provenance{}

	// Env is the only field that is merged instead of replaced: parent values
	// are inherited and a child may override individual keys.
	for _, l := range layers {
		for k, v := range l.Settings.Env {
			eff.Env[k] = v
		}
	}

	pickString(layers, &eff.Domain, prov, FieldDomain, func(s model.Settings) *string { return s.Domain })
	pickString(layers, &eff.Username, prov, FieldUsername, func(s model.Settings) *string { return s.Username })
	pickString(layers, &eff.PasswordRef, prov, FieldPasswordRef, func(s model.Settings) *string { return s.PasswordRef })
	pickInt(layers, &eff.Port, prov, FieldPort, func(s model.Settings) *int { return s.Port })
	pickValue(layers, &eff.Resolution, prov, FieldResolution, func(s model.Settings) *model.Resolution { return s.Resolution })
	pickBool(layers, &eff.SmartSizing, prov, FieldSmartSizing, func(s model.Settings) *bool { return s.SmartSizing })
	pickBool(layers, &eff.DynamicResize, prov, FieldDynamicResize, func(s model.Settings) *bool { return s.DynamicResize })
	pickBool(layers, &eff.MultiMonitor, prov, FieldMultiMonitor, func(s model.Settings) *bool { return s.MultiMonitor })
	pickValue(layers, &eff.Clipboard, prov, FieldClipboard, func(s model.Settings) *model.ClipboardMode { return s.Clipboard })
	pickValue(layers, &eff.Audio, prov, FieldAudio, func(s model.Settings) *model.AudioMode { return s.Audio })
	pickInt(layers, &eff.ColorDepth, prov, FieldColorDepth, func(s model.Settings) *int { return s.ColorDepth })
	pickValue(layers, &eff.Security, prov, FieldSecurity, func(s model.Settings) *model.SecurityMode { return s.Security })
	pickValue(layers, &eff.CertPolicy, prov, FieldCertPolicy, func(s model.Settings) *model.CertPolicy { return s.CertPolicy })
	if v, src, ok := pick(layers, func(s model.Settings) *model.Gateway { return s.Gateway }); ok {
		eff.Gateway = v
		prov[FieldGateway] = src
	}
	pickInt(layers, &eff.TimeoutMS, prov, FieldTimeoutMS, func(s model.Settings) *int { return s.TimeoutMS })
	pickBool(layers, &eff.AutoReconnect, prov, FieldAutoReconnect, func(s model.Settings) *bool { return s.AutoReconnect })
	pickBool(layers, &eff.AutoEnglishIME, prov, FieldAutoEnglishIME, func(s model.Settings) *bool { return s.AutoEnglishIME })
	pickString(layers, &eff.NetworkType, prov, FieldNetworkType, func(s model.Settings) *string { return s.NetworkType })
	pickBool(layers, &eff.AdminSession, prov, FieldAdminSession, func(s model.Settings) *bool { return s.AdminSession })
	pickValue(layers, &eff.Proxy, prov, FieldProxy, func(s model.Settings) *model.ProxyRef { return s.Proxy })

	if v, src, ok := pick(layers, func(s model.Settings) *[]model.DriveMap { return s.Drives }); ok {
		eff.Drives = append([]model.DriveMap(nil), (*v)...)
		prov[FieldDrives] = src
	}
	if v, src, ok := pick(layers, func(s model.Settings) *[]string { return ptrSlice(s.ExtraArgs) }); ok {
		eff.ExtraArgs = append([]string(nil), (*v)...)
		prov[FieldExtraArgs] = src
	}
	if len(eff.Env) == 0 {
		eff.Env = map[string]string{}
	}

	return eff, prov
}

// ptrSlice returns nil for an empty slice so that "no extra args" does not
// shadow an inherited value.
func ptrSlice(v []string) *[]string {
	if len(v) == 0 {
		return nil
	}
	return &v
}

func pick[T any](layers []Layer, get func(model.Settings) *T) (*T, string, bool) {
	for i := len(layers) - 1; i >= 0; i-- {
		if v := get(layers[i].Settings); v != nil {
			return v, layers[i].Source, true
		}
	}
	return nil, "", false
}

func pickString(layers []Layer, dst *string, prov Provenance, field string, get func(model.Settings) *string) {
	if v, src, ok := pick(layers, get); ok {
		*dst = *v
		prov[field] = src
	}
}

func pickInt(layers []Layer, dst *int, prov Provenance, field string, get func(model.Settings) *int) {
	if v, src, ok := pick(layers, get); ok {
		*dst = *v
		prov[field] = src
	}
}

func pickBool(layers []Layer, dst *bool, prov Provenance, field string, get func(model.Settings) *bool) {
	if v, src, ok := pick(layers, get); ok {
		*dst = *v
		prov[field] = src
	}
}

func pickValue[T any](layers []Layer, dst *T, prov Provenance, field string, get func(model.Settings) *T) {
	if v, src, ok := pick(layers, get); ok {
		*dst = *v
		prov[field] = src
	}
}

// Validate performs a light consistency check on a fully resolved config.
func Validate(eff Effective, host string) error {
	if host == "" {
		return fmt.Errorf("主机地址不能为空")
	}
	if eff.Port < 1 || eff.Port > 65535 {
		return fmt.Errorf("端口 %d 超出范围 (1-65535)", eff.Port)
	}
	if eff.Resolution.Mode == model.ResolutionFixed {
		if eff.Resolution.Width < 200 || eff.Resolution.Height < 200 {
			return fmt.Errorf("分辨率 %dx%d 过小", eff.Resolution.Width, eff.Resolution.Height)
		}
	}
	if eff.Proxy.Mode == model.ProxyUse && eff.Proxy.ID == "" {
		return fmt.Errorf("代理引用为空")
	}
	return nil
}
