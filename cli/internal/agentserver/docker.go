package agentserver

// Port of langgraph_cli/docker.py: what the installed Docker can do, the
// Compose file for running a server locally, and building an image.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const defaultPostgresURI = "postgres://postgres:postgres@langgraph-postgres:5432/postgres?sslmode=disable"

// DockerCapabilities is what the installed Docker and Compose support.
type DockerCapabilities struct {
	DockerVersion  [3]int
	ComposeVersion [3]int
	// HealthcheckStartInterval is healthcheck.start_interval, in Docker 25
	// and later.
	HealthcheckStartInterval bool
	// ComposeType is "plugin" for `docker compose` and "standalone" for
	// docker-compose.
	ComposeType string
}

// parseDockerVersion reads "v25.0.3", "25.0" or "2.24.5-desktop.1+build".
func parseDockerVersion(version string) ([3]int, error) {
	parts := strings.SplitN(version, ".", 3)
	for len(parts) < 3 {
		parts = append(parts, "0")
	}
	parts[0] = strings.TrimLeft(parts[0], "v")
	parts[2], _, _ = strings.Cut(parts[2], "-")
	parts[2], _, _ = strings.Cut(parts[2], "+")
	var parsed [3]int
	for i, part := range parts {
		number, ok := parsePyInt(part)
		if !ok {
			return parsed, fmt.Errorf("invalid literal for int() with base 10: %s", pyRepr(part))
		}
		parsed[i] = number
	}
	return parsed, nil
}

func onPath(program string) bool {
	_, err := exec.LookPath(program)
	return err == nil
}

// CanBuildLocally reports whether this machine can build an image for a
// deployment, and why not when it cannot: Docker must be installed and
// running, and off x86_64 Buildx is needed to build for linux/amd64.
func CanBuildLocally(ctx context.Context) (bool, string) {
	if !onPath("docker") {
		return false, "Docker is required but not installed.\n" +
			"Install Docker Desktop: https://docs.docker.com/get-docker/"
	}
	run := func(args ...string) (bool, error) {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		err := exec.CommandContext(ctx, "docker", args...).Run()
		if _, exited := errors.AsType[*exec.ExitError](err); exited && ctx.Err() == nil {
			return false, nil
		}
		return err == nil, err
	}
	ok, err := run("info")
	if err != nil {
		return false, "Unable to verify local Docker build support."
	}
	if !ok {
		return false, "Docker is installed but not running.\nStart Docker and try again."
	}
	if machine := pythonMachine(); machine != "x86_64" {
		ok, err := run("buildx", "version")
		if err != nil {
			return false, "Unable to verify local Docker build support."
		}
		if !ok {
			return false, "Docker Buildx is required but not installed.\n" +
				"Your machine architecture (" + machine +
				") requires Buildx to cross-compile images for linux/amd64.\n" +
				"Install Buildx: https://docs.docker.com/build/install-buildx/"
		}
	}
	return true, ""
}

// pythonMachine is platform.machine() for the architectures Go builds for.
func pythonMachine() string {
	switch runtime.GOARCH {
	case "amd64":
		if runtime.GOOS == "windows" {
			return "AMD64"
		}
		return "x86_64"
	case "arm64":
		if runtime.GOOS == "linux" {
			return "aarch64"
		}
		return "arm64"
	}
	return runtime.GOARCH
}

