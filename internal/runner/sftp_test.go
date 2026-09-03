package runner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsExcluded(t *testing.T) {
	cases := []struct {
		rel      string
		patterns []string
		want     bool
	}{
		{"main.go", []string{"*.go"}, true},
		{"main.go", []string{"*.py"}, false},
		{"a/b/target/debug", []string{"target"}, true},
		{"a/b/c.txt", []string{"target"}, false},
		{".git/config", []string{".git"}, true},
		{"nested/.git/config", []string{".git"}, true},
		{"anything", nil, false},
	}
	for _, tc := range cases {
		if got := IsExcluded(tc.rel, tc.patterns); got != tc.want {
			t.Errorf("IsExcluded(%q, %v) = %v, want %v", tc.rel, tc.patterns, got, tc.want)
		}
	}
}

func TestPush_UploadThenSkip(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)

	localDir := t.TempDir()
	remoteDir := t.TempDir()
	writeTestFile(t, filepath.Join(localDir, "a.txt"), "hello")
	writeTestFile(t, filepath.Join(localDir, "sub", "b.txt"), "world")

	stats, err := Push(client, localDir, remoteDir, "remote-key", nil, false, false)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	if stats.Uploaded != 2 {
		t.Errorf("Uploaded = %d, want 2", stats.Uploaded)
	}
	assertFileContent(t, filepath.Join(remoteDir, "a.txt"), "hello")
	assertFileContent(t, filepath.Join(remoteDir, "sub", "b.txt"), "world")

	stats2, err := Push(client, localDir, remoteDir, "remote-key", nil, false, false)
	if err != nil {
		t.Fatalf("Push (2nd): %v", err)
	}
	if stats2.Skipped != 2 || stats2.Uploaded != 0 {
		t.Errorf("2nd push stats = %+v, want Skipped=2 Uploaded=0", stats2)
	}
}

func TestPush_DeletesRemoved(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)

	localDir := t.TempDir()
	remoteDir := t.TempDir()
	p := filepath.Join(localDir, "gone.txt")
	writeTestFile(t, p, "bye")

	if _, err := Push(client, localDir, remoteDir, "remote-key", nil, false, false); err != nil {
		t.Fatalf("Push: %v", err)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}

	stats, err := Push(client, localDir, remoteDir, "remote-key", nil, false, false)
	if err != nil {
		t.Fatalf("Push (delete): %v", err)
	}
	if stats.Deleted != 1 {
		t.Errorf("Deleted = %d, want 1", stats.Deleted)
	}
	if _, err := os.Stat(filepath.Join(remoteDir, "gone.txt")); !os.IsNotExist(err) {
		t.Errorf("expected remote file to be removed")
	}
}

func TestPush_ExcludeAndForce(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)

	localDir := t.TempDir()
	remoteDir := t.TempDir()
	writeTestFile(t, filepath.Join(localDir, "keep.txt"), "k")
	writeTestFile(t, filepath.Join(localDir, "skip.log"), "s")

	stats, err := Push(client, localDir, remoteDir, "remote-key", []string{"*.log"}, false, false)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	if stats.Uploaded != 1 {
		t.Errorf("Uploaded = %d, want 1", stats.Uploaded)
	}
	if _, err := os.Stat(filepath.Join(remoteDir, "skip.log")); !os.IsNotExist(err) {
		t.Errorf("excluded file should not have been uploaded")
	}

	statsForce, err := Push(client, localDir, remoteDir, "remote-key", []string{"*.log"}, false, true)
	if err != nil {
		t.Fatalf("Push (force): %v", err)
	}
	if statsForce.Uploaded != 1 {
		t.Errorf("force Uploaded = %d, want 1", statsForce.Uploaded)
	}
}

func TestPull(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)

	remoteDir := t.TempDir()
	localDir := t.TempDir()
	writeTestFile(t, filepath.Join(remoteDir, "artifact.bin"), "binary-data")

	sc, err := NewSFTPClient(client)
	if err != nil {
		t.Fatalf("NewSFTPClient: %v", err)
	}
	defer sc.Close()

	if err := Pull(sc, remoteDir, []string{"artifact.bin"}, localDir, false); err != nil {
		t.Fatalf("Pull: %v", err)
	}
	assertFileContent(t, filepath.Join(localDir, "artifact.bin"), "binary-data")
}

func TestPull_NoArtifacts(t *testing.T) {
	if err := Pull(nil, "/remote", nil, "/local", false); err != nil {
		t.Fatalf("Pull with no artifacts should no-op: %v", err)
	}
}
