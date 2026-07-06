package state

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const dir = ".shtl"
const filename = "state.json"

type FileRecord struct {
	MtimeNano int64 `json:"mtime_ns"`
	Size      int64 `json:"size"`
}

type State struct {
	Remote string                `json:"remote"`
	Files  map[string]FileRecord `json:"files"`
}

func New(remote string) *State {
	return &State{Remote: remote, Files: make(map[string]FileRecord)}
}

func Load(localDir, remote string) *State {
	s := &State{Remote: remote, Files: make(map[string]FileRecord)}

	data, err := os.ReadFile(filepath.Join(localDir, dir, filename))
	if err != nil {
		return s
	}

	var persisted State
	if err := json.Unmarshal(data, &persisted); err != nil || persisted.Remote != remote {
		return s
	}

	s.Files = persisted.Files
	return s
}

func (s *State) Save(localDir string) error {
	stateDir := filepath.Join(localDir, dir)
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return err
	}

	data, err := json.Marshal(s)
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(stateDir, filename), data, 0o644)
}

func (s *State) UpToDate(rel string, info os.FileInfo) bool {
	rec, ok := s.Files[rel]
	if !ok {
		return false
	}
	return rec.MtimeNano == info.ModTime().UnixNano() && rec.Size == info.Size()
}

func (s *State) Record(rel string, info os.FileInfo) {
	s.Files[rel] = FileRecord{
		MtimeNano: info.ModTime().UnixNano(),
		Size:      info.Size(),
	}
}

func (s *State) Remove(rel string) {
	delete(s.Files, rel)
}
