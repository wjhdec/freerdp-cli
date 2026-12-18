// Package store persists the connection catalog in SQLite.
//
// The schema is intentionally small and the access layer is hand written SQL:
// no ORM, no code generation. Migrations are applied through PRAGMA
// user_version so upgrades stay predictable.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/wjhdec/freerdp-cli/internal/model"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("记录不存在")

// Store wraps the SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens (and migrates) the database at path. Use ":memory:" for tests.
func Open(path string) (*Store, error) {
	dsn := path
	if path != ":memory:" {
		dsn = "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	db.SetMaxOpenConns(1) // SQLite: serialize writers, avoids SQLITE_BUSY
	for _, pragma := range []string{
		`PRAGMA busy_timeout = 5000`,
		`PRAGMA foreign_keys = ON`,
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("设置数据库参数失败: %w", err)
		}
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying database.
func (s *Store) Close() error { return s.db.Close() }

const schemaV1 = `
CREATE TABLE IF NOT EXISTS workspace (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    name          TEXT NOT NULL DEFAULT '默认工作区',
    settings_json TEXT NOT NULL DEFAULT '{}'
);

CREATE TABLE IF NOT EXISTS groups (
    id            TEXT PRIMARY KEY,
    parent_id     TEXT REFERENCES groups(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    sort          INTEGER NOT NULL DEFAULT 0,
    color         TEXT NOT NULL DEFAULT '',
    settings_json TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS idx_groups_parent ON groups(parent_id);

CREATE TABLE IF NOT EXISTS connections (
    id            TEXT PRIMARY KEY,
    group_id      TEXT REFERENCES groups(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    host          TEXT NOT NULL,
    port          INTEGER NOT NULL DEFAULT 3389,
    sort          INTEGER NOT NULL DEFAULT 0,
    settings_json TEXT NOT NULL DEFAULT '{}',
    last_used_at  INTEGER NOT NULL DEFAULT 0,
    created_at    INTEGER NOT NULL DEFAULT 0,
    updated_at    INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_connections_group ON connections(group_id);

CREATE TABLE IF NOT EXISTS proxies (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    type          TEXT NOT NULL DEFAULT 'socks5',
    host          TEXT NOT NULL,
    port          INTEGER NOT NULL,
    username      TEXT NOT NULL DEFAULT '',
    password_ref  TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS sessions (
    id            TEXT PRIMARY KEY,
    connection_id TEXT NOT NULL DEFAULT '',
    connection    TEXT NOT NULL DEFAULT '',
    pid           INTEGER NOT NULL DEFAULT 0,
    binary        TEXT NOT NULL DEFAULT '',
    state         TEXT NOT NULL DEFAULT '',
    started_at    INTEGER NOT NULL DEFAULT 0,
    ended_at      INTEGER NOT NULL DEFAULT 0,
    exit_code     INTEGER NOT NULL DEFAULT 0,
    error         TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_sessions_started ON sessions(started_at DESC);

CREATE TABLE IF NOT EXISTS app_settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

INSERT OR IGNORE INTO workspace (id, name, settings_json) VALUES (1, '默认工作区', '{}');
`

// schemaV2 keeps the client output of finished sessions, so the session panel
// can show what FreeRDP printed before it exited.
const schemaV2 = `
CREATE TABLE IF NOT EXISTS session_logs (
    session_id TEXT PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
    output     TEXT NOT NULL DEFAULT ''
);
`

func (s *Store) migrate() error {
	var version int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("读取数据库版本失败: %w", err)
	}
	if version < 1 {
		if _, err := s.db.Exec(schemaV1); err != nil {
			return fmt.Errorf("初始化数据库失败: %w", err)
		}
		if _, err := s.db.Exec(`PRAGMA user_version = 1`); err != nil {
			return fmt.Errorf("写入数据库版本失败: %w", err)
		}
		version = 1
	}
	if version < 2 {
		if _, err := s.db.Exec(schemaV2); err != nil {
			return fmt.Errorf("迁移会话日志表失败: %w", err)
		}
		if _, err := s.db.Exec(`PRAGMA user_version = 2`); err != nil {
			return fmt.Errorf("写入数据库版本失败: %w", err)
		}
	}
	return nil
}

func encode(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func decodeSettings(raw string) model.Settings {
	var s model.Settings
	if raw == "" {
		return s
	}
	_ = json.Unmarshal([]byte(raw), &s)
	return s
}

// --- workspace ---

// Workspace returns the single workspace row.
func (s *Store) Workspace() (model.Workspace, error) {
	var w model.Workspace
	var raw string
	err := s.db.QueryRow(`SELECT name, settings_json FROM workspace WHERE id = 1`).Scan(&w.Name, &raw)
	if err != nil {
		return w, fmt.Errorf("读取工作区失败: %w", err)
	}
	w.ID = "workspace"
	w.Settings = decodeSettings(raw)
	return w, nil
}

// SaveWorkspaceSettings replaces the workspace level settings.
func (s *Store) SaveWorkspaceSettings(settings model.Settings) error {
	raw, err := encode(settings)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE workspace SET settings_json = ? WHERE id = 1`, raw)
	return err
}

// --- groups ---

// Groups returns all groups ordered by sort then name.
func (s *Store) Groups() ([]model.Group, error) {
	rows, err := s.db.Query(`SELECT id, COALESCE(parent_id, ''), name, sort, color, settings_json FROM groups ORDER BY sort, name`)
	if err != nil {
		return nil, fmt.Errorf("读取分组失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []model.Group{}
	for rows.Next() {
		var g model.Group
		var raw string
		if err := rows.Scan(&g.ID, &g.ParentID, &g.Name, &g.Sort, &g.Color, &raw); err != nil {
			return nil, err
		}
		g.Settings = decodeSettings(raw)
		out = append(out, g)
	}
	return out, rows.Err()
}

// CreateGroup inserts a group.
func (s *Store) CreateGroup(g model.Group) error {
	raw, err := encode(g.Settings)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO groups (id, parent_id, name, sort, color, settings_json) VALUES (?, NULLIF(?, ''), ?, ?, ?, ?)`,
		g.ID, g.ParentID, g.Name, g.Sort, g.Color, raw)
	if err != nil {
		return fmt.Errorf("创建分组失败: %w", err)
	}
	return nil
}

// UpdateGroup updates name/sort/color/settings/parent of a group.
func (s *Store) UpdateGroup(g model.Group) error {
	raw, err := encode(g.Settings)
	if err != nil {
		return err
	}
	res, err := s.db.Exec(`UPDATE groups SET parent_id = NULLIF(?, ''), name = ?, sort = ?, color = ?, settings_json = ? WHERE id = ?`,
		g.ParentID, g.Name, g.Sort, g.Color, raw, g.ID)
	if err != nil {
		return fmt.Errorf("更新分组失败: %w", err)
	}
	return mustAffect(res)
}

// DeleteGroup removes a group and its descendants (ON DELETE CASCADE).
func (s *Store) DeleteGroup(id string) error {
	res, err := s.db.Exec(`DELETE FROM groups WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("删除分组失败: %w", err)
	}
	return mustAffect(res)
}

// --- connections ---

// Connections returns every connection ordered by sort then name.
func (s *Store) Connections() ([]model.Connection, error) {
	rows, err := s.db.Query(`SELECT id, COALESCE(group_id, ''), name, host, port, sort, settings_json, last_used_at, created_at, updated_at FROM connections ORDER BY sort, name`)
	if err != nil {
		return nil, fmt.Errorf("读取连接失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []model.Connection{}
	for rows.Next() {
		var c model.Connection
		var raw string
		if err := rows.Scan(&c.ID, &c.GroupID, &c.Name, &c.Host, &c.Port, &c.Sort, &raw, &c.LastUsedAt, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Settings = decodeSettings(raw)
		out = append(out, c)
	}
	return out, rows.Err()
}

// Connection returns a single connection by ID.
func (s *Store) Connection(id string) (model.Connection, error) {
	var c model.Connection
	var raw string
	err := s.db.QueryRow(`SELECT id, COALESCE(group_id, ''), name, host, port, sort, settings_json, last_used_at, created_at, updated_at FROM connections WHERE id = ?`, id).
		Scan(&c.ID, &c.GroupID, &c.Name, &c.Host, &c.Port, &c.Sort, &raw, &c.LastUsedAt, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	if err != nil {
		return c, err
	}
	c.Settings = decodeSettings(raw)
	return c, nil
}

// CreateConnection inserts a connection.
func (s *Store) CreateConnection(c model.Connection) error {
	raw, err := encode(c.Settings)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	if c.CreatedAt == 0 {
		c.CreatedAt = now
	}
	c.UpdatedAt = now
	if c.Port == 0 {
		c.Port = 3389
	}
	_, err = s.db.Exec(`INSERT INTO connections (id, group_id, name, host, port, sort, settings_json, last_used_at, created_at, updated_at)
		VALUES (?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.GroupID, c.Name, c.Host, c.Port, c.Sort, raw, c.LastUsedAt, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return fmt.Errorf("创建连接失败: %w", err)
	}
	return nil
}

// UpdateConnection updates a connection.
func (s *Store) UpdateConnection(c model.Connection) error {
	raw, err := encode(c.Settings)
	if err != nil {
		return err
	}
	if c.Port == 0 {
		c.Port = 3389
	}
	res, err := s.db.Exec(`UPDATE connections SET group_id = NULLIF(?, ''), name = ?, host = ?, port = ?, sort = ?, settings_json = ?, updated_at = ? WHERE id = ?`,
		c.GroupID, c.Name, c.Host, c.Port, c.Sort, raw, time.Now().UnixMilli(), c.ID)
	if err != nil {
		return fmt.Errorf("更新连接失败: %w", err)
	}
	return mustAffect(res)
}

// DeleteConnection removes a connection.
func (s *Store) DeleteConnection(id string) error {
	res, err := s.db.Exec(`DELETE FROM connections WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("删除连接失败: %w", err)
	}
	return mustAffect(res)
}

// TouchConnection records that a connection was used just now.
func (s *Store) TouchConnection(id string) error {
	_, err := s.db.Exec(`UPDATE connections SET last_used_at = ? WHERE id = ?`, time.Now().UnixMilli(), id)
	return err
}

// --- proxies ---

// Proxies returns all proxy definitions.
func (s *Store) Proxies() ([]model.Proxy, error) {
	rows, err := s.db.Query(`SELECT id, name, type, host, port, username, password_ref FROM proxies ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("读取代理失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []model.Proxy{}
	for rows.Next() {
		var p model.Proxy
		if err := rows.Scan(&p.ID, &p.Name, &p.Type, &p.Host, &p.Port, &p.Username, &p.PasswordRef); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Proxy returns a single proxy by ID.
func (s *Store) Proxy(id string) (model.Proxy, error) {
	var p model.Proxy
	err := s.db.QueryRow(`SELECT id, name, type, host, port, username, password_ref FROM proxies WHERE id = ?`, id).
		Scan(&p.ID, &p.Name, &p.Type, &p.Host, &p.Port, &p.Username, &p.PasswordRef)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// CreateProxy inserts a proxy definition.
func (s *Store) CreateProxy(p model.Proxy) error {
	_, err := s.db.Exec(`INSERT INTO proxies (id, name, type, host, port, username, password_ref) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.Type, p.Host, p.Port, p.Username, p.PasswordRef)
	if err != nil {
		return fmt.Errorf("创建代理失败: %w", err)
	}
	return nil
}

// UpdateProxy updates a proxy definition.
func (s *Store) UpdateProxy(p model.Proxy) error {
	res, err := s.db.Exec(`UPDATE proxies SET name = ?, type = ?, host = ?, port = ?, username = ?, password_ref = ? WHERE id = ?`,
		p.Name, p.Type, p.Host, p.Port, p.Username, p.PasswordRef, p.ID)
	if err != nil {
		return fmt.Errorf("更新代理失败: %w", err)
	}
	return mustAffect(res)
}

// DeleteProxy removes a proxy definition.
func (s *Store) DeleteProxy(id string) error {
	res, err := s.db.Exec(`DELETE FROM proxies WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("删除代理失败: %w", err)
	}
	return mustAffect(res)
}

// --- sessions ---

// InsertSession records a newly launched session.
func (s *Store) InsertSession(sess model.Session) error {
	_, err := s.db.Exec(`INSERT INTO sessions (id, connection_id, connection, pid, binary, state, started_at, ended_at, exit_code, error)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sess.ID, sess.ConnectionID, sess.Connection, sess.PID, sess.Binary, string(sess.State), sess.StartedAt, sess.EndedAt, sess.ExitCode, sess.Error)
	return err
}

// FinishSession marks a session as finished.
func (s *Store) FinishSession(id string, endedAt int64, exitCode int, state model.SessionState, errMsg string) error {
	_, err := s.db.Exec(`UPDATE sessions SET ended_at = ?, exit_code = ?, state = ?, error = ? WHERE id = ?`,
		endedAt, exitCode, string(state), errMsg, id)
	return err
}

// Sessions returns the most recent sessions first.
func (s *Store) Sessions(limit int) ([]model.Session, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT id, connection_id, connection, pid, binary, state, started_at, ended_at, exit_code, error
		FROM sessions ORDER BY started_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("读取会话失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []model.Session{}
	for rows.Next() {
		var sess model.Session
		var state string
		if err := rows.Scan(&sess.ID, &sess.ConnectionID, &sess.Connection, &sess.PID, &sess.Binary, &state, &sess.StartedAt, &sess.EndedAt, &sess.ExitCode, &sess.Error); err != nil {
			return nil, err
		}
		sess.State = model.SessionState(state)
		out = append(out, sess)
	}
	return out, rows.Err()
}

// DeleteFinishedSessions removes the history of sessions that ended,
// keeping the ones that are still running. It returns how many rows it
// removed.
func (s *Store) DeleteFinishedSessions() (int64, error) {
	res, err := s.db.Exec(`DELETE FROM sessions WHERE state IN (?, ?)`,
		string(model.SessionExited), string(model.SessionFailed))
	if err != nil {
		return 0, fmt.Errorf("清理会话失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, nil
}

// SaveSessionLog replaces the captured output of a session.
func (s *Store) SaveSessionLog(sessionID, output string) error {
	_, err := s.db.Exec(`INSERT INTO session_logs (session_id, output) VALUES (?, ?)
		ON CONFLICT(session_id) DO UPDATE SET output = excluded.output`, sessionID, output)
	if err != nil {
		return fmt.Errorf("保存会话日志失败: %w", err)
	}
	return nil
}

// SessionLog returns the captured output of a session.
func (s *Store) SessionLog(sessionID string) (string, error) {
	var out string
	err := s.db.QueryRow(`SELECT output FROM session_logs WHERE session_id = ?`, sessionID).Scan(&out)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("读取会话日志失败: %w", err)
	}
	return out, nil
}

// --- app settings ---

// GetAppSetting reads a key from the app settings table.
func (s *Store) GetAppSetting(key string) (string, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM app_settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

// SetAppSetting writes a key into the app settings table.
func (s *Store) SetAppSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO app_settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func mustAffect(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
