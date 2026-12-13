package cmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartCommandStartsRegisteredStoppedWorkspace(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForBakeTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForBakeTest(t, limaListJSONFilePath, "{\"name\":\"myapp-feat-login\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForBakeTest(t, limactlCallsFilePath, limaListJSONFilePath)

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForBakeTest([]string{"--config", limatreeConfigFilePath, "start", "feat-login"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("start failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	limactlCalls := readLimactlCallsFileForBakeTest(t, limactlCallsFilePath)
	if !strings.Contains(limactlCalls, "start myapp-feat-login") {
		t.Errorf("fake limactl calls do not contain starting myapp-feat-login:\n%s", limactlCalls)
	}
	if !strings.Contains(stdoutBuffer.String(), "myapp-feat-login") {
		t.Errorf("start output does not name the workspace instance:\n%s", stdoutBuffer.String())
	}
}

func TestStartCommandRefusesAlreadyRunningWorkspace(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForBakeTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForBakeTest(t, limaListJSONFilePath, "{\"name\":\"myapp-feat-login\",\"status\":\"Running\"}\n")
	writeFakeLimactlExecutableForBakeTest(t, limactlCallsFilePath, limaListJSONFilePath)

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForBakeTest([]string{"--config", limatreeConfigFilePath, "start", "feat-login"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("start succeeded on a running workspace, want refusal (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "already") {
		t.Errorf("refusal does not say the workspace is already running: %v", err)
	}
	if strings.Contains(readLimactlCallsFileForBakeTest(t, limactlCallsFilePath), "start myapp-feat-login") {
		t.Errorf("start called limactl start on an already-running workspace")
	}
}

func TestStartCommandRefusesUnregisteredWorkspace(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForBakeTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForBakeTest(t, limaListJSONFilePath, "{\"name\":\"myapp-feat-login\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForBakeTest(t, limactlCallsFilePath, limaListJSONFilePath)

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForBakeTest([]string{"--config", limatreeConfigFilePath, "start", "no-such-workspace"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("start succeeded for an unregistered workspace (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "no-such-workspace") {
		t.Errorf("refusal does not name the unregistered workspace: %v", err)
	}
	if strings.Contains(readLimactlCallsFileForBakeTest(t, limactlCallsFilePath), "start ") {
		t.Errorf("start called limactl start for an unregistered workspace")
	}
}
