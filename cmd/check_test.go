package cmd

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{500, "500 B"},
		{1024, "1.0 KB"},
		{1536, "1.5 KB"},
		{1024 * 1024, "1.0 MB"},
	}
	for _, tc := range cases {
		if got := formatBytes(tc.in); got != tc.want {
			t.Errorf("formatBytes(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFirstLine(t *testing.T) {
	if got := firstLine("a\nb\nc"); got != "a" {
		t.Errorf("firstLine(multiline) = %q, want %q", got, "a")
	}
	if got := firstLine("solo"); got != "solo" {
		t.Errorf("firstLine(solo) = %q, want %q", got, "solo")
	}
}

func TestIsPortFree(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	if isPortFree(port) {
		t.Errorf("expected port %d to be reported busy", port)
	}
}

func TestSyncPreview(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "node_modules", "x.js"), []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}

	count, size := syncPreview(dir, []string{"node_modules"})
	if count != 1 || size != 5 {
		t.Errorf("syncPreview = (%d, %d), want (1, 5)", count, size)
	}
}