// CheckCapabilities asks the installed Docker what it supports. It fails
// with a usage error when Docker or Compose is missing or not running.
func CheckCapabilities(ctx context.Context, runner *Runner) (DockerCapabilities, error) {
	if !onPath("docker") {
		return DockerCapabilities{}, usageErrorf("Docker not installed")
	}
	stdout, _, err := runner.Exec(ctx, ExecOptions{}, "docker", "info", "-f", "{{json .}}")
	if ctx.Err() != nil {
		return DockerCapabilities{}, ctx.Err()
	}
	var info *Object
	if err == nil {
		value, parseErr := ParseJSON(stdout)
		info, _ = value.(*Object)
		err = parseErr
	}
	if err != nil || info == nil {
		return DockerCapabilities{}, usageErrorf("Docker not installed or not running")
	}
	serverVersion, _ := info.Value("ServerVersion").(string)
	if serverVersion == "" {
		return DockerCapabilities{}, usageErrorf("Docker not running")
	}

	capabilities := DockerCapabilities{ComposeType: "plugin"}
	composeVersion := ""
	clientInfo, _ := info.Value("ClientInfo").(*Object)
	plugins, _ := clientInfo.Value("Plugins").([]any)
	for _, plugin := range plugins {
		if object, _ := plugin.(*Object); object.Value("Name") == "compose" {
			composeVersion, _ = object.Value("Version").(string)
			break
		}
	}
	if composeVersion == "" {
		if !onPath("docker-compose") {
			return DockerCapabilities{}, usageErrorf("Docker Compose not installed")
		}
		composeVersion, _, err = runner.Exec(ctx, ExecOptions{}, "docker-compose", "--version", "--short")
		if err != nil {
			return DockerCapabilities{}, err
		}
		capabilities.ComposeType = "standalone"
	}

	if capabilities.DockerVersion, err = parseDockerVersion(serverVersion); err != nil {
		return DockerCapabilities{}, err
	}
	if capabilities.ComposeVersion, err = parseDockerVersion(strings.TrimSpace(composeVersion)); err != nil {
		return DockerCapabilities{}, err
	}
	capabilities.HealthcheckStartInterval = slices.Compare(capabilities.DockerVersion[:], []int{25, 0, 0}) >= 0
	return capabilities, nil
}

// object builds an *Object from alternating keys and values.
func object(pairs ...any) *Object {
	out := NewObject()
	for i := 0; i < len(pairs); i += 2 {
		out.Set(pairs[i].(string), pairs[i+1])
	}
	return out
}

// DictToYAML is dict_to_yaml: a Compose file written from nested objects,
// lists and scalars, four spaces to a level, with a blank line between the
// keys of the top two levels.
func DictToYAML(d *Object) string {
	return dictToYAML(d, 0)
}

func dictToYAML(d *Object, indent int) string {
	var out strings.Builder
	space := strings.Repeat("    ", indent)
	for i, key := range d.Keys() {
		if i >= 1 && indent < 2 {
			out.WriteString("\n")
		}
		switch value := d.Value(key).(type) {
		case *Object:
			out.WriteString(space + key + ":\n" + dictToYAML(value, indent+1))
		case []any:
			out.WriteString(space + key + ":\n")
			for _, item := range value {
				out.WriteString(space + "    - " + pyStr(item) + "\n")
			}
		default:
			out.WriteString(space + key + ": " + pyStr(value) + "\n")
		}
	}
	return out.String()
}

// ComposeFileOptions are compose_as_dict's keyword arguments.
type ComposeFileOptions struct {
	Port int
	// PostgresURI is a database that is already running. Without one the
	// Compose file starts Postgres itself.
	PostgresURI string
	// Image is an image that is already built, for the langgraph-api service.
	Image             string
	EngineRuntimeMode string
}

