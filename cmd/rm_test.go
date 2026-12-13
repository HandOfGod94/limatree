package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRegistryFileForRmTest(t *testing.T, projectDirectoryPath string, registryFileContent string) string {
	t.Helper()
	registryFilePath := filepath.Join(projectDirectoryPath, ".limatree", "registry.json")
	writeFileForSetupTest(t, registryFilePath, registryFileContent)
	return registryFilePath
}

func readRegistryWorkspacesForRmTest(t *testing.T, registryFilePath string) map[string]workspaceRegistryEntry {
	t.Helper()
	registryFileContent, err := os.ReadFile(registryFilePath)
	if err != nil {
		t.Fatalf("read registry file: %v", err)
	}
	var registryFromFile workspaceRegistryFileContent
	if err := json.Unmarshal(registryFileContent, &registryFromFile); err != nil {
		t.Fatalf("registry file did not parse: %v (%s)", err, registryFileContent)
	}
	return registryFromFile.Workspaces
}

const registryWithFeatLoginForRmTest = "{\"workspaces\":{\"feat-login\":{\"instanceName\":\"myapp-feat-login\",\"source\":\"myapp-base\",\"createdAt\":\"2026-12-14T00:00:00Z\"},\"keep-me\":{\"instanceName\":\"myapp-keep-me\",\"source\":\"myapp-base\",\"createdAt\":\"2026-12-14T00:00:00Z\"}}}\n"

func TestRmCommandWithForceDeletesStoppedWorkspaceAndRemovesRegistryEntry(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	registryFilePath := writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-base\",\"status\":\"Stopped\"}\n{\"name\":\"myapp-feat-login\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)
	rmForceFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "rm", "feat-login", "--force"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("rm --force failed: %v (output: %s)", err, stdoutBuffer.String())
	}

	limactlCalls := readLimactlCallsFileForSetupTest(t, limactlCallsFilePath)
	if !strings.Contains(limactlCalls, "delete ") || !strings.Contains(limactlCalls, "myapp-feat-login") {
		t.Errorf("fake limactl calls do not contain deleting myapp-feat-login:\n%s", limactlCalls)
	}
	if strings.Contains(limactlCalls, "stop myapp-feat-login") {
		t.Errorf("rm stopped an already-stopped workspace:\n%s", limactlCalls)
	}
	workspacesInRegistry := readRegistryWorkspacesForRmTest(t, registryFilePath)
	if _, removedWorkspaceStillPresent := workspacesInRegistry["feat-login"]; removedWorkspaceStillPresent {
		t.Errorf("registry still records removed workspace feat-login: %v", workspacesInRegistry)
	}
	if _, keptWorkspacePresent := workspacesInRegistry["keep-me"]; !keptWorkspacePresent {
		t.Errorf("registry lost unrelated workspace keep-me: %v", workspacesInRegistry)
	}
	if !strings.Contains(stdoutBuffer.String(), "feat-login") {
		t.Errorf("rm output does not name the removed workspace:\n%s", stdoutBuffer.String())
	}
}

func TestRmCommandWithoutForceRefusesToDeleteWorkspace(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	registryFilePath := writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-feat-login\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)
	rmForceFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "rm", "feat-login"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("rm without --force succeeded, want refusal (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "--force") {
		t.Errorf("refusal does not name --force: %v", err)
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "delete ") {
		t.Errorf("rm deleted a workspace without --force")
	}
	if _, stillPresent := readRegistryWorkspacesForRmTest(t, registryFilePath)["feat-login"]; !stillPresent {
		t.Errorf("rm without --force removed the registry entry")
	}
}

func TestRmCommandWithForceStopsRunningWorkspaceBeforeDeleting(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-feat-login\",\"status\":\"Running\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)
	rmForceFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "rm", "feat-login", "--force"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("rm --force on a running workspace failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	limactlCalls := readLimactlCallsFileForSetupTest(t, limactlCallsFilePath)
	stopCallIndex := strings.Index(limactlCalls, "stop myapp-feat-login")
	deleteCallIndex := strings.Index(limactlCalls, "delete ")
	if stopCallIndex < 0 {
		t.Fatalf("rm --force did not stop the running workspace first:\n%s", limactlCalls)
	}
	if deleteCallIndex < 0 || deleteCallIndex < stopCallIndex {
		t.Errorf("rm --force must stop before deleting:\n%s", limactlCalls)
	}
}

func TestRmCommandRefusesUnknownWorkspace(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-feat-login\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)
	rmForceFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "rm", "no-such-workspace", "--force"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("rm succeeded for an unknown workspace (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "no-such-workspace") {
		t.Errorf("refusal does not name the unknown workspace: %v", err)
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "delete ") {
		t.Errorf("rm deleted something for an unknown workspace")
	}
}

func TestRmCommandRefusesReservedBaseWorkspaceName(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-base\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)
	rmForceFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "rm", "base", "--force"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("rm succeeded with reserved workspace name base (output: %s)", stdoutBuffer.String())
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "delete ") {
		t.Errorf("rm deleted something for the reserved name base")
	}
}

func TestRmCommandRemovesStaleRegistryEntryWhenLimaInstanceIsGone(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	registryFilePath := writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, filepath.Join(t.TempDir(), "limactl-list.json"))
	rmForceFlagValue = false

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "rm", "feat-login", "--force"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("rm --force on a stale registry entry failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "delete ") {
		t.Errorf("rm called limactl delete for an instance that no longer exists")
	}
	if _, stillPresent := readRegistryWorkspacesForRmTest(t, registryFilePath)["feat-login"]; stillPresent {
		t.Errorf("stale registry entry for feat-login was not removed")
	}
}
