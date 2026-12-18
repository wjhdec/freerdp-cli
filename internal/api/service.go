package api

import (
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/wjhdec/freerdp-cli/internal/model"
	"github.com/wjhdec/freerdp-cli/internal/platform"
	"github.com/wjhdec/freerdp-cli/internal/proxy"
	"github.com/wjhdec/freerdp-cli/internal/rdp"
	"github.com/wjhdec/freerdp-cli/internal/secret"
	"github.com/wjhdec/freerdp-cli/internal/store"
)

const (
	settingClientPath = "clientPath"
	settingTheme      = "theme"
	settingLanguage   = "language"
	settingFontFamily = "fontFamily"
	settingFontSize   = "fontSize"
	settingZoom       = "zoom"

	// Values outside these ranges are treated as unset. The settings form
	// offers a narrower range, but stored values may come from an edited DB.
	minFontSize = 8
	maxFontSize = 72
	minZoom     = 0.5
	maxZoom     = 2
)

// Service is the application logic used by the native window. It knows
// nothing about the UI toolkit; the desktop package observes it through
// Observe.
type Service struct {
	store   *store.Store
	secrets *secret.Manager
	paths   platform.Paths
	log     *slog.Logger
	closeDB func() error

	launcher *rdp.Launcher

	mu        sync.Mutex
	caps      *rdp.Capabilities
	forwards  map[string]*proxy.Forwarder
	onSession func(model.Session)
	onCatalog func(string)
	// startedAt separates sessions of this run from rows left active by an
	// earlier launch: only the launcher's own processes can be disconnected.
	startedAt int64

	imeMu       sync.Mutex
	imeRestore  func()
	imeSessions map[string]struct{}
}

// Deps are the collaborators required by the service.
type Deps struct {
	Store   *store.Store
	Secrets *secret.Manager
	Paths   platform.Paths
	Logger  *slog.Logger
	// Close releases the database when the service stops.
	Close func() error
}

// New builds the service.
func New(d Deps) *Service {
	s := &Service{
		store:     d.Store,
		secrets:   d.Secrets,
		paths:     d.Paths,
		log:       d.Logger,
		closeDB:   d.Close,
		forwards:  map[string]*proxy.Forwarder{},
		startedAt: time.Now().UnixMilli(),

		imeSessions: map[string]struct{}{},
	}
	s.launcher = rdp.NewLauncher(s.onSessionEvent)
	return s
}

// Observe registers the callbacks that report session changes and catalog
// mutations. They run on the goroutine that caused the change; the desktop
// package forwards them to the UI thread.
func Observe(s *Service, onSession func(model.Session), onCatalog func(string)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onSession = onSession
	s.onCatalog = onCatalog
	s.mu.Unlock()
}

// Start runs once the application is ready.
func Start(s *Service) {
	if s == nil || s.log == nil {
		return
	}
	s.log.Info("service started", "dataDir", s.paths.DataDir)
}

// Stop terminates the running sessions, the proxy forwarders and the
// database. It is called when the application is about to quit.
func Stop(s *Service) {
	if s == nil {
		return
	}
	s.mu.Lock()
	for _, f := range s.forwards {
		_ = f.Close()
	}
	s.forwards = map[string]*proxy.Forwarder{}
	s.mu.Unlock()
	if s.launcher != nil {
		s.launcher.StopAll()
	}
	s.releaseAllEnglishIME()
	if s.closeDB != nil {
		if err := s.closeDB(); err != nil && s.log != nil {
			s.log.Warn("关闭数据库失败", "err", err)
		}
	}
}

// --- bootstrap ---

