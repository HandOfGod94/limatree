// Package config loads and writes the per-project limatree.yaml.
//
// The config is the shared recipe (like .clove.toml for Clove, but for a
// Lima golden VM): which base image to boot, VM sizing, and the shell steps
// that warm the golden image / set up each clone. It does NOT implement the
// copy — copy-on-write comes from `limactl clone` of the stopped golden disk.
package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// FileName is the project config file, searched from cwd upward.
const FileName = "limatree.yaml"

// StateDir is the project-local state directory (registry, generated files).
// It must be gitignored; see `limatree init`.
const StateDir = ".limatree"

// Config is the parsed limatree.yaml.
type Config struct {
	Project string `yaml:"project"`
	Repo    Repo   `yaml:"repo"`
	Lima    Lima   `yaml:"lima"`
	// Warm steps run once inside the golden VM while baking it.
	// They must be idempotent: per-clone provision (cloud-init) re-runs them.
	Warm []string `yaml:"warm,omitempty"`
	// Setup steps run inside each clone after first boot (e.g. git checkout).
	Setup []string `yaml:"setup,omitempty"`
}

type Repo struct {
	// GuestPath is where the repo lives *inside* the guest, on the instance
	// disk (never on a host mount — mounts are shared, not forked).
	GuestPath string `yaml:"guestPath"`
	// DefaultBranch is checked out in the golden image.
	DefaultBranch string `yaml:"defaultBranch,omitempty"`
}

type Lima struct {
	// Template is a Lima template name (e.g. "ubuntu", "alpine") or a path
	// to a lima.yaml. On macOS the default vmType is "vz".
	Template string `yaml:"template"`
	VMType   string `yaml:"vmType,omitempty"`
	CPUs     int    `yaml:"cpus,omitempty"`
	Memory   string `yaml:"memory,omitempty"` // e.g. "4GiB"
	Disk     string `yaml:"disk,omitempty"`   // e.g. "100GiB"
}

// Default returns a starter config for project name / guest path.
func Default(project, guestPath string) *Config {
	return &Config{
		Project: project,
		Repo:    Repo{GuestPath: guestPath, DefaultBranch: "main"},
		Lima: Lima{
			Template: "ubuntu",
			VMType:   "vz",
			CPUs:     4,
			Memory:   "4GiB",
			Disk:     "100GiB",
		},
		Warm: []string{
			"# TODO: install dependencies inside the golden VM, e.g.:",
			"# sudo apt-get install -y postgresql redis-server git",
			"# git clone <repo-url> " + guestPath + "  # on the instance disk, NOT a mount",
		},
	}
}

// Validate reports config problems. In particular, a golden disk only forks
// what is on it, so repo/services must not live on host mounts.
func (c *Config) Validate() error {
	if strings.TrimSpace(c.Project) == "" {
		return fmt.Errorf("config: project name is required")
	}
	if strings.TrimSpace(c.Lima.Template) == "" {
		return fmt.Errorf("config: lima.template is required (e.g. ubuntu, alpine)")
	}
	if strings.TrimSpace(c.Repo.GuestPath) == "" {
		return fmt.Errorf("config: repo.guestPath is required (path inside the guest, on the instance disk)")
	}
	return nil
}

func (c *Config) Marshal() ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	defer enc.Close()
	if err := enc.Encode(c); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Write writes cfg to path (0600 parent dirs 0755), refusing to overwrite.
func Write(path string, cfg *Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists (refusing to overwrite)", path)
	}
	data, err := cfg.Marshal()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Load reads and validates the config at path.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &cfg, nil
}

// Find locates limatree.yaml walking up from dir, returning its path and the
// directory containing it (the project root).
func Find(dir string) (path, root string, err error) {
	dir, err = filepath.Abs(dir)
	if err != nil {
		return "", "", err
	}
	for {
		candidate := filepath.Join(dir, FileName)
		if _, serr := os.Stat(candidate); serr == nil {
			return candidate, dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", fmt.Errorf("no %s found from %s upward (run `limatree init`)", FileName, dir)
		}
		dir = parent
	}
}

// GoldenInstance is the Lima instance name for the golden VM.
func (c *Config) GoldenInstance() string { return Sanitize(c.Project) + "-golden" }

// CloneInstance is the Lima instance name for clone name.
func (c *Config) CloneInstance(name string) string {
	return Sanitize(c.Project) + "-" + Sanitize(name)
}

// Sanitize makes s safe as (part of) a Lima instance name.
func Sanitize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_':
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "project"
	}
	return out
}