// ComposeAsDict is compose_as_dict: the Compose file for running a server
// with Redis and, unless a database is given, Postgres.
func ComposeAsDict(capabilities DockerCapabilities, opts ComposeFileOptions) *Object {
	includeDB := opts.PostgresURI == ""
	postgresURI := opts.PostgresURI
	if includeDB {
		postgresURI = defaultPostgresURI
	}

	services := object("langgraph-redis", object(
		"image", "redis:6",
		"healthcheck", object(
			"test", "redis-cli ping",
			"interval", "5s",
			"timeout", "1s",
			"retries", 5,
		),
	))
	if includeDB {
		healthcheck := object(
			"test", "pg_isready -U postgres",
			"start_period", "10s",
			"timeout", "1s",
			"retries", 5,
		)
		if capabilities.HealthcheckStartInterval {
			healthcheck.Set("interval", "60s")
			healthcheck.Set("start_interval", "1s")
		} else {
			healthcheck.Set("interval", "5s")
		}
		services.Set("langgraph-postgres", object(
			"image", "pgvector/pgvector:pg16",
			"ports", []any{`"5433:5432"`},
			"environment", object(
				"POSTGRES_DB", "postgres",
				"POSTGRES_USER", "postgres",
				"POSTGRES_PASSWORD", "postgres",
			),
			"command", []any{"postgres", "-c", "shared_preload_libraries=vector"},
			"volumes", []any{"langgraph-data:/var/lib/postgresql/data"},
			"healthcheck", healthcheck,
		))
	}

	environment := object(
		"REDIS_URI", "redis://langgraph-redis:6379",
		"POSTGRES_URI", postgresURI,
	)
	if opts.EngineRuntimeMode == "distributed" {
		environment.Set("N_JOBS_PER_WORKER", `"0"`)
	}
	dependsOn := object("langgraph-redis", object("condition", "service_healthy"))
	api := object(
		"ports", []any{`"` + strconv.Itoa(opts.Port) + `:8000"`},
		"depends_on", dependsOn,
		"environment", environment,
	)
	if opts.Image != "" {
		api.Set("image", opts.Image)
	}
	if includeDB {
		dependsOn.Set("langgraph-postgres", object("condition", "service_healthy"))
	}
	if capabilities.HealthcheckStartInterval {
		api.Set("healthcheck", object(
			"test", "python /api/healthcheck.py",
			"interval", "60s",
			"start_interval", "1s",
			"start_period", "60s",
		))
	}
	services.Set("langgraph-api", api)

	compose := NewObject()
	if includeDB {
		compose.Set("volumes", object("langgraph-data", object("driver", "local")))
	}
	compose.Set("services", services)
	return compose
}

// BuildOptions are build_docker_image's arguments.
type BuildOptions struct {
	BaseImage  string
	APIVersion string
	// Pull fetches the base image before building, so the build is on the
	// newest one.
	Pull bool
	Tag  string
	// Passthrough are extra arguments for `docker build`.
	Passthrough    []string
	InstallCommand string
	BuildCommand   string
	// DockerCommand replaces "docker build", and ExtraFlags go before
	// Passthrough.
	DockerCommand []string
	ExtraFlags    []string
	// Quiet runs docker without printing its command lines and output.
	Quiet bool
}

// BuildDockerImage is build_docker_image: it writes the Dockerfile for a
// validated config and gives it to `docker build` on stdin. setStatus is
// told what is happening.
func BuildDockerImage(ctx context.Context, runner *Runner, setStatus func(string), configPath string, config *Object, opts BuildOptions) error {
	verbose := !opts.Quiet
	if opts.Pull {
		image, err := dockerTag(config, opts.BaseImage, opts.APIVersion)
		if err != nil {
			return err
		}
		if _, _, err := runner.Exec(ctx, ExecOptions{Verbose: verbose}, "docker", "pull", image); err != nil {
			return err
		}
	}
	setStatus("Building...")

	// A JavaScript project given its own install or build command is built
	// from the working directory, a monorepo's root. Everything else is
	// built from the config's directory.
	buildContext := filepath.Dir(configPath)
	if isNodeOnly(config) && (opts.BuildCommand != "" || opts.InstallCommand != "") {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		buildContext = cwd
	}

	// The Dockerfile is written from a copy: writing it renames the config's
	// paths to the ones in the image.
	dockerfile, contexts, err := ConfigToDocker(configPath, config.Copy(), DockerOptions{
		BaseImage:      opts.BaseImage,
		APIVersion:     opts.APIVersion,
		InstallCommand: opts.InstallCommand,
		BuildCommand:   opts.BuildCommand,
		BuildContext:   buildContext,
	})
	if err != nil {
		return err
	}
	command := []string{"docker", "build"}
	if len(opts.DockerCommand) > 0 {
		command = opts.DockerCommand
	}
	args := append(slices.Clone(command[1:]), "-f", "-", "-t", opts.Tag)
	for _, context := range contexts {
		args = append(args, "--build-context", context.Name+"="+context.Path)
	}
	args = append(args, opts.ExtraFlags...)
	args = append(args, opts.Passthrough...)
	args = append(args, buildContext)
	_, _, err = runner.Exec(ctx, ExecOptions{Input: dockerfile, Verbose: verbose}, command[0], args...)
	return err
}
