package cmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestShellCommandWithCommandPassesCommandThroughToLimactlShell(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-feat-login\",\"status\":\"Running\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "shell", "feat-login", "--", "ls", "-la", "~/workspace"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("shell with command failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	limactlCalls := readLimactlCallsFileForSetupTest(t, limactlCallsFilePath)
	if !strings.Contains(limactlCalls, "shell --start myapp-feat-login ls -la ~/workspace") {
		t.Errorf("fake limactl calls do not contain the passthrough shell command:\n%s", limactlCalls)
	}
}

func TestShellCommandWithoutCommandOpensInteractiveShellInWorkspace(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-feat-login\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "shell", "feat-login"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("shell without command failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	limactlCalls := readLimactlCallsFileForSetupTest(t, limactlCallsFilePath)
	if !strings.Contains(limactlCalls, "shell --start myapp-feat-login") {
		t.Errorf("fake limactl calls do not contain starting a shell in myapp-feat-login:\n%s", limactlCalls)
	}
}

func TestShellCommandRefusesUnregisteredWorkspace(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-feat-login\",\"status\":\"Running\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "shell", "no-such-workspace", "--", "ls"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("shell succeeded for an unregistered workspace (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "no-such-workspace") {
		t.Errorf("refusal does not name the unregistered workspace: %v", err)
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "shell ") {
		t.Errorf("shell called limactl shell for an unregistered workspace")
	}
}

func TestShellCommandRefusesReservedBaseWorkspaceName(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-base\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "shell", "base"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("shell succeeded with reserved workspace name base (output: %s)", stdoutBuffer.String())
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "shell ") {
		t.Errorf("shell called limactl shell for the reserved name base")
	}
}
