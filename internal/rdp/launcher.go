package rdp

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/wjhdec/freerdp-cli/internal/model"
)

// EventFunc receives session lifecycle updates.
type EventFunc func(model.Session)

// LaunchRequest describes one client process to start.
type LaunchRequest struct {
	SessionID      string
	ConnectionID   string
	ConnectionName string
	Caps           Capabilities
	Args           []string
	Env            map[string]string
	Password       string
	ProxyPassword  string
}

// Launcher supervises RDP client processes.
type Launcher struct {
	mu      sync.Mutex
	procs   map[string]*running
	onEvent EventFunc
}

type running struct {
	sess     model.Session
	cmd      *exec.Cmd
	tempFile string
	stderr   *tailBuffer
	secrets  []string
	done     chan struct{}
}

// output returns what the client printed, with the passwords it was given
// masked, in case it echoes its arguments.
func (r *running) output() string {
	out := r.stderr.String()
	for _, secret := range r.secrets {
		if secret != "" {
			out = strings.ReplaceAll(out, secret, "***")
		}
	}
	return RedactText(out)
}

// NewLauncher creates a launcher. onEvent may be nil.
func NewLauncher(onEvent EventFunc) *Launcher {
	return &Launcher{procs: map[string]*running{}, onEvent: onEvent}
}

// Start launches the client and returns the initial session state.
func (l *Launcher) Start(req LaunchRequest) (model.Session, error) {
	if len(req.Args) == 0 {
		return model.Session{}, fmt.Errorf("参数为空")
	}

	cmdArgs := req.Args
	stdin := ""
	tempFile := ""

	if req.Caps.SupportsStdinArgs {
		// FreeRDP reads one argument per line from stdin, keeping the
		// password out of the process table.
		cmdArgs = []string{"/args-from:stdin"}
		stdin = strings.Join(req.Args, "\n") + "\n"
	} else if req.Caps.SupportsArgsFile {
		path, err := writeArgsFile(req.Args)
		if err != nil {
			return model.Session{}, err
		}
		tempFile = path
		cmdArgs = []string{"/args-from:file:" + tempFile}
	}

	cmd := exec.Command(req.Caps.Path, cmdArgs...)
	cmd.Env = EnvList(os.Environ(), req.Env)
	setProcAttr(cmd)

	buf := &tailBuffer{max: 64 * 1024}
	cmd.Stderr = buf
	cmd.Stdout = buf

	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}

	if err := cmd.Start(); err != nil {
		if tempFile != "" {
			_ = os.Remove(tempFile)
		}
		return model.Session{}, fmt.Errorf("启动 RDP 客户端失败: %w", err)
	}

	sess := model.Session{
		ID:           req.SessionID,
		ConnectionID: req.ConnectionID,
		Connection:   req.ConnectionName,
		PID:          cmd.Process.Pid,
		Binary:       req.Caps.Path,
		State:        model.SessionRunning,
		StartedAt:    time.Now().UnixMilli(),
	}

	r := &running{
		sess:     sess,
		cmd:      cmd,
		tempFile: tempFile,
		stderr:   buf,
		secrets:  []string{req.Password, req.ProxyPassword},
		done:     make(chan struct{}),
	}
	l.mu.Lock()
	l.procs[sess.ID] = r
	l.mu.Unlock()

	if l.onEvent != nil {
		l.onEvent(sess)
	}

	go l.wait(sess.ID, r)
	return sess, nil
}

func (l *Launcher) wait(id string, r *running) {
	err := r.cmd.Wait()

	if r.tempFile != "" {
		_ = os.Remove(r.tempFile)
	}

	sess := r.sess
	sess.EndedAt = time.Now().UnixMilli()
	sess.State = model.SessionExited
	sess.Output = r.output()
	exitCode := 0
	if r.cmd.ProcessState != nil {
		exitCode = r.cmd.ProcessState.ExitCode()
	}
	sess.ExitCode = exitCode
	if err != nil {
		sess.State = model.SessionFailed
		sess.Error = ExplainExit(exitCode, r.stderr.String())
	}

	l.mu.Lock()
	delete(l.procs, id)
	l.mu.Unlock()

	if l.onEvent != nil {
		l.onEvent(sess)
	}
	// Signal waiters only after the exit event has been delivered: StopAll
	// uses done to shut down, and must not close the DB before FinishSession
	// has persisted the terminal state.
	close(r.done)
}

// Output returns what a running client wrote to stdout and stderr so far.
func (l *Launcher) Output(id string) (string, bool) {
	l.mu.Lock()
	r, ok := l.procs[id]
	l.mu.Unlock()
	if !ok {
		return "", false
	}
	return r.output(), true
}

// Stop terminates a running session.
func (l *Launcher) Stop(id string) error {
	l.mu.Lock()
	r, ok := l.procs[id]
	if ok {
		delete(l.procs, id)
	}
	l.mu.Unlock()
	if !ok {
		return fmt.Errorf("会话不存在或已结束")
	}
	return killProcess(r.cmd)
}

// Running returns a snapshot of the currently tracked sessions.
func (l *Launcher) Running() []model.Session {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]model.Session, 0, len(l.procs))
	for _, r := range l.procs {
		out = append(out, r.sess)
	}
	return out
}

// StopAll terminates every tracked session. Used on application shutdown.
func (l *Launcher) StopAll() {
	l.mu.Lock()
	list := make([]*running, 0, len(l.procs))
	for _, r := range l.procs {
		list = append(list, r)
	}
	l.mu.Unlock()
	for _, r := range list {
		_ = killProcess(r.cmd)
		select {
		case <-r.done:
		case <-time.After(2 * time.Second):
		}
	}
}

// writeArgsFile writes the argument list to a 0600 file so the password never
// appears in the process table.
func writeArgsFile(args []string) (string, error) {
	f, err := os.CreateTemp("", "rdp-cli-args-*")
	if err != nil {
		return "", fmt.Errorf("创建参数文件失败: %w", err)
	}
	name := f.Name()
	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(name)
	}
	if err := f.Chmod(0o600); err != nil {
		cleanup()
		return "", fmt.Errorf("设置参数文件权限失败: %w", err)
	}
	if _, err := f.WriteString(strings.Join(args, "\n") + "\n"); err != nil {
		cleanup()
		return "", fmt.Errorf("写入参数文件失败: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return "", fmt.Errorf("关闭参数文件失败: %w", err)
	}
	return name, nil
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n, err := t.buf.Write(p)
	if t.buf.Len() > t.max {
		b := t.buf.Bytes()
		keep := b[len(b)-t.max:]
		next := make([]byte, len(keep))
		copy(next, keep)
		t.buf.Reset()
		t.buf.Write(next)
	}
	return n, err
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buf.String()
}
