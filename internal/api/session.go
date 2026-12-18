package api

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/wjhdec/freerdp-cli/internal/config"
	"github.com/wjhdec/freerdp-cli/internal/model"
	"github.com/wjhdec/freerdp-cli/internal/proxy"
	"github.com/wjhdec/freerdp-cli/internal/rdp"
	"github.com/wjhdec/freerdp-cli/internal/secret"
	"github.com/wjhdec/freerdp-cli/internal/store"
)

// Connect resolves the connection, builds the client command line and starts
// the RDP client process.
func (s *Service) Connect(req ConnectRequest) (ConnectResult, error) {
	conn, err := s.store.Connection(req.ConnectionID)
	if err != nil {
		return ConnectResult{}, err
	}
	view, err := s.resolveView(conn)
	if err != nil {
		return ConnectResult{}, err
	}
	eff := view.Effective
	if err := config.Validate(eff, conn.Host); err != nil {
		return ConnectResult{}, err
	}

	info, err := s.clientInfo(false)
	if err != nil {
		return ConnectResult{}, fmt.Errorf("未找到可用的 RDP 客户端: %w", err)
	}
	caps := capabilitiesFor(info)

	var warnings []string
	ref := connPasswordRef(conn, eff)
	password := req.Password
	if password == "" && ref != "" {
		if stored, err := s.secrets.Get(ref); err == nil {
			password = stored
		} else if errors.Is(err, secret.ErrLocked) || errors.Is(err, secret.ErrNoMasterPassword) {
			warnings = append(warnings, "密码库未解锁，已跳过已保存的密码")
		}
	}
	if password == "" {
		warnings = append(warnings, "未提供密码，客户端可能会提示输入")
	}
	if req.Remember && req.Password != "" && ref != "" {
		if err := s.secrets.Set(ref, req.Password); err != nil {
			warnings = append(warnings, "密码未保存: "+err.Error())
		}
	}

	var proxyDef *model.Proxy
	proxyPassword := ""
	if eff.Proxy.Mode == model.ProxyUse {
		p, err := s.store.Proxy(eff.Proxy.ID)
		if err != nil {
			return ConnectResult{}, fmt.Errorf("代理不存在: %w", err)
		}
		proxyDef = &p
		proxyPassword, _ = s.secrets.Get(p.PasswordRef)
	}

	spec := rdp.Spec{
		ConnectionID:  conn.ID,
		Host:          conn.Host,
		Effective:     eff,
		Proxy:         proxyDef,
		ProxyPassword: proxyPassword,
		Password:      password,
		Caps:          caps,
	}

	var forwarder *proxy.Forwarder
	if proxyDef != nil && !caps.SupportsProxy {
		fw, err := proxy.StartForwarder(*proxyDef, proxyPassword, conn.Host, eff.Port)
		if err != nil {
			return ConnectResult{}, err
		}
		forwarder = fw
		host, portStr, err := net.SplitHostPort(fw.Addr())
		if err != nil {
			_ = fw.Close()
			return ConnectResult{}, err
		}
		localPort, _ := strconv.Atoi(portStr)
		spec.Host = host
		spec.Proxy = nil
		spec.Effective.Proxy = model.ProxyRef{Mode: model.ProxyNone}
		spec.Effective.Port = localPort
		if caps.SupportsServerName {
			spec.Effective.ExtraArgs = append(spec.Effective.ExtraArgs, "/server-name:"+conn.Host)
		}
		warnings = append(warnings, "已通过本地转发使用代理（客户端不支持原生代理）")
	}

	args, err := rdp.BuildArgs(spec)
	if err != nil {
		if forwarder != nil {
			_ = forwarder.Close()
		}
		return ConnectResult{}, err
	}

	sessionID := newID("ses")
	if w := s.holdEnglishIME(sessionID, eff.AutoEnglishIME); w != "" {
		warnings = append(warnings, w)
	}

	sess, err := s.launcher.Start(rdp.LaunchRequest{
		SessionID:      sessionID,
		ConnectionID:   conn.ID,
		ConnectionName: conn.Name,
		Caps:           caps,
		Args:           args,
		Env:            eff.Env,
		Password:       password,
		ProxyPassword:  proxyPassword,
	})
	if err != nil {
		s.releaseEnglishIME(sessionID)
		if forwarder != nil {
			_ = forwarder.Close()
		}
		return ConnectResult{}, err
	}
	if forwarder != nil {
		s.mu.Lock()
		s.forwards[sessionID] = forwarder
		s.mu.Unlock()
	}

	s.log.Info("session started", "session", sessionID, "connection", conn.ID, "client", caps.Path)
	return ConnectResult{
		Session: sess,
		Args:    rdp.RedactArgs(args),
		Warning: strings.Join(warnings, "；"),
	}, nil
}

// Disconnect stops a running session.
func (s *Service) Disconnect(sessionID string) error {
	return s.launcher.Stop(sessionID)
}

// Sessions returns the recent session history.
func (s *Service) Sessions() ([]model.Session, error) {
	return s.store.Sessions(100)
}

// RunningSessions returns the currently running client processes.
func (s *Service) RunningSessions() []model.Session {
	return s.launcher.Running()
}

// ClearFinishedSessions removes the history of sessions that ended, keeping
// the running ones. It returns how many entries it removed.
func (s *Service) ClearFinishedSessions() (int64, error) {
	return s.store.DeleteFinishedSessions()
}

// SessionLog returns what the client wrote to stdout and stderr: the live
// buffer of a running session, or the saved log of a finished one. It returns
// an empty string when the session wrote nothing or its log was cleaned up.
func (s *Service) SessionLog(sessionID string) (string, error) {
	if out, ok := s.launcher.Output(sessionID); ok {
		return out, nil
	}
	out, err := s.store.SessionLog(sessionID)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	}
	return out, err
}
