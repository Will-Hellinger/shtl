package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeAt(t *testing.T, path string, mtime time.Time, size int) os.FileInfo {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestNew(t *testing.T) {
	s := New("remote-a")
	if s.Remote != "remote-a" {
		t.Errorf("Remote = %q", s.Remote)
	}
	if len(s.Files) != 0 {
		t.Errorf("Files should start empty, got %v", s.Files)
	}
}

func TestLoad_NoFile(t *testing.T) {
	dir := t.TempDir()
	s := Load(dir, "remote-a")
	if s.Remote != "remote-a" || len(s.Files) != 0 {
		t.Errorf("expected fresh state, got %+v", s)
	}
}

func TestSaveLoad_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := New("remote-a")
	info := writeAt(t, filepath.Join(dir, "f.txt"), time.Now(), 5)
	s.Record("f.txt", info)

	if err := s.Save(dir); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded := Load(dir, "remote-a")
	if len(loaded.Files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(loaded.Files))
	}
	if !loaded.UpToDate("f.txt", info) {
		t.Error("expected f.txt to be up to date after round-trip")
	}
}

func TestLoad_RemoteMismatch(t *testing.T) {
	dir := t.TempDir()
	s := New("remote-a")
	info := writeAt(t, filepath.Join(dir, "f.txt"), time.Now(), 5)
	s.Record("f.txt", info)
	if err := s.Save(dir); err != nil {
		t.Fatal(err)
	}

	loaded := Load(dir, "remote-b")
	if len(loaded.Files) != 0 {
		t.Errorf("expected empty state for a different remote key, got %d files", len(loaded.Files))
	}
}

func TestLoad_Corrupt(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".shtl"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".shtl", "state.json"), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := Load(dir, "remote-a")
	if len(s.Files) != 0 {
		t.Errorf("expected fresh state for a corrupt file, got %d files", len(s.Files))
	}
}

func TestUpToDate(t *testing.T) {
	dir := t.TempDir()
	s := New("r")
	info := writeAt(t, filepath.Join(dir, "f.txt"), time.Now(), 5)

	if s.UpToDate("f.txt", info) {
		t.Error("expected not up to date before Record")
	}
	s.Record("f.txt", info)
	if !s.UpToDate("f.txt", info) {
		t.Error("expected up to date after Record")
	}

	changed := writeAt(t, filepath.Join(dir, "f.txt"), time.Now().Add(time.Hour), 6)
	if s.UpToDate("f.txt", changed) {
		t.Error("expected stale after mtime/size change")
	}
}

func TestRemove(t *testing.T) {
	dir := t.TempDir()
	s := New("r")
	info := writeAt(t, filepath.Join(dir, "f.txt"), time.Now(), 3)
	s.Record("f.txt", info)
	s.Remove("f.txt")
	if s.UpToDate("f.txt", info) {
		t.Error("expected removed entry to no longer be up to date")
	}
}
