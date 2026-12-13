// Package registry persists which clone lives where.
//
// Lima knows instances exist; it does not know which branch each clone is
// for. That mapping (name -> branch, lima instance, timestamps) is ours,
// stored as JSON in <project>/.limatree/registry.json.
package registry

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Entry is one registered clone.
type Entry struct {
	Name         string    `json:"name"`
	Branch       string    `json:"branch,omitempty"`
	LimaInstance string    `json:"limaInstance"`
	Golden       string    `json:"golden,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

// Registry is the on-disk clone list.
type Registry struct {
	Clones []Entry `json:"clones"`
	path   string
}

// Path returns the registry file path for a project root.
func Path(projectRoot string) string {
	return filepath.Join(projectRoot, ".limatree", "registry.json")
}

// Load reads the registry at path; a missing file is an empty registry.
func Load(path string) (*Registry, error) {
	r := &Registry{path: path}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, r); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	r.path = path
	return r, nil
}

func (r *Registry) Save() error {
	if err := os.MkdirAll(filepath.Dir(r.path), 0o755); err != nil {
		return err
	}
	sort.Slice(r.Clones, func(i, j int) bool { return r.Clones[i].Name < r.Clones[j].Name })
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(r.path, append(data, '\n'), 0o644)
}

func (r *Registry) Get(name string) (Entry, bool) {
	for _, c := range r.Clones {
		if c.Name == name {
			return c, true
		}
	}
	return Entry{}, false
}

// Add registers (or replaces) a clone.
func (r *Registry) Add(e Entry) {
	e.CreatedAt = time.Now().UTC()
	for i, c := range r.Clones {
		if c.Name == e.Name {
			r.Clones[i] = e
			return
		}
	}
	r.Clones = append(r.Clones, e)
}

// Remove deletes a clone by name, reporting whether it existed.
func (r *Registry) Remove(name string) bool {
	for i, c := range r.Clones {
		if c.Name == name {
			r.Clones = append(r.Clones[:i], r.Clones[i+1:]...)
			return true
		}
	}
	return false
}
