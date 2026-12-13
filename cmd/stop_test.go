package cmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestStopCommandStopsRegisteredRunningWorkspace(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-feat-login\",\"status\":\"Running\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "stop", "feat-login"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("stop failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	limactlCalls := readLimactlCallsFileForSetupTest(t, limactlCallsFilePath)
	if !strings.Contains(limactlCalls, "stop myapp-feat-login") {
		t.Errorf("fake limactl calls do not contain stopping myapp-feat-login:\n%s", limactlCalls)
	}
	if !strings.Contains(stdoutBuffer.String(), "myapp-feat-login") {
		t.Errorf("stop output does not name the workspace instance:\n%s", stdoutBuffer.String())
	}
}

func TestStopCommandRefusesAlreadyStoppedWorkspace(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-feat-login\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "stop", "feat-login"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("stop succeeded on an already-stopped workspace, want refusal (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "already") {
		t.Errorf("refusal does not say the workspace is already stopped: %v", err)
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "stop myapp-feat-login") {
		t.Errorf("stop called limactl stop on an already-stopped workspace")
	}
}

func TestStopCommandRefusesUnregisteredWorkspace(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-feat-login\",\"status\":\"Running\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "stop", "no-such-workspace"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("stop succeeded for an unregistered workspace (output: %s)", stdoutBuffer.String())
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "stop ") {
		t.Errorf("stop called limactl stop for an unregistered workspace")
	}
}
