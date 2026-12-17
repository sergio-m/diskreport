package model

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Load reads a snapshot from a JSON file.
func Load(path string) (*Snapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%s: not a diskreport snapshot: %w", path, err)
	}
	if s.Tree == nil {
		return nil, fmt.Errorf("%s: snapshot has no tree", path)
	}
	if s.Version > FormatVersion {
		return nil, fmt.Errorf("%s: snapshot format v%d is newer than this build (v%d)", path, s.Version, FormatVersion)
	}
	return &s, nil
}

// Save writes a snapshot as indented JSON. A path of "-" writes to stdout.
func Save(path string, s *Snapshot) error {
	if path == "-" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", " ")
		return enc.Encode(s)
	}
	data, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".diskreport-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
