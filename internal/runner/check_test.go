package runner

import (
	"path/filepath"
	"testing"
)

func TestRemotePathExists(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "here.txt"), "x")

	ok, err := RemotePathExists(client, filepath.Join(dir, "here.txt"))
	if err != nil {
		t.Fatalf("RemotePathExists: %v", err)
	}
	if !ok {
		t.Error("expected existing path to be found")
	}

	ok, err = RemotePathExists(client, filepath.Join(dir, "missing.txt"))
	if err != nil {
		t.Fatalf("RemotePathExists: %v", err)
	}
	if ok {
		t.Error("expected missing path to be reported absent")
	}
}
