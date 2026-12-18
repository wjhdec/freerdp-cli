package rdp

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/wjhdec/freerdp-cli/internal/config"
	"github.com/wjhdec/freerdp-cli/internal/model"
)

// Spec is everything needed to build a client command line.
type Spec struct {
	ConnectionID  string
	Host          string
	Effective     config.Effective
	Proxy         *model.Proxy
	ProxyPassword string
	Password      string
	Caps          Capabilities
}

// BuildArgs renders the FreeRDP (or mstsc) argument list.
//
// The returned slice may contain the password in /p: form. Callers must use
// stdin or a 0600 file to deliver it when the client supports it; the launcher
// does this automatically.
func BuildArgs(s Spec) ([]string, error) {
	if err := config.Validate(s.Effective, s.Host); err != nil {
		return nil, err
	}
	if s.Caps.Kind == "mstsc" {
		return buildMstscArgs(s)
	}
	return buildFreeRDPArgs(s)
}

func buildFreeRDPArgs(s Spec) ([]string, error) {
	eff := s.Effective
	var args []string

	host := s.Host
	if eff.Port > 0 && eff.Port != 3389 {
		host = netJoin(host, eff.Port)
	}
	args = append(args, "/v:"+host)

	if eff.Username != "" {
		args = append(args, "/u:"+eff.Username)
	}
	if eff.Domain != "" {
		args = append(args, "/d:"+eff.Domain)
	}
	if s.Password != "" {
		args = append(args, "/p:"+s.Password)
	}

	switch eff.Resolution.Mode {
	case model.ResolutionFullscreen:
		args = append(args, "/f")
	case model.ResolutionPercent:
		p := eff.Resolution.Percent
		if p <= 0 {
			p = 100
		}
		args = append(args, fmt.Sprintf("/size:%d%%w", p))
	case model.ResolutionDynamic:
		w, h := eff.Resolution.Width, eff.Resolution.Height
		if w <= 0 {
			w = 1280
		}
		if h <= 0 {
			h = 800
		}
		args = append(args, fmt.Sprintf("/size:%dx%d", w, h))
	default:
		args = append(args, fmt.Sprintf("/size:%dx%d", eff.Resolution.Width, eff.Resolution.Height))
	}

	// Smart sizing and dynamic resolution both make the window resizable, but
	// they achieve it differently: smart sizing scales the fixed session
	// locally, while dynamic resolution asks the server for a new size.
	// Emitting both would make the two redraw strategies fight, so local
	// scaling wins for windowed sessions when it is enabled. Dynamic mode and
	// fullscreen keep their own behaviour: their size follows the window or
	// the display instead of being scaled.
	if eff.SmartSizing && (eff.Resolution.Mode == model.ResolutionFixed || eff.Resolution.Mode == model.ResolutionPercent) {
		args = append(args, "+smart-sizing")
	} else if eff.DynamicResize || eff.Resolution.Mode == model.ResolutionDynamic {
		args = append(args, "+dynamic-resolution")
	}
	if eff.MultiMonitor {
		args = append(args, "/multimon:on")
	}
	if eff.ColorDepth > 0 {
		args = append(args, "/bpp:"+strconv.Itoa(eff.ColorDepth))
	}

	// FreeRDP keeps text and file clipboard directions in two independent
	// masks; direction-to alone leaves files bidirectional. Set both so a
	// one-way mode really is one-way.
	switch eff.Clipboard {
	case model.ClipboardOff:
		args = append(args, "-clipboard")
	case model.ClipboardToRemote:
		args = append(args, "+clipboard", "/clipboard:direction-to:remote,files-to:remote")
	case model.ClipboardFromRemote:
		args = append(args, "+clipboard", "/clipboard:direction-to:local,files-to:local")
	default:
		args = append(args, "+clipboard")
	}

	for _, d := range eff.Drives {
		if d.Name == "" || d.Path == "" {
			continue
		}
		args = append(args, "/drive:"+d.Name+","+d.Path)
	}

	if eff.Audio == model.AudioOff {
		args = append(args, "-sound")
	} else {
		args = append(args, "/sound")
	}

	if eff.Security != model.SecurityAuto {
		args = append(args, "/sec:"+string(eff.Security))
	}
	if eff.CertPolicy != "" {
		args = append(args, "/cert:"+string(eff.CertPolicy))
	}
	if eff.TimeoutMS > 0 {
		args = append(args, "/timeout:"+strconv.Itoa(eff.TimeoutMS))
	}
	if eff.AutoReconnect {
		args = append(args, "+auto-reconnect")
	}
	if eff.NetworkType != "" {
		args = append(args, "/network:"+eff.NetworkType)
	}
	if eff.AdminSession {
		args = append(args, "/admin")
	}
	if g := eff.Gateway; g != nil && g.Host != "" {
		gw := "/gateway:g:" + g.Host
		if g.Port > 0 {
			gw += ":" + strconv.Itoa(g.Port)
		}
		if g.Username != "" {
			gw += ",u:" + g.Username
		}
		if g.Domain != "" {
			gw += ",d:" + g.Domain
		}
		args = append(args, gw)
	}

	if s.Proxy != nil {
		if !s.Caps.SupportsProxy {
			return nil, fmt.Errorf("当前客户端 %s 不支持代理", s.Caps.Path)
		}
		args = append(args, "/proxy:"+s.Proxy.URL(s.ProxyPassword))
	}

	args = append(args,
		"/t:rdp-cli:"+sanitizeTitle(s.ConnectionID),
		"/wm-class:rdp-cli",
		"/log-level:INFO",
	)
	args = append(args, eff.ExtraArgs...)

	return args, validateArgs(args)
}

