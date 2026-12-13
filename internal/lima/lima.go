// Package lima is a thin wrapper around the `limactl` CLI.
//
// All copy-on-write, VM lifecycle, and cloud-init behaviour is Lima's.
// limatree only orchestrates: clone the stopped golden, start it, record
// which branch it is. Keep this package a faithful pass-through — no
// behaviour of our own belongs here.
package lima

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Instance is the subset of `limactl list --format json` we use.
type Instance struct {
	Name   string `json:"name"`
	Status string `json:"status"` // "Running", "Stopped", ...
	VMType string `json:"vmType,omitempty"`
	Arch   string `json:"arch,omitempty"`
	CPUs   int    `json:"cpus,omitempty"`
	Memory int64  `json:"memory,omitempty"`
	Disk   int64  `json:"disk,omitempty"`
}

// Available reports whether limactl is on PATH.
func Available() bool {
	_, err := exec.LookPath("limactl")
	return err == nil
}

// Version returns `limactl --version` output (first line).
func Version() (string, error) {
	out, err := exec.Command("limactl", "--version").Output()
	if err != nil {
		return "", err
	}
	line := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
	return line, nil
}

// List returns all Lima instances.
func List() ([]Instance, error) {
	out, err := exec.Command("limactl", "list", "--format", "json").Output()
	if err != nil {
		return nil, fmt.Errorf("limactl list: %w", err)
	}
	if len(bytes.TrimSpace(out)) == 0 {
		return nil, nil
	}
	var insts []Instance
	if err := json.Unmarshal(out, &insts); err != nil {
		return nil, fmt.Errorf("parse limactl list output: %w", err)
	}
	return insts, nil
}

// Get returns one instance by name.
func Get(name string) (*Instance, error) {
	insts, err := List()
	if err != nil {
		return nil, err
	}
	for i := range insts {
		if insts[i].Name == name {
			return &insts[i], nil
		}
	}
	return nil, fmt.Errorf("lima instance %q not found", name)
}

// RunCmd runs limactl with stdio attached (for interactive/long commands).
func RunCmd(args ...string) error {
	cmd := exec.Command("limactl", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("limactl %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// Clone forks a (stopped) instance: disk CoW via APFS clonefile on macOS.
func Clone(oldInst, newInst string, start bool) error {
	args := []string{"clone", "--mount-none", "-y", oldInst, newInst}
	if start {
		args = append(args, "--start")
	}
	return RunCmd(args...)
}

// Start, Stop and Delete are thin pass-throughs.
func Start(name string) error  { return RunCmd("start", name) }
func Stop(name string) error   { return RunCmd("stop", name) }
func Delete(name string) error { return RunCmd("delete", "--yes", name) }

// Shell opens an interactive shell (or runs args) inside the instance.
func Shell(name string, args ...string) error {
	return RunCmd(append([]string{"shell", "--start", name}, args...)...)
}
