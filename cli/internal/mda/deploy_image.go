package mda

// Port of crates/mda/src/deploy/image.rs: build and publish customer-managed
// Agent Server images.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/procutil"
	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
)

const digestPrefix = "@sha256:"

// imageSource is where a deployment's Agent Server image comes from.
type imageSource struct {
	// Push is the customer registry the image is built and pushed to; nil
	// when LangSmith builds the image from the uploaded source.
	Push *pushTarget
}

// pushTarget is a validated --push-to value.
type pushTarget struct {
	repository  string
	taggedImage string
}

type commandSpec struct {
	program string
	args    []string
}

// hostBuildsImagesEnv is set to `1` when the host backend builds images from
// the uploaded source even though it is served below /api-host, as the local
// stack in tools/local-stack does. `mda-local env` sets it.
const hostBuildsImagesEnv = "MDA_HOST_BUILDS_IMAGES"

// requiresExternalImage reports whether a deploy to hostURL must bring its
// own image.
func requiresExternalImage(hostURL string) bool {
	value, set := os.LookupEnv(hostBuildsImagesEnv)
	return requiresExternalImageWith(hostURL, value, set)
}

func requiresExternalImageWith(hostURL, hostBuildsImages string, set bool) bool {
	optedOut := false
	if set {
		switch strings.ToLower(strings.TrimSpace(hostBuildsImages)) {
		case "1", "true":
			optedOut = true
		}
	}
	return !optedOut && projectauth.IsSelfHostedHostBackendURL(hostURL)
}

// selectImageSource picks the image source from --push-to (nil when the flag
// was not given).
func selectImageSource(selfHosted bool, pushTo *string) (imageSource, error) {
	switch {
	case pushTo != nil && selfHosted:
		target, err := parsePushTarget(*pushTo)
		if err != nil {
			return imageSource{}, err
		}
		return imageSource{Push: &target}, nil
	case pushTo != nil:
		return imageSource{}, errors.New("--push-to is only supported for self-hosted LangSmith deployments")
	case selfHosted:
		return imageSource{}, errors.New("self-hosted LangSmith requires a customer-managed image; pass --push-to <repository[:tag]>")
	}
	return imageSource{}, nil
}

func parsePushTarget(value string) (pushTarget, error) {
	value = strings.TrimSpace(value)
	if strings.Contains(value, "@") || len(value) > 255 {
		return pushTarget{}, errors.New("--push-to must be a Docker repository with an optional tag, such as registry.example.com/team/agent:latest")
	}

	repository, taggedImage, tag := value, value+":latest", ""
	separator := strings.LastIndex(value, ":")
	hasTag := separator >= 0 && separator > strings.LastIndex(value, "/")
	if hasTag {
		repository, taggedImage, tag = value[:separator], value, value[separator+1:]
	}
	if !validRepository(repository) || (hasTag && !validTag(tag)) {
		return pushTarget{}, errors.New("--push-to must be a valid Docker repository with an optional tag")
	}
	return pushTarget{repository: repository, taggedImage: taggedImage}, nil
}

func isASCIIAlphanumeric(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func validRepository(value string) bool {
	if value == "" || strings.Contains(value, "//") {
		return false
	}
	for i := 0; i < len(value); i++ {
		b := value[i]
		if (b < 'a' || b > 'z') && (b < '0' || b > '9') && !strings.ContainsRune("._-/:", rune(b)) {
			return false
		}
	}
	// A colon is a registry port, so only before the last slash.
	name := value[strings.LastIndex(value, "/")+1:]
	return !strings.Contains(name, ":") && isASCIIAlphanumeric(value[0]) && isASCIIAlphanumeric(value[len(value)-1])
}

func validTag(value string) bool {
	if value == "" || len(value) > 128 || value[0] == '.' || value[0] == '-' {
		return false
	}
	for i := 0; i < len(value); i++ {
		if b := value[i]; !isASCIIAlphanumeric(b) && b != '_' && b != '.' && b != '-' {
			return false
		}
	}
	return true
}

// buildAndPush builds the Agent Server image from buildDir with the
// language's LangGraph CLI, pushes it, and returns its immutable
// `repository@sha256:…` reference.
func buildAndPush(ctx context.Context, language Language, buildDir string, target pushTarget) (string, error) {
	if _, err := runImageCommand(ctx, buildCommandForArch(language, target, runtime.GOARCH), buildDir, "build the Agent Server image"); err != nil {
		return "", err
	}
	push := commandSpec{program: "docker", args: []string{"push", target.taggedImage}}
	if _, err := runImageCommand(ctx, push, buildDir, "push the Agent Server image"); err != nil {
		return "", err
	}
	inspect := commandSpec{program: "docker", args: []string{"image", "inspect", "--format", "{{json .RepoDigests}}", target.taggedImage}}
	output, err := runImageCommand(ctx, inspect, buildDir, "inspect the pushed Agent Server image")
	if err != nil {
		return "", err
	}
	return resolvePushedDigest(target, output.Stdout)
}

// buildCommandForArch is the image build command on a GOARCH. Agent Servers
// run on linux/amd64, so any other machine cross-builds.
func buildCommandForArch(language Language, target pushTarget, arch string) commandSpec {
	var spec commandSpec
	if language == Python {
		dep := pythonLocalDev[0]
		spec = commandSpec{program: "uv", args: []string{"run", "--no-project", "--with", dep.Name + dep.Version, "langgraph", "build", "-t", target.taggedImage}}
	} else {
		dep := typescriptLocalDev[0]
		spec = commandSpec{program: "npx", args: []string{"--yes", dep.Name + "@" + dep.Version, "build", "-t", target.taggedImage}}
	}
	if arch != "amd64" {
		spec.args = append(spec.args, "--platform", "linux/amd64")
	}
	return spec
}

func runImageCommand(ctx context.Context, spec commandSpec, cwd, action string) (procutil.Output, error) {
	program := spec.program
	if program == "npx" {
		program = npxProgram()
	}
	output, err := procutil.OutputOf(ctx, cwd, nil, program, spec.args...)
	if err != nil {
		return output, fmt.Errorf("failed to %s: could not run %s: %w", action, spec.program, err)
	}
	if !output.Success() {
		return output, childFailed(output.Stderr, "failed to "+action)
	}
	return output, nil
}

func resolvePushedDigest(target pushTarget, stdout []byte) (string, error) {
	var digests []string
	if err := json.Unmarshal(stdout, &digests); err != nil {
		return "", fmt.Errorf("docker returned an invalid image digest list: %w", err)
	}
	prefix := target.repository + digestPrefix
	for _, digest := range digests {
		if strings.HasPrefix(digest, prefix) {
			return validateImageURI(digest)
		}
	}
	return "", fmt.Errorf("pushed image has no digest for %s", target.repository)
}

func validateImageURI(value string) (string, error) {
	invalid := errors.New("pushed image did not resolve to an immutable sha256 digest")
	separator := strings.LastIndex(value, digestPrefix)
	if separator < 0 {
		return "", invalid
	}
	repository, digest := value[:separator], value[separator+len(digestPrefix):]
	if repository == "" || strings.Contains(repository, "@") || len(digest) != 64 {
		return "", invalid
	}
	for i := 0; i < len(digest); i++ {
		if b := digest[i]; (b < '0' || b > '9') && (b < 'a' || b > 'f') && (b < 'A' || b > 'F') {
			return "", invalid
		}
	}
	return value, nil
}
