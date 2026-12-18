package agentserver

// Port of the build command in langgraph_cli/cli.py.

import (
	"context"
	"io"
	"regexp"
	"strings"
)

// disallowedBuildCommandChars may not appear in --install-command or
// --build-command, which are written into the Dockerfile's RUN lines.
const disallowedBuildCommandChars = "\"`\\\n\r\x00\t|;$><"

// ampersandRuns finds every run of "&". A run of odd length holds an "&" that
// is not part of an "&&": chaining commands is allowed, running one in the
// background is not.
var ampersandRuns = regexp.MustCompile(`&+`)

// HasDisallowedBuildCommandContent reports whether a build or install
// command has characters or patterns that are refused.
func HasDisallowedBuildCommandContent(command string) bool {
	if strings.ContainsAny(command, disallowedBuildCommandChars) {
		return true
	}
	for _, run := range ampersandRuns.FindAllString(command, -1) {
		if len(run)%2 == 1 {
			return true
		}
	}
	return false
}

// BuildCommandOptions are the build command's arguments.
type BuildCommandOptions struct {
	ConfigPath        string
	Tag               string
	Pull              bool
	BaseImage         string
	APIVersion        string
	EngineRuntimeMode string
	InstallCommand    string
	BuildCommand      string
	// DockerBuildArgs are passed to `docker build` as they are.
	DockerBuildArgs []string
}

// RunBuild builds the Docker image for a langgraph.json.
func RunBuild(ctx context.Context, opts BuildCommandOptions, stdout, stderr io.Writer) error {
	configPath, err := ResolveConfigPath(opts.ConfigPath)
	if err != nil {
		return err
	}
	if opts.InstallCommand != "" && HasDisallowedBuildCommandContent(opts.InstallCommand) {
		return usageErrorf("install_command contains disallowed characters or patterns.")
	}
	if opts.BuildCommand != "" && HasDisallowedBuildCommandContent(opts.BuildCommand) {
		return usageErrorf("build_command contains disallowed characters or patterns.")
	}
	progress := StartProgress(stdout, stderr, "Pulling...")
	defer progress.Stop()
	if !onPath("docker") {
		return usageErrorf("Docker not installed")
	}
	config, err := ValidateConfigFile(configPath)
	if err != nil {
		return err
	}
	warnNonWolfiDistro(config, stdout)
	baseImage := opts.BaseImage
	if opts.EngineRuntimeMode == "distributed" && baseImage == "" {
		baseImage = DefaultBaseImage(config, opts.EngineRuntimeMode)
	}
	return BuildDockerImage(ctx, NewRunner(stdout, stderr), progress.Set, configPath, config, BuildOptions{
		BaseImage:      baseImage,
		APIVersion:     opts.APIVersion,
		Pull:           opts.Pull,
		Tag:            opts.Tag,
		Passthrough:    opts.DockerBuildArgs,
		InstallCommand: opts.InstallCommand,
		BuildCommand:   opts.BuildCommand,
	})
}
