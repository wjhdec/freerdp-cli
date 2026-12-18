package rdp

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/wjhdec/freerdp-cli/internal/model"
)

func TestLauncherRunsAndReportsExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses /bin/sh")
	}
	events := make(chan model.Session, 8)
	l := NewLauncher(func(s model.Session) { events <- s })

	sess, err := l.Start(LaunchRequest{
		SessionID:      "s1",
		ConnectionID:   "c1",
		ConnectionName: "test",
		Caps:           Capabilities{Path: "/bin/sh", Kind: "freerdp"},
		Args:           []string{"-c", "exit 0"},
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if sess.PID == 0 {
		t.Fatal("pid should be set")
	}

	deadline := time.After(5 * time.Second)
	var final model.Session
	for {
		select {
		case ev := <-events:
			if ev.State == model.SessionExited || ev.State == model.SessionFailed {
				final = ev
			}
		case <-deadline:
			t.Fatal("timed out waiting for session exit")
		}
		if final.ID != "" {
			break
		}
	}
	if final.ExitCode != 0 {
		t.Fatalf("exit code = %d", final.ExitCode)
	}
	if len(l.Running()) != 0 {
		t.Fatal("session should be removed from the running set")
	}
}

func TestWriteArgsFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix file permissions are not observable on Windows")
	}
	path, err := writeArgsFile([]string{"/v:host", "/p:secret"})
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	defer os.Remove(path)
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("perm = %o, want 600", st.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "/v:host\n/p:secret\n" {
		t.Fatalf("content = %q", data)
	}
}

func TestLauncherStop(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep")
	}
	l := NewLauncher(nil)
	sess, err := l.Start(LaunchRequest{
		SessionID: "s3",
		Caps:      Capabilities{Path: "/bin/sh", Kind: "freerdp"},
		Args:      []string{"-c", "sleep 30"},
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := l.Stop(sess.ID); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if err := l.Stop(sess.ID); err == nil {
		t.Fatal("second stop should report a missing session")
	}
	l.StopAll()
}

func TestTailBufferKeepsLastBytes(t *testing.T) {
	b := &tailBuffer{max: 5}
	_, _ = b.Write([]byte("abcdefgh"))
	if got := b.String(); got != "defgh" {
		t.Fatalf("tail = %q", got)
	}
}

func TestRunningOutputRedactsSecrets(t *testing.T) {
	r := &running{
		stderr:  &tailBuffer{max: 4096},
		secrets: []string{"hunter2", "proxy-pass"},
	}
	_, _ = r.stderr.Write([]byte("password hunter2 /p:hunter2 /proxy:socks5://user:proxy-pass@10.0.0.1:1080"))
	out := r.output()
	if strings.Contains(out, "hunter2") || strings.Contains(out, "proxy-pass") {
		t.Fatalf("secret leaked: %q", out)
	}
}
