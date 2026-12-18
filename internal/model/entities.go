package model

// Workspace holds the global defaults inherited by every group.
type Workspace struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Settings Settings `json:"settings"`
}

// Group is a nested environment. A group may be nested arbitrarily deep.
type Group struct {
	ID       string   `json:"id"`
	ParentID string   `json:"parentId,omitempty"`
	Name     string   `json:"name"`
	Sort     int      `json:"sort"`
	Color    string   `json:"color,omitempty"`
	Settings Settings `json:"settings"`
}

// Connection is a single remote desktop target.
type Connection struct {
	ID         string   `json:"id"`
	GroupID    string   `json:"groupId,omitempty"`
	Name       string   `json:"name"`
	Host       string   `json:"host"`
	Port       int      `json:"port,omitempty"`
	Sort       int      `json:"sort"`
	Settings   Settings `json:"settings"`
	LastUsedAt int64    `json:"lastUsedAt,omitempty"`
	CreatedAt  int64    `json:"createdAt"`
	UpdatedAt  int64    `json:"updatedAt"`
}

// SessionState is the lifecycle state of a launched RDP client.
type SessionState string

const (
	SessionStarting SessionState = "starting"
	SessionRunning  SessionState = "running"
	SessionExited   SessionState = "exited"
	SessionFailed   SessionState = "failed"
)

// Active reports whether the session still represents a live client process.
// Exited and failed are terminal: a process that has ended never runs again.
func (s SessionState) Active() bool {
	return s == SessionStarting || s == SessionRunning
}

// Session is a running (or finished) RDP client process.
type Session struct {
	ID           string       `json:"id"`
	ConnectionID string       `json:"connectionId"`
	Connection   string       `json:"connection"`
	PID          int          `json:"pid"`
	Binary       string       `json:"binary"`
	State        SessionState `json:"state"`
	StartedAt    int64        `json:"startedAt"`
	EndedAt      int64        `json:"endedAt,omitempty"`
	ExitCode     int          `json:"exitCode,omitempty"`
	Error        string       `json:"error,omitempty"`
	// Output is the tail of the client's stdout and stderr. It is kept with
	// the finished session's log, not in the sessions table, and never
	// crosses a JSON boundary.
	Output string `json:"-"`
}

// ClientInfo describes a detected RDP client binary.
type ClientInfo struct {
	Path             string `json:"path"`
	Kind             string `json:"kind"` // freerdp | mstsc
	Version          string `json:"version,omitempty"`
	SupportsProxy    bool   `json:"supportsProxy"`
	SupportsStdinArg bool   `json:"supportsStdinArg"`
	SupportsServerNm bool   `json:"supportsServerName"`
	Platform         string `json:"platform"`
	Source           string `json:"source"` // detected | configured
	Warning          string `json:"warning,omitempty"`
}
