// Package api exposes the application logic to the UI.
package api

import (
	"github.com/wjhdec/freerdp-cli/internal/config"
	"github.com/wjhdec/freerdp-cli/internal/model"
	"github.com/wjhdec/freerdp-cli/internal/secret"
)

// AppSettings are the non-catalog preferences stored in app_settings.
// An empty FontFamily, a zero FontSize and a zero Zoom mean "use the
// defaults"; Zoom is a factor (1 is 100%).
type AppSettings struct {
	ClientPath string  `json:"clientPath"`
	Theme      string  `json:"theme"`
	Language   string  `json:"language"`
	FontFamily string  `json:"fontFamily"`
	FontSize   float32 `json:"fontSize"`
	Zoom       float32 `json:"zoom"`
}

// Bootstrap is the single payload the UI needs on startup.
type Bootstrap struct {
	Workspace   model.Workspace    `json:"workspace"`
	Groups      []model.Group      `json:"groups"`
	Connections []model.Connection `json:"connections"`
	Proxies     []model.Proxy      `json:"proxies"`
	Client      model.ClientInfo   `json:"client"`
	ClientError string             `json:"clientError"`
	Secret      secret.Status      `json:"secret"`
	Sessions    []model.Session    `json:"sessions"`
	App         AppSettings        `json:"app"`
	Paths       PathsInfo          `json:"paths"`
}

// PathsInfo is the subset of filesystem locations shown in settings.
type PathsInfo struct {
	DataDir string `json:"dataDir"`
	DBPath  string `json:"dbPath"`
	LogDir  string `json:"logDir"`
}

// EffectiveView is the resolved configuration for a connection together with
// provenance information for the UI.
type EffectiveView struct {
	ConnectionID string            `json:"connectionId"`
	Effective    config.Effective  `json:"effective"`
	Provenance   config.Provenance `json:"provenance"`
	Proxy        *model.Proxy      `json:"proxy,omitempty"`
	Args         []string          `json:"args"`
	Warnings     []string          `json:"warnings"`
	HasPassword  bool              `json:"hasPassword"`
}

// ConnectRequest is sent when the user opens a session.
type ConnectRequest struct {
	ConnectionID string `json:"connectionId"`
	Password     string `json:"password"`
	Remember     bool   `json:"remember"`
}

// ConnectResult reports the launched process and the effective arguments.
type ConnectResult struct {
	Session model.Session `json:"session"`
	Args    []string      `json:"args"`
	Warning string        `json:"warning"`
}

// ShortcutRequest describes a shortcut to create for a connection. Location
// is "desktop" or "menu"; an empty or unknown value means the desktop.
type ShortcutRequest struct {
	ConnectionID string `json:"connectionId"`
	Name         string `json:"name"`
	Comment      string `json:"comment"`
	Location     string `json:"location"`
	Overwrite    bool   `json:"overwrite"`
}

// ShortcutResult reports the file that was written.
type ShortcutResult struct {
	Path    string `json:"path"`
	Warning string `json:"warning,omitempty"`
}

// TestResult reports proxy or target reachability.
type TestResult struct {
	OK        bool   `json:"ok"`
	LatencyMS int64  `json:"latencyMs"`
	Message   string `json:"message"`
}

// GroupInput is the payload for creating a group.
type GroupInput struct {
	Name     string         `json:"name"`
	ParentID string         `json:"parentId"`
	Color    string         `json:"color"`
	Settings model.Settings `json:"settings"`
}

// ConnectionInput is the payload for creating a connection.
type ConnectionInput struct {
	GroupID  string         `json:"groupId"`
	Name     string         `json:"name"`
	Host     string         `json:"host"`
	Port     int            `json:"port"`
	Settings model.Settings `json:"settings"`
}

// ProxyInput is the payload for creating or updating a proxy.
type ProxyInput struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// ExportBundle is the JSON backup format.
type ExportBundle struct {
	Version     int                `json:"version"`
	Workspace   model.Workspace    `json:"workspace"`
	Groups      []model.Group      `json:"groups"`
	Connections []model.Connection `json:"connections"`
	Proxies     []model.Proxy      `json:"proxies"`
}
