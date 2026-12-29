package mda

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sandboxBoxTestLine(t *testing.T, box string, runtime AgentRuntime) (string, error) {
	t.Helper()
	root := t.TempDir()
	toml := "[tool.mda]\nruntime = \"sandbox\"\n\n[tool.mda.sandbox.box]\n" + box
	if err := os.WriteFile(filepath.Join(root, "pyproject.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	return sandboxBoxDockerfileLine(root, runtime)
}

func TestSandboxBoxBecomesTheImageLabelInTheAPISNamesAndBytes(t *testing.T) {
	line, err := sandboxBoxTestLine(t, "disk_gib = 64\nmemory_mib = 7936\nvcpus = 2\n", AgentRuntimeSandbox)
	if err != nil {
		t.Fatal(err)
	}
	want := `LABEL langsmith.deployment.sandbox-box='{"vcpus":2,"mem_bytes":8321499136,"fs_capacity_bytes":68719476736}'`
	if line != want {
		t.Fatalf("line = %s\nwant   %s", line, want)
	}
}

func TestSandboxBoxLeavesOutAbsentFields(t *testing.T) {
	line, err := sandboxBoxTestLine(t, "disk_gib = 2\n", AgentRuntimeSandbox)
	if err != nil {
		t.Fatal(err)
	}
	if want := `LABEL langsmith.deployment.sandbox-box='{"fs_capacity_bytes":2147483648}'`; line != want {
		t.Fatalf("line = %s", line)
	}
	line, err = sandboxBoxTestLine(t, "", AgentRuntimeSandbox)
	if err != nil || line != `LABEL langsmith.deployment.sandbox-box='{}'` {
		t.Fatalf("an empty section: line = %q, err = %v", line, err)
	}
}

func TestSandboxBoxNoSectionNoLabel(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "pyproject.toml"), []byte("[tool.mda]\nruntime = \"sandbox\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if line, err := sandboxBoxDockerfileLine(root, AgentRuntimeSandbox); err != nil || line != "" {
		t.Fatalf("line = %q, err = %v", line, err)
	}
}

func TestSandboxBoxIsRefusedOnAnAgentServer(t *testing.T) {
	_, err := sandboxBoxTestLine(t, "vcpus = 2\n", AgentRuntimeAgentServer)
	if err == nil || !strings.Contains(err.Error(), "this build is for an Agent Server") {
		t.Fatalf("err = %v", err)
	}
}

func TestSandboxBoxRefusesWhatItCannotSize(t *testing.T) {
	for box, want := range map[string]string{
		"vcpus = 0\n":                           "vcpus must be an integer from 1 to 16",
		"vcpus = 17\n":                          "vcpus must be an integer from 1 to 16",
		"vcpus = 2.0\n":                         "vcpus must be an integer from 1 to 16",
		"vcpus = \"2\"\n":                       "vcpus must be an integer from 1 to 16",
		"memory_mib = 1023\n":                   "memory_mib must be an integer from 1024 to 65536",
		"memory_mib = 65537\n":                  "memory_mib must be an integer from 1024 to 65536",
		"disk_gib = 641\n":                      "disk_gib must be an integer from 1 to 640",
		"disk_gib = true\n":                     "disk_gib must be an integer from 1 to 640",
		"vcpus = 1\nmemory_mib = 4097\n":        "memory_mib = 4097 must be 2048 to 4096 MiB per vCPU: with vcpus = 1, from 2048 to 4096",
		"vcpus = 4\nmemory_mib = 8191\n":        "memory_mib = 8191 must be 2048 to 4096 MiB per vCPU: with vcpus = 4, from 8192 to 16384",
		"memory_mib = 2049\n":                   "memory_mib = 2049 must be 2048 to 4096 MiB per vCPU: with vcpus = the default 0.5, from 1024 to 2048",
		"memory_gib = 8\n":                      "takes vcpus, memory_mib and disk_gib, not `memory_gib`",
		"vcpus = 2\n[tool.mda.sandbox.box.x]\n": "takes vcpus, memory_mib and disk_gib, not `x`",
	} {
		_, err := sandboxBoxTestLine(t, box, AgentRuntimeSandbox)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", box, err, want)
		}
	}
	for _, box := range []string{"vcpus = 2\nmemory_mib = 8192\n", "vcpus = 2\nmemory_mib = 4096\n", "memory_mib = 1024\n", "vcpus = 16\n",
		// Every form of TOML integer, as the Rust CLI's toml_edit reads them.
		"vcpus = 16\nmemory_mib = 65_536\n", "vcpus = 0x2\n", "vcpus = 0o20\n", "vcpus = 0b10\nmemory_mib = 0x1000\n", "vcpus = +2\n",
		"vcpus = 1\nmemory_mib = 4_096\n"} {
		if _, err := sandboxBoxTestLine(t, box, AgentRuntimeSandbox); err != nil {
			t.Errorf("%q is allowed: %v", box, err)
		}
	}
}
