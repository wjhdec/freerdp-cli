package api

import (
	"context"
	"fmt"
	"time"

	"github.com/wjhdec/freerdp-cli/internal/config"
	"github.com/wjhdec/freerdp-cli/internal/model"
	"github.com/wjhdec/freerdp-cli/internal/rdp"
)

// EffectiveFor resolves the configuration of a stored connection.
func (s *Service) EffectiveFor(connectionID string) (EffectiveView, error) {
	conn, err := s.store.Connection(connectionID)
	if err != nil {
		return EffectiveView{}, err
	}
	return s.resolveView(conn)
}

// ResolveDraft resolves an unsaved connection so the editor can preview
// inherited values.
func (s *Service) ResolveDraft(conn model.Connection) (EffectiveView, error) {
	return s.resolveView(conn)
}

func (s *Service) resolveView(conn model.Connection) (EffectiveView, error) {
	layers, err := s.buildLayers(conn)
	if err != nil {
		return EffectiveView{}, err
	}
	eff, prov := config.Resolve(layers)

	view := EffectiveView{
		ConnectionID: conn.ID,
		Effective:    eff,
		Provenance:   prov,
	}

	if err := config.Validate(eff, conn.Host); err != nil {
		view.Warnings = append(view.Warnings, err.Error())
	}

	if eff.Proxy.Mode == model.ProxyUse {
		p, err := s.store.Proxy(eff.Proxy.ID)
		if err != nil {
			view.Warnings = append(view.Warnings, "引用的代理已不存在")
		} else {
			view.Proxy = &p
		}
	}

	if ref := connPasswordRef(conn, eff); ref != "" {
		view.HasPassword = s.secrets.Has(ref)
	}

	client, clientErr := s.clientInfo(false)
	if clientErr != nil {
		view.Warnings = append(view.Warnings, "未找到可用的 RDP 客户端: "+clientErr.Error())
		return view, nil
	}
	if view.Proxy != nil && !client.SupportsProxy {
		view.Warnings = append(view.Warnings, "当前客户端不支持代理，将使用本地转发兜底")
	}
	if view.Proxy != nil && eff.Proxy.Mode == model.ProxyUse && client.Kind == "mstsc" {
		view.Warnings = append(view.Warnings, "mstsc 不支持代理，请安装 FreeRDP")
	}

	args, err := rdp.BuildArgs(rdp.Spec{
		ConnectionID: conn.ID,
		Host:         conn.Host,
		Effective:    eff,
		Proxy:        view.Proxy,
		Caps:         capabilitiesFor(client),
	})
	if err != nil {
		view.Warnings = append(view.Warnings, err.Error())
		return view, nil
	}
	view.Args = rdp.RedactArgs(args)
	return view, nil
}

// buildLayers returns workspace -> root group -> ... -> leaf group -> connection.
func (s *Service) buildLayers(conn model.Connection) ([]config.Layer, error) {
	ws, err := s.store.Workspace()
	if err != nil {
		return nil, err
	}
	groups, err := s.store.Groups()
	if err != nil {
		return nil, err
	}

	layers := []config.Layer{{Source: "全局默认", Settings: ws.Settings}}

	byID := make(map[string]model.Group, len(groups))
	for _, g := range groups {
		byID[g.ID] = g
	}

	var chain []model.Group
	seen := map[string]bool{}
	cur := conn.GroupID
	for cur != "" {
		if seen[cur] {
			return nil, fmt.Errorf("分组结构存在循环引用")
		}
		seen[cur] = true
		g, ok := byID[cur]
		if !ok {
			break
		}
		chain = append(chain, g)
		cur = g.ParentID
	}
	for i := len(chain) - 1; i >= 0; i-- {
		layers = append(layers, config.Layer{Source: chain[i].Name, Settings: chain[i].Settings})
	}

	// The connection's own port field is the most specific value: treat it as
	// an implicit override so it wins over group/global defaults.
	connSettings := conn.Settings
	if conn.Port > 0 && connSettings.Port == nil {
		p := conn.Port
		connSettings.Port = &p
	}
	layers = append(layers, config.Layer{Source: "本连接", Settings: connSettings})
	return layers, nil
}

// connPasswordRef returns the secret reference for a connection.
func connPasswordRef(conn model.Connection, eff config.Effective) string {
	if eff.PasswordRef != "" {
		return eff.PasswordRef
	}
	if conn.ID == "" {
		return ""
	}
	return connSecretRef(conn.ID)
}

// capabilitiesFor converts the DTO back into the internal capability type.
func capabilitiesFor(info model.ClientInfo) rdp.Capabilities {
	major := 0
	switch info.Kind {
	case "mstsc":
		major = 0
	default:
		if info.Version != "" {
			major = parseMajorVersion(info.Version)
		}
	}
	return rdp.Capabilities{
		Path:               info.Path,
		Kind:               info.Kind,
		Version:            info.Version,
		Major:              major,
		SupportsProxy:      info.SupportsProxy,
		SupportsStdinArgs:  info.SupportsStdinArg,
		SupportsArgsFile:   info.Kind == "freerdp",
		SupportsServerName: info.SupportsServerNm,
	}
}

func parseMajorVersion(v string) int {
	n := 0
	for _, r := range v {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func contextWithTimeout(d time.Duration) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	_ = cancel // the caller closes the connection; the timer is short lived
	return ctx
}
