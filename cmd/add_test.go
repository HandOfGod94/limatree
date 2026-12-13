package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeLimaListJSONFileForAddTest(t *testing.T, limaListJSONFilePath string, limaListJSONContent string) {
	t.Helper()
	writeFileForSetupTest(t, limaListJSONFilePath, limaListJSONContent)
}

func TestAddCommandClonesBaseInstanceAndRecordsWorkspaceInRegistry(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeLimaListJSONFileForAddTest(t, limaListJSONFilePath, "{\"name\":\"myapp-base\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)
	noStartFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "add", "feat-login"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("add failed: %v (output: %s)", err, stdoutBuffer.String())
	}

	limactlCalls := readLimactlCallsFileForSetupTest(t, limactlCallsFilePath)
	for _, expectedLimactlCall := range []string{
		"clone myapp-base myapp-feat-login",
		"--mount-none",
		"--start",
	} {
		if !strings.Contains(limactlCalls, expectedLimactlCall) {
			t.Errorf("fake limactl calls do not contain %q:\n%s", expectedLimactlCall, limactlCalls)
		}
	}
	if !strings.Contains(stdoutBuffer.String(), "myapp-feat-login") {
		t.Errorf("add output does not name the workspace instance:\n%s", stdoutBuffer.String())
	}

	registryFileContent, err := os.ReadFile(filepath.Join(projectDirectoryPath, ".limatree", "registry.json"))
	if err != nil {
		t.Fatalf("registry file was not written: %v", err)
	}
	var registryFromFile struct {
		Workspaces map[string]struct {
			InstanceName string `json:"instanceName"`
			Source       string `json:"source"`
		} `json:"workspaces"`
	}
	if err := json.Unmarshal(registryFileContent, &registryFromFile); err != nil {
		t.Fatalf("registry file did not parse: %v (%s)", err, registryFileContent)
	}
	workspaceEntry, workspaceRecorded := registryFromFile.Workspaces["feat-login"]
	if !workspaceRecorded {
		t.Fatalf("registry does not record workspace feat-login: %s", registryFileContent)
	}
	if workspaceEntry.InstanceName != "myapp-feat-login" {
		t.Errorf("registry instanceName = %q, want %q", workspaceEntry.InstanceName, "myapp-feat-login")
	}
	if workspaceEntry.Source != "myapp-base" {
		t.Errorf("registry source = %q, want %q", workspaceEntry.Source, "myapp-base")
	}
}

func TestAddCommandWithNoStartFlagClonesWithoutStarting(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeLimaListJSONFileForAddTest(t, limaListJSONFilePath, "{\"name\":\"myapp-base\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)
	noStartFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "add", "feat-login", "--no-start"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("add --no-start failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	limactlCalls := readLimactlCallsFileForSetupTest(t, limactlCallsFilePath)
	if !strings.Contains(limactlCalls, "clone myapp-base myapp-feat-login") {
		t.Errorf("fake limactl calls do not contain the clone:\n%s", limactlCalls)
	}
	if strings.Contains(limactlCalls, "--start") {
		t.Errorf("add --no-start still passed --start to limactl clone:\n%s", limactlCalls)
	}
}

func TestAddCommandRefusesWhenBaseInstanceIsMissing(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, filepath.Join(t.TempDir(), "limactl-list.json"))
	noStartFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "add", "feat-login"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("add succeeded without a base instance, want refusal (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "myapp-base") || !strings.Contains(err.Error(), "limatree setup") {
		t.Errorf("refusal does not name the missing base and the setup command: %v", err)
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "clone ") {
		t.Errorf("add cloned despite the missing base instance")
	}
}

func TestAddCommandRefusesWhenBaseInstanceIsRunning(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeLimaListJSONFileForAddTest(t, limaListJSONFilePath, "{\"name\":\"myapp-base\",\"status\":\"Running\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)
	noStartFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "add", "feat-login"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("add succeeded with a running base, want refusal (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "myapp-base") || !strings.Contains(err.Error(), "stop") {
		t.Errorf("refusal does not name the running base and stopping it: %v", err)
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "clone ") {
		t.Errorf("add cloned from a running base instance")
	}
}

func TestAddCommandRefusesWhenWorkspaceInstanceAlreadyExists(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeLimaListJSONFileForAddTest(t, limaListJSONFilePath, "{\"name\":\"myapp-base\",\"status\":\"Stopped\"}\n{\"name\":\"myapp-feat-login\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)
	noStartFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "add", "feat-login"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("add succeeded with an existing workspace instance, want refusal (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "myapp-feat-login") {
		t.Errorf("refusal does not name the existing workspace instance: %v", err)
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "clone ") {
		t.Errorf("add cloned over an existing workspace instance")
	}
}

func TestAddCommandRefusesReservedBaseWorkspaceName(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeLimaListJSONFileForAddTest(t, limaListJSONFilePath, "{\"name\":\"myapp-base\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)
	noStartFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "add", "base"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("add succeeded with reserved workspace name base (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "base") {
		t.Errorf("refusal does not name the reserved workspace name: %v", err)
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "clone ") {
		t.Errorf("add cloned with the reserved workspace name base")
	}
}

func TestAddCommandRefusesInvalidWorkspaceName(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeLimaListJSONFileForAddTest(t, limaListJSONFilePath, "{\"name\":\"myapp-base\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)
	noStartFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "add", "Feat Login"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("add succeeded with invalid workspace name (output: %s)", stdoutBuffer.String())
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "clone ") {
		t.Errorf("add cloned with an invalid workspace name")
	}
}

func TestAddCommandInjectsWarmScriptsIntoCloneProvision(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\nworkdir: ~/workspace\nwarm: |\n  echo top-warm-ran > /tmp/top-warm-ran\nrepos:\n  - source: .\n    destination: myapp\n    ref: HEAD\n    warm: |\n      repo-warm-marker\n")
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeLimaListJSONFileForAddTest(t, limaListJSONFilePath, "{\"name\":\"myapp-base\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)
	noStartFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "add", "feat-login"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("add with warm failed: %v (output: %s)", err, stdoutBuffer.String())
	}

	limactlCalls := readLimactlCallsFileForSetupTest(t, limactlCallsFilePath)
	for _, expectedLimactlCall := range []string{
		"--set",
		".provision +=",
		"echo top-warm-ran > /tmp/top-warm-ran",
		"repo-warm-marker",
		"cd \\\"$HOME/workspace/myapp\\\"",
	} {
		if !strings.Contains(limactlCalls, expectedLimactlCall) {
			t.Errorf("clone calls do not contain warm injection %q:\n%s", expectedLimactlCall, limactlCalls)
		}
	}
	if strings.Contains(limactlCalls, "\\u003e") {
		t.Errorf("warm provision script contains HTML-escaped redirection instead of literal >:\n%s", limactlCalls)
	}
	if strings.Index(limactlCalls, "echo top-warm-ran > /tmp/top-warm-ran") > strings.Index(limactlCalls, "repo-warm-marker") {
		t.Errorf("top-level warm must be injected before repo-level warm:\n%s", limactlCalls)
	}
}

func TestAddCommandWithoutWarmDoesNotInjectProvision(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeLimaListJSONFileForAddTest(t, limaListJSONFilePath, "{\"name\":\"myapp-base\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)
	noStartFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "add", "feat-login"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("add without warm failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "--set") {
		t.Errorf("add without warm passed --set to limactl clone")
	}
}