func buildMstscArgs(s Spec) ([]string, error) {
	eff := s.Effective
	host := netJoin(s.Host, eff.Port)
	args := []string{"/v:" + host}
	if eff.Resolution.Mode == model.ResolutionFullscreen {
		args = append(args, "/f")
	} else if eff.Resolution.Mode == model.ResolutionFixed && eff.Resolution.Width > 0 {
		args = append(args, "/w:"+strconv.Itoa(eff.Resolution.Width), "/h:"+strconv.Itoa(eff.Resolution.Height))
	}
	if eff.AdminSession {
		args = append(args, "/admin")
	}
	args = append(args, eff.ExtraArgs...)
	return args, validateArgs(args)
}

func netJoin(host string, port int) string {
	if port <= 0 || port == 3389 {
		return host
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		return "[" + host + "]:" + strconv.Itoa(port)
	}
	return host + ":" + strconv.Itoa(port)
}

func sanitizeTitle(v string) string {
	v = strings.ReplaceAll(v, "\n", "")
	v = strings.ReplaceAll(v, "\r", "")
	if v == "" {
		return "session"
	}
	return v
}

// validateArgs rejects values that would break /args-from:stdin (one argument
// per line) or inject additional options.
func validateArgs(args []string) error {
	for _, a := range args {
		if strings.ContainsAny(a, "\r\n") {
			return fmt.Errorf("参数包含换行符，已拒绝: %q", a)
		}
	}
	return nil
}

// RedactArgs replaces passwords in an argument list so it can be logged or
// shown in the UI.
func RedactArgs(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		switch {
		case strings.HasPrefix(a, "/p:"):
			out[i] = "/p:***"
		case strings.HasPrefix(a, "/proxy:"):
			out[i] = redactProxy(a)
		default:
			out[i] = a
		}
	}
	return out
}

var (
	passwordArg = regexp.MustCompile(`/p:\S+`)
	proxyArg    = regexp.MustCompile(`/proxy:\S+`)
)

// RedactText removes passwords from text a client printed, in case it echoed
// its arguments. The exact password is replaced by the caller as well.
func RedactText(s string) string {
	s = passwordArg.ReplaceAllString(s, "/p:***")
	return proxyArg.ReplaceAllStringFunc(s, redactProxy)
}

func redactProxy(a string) string {
	// /proxy:socks5://user:pass@host:port
	idx := strings.LastIndex(a, "@")
	if idx < 0 {
		return a
	}
	scheme := strings.Index(a, "://")
	if scheme < 0 || scheme+3 > idx {
		return a
	}
	creds := a[scheme+3 : idx]
	user := creds
	if c := strings.Index(creds, ":"); c >= 0 {
		user = creds[:c]
	}
	return a[:scheme+3] + user + ":***" + a[idx:]
}

// EnvList merges the inherited environment map into the parent process
// environment, returning KEY=VALUE entries.
func EnvList(base []string, extra map[string]string) []string {
	if len(extra) == 0 {
		return base
	}
	out := make([]string, 0, len(base)+len(extra))
	for _, kv := range base {
		key := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			key = kv[:i]
		}
		if _, overridden := extra[key]; overridden {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}
