package mda

// Port of the tests in crates/mda/src/deploy/image.rs.

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func mustPushTarget(t *testing.T, value string) pushTarget {
	t.Helper()
	target, err := parsePushTarget(value)
	if err != nil {
		t.Fatalf("parsePushTarget(%q): %v", value, err)
	}
	return target
}

func TestSelectImageSource(t *testing.T) {
	pushTo := "example.com/team/agent"
	if _, err := selectImageSource(true, nil); err == nil || !strings.Contains(err.Error(), "--push-to") {
		t.Errorf("self-hosted without --push-to: %v", err)
	}
	source, err := selectImageSource(false, nil)
	if err != nil || source.Push != nil {
		t.Errorf("cloud default = %+v, %v", source, err)
	}
	if _, err := selectImageSource(false, &pushTo); err == nil {
		t.Error("cloud accepted --push-to")
	}
	source, err = selectImageSource(true, &pushTo)
	if err != nil || source.Push == nil || source.Push.taggedImage != "example.com/team/agent:latest" {
		t.Errorf("self-hosted = %+v, %v", source, err)
	}
}

func TestRequiresExternalImage(t *testing.T) {
	t.Setenv(hostBuildsImagesEnv, "")
	if !requiresExternalImage("http://langsmith.localhost/api-host") {
		t.Error("an /api-host path did not identify a self-hosted deployment")
	}
	if requiresExternalImage("https://api.host.langchain.com") {
		t.Error("the cloud host required an external image")
	}
	const localStack = "http://localhost:21980/api-host"
	if !requiresExternalImageWith(localStack, "", false) {
		t.Error("the local stack host did not require an external image")
	}
	if requiresExternalImageWith(localStack, "1", true) {
		t.Error("the opt-out was ignored")
	}
	for _, value := range []string{"", "0", "false", "yes"} {
		if !requiresExternalImageWith(localStack, value, true) {
			t.Errorf("%q must not opt out", value)
		}
	}
}

func TestParsePushTarget(t *testing.T) {
	target := mustPushTarget(t, "localhost:5000/team/agent")
	if target.repository != "localhost:5000/team/agent" || target.taggedImage != "localhost:5000/team/agent:latest" {
		t.Errorf("default tag: %+v", target)
	}
	target = mustPushTarget(t, "registry.example/team/agent:preview")
	if target.repository != "registry.example/team/agent" || target.taggedImage != "registry.example/team/agent:preview" {
		t.Errorf("explicit tag: %+v", target)
	}
	for _, value := range []string{
		"example/agent@sha256:" + strings.Repeat("a", 64),
		"registry.example/Team/agent",
		"example/agent::tag",
		"example/agent:-tag",
	} {
		if _, err := parsePushTarget(value); err == nil {
			t.Errorf("accepted %s", value)
		}
	}
}

func TestBuildCommandsUseLanguageSpecificCLI(t *testing.T) {
	target := mustPushTarget(t, "example/agent:test")
	ts := buildCommandForArch(TypeScript, target, "amd64")
	if ts.program != "npx" || !slices.Equal(ts.args[len(ts.args)-3:], []string{"build", "-t", "example/agent:test"}) {
		t.Errorf("typescript = %+v", ts)
	}
	py := buildCommandForArch(Python, target, "amd64")
	want := []string{"run", "--no-project", "--with", "langgraph-cli[inmem]>=0.4.36", "langgraph", "build", "-t", "example/agent:test"}
	if py.program != "uv" || !reflect.DeepEqual(py.args, want) {
		t.Errorf("python = %+v", py)
	}
}

func TestNonAmd64BuildTargetsLinuxAmd64(t *testing.T) {
	command := buildCommandForArch(TypeScript, mustPushTarget(t, "example/agent:test"), "arm64")
	if !slices.Equal(command.args[len(command.args)-3:], []string{"example/agent:test", "--platform", "linux/amd64"}) {
		t.Errorf("args = %v", command.args)
	}
}

func TestDigestMustMatchRequestedRepository(t *testing.T) {
	target := mustPushTarget(t, "example/agent:preview")
	wanted := "example/agent@sha256:" + strings.Repeat("a", 64)
	other := "other/agent@sha256:" + strings.Repeat("b", 64)
	stdout, err := json.Marshal([]string{other, wanted})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := resolvePushedDigest(target, stdout); err != nil || got != wanted {
		t.Errorf("digest = %q, %v", got, err)
	}
	if _, err := resolvePushedDigest(target, []byte(`["other/agent@sha256:abc"]`)); err == nil || err.Error() != "pushed image has no digest for example/agent" {
		t.Errorf("err = %v", err)
	}
}
