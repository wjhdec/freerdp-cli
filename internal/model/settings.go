// Package model contains the domain types shared by the store, the
// configuration resolver, the RDP launcher and the mygo service.
//
// The central idea is that every layer (workspace, group, connection) stores
// only *explicit overrides*. A nil pointer means "inherit from the parent
// layer". Boolean settings therefore use *bool: a nil means "not set" while a
// pointer to false means "explicitly disabled".
package model

// ResolutionMode describes how the remote desktop size is chosen.
type ResolutionMode string

const (
	ResolutionFixed      ResolutionMode = "fixed"
	ResolutionPercent    ResolutionMode = "percent"
	ResolutionFullscreen ResolutionMode = "fullscreen"
	ResolutionDynamic    ResolutionMode = "dynamic"
)

// Resolution holds display sizing options.
type Resolution struct {
	Mode    ResolutionMode `json:"mode"`
	Width   int            `json:"width,omitempty"`
	Height  int            `json:"height,omitempty"`
	Percent int            `json:"percent,omitempty"`
}

// DriveMap redirects a local directory into the session.
type DriveMap struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// Gateway holds RD Gateway settings.
type Gateway struct {
	Host        string `json:"host"`
	Port        int    `json:"port,omitempty"`
	Username    string `json:"username,omitempty"`
	Domain      string `json:"domain,omitempty"`
	PasswordRef string `json:"passwordRef,omitempty"`
}

// SecurityMode maps to FreeRDP's /sec option.
type SecurityMode string

const (
	SecurityAuto SecurityMode = "auto"
	SecurityNLA  SecurityMode = "nla"
	SecurityTLS  SecurityMode = "tls"
	SecurityRDP  SecurityMode = "rdp"
	SecurityExt  SecurityMode = "ext"
)

// CertPolicy maps to FreeRDP's /cert option.
type CertPolicy string

const (
	CertTOFU   CertPolicy = "tofu"
	CertIgnore CertPolicy = "ignore"
	CertDeny   CertPolicy = "deny"
)

// ClipboardMode controls clipboard redirection.
type ClipboardMode string

const (
	ClipboardOff        ClipboardMode = "off"
	ClipboardBoth       ClipboardMode = "both"
	ClipboardToRemote   ClipboardMode = "to-remote"
	ClipboardFromRemote ClipboardMode = "from-remote"
)

// AudioMode controls audio redirection.
type AudioMode string

const (
	AudioOff   AudioMode = "off"
	AudioLocal AudioMode = "local"
)

// ProxyMode distinguishes "inherit", "explicitly no proxy" and "use proxy X".
type ProxyMode string

const (
	ProxyInherit ProxyMode = "inherit"
	ProxyNone    ProxyMode = "none"
	ProxyUse     ProxyMode = "id"
)

// ProxyRef references a proxy definition by ID, or explicitly disables the
// proxy for a connection.
type ProxyRef struct {
	Mode ProxyMode `json:"mode"`
	ID   string    `json:"id,omitempty"`
}

// Settings is one layer of configuration. Only non-nil fields override the
// parent layer.
type Settings struct {
	Proxy         *ProxyRef      `json:"proxy,omitempty"`
	Domain        *string        `json:"domain,omitempty"`
	Username      *string        `json:"username,omitempty"`
	PasswordRef   *string        `json:"passwordRef,omitempty"`
	Port          *int           `json:"port,omitempty"`
	Resolution    *Resolution    `json:"resolution,omitempty"`
	SmartSizing   *bool          `json:"smartSizing,omitempty"`
	DynamicResize *bool          `json:"dynamicResize,omitempty"`
	MultiMonitor  *bool          `json:"multiMonitor,omitempty"`
	Clipboard     *ClipboardMode `json:"clipboard,omitempty"`
	Drives        *[]DriveMap    `json:"drives,omitempty"`
	Audio         *AudioMode     `json:"audio,omitempty"`
	ColorDepth    *int           `json:"colorDepth,omitempty"`
	Security      *SecurityMode  `json:"security,omitempty"`
	CertPolicy    *CertPolicy    `json:"certPolicy,omitempty"`
	Gateway       *Gateway       `json:"gateway,omitempty"`
	TimeoutMS     *int           `json:"timeoutMs,omitempty"`
	AutoReconnect *bool          `json:"autoReconnect,omitempty"`
	// AutoEnglishIME keeps the local input method in English while a session
	// runs. The FreeRDP SDL client does not sync IME state, so a local CJK IME
	// would otherwise swallow the keys it needs to forward.
	AutoEnglishIME *bool             `json:"autoEnglishIME,omitempty"`
	NetworkType    *string           `json:"networkType,omitempty"`
	AdminSession   *bool             `json:"adminSession,omitempty"`
	ExtraArgs      []string          `json:"extraArgs,omitempty"`
	Env            map[string]string `json:"env,omitempty"`
}

// Proxy is a stored proxy definition.
type Proxy struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"` // "socks5" or "http"
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username,omitempty"`
	PasswordRef string `json:"passwordRef,omitempty"`
}

// URL renders the proxy as a FreeRDP compatible /proxy value.
func (p Proxy) URL(password string) string {
	scheme := p.Type
	if scheme == "" {
		scheme = "socks5"
	}
	auth := ""
	if p.Username != "" {
		auth = p.Username
		if password != "" {
			auth += ":" + password
		}
		auth += "@"
	}
	return scheme + "://" + auth + p.Host + ":" + itoa(p.Port)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	neg := v < 0
	if neg {
		v = -v
	}
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
