package cmd

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestVersionCommandPrintsDefaultVersion(t *testing.T) {
	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForBakeTest([]string{"version"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("version failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	if got := stdoutBuffer.String(); got != "limatree dev\n" {
		t.Fatalf("version output = %q, want %q", got, "limatree dev\n")
	}
}

func TestVersionCommandDoesNotReadLimatreeConfigFile(t *testing.T) {
	missingConfigFilePath := filepath.Join(t.TempDir(), "missing-limatree.yaml")
	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForBakeTest([]string{"--config", missingConfigFilePath, "version"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("version with missing --config failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	if got := stdoutBuffer.String(); got != "limatree dev\n" {
		t.Fatalf("version output = %q, want %q", got, "limatree dev\n")
	}
}

func TestVersionCommandRejectsUnexpectedArguments(t *testing.T) {
	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForBakeTest([]string{"version", "extra"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("version with extra argument succeeded (output: %s), want error", stdoutBuffer.String())
	}
}

func TestVersionCommandPrintsConfiguredVersion(t *testing.T) {
	previousVersion := Version
	Version = "1.2.3"
	t.Cleanup(func() {
		Version = previousVersion
	})

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForBakeTest([]string{"version"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("version failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	if got := stdoutBuffer.String(); got != "limatree 1.2.3\n" {
		t.Fatalf("version output = %q, want %q", got, "limatree 1.2.3\n")
	}
}
