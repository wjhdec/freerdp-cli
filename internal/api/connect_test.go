package api

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/wjhdec/freerdp-cli/internal/model"
)

// fakeClient writes the arguments it receives on stdin to $ARGS_OUT and
// reports a FreeRDP 3.x version so the launcher picks the stdin delivery path.
const fakeClient = `#!/bin/sh
if [ "$1" = "--version" ] || [ "$1" = "/version" ]; then
  echo "This is FreeRDP version 3.32.1 (test)"
  exit 0
fi
cat > "$ARGS_OUT"
exit 0
`

func TestConnectDeliversPasswordViaStdin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	svc := newTestService(t)
	if err := svc.SetMasterPassword("hunter2"); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	clientPath := filepath.Join(dir, "xfreerdp3")
	if err := os.WriteFile(clientPath, []byte(fakeClient), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveAppSettings(AppSettings{ClientPath: clientPath, Theme: "dark", Language: "zh-CN"}); err != nil {
		t.Fatal(err)
	}

	argsOut := filepath.Join(dir, "args.txt")
	env := map[string]string{"ARGS_OUT": argsOut}
	conn, err := svc.CreateConnection(ConnectionInput{
		Name:     "prod",
		Host:     "10.0.0.9",
		Port:     3390,
		Settings: model.Settings{Env: env},
	})
	if err != nil {
		t.Fatal(err)
	}

	res, err := svc.Connect(ConnectRequest{ConnectionID: conn.ID, Password: "s3cret", Remember: true})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if res.Session.PID == 0 {
		t.Fatal("session pid not set")
	}

	deadline := time.Now().Add(5 * time.Second)
	var data []byte
	for time.Now().Before(deadline) {
		data, _ = os.ReadFile(argsOut)
		if len(data) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(data) == 0 {
		t.Fatal("client did not receive arguments on stdin")
	}
	text := string(data)
	if !strings.Contains(text, "/p:s3cret") {
		t.Fatalf("password missing from stdin args:\n%s", text)
	}
	if !strings.Contains(text, "/v:10.0.0.9:3390") {
		t.Fatalf("host missing from args:\n%s", text)
	}
	// The redacted preview must never expose the password.
	for _, a := range res.Args {
		if strings.Contains(a, "s3cret") {
			t.Fatalf("password leaked into preview args: %v", res.Args)
		}
	}
	// Remember must persist the password.
	if !svc.secrets.Has(connSecretRef(conn.ID)) {
		t.Fatal("password was not remembered")
	}
}

func TestConnectWithoutClient(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	svc := newTestService(t)
	if err := svc.SaveAppSettings(AppSettings{ClientPath: "/nonexistent/xfreerdp", Theme: "dark", Language: "zh-CN"}); err != nil {
		t.Fatal(err)
	}
	conn, err := svc.CreateConnection(ConnectionInput{Name: "c", Host: "10.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Connect(ConnectRequest{ConnectionID: conn.ID}); err == nil {
		t.Fatal("connect without a client must fail")
	}
}
