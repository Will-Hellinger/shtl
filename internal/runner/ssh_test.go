package runner

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/will-hellinger/shtl/internal/config"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestShellescape(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plain", "'plain'"},
		{"", "''"},
		{"has space", "'has space'"},
		{"it's here", `'it'\''s here'`},
	}
	for _, tc := range cases {
		if got := Shellescape(tc.in); got != tc.want {
			t.Errorf("Shellescape(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBuildEnv(t *testing.T) {
	t.Setenv("SHTL_TEST_PASS", "from-shell")

	cfg := &config.Config{
		Env: config.Env{
			Pass: []string{"SHTL_TEST_PASS", "SHTL_TEST_MISSING"},
			Set:  map[string]string{"SHTL_TEST_SET": "fixed"},
		},
	}

	env := BuildEnv(cfg)

	if env["SHTL_TEST_PASS"] != "from-shell" {
		t.Errorf("SHTL_TEST_PASS = %q", env["SHTL_TEST_PASS"])
	}
	if _, ok := env["SHTL_TEST_MISSING"]; ok {
		t.Errorf("unset pass-through var should be omitted, got %q", env["SHTL_TEST_MISSING"])
	}
	if env["SHTL_TEST_SET"] != "fixed" {
		t.Errorf("SHTL_TEST_SET = %q", env["SHTL_TEST_SET"])
	}
}

func testConfig(srv *testServer, sshKeyPath string, verifyHostKey bool) *config.Config {
	host, portStr, _ := net.SplitHostPort(srv.addr)
	port, _ := strconv.Atoi(portStr)
	verify := verifyHostKey
	return &config.Config{
		Remote: config.Remote{
			Host:          "test@" + host,
			Port:          port,
			SSHKey:        sshKeyPath,
			VerifyHostKey: &verify,
		},
		User: "test",
		Host: host,
	}
}

func TestConnect_InsecureHostKey(t *testing.T) {
	srv := startTestServer(t)
	keyPath, _ := writeTestPrivateKey(t, t.TempDir())
	cfg := testConfig(srv, keyPath, false)

	client, err := Connect(cfg)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer client.Close()
}

func TestConnect_KnownHostsVerified(t *testing.T) {
	srv := startTestServer(t)
	keyPath, _ := writeTestPrivateKey(t, t.TempDir())
	cfg := testConfig(srv, keyPath, true)

	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	if err := os.MkdirAll(filepath.Join(fakeHome, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	normalized := knownhosts.Normalize(srv.addr)
	line := knownhosts.Line([]string{normalized}, srv.hostKey)
	writeTestFile(t, filepath.Join(fakeHome, ".ssh", "known_hosts"), line+"\n")

	client, err := Connect(cfg)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer client.Close()
}

func TestConnect_KnownHostsMismatch(t *testing.T) {
	srv := startTestServer(t)
	keyPath, _ := writeTestPrivateKey(t, t.TempDir())
	cfg := testConfig(srv, keyPath, true)

	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	if err := os.MkdirAll(filepath.Join(fakeHome, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, wrongKey := writeTestPrivateKey(t, t.TempDir())
	normalized := knownhosts.Normalize(srv.addr)
	line := knownhosts.Line([]string{normalized}, wrongKey)
	writeTestFile(t, filepath.Join(fakeHome, ".ssh", "known_hosts"), line+"\n")

	if _, err := Connect(cfg); err == nil {
		t.Fatal("expected host key mismatch error")
	}
}

func TestConnect_MissingKeyFile(t *testing.T) {
	srv := startTestServer(t)
	cfg := testConfig(srv, "/nonexistent/id_ed25519", false)

	if _, err := Connect(cfg); err == nil {
		t.Fatal("expected error for missing key file")
	}
}

func TestConnect_NoAuthConfigured(t *testing.T) {
	srv := startTestServer(t)
	t.Setenv("SSH_AUTH_SOCK", "")
	cfg := testConfig(srv, "", false)

	_, err := Connect(cfg)
	if err == nil {
		t.Fatal("expected error when no ssh_key and no SSH_AUTH_SOCK")
	}
	if !strings.Contains(err.Error(), "SSH_AUTH_SOCK") {
		t.Errorf("error = %v, want mention of SSH_AUTH_SOCK", err)
	}
}

func TestRunCommand_Success(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)

	var stdout bytes.Buffer
	if err := RunCommand(client, "", "echo hello", &stdout, io.Discard, nil); err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "hello" {
		t.Errorf("stdout = %q, want %q", got, "hello")
	}
}

func TestRunCommand_WorkDir(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)
	dir := t.TempDir()

	var stdout bytes.Buffer
	if err := RunCommand(client, dir, "pwd", &stdout, io.Discard, nil); err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	want, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(stdout.String()); got != want {
		t.Errorf("pwd = %q, want %q", got, want)
	}
}

func TestRunCommand_Failure(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)

	if err := RunCommand(client, "", "exit 3", io.Discard, io.Discard, nil); err == nil {
		t.Fatal("expected error for nonzero exit status")
	}
}

func TestRunCommand_Env(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)

	var stdout bytes.Buffer
	err := RunCommand(client, "", "echo $SHTL_TEST_FOO", &stdout, io.Discard, map[string]string{"SHTL_TEST_FOO": "bar"})
	if err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "bar" {
		t.Errorf("env var did not reach remote command: got %q, want %q", got, "bar")
	}
}

func TestRunCommand_EnvFallbackWhenRejected(t *testing.T) {
	srv := startTestServer(t)
	srv.rejectEnv = true
	client := srv.dial(t)

	var stdout bytes.Buffer
	err := RunCommand(client, "", "echo $SHTL_TEST_FOO", &stdout, io.Discard, map[string]string{"SHTL_TEST_FOO": "bar"})
	if err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "bar" {
		t.Errorf("env var did not reach remote command via export fallback: got %q, want %q", got, "bar")
	}
}

func TestEnsureRemoteDirs(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)
	base := t.TempDir()
	dirs := []string{
		filepath.Join(base, "a", "b"),
		filepath.Join(base, "c"),
	}

	if err := EnsureRemoteDirs(client, dirs); err != nil {
		t.Fatalf("EnsureRemoteDirs: %v", err)
	}
	for _, d := range dirs {
		if info, err := os.Stat(d); err != nil || !info.IsDir() {
			t.Errorf("expected dir %s to exist", d)
		}
	}
}

func TestEnsureRemoteDirs_Empty(t *testing.T) {
	if err := EnsureRemoteDirs(nil, nil); err != nil {
		t.Fatalf("EnsureRemoteDirs(nil): %v", err)
	}
}

func TestRemoveRemoteFiles(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)
	dir := t.TempDir()

	var files []string
	for i := 0; i < 5; i++ {
		p := filepath.Join(dir, fmt.Sprintf("f%d.txt", i))
		writeTestFile(t, p, "x")
		files = append(files, p)
	}

	if err := RemoveRemoteFiles(client, files); err != nil {
		t.Fatalf("RemoveRemoteFiles: %v", err)
	}
	for _, f := range files {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Errorf("expected %s to be removed", f)
		}
	}
}

func TestRemoveRemoteFiles_Batching(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)
	dir := t.TempDir()

	var files []string
	for i := 0; i < 250; i++ { // spans multiple 100-file batches
		p := filepath.Join(dir, fmt.Sprintf("f%d.txt", i))
		writeTestFile(t, p, "")
		files = append(files, p)
	}

	if err := RemoveRemoteFiles(client, files); err != nil {
		t.Fatalf("RemoveRemoteFiles: %v", err)
	}
	remaining, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Errorf("expected all files removed, %d remain", len(remaining))
	}
}

func TestStartPortForward_ListenAndStop(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)

	tmpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	port := tmpLn.Addr().(*net.TCPAddr).Port
	tmpLn.Close()

	pf, err := StartPortForward(client, port)
	if err != nil {
		t.Fatalf("StartPortForward: %v", err)
	}

	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
	if err != nil {
		t.Fatalf("dial forwarded port: %v", err)
	}
	conn.Close()

	pf.Stop()

	if _, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second); err == nil {
		t.Error("expected dial to fail after Stop")
	}
}