// Bootstrap returns the full catalog for the initial render.
func (s *Service) Bootstrap() (Bootstrap, error) {
	ws, err := s.store.Workspace()
	if err != nil {
		return Bootstrap{}, err
	}
	groups, err := s.store.Groups()
	if err != nil {
		return Bootstrap{}, err
	}
	conns, err := s.store.Connections()
	if err != nil {
		return Bootstrap{}, err
	}
	proxies, err := s.store.Proxies()
	if err != nil {
		return Bootstrap{}, err
	}
	sessions, err := s.store.Sessions(50)
	if err != nil {
		return Bootstrap{}, err
	}
	if err := s.reconcileStaleSessions(sessions); err != nil {
		return Bootstrap{}, err
	}
	client, clientErr := s.clientInfo(false)
	app, err := s.appSettings()
	if err != nil {
		return Bootstrap{}, err
	}
	b := Bootstrap{
		Workspace:   ws,
		Groups:      groups,
		Connections: conns,
		Proxies:     proxies,
		Client:      client,
		Secret:      s.secrets.Status(),
		Sessions:    sessions,
		App:         app,
		Paths: PathsInfo{
			DataDir: s.paths.DataDir,
			DBPath:  s.paths.DBPath,
			LogDir:  s.paths.LogDir,
		},
	}
	if clientErr != nil {
		b.ClientError = clientErr.Error()
	}
	return b, nil
}

// reconcileStaleSessions finalises sessions that a previous run left active.
// The launcher only tracks processes started by this Service, so such a row
// has no process to disconnect and would otherwise stay "running" forever,
// unremovable by ClearFinishedSessions. Sessions started by this run are
// always in the launcher and are left alone.
func (s *Service) reconcileStaleSessions(sessions []model.Session) error {
	now := time.Now().UnixMilli()
	for i := range sessions {
		sess := &sessions[i]
		if !sess.State.Active() || sess.StartedAt >= s.startedAt {
			continue
		}
		sess.State = model.SessionFailed
		sess.EndedAt = now
		sess.Error = "应用重启，会话已中断"
		if err := s.store.FinishSession(sess.ID, sess.EndedAt, sess.ExitCode, sess.State, sess.Error); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) appSettings() (AppSettings, error) {
	out := AppSettings{Theme: "system", Language: "zh-CN"}
	if v, ok, err := s.store.GetAppSetting(settingClientPath); err != nil {
		return out, err
	} else if ok {
		out.ClientPath = v
	}
	if v, ok, err := s.store.GetAppSetting(settingTheme); err != nil {
		return out, err
	} else if ok {
		out.Theme = v
	}
	if v, ok, err := s.store.GetAppSetting(settingLanguage); err != nil {
		return out, err
	} else if ok {
		out.Language = v
	}
	if v, ok, err := s.store.GetAppSetting(settingFontFamily); err != nil {
		return out, err
	} else if ok {
		out.FontFamily = v
	}
	if v, ok, err := s.store.GetAppSetting(settingFontSize); err != nil {
		return out, err
	} else if ok {
		if size, err := strconv.ParseFloat(v, 32); err == nil && size >= minFontSize && size <= maxFontSize {
			out.FontSize = float32(size)
		}
	}
	if v, ok, err := s.store.GetAppSetting(settingZoom); err != nil {
		return out, err
	} else if ok {
		if z, err := strconv.ParseFloat(v, 32); err == nil && z >= minZoom && z <= maxZoom {
			out.Zoom = float32(z)
		}
	}
	return out, nil
}

// AppSettings returns the stored preferences.
func (s *Service) AppSettings() (AppSettings, error) { return s.appSettings() }

// SaveAppSettings persists the preferences.
func (s *Service) SaveAppSettings(in AppSettings) error {
	if err := s.store.SetAppSetting(settingClientPath, in.ClientPath); err != nil {
		return err
	}
	if err := s.store.SetAppSetting(settingTheme, in.Theme); err != nil {
		return err
	}
	if err := s.store.SetAppSetting(settingLanguage, in.Language); err != nil {
		return err
	}
	if err := s.store.SetAppSetting(settingFontFamily, in.FontFamily); err != nil {
		return err
	}
	size := in.FontSize
	if size != 0 && (size < minFontSize || size > maxFontSize) {
		size = 0
	}
	if err := s.store.SetAppSetting(settingFontSize, strconv.FormatFloat(float64(size), 'g', -1, 32)); err != nil {
		return err
	}
	zoom := in.Zoom
	if zoom != 0 && (zoom < minZoom || zoom > maxZoom) {
		zoom = 0
	}
	if err := s.store.SetAppSetting(settingZoom, strconv.FormatFloat(float64(zoom), 'g', -1, 32)); err != nil {
		return err
	}
	s.invalidateClient()
	return nil
}

// --- client detection ---

func (s *Service) invalidateClient() {
	s.mu.Lock()
	s.caps = nil
	s.mu.Unlock()
}

func (s *Service) clientInfo(refresh bool) (model.ClientInfo, error) {
	s.mu.Lock()
	if refresh {
		s.caps = nil
	}
	caps := s.caps
	configured := s.configuredClientPath()
	s.mu.Unlock()

	if caps == nil {
		detected, err := rdp.Detect(configured)
		if err != nil {
			return model.ClientInfo{Platform: platformName()}, err
		}
		s.mu.Lock()
		s.caps = &detected
		s.mu.Unlock()
		source := "detected"
		if configured != "" && detected.Path == configured {
			source = "configured"
		}
		return detected.Info(source), nil
	}
	source := "detected"
	if configured != "" && caps.Path == configured {
		source = "configured"
	}
	return caps.Info(source), nil
}

func (s *Service) configuredClientPath() string {
	v, _, err := s.store.GetAppSetting(settingClientPath)
	if err != nil {
		return ""
	}
	return v
}

// ClientInfo returns the detected RDP client, refreshing the cache when asked.
func (s *Service) ClientInfo(refresh bool) (model.ClientInfo, error) {
	return s.clientInfo(refresh)
}

// --- secrets ---

// SecretStatus reports the credential backend state.
func (s *Service) SecretStatus() secret.Status { return s.secrets.Status() }

// SetMasterPassword initialises the encrypted vault.
func (s *Service) SetMasterPassword(password string) error {
	return s.secrets.SetMasterPassword(password)
}

// UnlockVault unlocks the encrypted vault.
func (s *Service) UnlockVault(password string) error { return s.secrets.Unlock(password) }

// LockVault wipes the in-memory key.
func (s *Service) LockVault() { s.secrets.Lock() }

// SaveConnectionPassword stores a password for a connection.
func (s *Service) SaveConnectionPassword(connectionID, password string) error {
	if password == "" {
		return s.secrets.Delete(connSecretRef(connectionID))
	}
	return s.secrets.Set(connSecretRef(connectionID), password)
}

// ClearConnectionPassword removes a stored password.
func (s *Service) ClearConnectionPassword(connectionID string) error {
	return s.secrets.Delete(connSecretRef(connectionID))
}

// --- events ---

func (s *Service) emitCatalog(reason string) {
	s.mu.Lock()
	fn := s.onCatalog
	s.mu.Unlock()
	if fn != nil {
		fn(reason)
	}
}

func (s *Service) onSessionEvent(sess model.Session) {
	state := sess.State
	if state == model.SessionExited || state == model.SessionFailed {
		s.releaseEnglishIME(sess.ID)
		if err := s.store.FinishSession(sess.ID, sess.EndedAt, sess.ExitCode, state, sess.Error); err != nil {
			s.log.Warn("finish session", "err", err)
		}
		if sess.Output != "" {
			if err := s.store.SaveSessionLog(sess.ID, sess.Output); err != nil {
				s.log.Warn("save session log", "err", err)
			}
		}
		s.mu.Lock()
		if f, ok := s.forwards[sess.ID]; ok {
			_ = f.Close()
			delete(s.forwards, sess.ID)
		}
		s.mu.Unlock()
	} else {
		if err := s.store.InsertSession(sess); err != nil {
			s.log.Warn("insert session", "err", err)
		}
	}
	if sess.State == model.SessionRunning {
		_ = s.store.TouchConnection(sess.ConnectionID)
	}
	s.mu.Lock()
	fn := s.onSession
	s.mu.Unlock()
	if fn != nil {
		fn(sess)
	}
}

// --- helpers ---

func connSecretRef(id string) string  { return "conn:" + id }
func proxySecretRef(id string) string { return "proxy:" + id }

func platformName() string { return platform.GOOS() }
