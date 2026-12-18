package agentserver

// Port of the `deploy` command in langgraph_cli/deploy.py: the env and
// secrets it reads, the local and remote build runners, and the wait for the
// revision.

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	deploymentNameEnv   = "LANGSMITH_DEPLOYMENT_NAME"
	agentIDEnv          = "LANGSMITH_AGENT_ID"
	agentEnvironmentEnv = "LANGSMITH_AGENT_ENVIRONMENT"

	// defaultRegistryUsername is Artifact Registry's username for access
	// tokens. Control planes whose registry needs another return it.
	defaultRegistryUsername = "oauth2accesstoken"

	// uploadIdleTimeout is how long an upload may make no progress.
	uploadIdleTimeout = 300 * time.Second
	bytesPerMiB       = 1_048_576
	// gcsSizeRange is the byte range Cloud Storage signs into upload URLs, up
	// to the 200 MB archive limit.
	gcsSizeRange = "0,209715200"
)

// reservedEnvVars are the variables the host backend sets itself or refuses:
// they are not sent as secrets.
var reservedEnvVars = map[string]bool{}

func init() {
	for _, name := range []string{
		// LANGCHAIN_RESERVED_ENV_VARS in the host backend.
		"LANGCHAIN_TRACING_V2", "LANGSMITH_TRACING_V2", "LANGCHAIN_ENDPOINT", "LANGCHAIN_PROJECT",
		"LANGSMITH_PROJECT", "LANGSMITH_LANGGRAPH_GIT_REPO", "LANGGRAPH_GIT_REPO_PATH", "LANGCHAIN_API_KEY",
		"LANGSMITH_CONTROL_PLANE_API_KEY", "POSTGRES_URI", "POSTGRES_PASSWORD", "DATABASE_URI",
		"LANGSMITH_LANGGRAPH_GIT_REF", "LANGSMITH_LANGGRAPH_GIT_REF_SHA", "LANGGRAPH_AUTH_TYPE",
		"LANGSMITH_AUTH_ENDPOINT", "LANGSMITH_TENANT_ID", "LANGSMITH_AUTH_VERIFY_TENANT_ID",
		"LANGSMITH_HOST_PROJECT_ID", "LANGSMITH_HOST_PROJECT_NAME", "LANGSMITH_HOST_REVISION_ID", "LOG_JSON",
		"LOG_DICT_TRACEBACKS", "REDIS_URI", "LANGCHAIN_CALLBACKS_BACKGROUND", "DD_TRACE_PSYCOPG_ENABLED",
		"DD_TRACE_REDIS_ENABLED", "LANGSMITH_DEPLOYMENT_NAME", "LANGGRAPH_CLOUD_LICENSE_KEY",
		// ALLOWED_SELF_HOSTED_ENV_VARS, refused off self-hosted.
		"LANGSMITH_API_KEY", "LANGSMITH_ENDPOINT", "POSTGRES_URI_CUSTOM", "REDIS_URI_CUSTOM", "PATH", "PORT",
		"MOUNT_PREFIX", "LSD_ENV", "LSD_DD_API_KEY", "LSD_DD_ENDPOINT", "LSD_DEPLOYMENT_TYPE",
	} {
		reservedEnvVars[name] = true
	}
}

var (
	agentEnvironments = []string{"development", "staging", "production"}
	agentServerTypes  = []string{"serverless", "dedicated", "dev", "prod"}
)

// choiceError is click.Choice's refusal.
func choiceError(flag, value string, choices []string) error {
	quoted := make([]string, len(choices))
	for i, choice := range choices {
		quoted[i] = "'" + choice + "'"
	}
	return usageErrorf("Invalid value for '%s': %s is not one of %s.", flag, pyRepr(value), strings.Join(quoted, ", "))
}

// deployIO is where a deploy command reads and prints.
type deployIO struct {
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

func (d deployIO) runner() *Runner { return NewRunner(d.stdout, d.stderr) }

// sleepContext waits, or returns early with the context's error. Tests
// replace it.
var sleepContext = func(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// buildSpec is what a build of the project needs.
type buildSpec struct {
	configPath      string
	config          *Object
	baseImage       string
	apiVersion      string
	pull            bool
	dockerBuildArgs []string
	// installCommand and buildCommand are nil when not given.
	installCommand *string
	buildCommand   *string
}

// buildResult is how a build stage ended, and how to wait for its revision.
type buildResult struct {
	updated         map[string]any
	progressMessage string
	timeout         time.Duration
	pollInterval    time.Duration
	noResultMessage string
	// onPoll runs after each status check.
	onPoll func(status, revisionID string, setProgress func(string))
	// onInterrupt runs when the wait is interrupted.
	onInterrupt            func(revisionID string)
	showBuildLogsOnFailure bool
}

// projectEnvVars is the project's environment: its names in order, and where
// it was read from.
type projectEnvVars struct {
	names  []string
	values map[string]string
	// credentials is values as the langsmith CLI reads its endpoint, key and
	// workspace from them: an env file's ${NAME} takes nothing from the
	// shell, so a project cannot name a variable of the user's shell as the
	// key to send to the endpoint it chose.
	credentials map[string]string
	// path is the env file, "" when the langgraph.json holds the variables
	// itself or names a file that is missing.
	path string
}

// resolveEnvPath is _resolve_env_path: the env file a langgraph.json implies,
// "" when it holds its variables inline or names a missing file.
func resolveEnvPath(config *Object, configPath string, note func(string)) string {
	switch env := config.Value("env").(type) {
	case *Object:
		if env.Len() > 0 {
			return ""
		}
	case string:
		path := resolvePath(pathlibJoin(filepath.Dir(configPath), env))
		if _, err := os.Stat(path); err != nil {
			note(fmt.Sprintf("Warning: env file '%s' specified in langgraph.json not found.", env))
			return ""
		}
		return path
	}
	cwd, _ := os.Getwd()
	return filepath.Join(cwd, ".env")
}

// parseEnvFromConfig is _parse_env_from_config: the variables of the
// langgraph.json's `env`, or of the .env in the working directory.
func parseEnvFromConfig(config *Object, configPath string, note func(string)) projectEnvVars {
	vars := projectEnvVars{values: map[string]string{}, credentials: map[string]string{}}
	if env, ok := config.Value("env").(*Object); ok && env.Len() > 0 {
		for _, key := range env.Keys() {
			vars.names = append(vars.names, key)
			vars.values[key] = pyStr(env.Value(key))
		}
		vars.credentials = vars.values
		return vars
	}
	vars.path = resolveEnvPath(config, configPath, note)
	if vars.path == "" {
		return vars
	}
	data, err := os.ReadFile(vars.path)
	if err != nil {
		return vars
	}
	var unparsed []int
	vars.values, vars.names, unparsed = parseDotenv(string(data), os.LookupEnv)
	for _, line := range unparsed {
		note(fmt.Sprintf("Warning: could not parse the statement starting at line %d of %s; it is skipped.", line, vars.path))
	}
	vars.credentials, _, _ = parseDotenv(string(data), noEnviron)
	return vars
}

// secretsFromEnv is _secrets_from_env: the project's variables as secrets,
// without the reserved ones, the empty ones and the deployment name.
func secretsFromEnv(vars projectEnvVars, note func(string)) []map[string]string {
	secrets := []map[string]string{}
	for _, name := range vars.names {
		if name == deploymentNameEnv {
			continue
		}
		if reservedEnvVars[name] {
			note("Skipping reserved env var: " + name)
			continue
		}
		if value := vars.values[name]; value != "" {
			secrets = append(secrets, map[string]string{"name": name, "value": value})
		}
	}
	return secrets
}

// setEnvKey is python-dotenv's set_key: it sets key in the env file at path,
// replacing the line that sets it or adding one, and creates the file when
// there is none.
func setEnvKey(path, key, value string) error {
	line := fmt.Sprintf("%s='%s'\n", key, strings.ReplaceAll(value, "'", `\'`))
	mode := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	binding := regexp.MustCompile(`^[ \t]*(?:export[ \t]+)?'?` + regexp.QuoteMeta(key) + `'?[ \t]*=`)
	var out strings.Builder
	replaced := false
	for _, existing := range strings.SplitAfter(string(data), "\n") {
		if binding.MatchString(existing) {
			out.WriteString(line)
			replaced = true
			continue
		}
		out.WriteString(existing)
	}
	if !replaced {
		if text := out.String(); text != "" && !strings.HasSuffix(text, "\n") {
			out.WriteString("\n")
		}
		out.WriteString(line)
	}
	return os.WriteFile(path, []byte(out.String()), mode)
}

// DeployOptions are `deploy`'s flags. A nil pointer is a flag that was not
// given.
type DeployOptions struct {
	Target     DeployTarget
	ConfigPath string

	// Name falls back to LANGSMITH_DEPLOYMENT_NAME, AgentID to
	// LANGSMITH_AGENT_ID and AgentEnvironment to LANGSMITH_AGENT_ENVIRONMENT.
	Name             *string
	AgentID          *string
	AgentEnvironment *string
	AgentServerID    *string
	AgentServerType  *string

	NoWait  bool
	Verbose bool
	// NoInput never prompts and does not save the name to the env file.
	NoInput bool
	// Interactive reports that Stdin is a terminal a prompt can be put to.
	Interactive bool

	ImageName        string
	Tag              *string
	Image            *string
	PushTo           *string
	ImageURI         *string
	ListenerID       *string
	K8sNamespace     *string
	ImagePullSecrets []string
	Remote           *bool

	Pull            bool
	BaseImage       string
	APIVersion      string
	InstallCommand  *string
	BuildCommand    *string
	DockerBuildArgs []string

	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// envDefault is a click option's envvar: the flag's value, else the
// variable's when it is not empty.
func envDefault(flag *string, getenv func(string) string, name string) (value *string, fromEnv bool) {
	if flag != nil {
		return flag, false
	}
	if fromEnvironment := getenv(name); fromEnvironment != "" {
		return &fromEnvironment, true
	}
	return nil, false
}

// RunDeploy builds the project's Agent Server image (or takes one), creates
// or updates the Agent Server, and waits for the revision to deploy.
func RunDeploy(ctx context.Context, opts DeployOptions) error {
	streams := deployIO{stdin: opts.Stdin, stdout: opts.Stdout, stderr: opts.Stderr}
	em := deployEmitter{out: opts.Stdout}

	name, nameFromEnv := envDefault(opts.Name, opts.Target.getenv, deploymentNameEnv)
	agentID, _ := envDefault(opts.AgentID, opts.Target.getenv, agentIDEnv)
	environment, _ := envDefault(opts.AgentEnvironment, opts.Target.getenv, agentEnvironmentEnv)
	if environment != nil && !slices.Contains(agentEnvironments, *environment) {
		return choiceError("--agent-environment", *environment, agentEnvironments)
	}
	if opts.AgentServerType != nil && !slices.Contains(agentServerTypes, *opts.AgentServerType) {
		return choiceError("--agent-server-type", *opts.AgentServerType, agentServerTypes)
	}
	if (agentID != nil || environment != nil) && nameFromEnv {
		// A name from the environment is a default, not a choice against
		// deploying by agent.
		name = nil
	}

	em.note("Note: 'langsmith agent-server deploy' is in beta. Expect frequent updates and improvements.")
	em.note("")

	for _, command := range []struct {
		label string
		value *string
	}{{"install_command", opts.InstallCommand}, {"build_command", opts.BuildCommand}} {
		if command.value != nil && *command.value != "" && HasDisallowedBuildCommandContent(*command.value) {
			return usageErrorf("%s contains disallowed characters or patterns.", command.label)
		}
	}
	var selector deploymentSelector
	byAgent := agentID != nil || environment != nil
	if byAgent {
		if agentID == nil || pyStrip(*agentID) == "" || environment == nil || *environment == "" {
			return usageErrorf("--agent-id and --agent-environment are required together.")
		}
		if name != nil || opts.AgentServerID != nil {
			return usageErrorf("--agent-id and --agent-environment cannot be combined with --name or --agent-server-id.")
		}
		selector = deploymentSelector{agentID: *agentID, environment: *environment}
	}

	if info, err := os.Stat(opts.ConfigPath); err != nil || info.IsDir() {
		return errors.New("We couldn't find a langgraph.json file. Run `langsmith agent-server deploy` from " +
			"the root of your LangGraph project. To get started, visit " +
			"https://docs.langchain.com/langsmith/deployment-quickstart.")
	}
	configPath := resolvePath(opts.ConfigPath)
	config, err := ValidateConfigFile(configPath)
	if err != nil {
		return err
	}
	warnNonWolfiDistro(config, opts.Stdout)

	envVars := parseEnvFromConfig(config, configPath, em.note)

	deploymentID, deploymentName := stringOr(opts.AgentServerID, ""), stringOr(name, "")
	if !byAgent && deploymentID == "" && deploymentName == "" {
		deploymentName = envVars.values[deploymentNameEnv]
	}
	if !byAgent && deploymentID == "" && deploymentName == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		deploymentName = normalizeName(filepath.Base(cwd))
		if !opts.NoInput && opts.Interactive {
			if deploymentName, err = promptWithDefault(streams, "Agent Server name", deploymentName); err != nil {
				return err
			}
		}
	}
	if deploymentName != "" && deploymentID == "" {
		deploymentName = normalizeName(deploymentName)
		if !opts.NoInput && envVars.path != "" {
			if err := setEnvKey(envVars.path, deploymentNameEnv, deploymentName); err != nil {
				return err
			}
			em.info("Saved Agent Server name to " + envVars.path)
		}
	}

	secrets := secretsFromEnv(envVars, em.note)

	if !byAgent {
		if selector, err = selectDeployment(deploymentID, deploymentName); err != nil {
			return err
		}
	}
	source, err := selectSource(ctx, em, sourceFlags{
		pushTo:           opts.PushTo,
		image:            opts.Image,
		imageURI:         opts.ImageURI,
		imageName:        opts.ImageName,
		tag:              opts.Tag,
		remote:           opts.Remote,
		placement:        requestedPlacement{listenerID: opts.ListenerID, k8sNamespace: opts.K8sNamespace},
		imagePullSecrets: opts.ImagePullSecrets,
	})
	if err != nil {
		return err
	}

	client, err := opts.Target.connect(ctx, envVars.credentials, envVars.path)
	if err != nil {
		return err
	}
	dc := &deployContext{
		ctx:    ctx,
		client: client,
		io:     streams,
		em:     em,
		spec: buildSpec{
			configPath:      configPath,
			config:          config,
			baseImage:       opts.BaseImage,
			apiVersion:      opts.APIVersion,
			pull:            opts.Pull,
			dockerBuildArgs: opts.DockerBuildArgs,
			installCommand:  opts.InstallCommand,
			buildCommand:    opts.BuildCommand,
		},
		verbose:         opts.Verbose,
		selector:        selector,
		agentServerType: opts.AgentServerType,
		secrets:         secrets,
		trackedPackages: findTrackedPackages(configPath, config),
	}
	outcome, err := source.run(dc)
	if err != nil {
		return err
	}
	result := outcome.result
	statusURL := deploymentStatusURL(result.updated, outcome.deploymentID, client.endpoints)
	if statusURL != "" {
		em.statusURL(statusURL)
	}
	if opts.NoWait {
		em.info(result.noResultMessage)
		return nil
	}

	lastStatus, revisionID, err := pollRevisionStatus(dc, outcome.deploymentID, result)
	if err != nil {
		return err
	}
	if lastStatus == "" {
		em.info(result.noResultMessage)
		return nil
	}
	if result.showBuildLogsOnFailure && lastStatus == "BUILD_FAILED" && !opts.Verbose && revisionID != "" {
		em.errorLine("Last build log lines:")
		logs, err := client.getBuildLogs(ctx, outcome.deploymentID, revisionID, map[string]any{"order": "desc", "limit": 30})
		if err != nil {
			em.errorLine("(failed to fetch build logs)")
		} else {
			entries := logEntries(logs)
			slices.Reverse(entries)
			for _, entry := range entries {
				if message := entryText(entry, "message"); message != "" {
					em.log(message)
				}
			}
		}
		em.warn("Re-run with --verbose to see full build output.")
	}
	return printDeploymentResult(dc, outcome.deploymentID, lastStatus, statusURL)
}

// promptWithDefault is click.prompt with a default: an empty answer takes it.
func promptWithDefault(streams deployIO, text, fallback string) (string, error) {
	fmt.Fprintf(streams.stdout, "%s [%s]: ", text, fallback)
	answer, err := bufio.NewReader(streams.stdin).ReadString('\n')
	if err != nil && answer == "" {
		fmt.Fprintln(streams.stdout)
		return "", errors.New("Aborted!")
	}
	if answer = strings.TrimRight(answer, "\r\n"); answer == "" {
		return fallback, nil
	}
	return answer, nil
}

// logEntries is the `logs` of a logs response.
func logEntries(response any) []map[string]any {
	object, _ := response.(map[string]any)
	list, _ := object["logs"].([]any)
	entries := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if entry, ok := item.(map[string]any); ok {
			entries = append(entries, entry)
		}
	}
	return entries
}

// deploymentStatusURL is the Agent Server's page in the LangSmith UI, "" when
// the resource does not say which workspace it is in.
func deploymentStatusURL(updated map[string]any, deploymentID string, endpoints controlPlaneEndpoints) string {
	tenantID := updated["tenant_id"]
	if !pyTruthyJSON(tenantID) {
		return ""
	}
	return fmt.Sprintf("%s/o/%s/host/deployments/%s", endpoints.DashboardURL, jsonValueText(tenantID), deploymentID)
}

// pollRevisionStatus waits for the Agent Server's newest revision to reach a
// terminal status. It returns the last status seen ("" when the Agent Server
// has no revision) and the revision's ID.
func pollRevisionStatus(dc *deployContext, deploymentID string, result buildResult) (lastStatus, revisionID string, err error) {
	revisions, err := dc.client.listRevisions(dc.ctx, deploymentID, 1)
	if err != nil {
		return "", "", err
	}
	if len(revisions) == 0 {
		return "", "", nil
	}
	revisionID = jsonValueText(revisions[0]["id"])
	started := time.Now()
	deadline := started.Add(result.timeout)
	progress := StartProgressElapsed(dc.io.stdout, dc.io.stderr, result.progressMessage)
	defer progress.Stop()
	interrupted := func(cause error) (string, string, error) {
		progress.Set("")
		if errors.Is(cause, context.Canceled) && result.onInterrupt != nil {
			result.onInterrupt(revisionID)
		}
		return "", "", cause
	}
	for time.Now().Before(deadline) {
		revision, err := dc.client.getRevision(dc.ctx, deploymentID, revisionID)
		if err != nil {
			if dc.ctx.Err() != nil {
				return interrupted(dc.ctx.Err())
			}
			return "", "", err
		}
		status := "UNKNOWN"
		if reported, ok := revision["status"]; ok {
			status = jsonValueText(reported)
		}
		if status != lastStatus {
			progress.Set("")
			if lastStatus != "" {
				dc.em.statusChange(lastStatus, time.Since(started))
			}
			lastStatus = status
			if slices.Contains(terminalStatuses, status) {
				return lastStatus, revisionID, nil
			}
			progress.Set(status + "...")
		}
		if result.onPoll != nil {
			result.onPoll(status, revisionID, progress.Set)
		}
		if err := sleepContext(dc.ctx, result.pollInterval); err != nil {
			return interrupted(err)
		}
	}
	progress.Set("")
	return lastStatus, revisionID, nil
}

func printDeploymentResult(dc *deployContext, deploymentID, lastStatus, statusURL string) error {
	deployment, err := dc.client.getDeployment(dc.ctx, deploymentID)
	if err != nil {
		return err
	}
	switch lastStatus {
	case "DEPLOYED":
		dc.em.result("succeeded", deploymentURL(deployment), statusURL, "")
	case "BUILD_FAILED", "DEPLOY_FAILED", "CREATE_FAILED":
		dc.em.result("failed", "", statusURL, "")
		return ErrReported
	default:
		dc.em.result("timed_out", "", statusURL, "Check status in the LangSmith Agent Server dashboard.")
	}
	return nil
}

// stripURLScheme is a registry reference without a URL scheme or a trailing
// slash.
func stripURLScheme(url string) string {
	reference := strings.TrimRight(url, "/")
	if strings.Contains(reference, "://") {
		_, reference, _ = strings.Cut(reference, "//")
	}
	return reference
}

// dockerConfigForToken writes a Docker config directory that holds only the
// push token, for `docker --config`, so that the machine's credential
// helpers do not get in the way of it. The caller removes the directory.
func dockerConfigForToken(registryHost, token, username string) (string, error) {
	dir, err := os.MkdirTemp("", "langsmith-deploy-docker-")
	if err != nil {
		return "", err
	}
	auth := base64.StdEncoding.EncodeToString([]byte(username + ":" + token))
	data, err := json.Marshal(map[string]any{"auths": map[string]any{registryHost: map[string]string{"auth": auth}}})
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "config.json"), data, 0o600)
	}
	if err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

// validatePrebuiltImage checks that an image is here and is for linux/amd64.
func validatePrebuiltImage(dc *deployContext, runner *Runner, image string) error {
	stdout, _, err := runner.Exec(dc.ctx, ExecOptions{Verbose: dc.verbose}, "docker", "image", "inspect", "--format", "{{.Os}}/{{.Architecture}}", image)
	if err != nil {
		switch {
		case dc.ctx.Err() != nil:
			return err
		case errors.Is(err, exec.ErrNotFound):
			return errors.New("Docker is required but not installed.\nInstall Docker Desktop: https://docs.docker.com/get-docker/")
		}
		if _, exited := errors.AsType[*ExitError](err); exited {
			return fmt.Errorf("Docker image '%s' was not found locally. Build or pull the image before deploying with --image.", image)
		}
		return err
	}
	platform := pyStrip(stdout)
	if platform != deploymentPlatform {
		if platform == "" {
			platform = "unknown"
		}
		return fmt.Errorf("Docker image '%s' targets %s, but LangSmith Agent Server hosting requires %s. "+
			"Rebuild or pull the image for %s before deploying with --image.", image, platform, deploymentPlatform, deploymentPlatform)
	}
	dc.em.info("Image is available for " + deploymentPlatform)
	return nil
}

// dockerBuildCommand is the `docker build` for the machine: anything but
// x86_64 cross-builds for linux/amd64 with buildx.
func dockerBuildCommand(machine string, verbose bool) (command, flags []string) {
	if machine == nativeAMD64Machine {
		return []string{"docker", "build"}, nil
	}
	flags = []string{"--platform", deploymentPlatform, "--load"}
	if !verbose {
		flags = append(flags, "--progress=plain")
	}
	return []string{"docker", "buildx", "build"}, flags
}

// startStageProgress shows a stage's spinner, with the elapsed time unless
// the program's own output is being printed.
func startStageProgress(dc *deployContext, message string) *Progress {
	if dc.verbose {
		return StartProgress(dc.io.stdout, dc.io.stderr, message)
	}
	return StartProgressElapsed(dc.io.stdout, dc.io.stderr, message)
}

func buildImage(dc *deployContext, runner *Runner, tag string) error {
	command, flags := dockerBuildCommand(pythonMachine(), dc.verbose)
	progress := startStageProgress(dc, "Building...")
	defer progress.Stop()
	return BuildDockerImage(dc.ctx, runner, func(string) {}, dc.spec.configPath, dc.spec.config, BuildOptions{
		BaseImage:      dc.spec.baseImage,
		APIVersion:     dc.spec.apiVersion,
		Pull:           dc.spec.pull,
		Tag:            tag,
		Passthrough:    dc.spec.dockerBuildArgs,
		InstallCommand: stringOr(dc.spec.installCommand, ""),
		BuildCommand:   stringOr(dc.spec.buildCommand, ""),
		DockerCommand:  command,
		ExtraFlags:     flags,
		Quiet:          !dc.verbose,
	})
}

// pushImage pushes with docker (the program and its global flags), trying
// again when a push fails.
func pushImage(dc *deployContext, runner *Runner, image string, docker []string) error {
	args := append(slices.Clone(docker[1:]), "push", image)
	for attempt := 1; ; attempt++ {
		progress := startStageProgress(dc, "Pushing...")
		_, _, err := runner.Exec(dc.ctx, ExecOptions{Verbose: dc.verbose}, docker[0], args...)
		progress.Stop()
		if err == nil {
			return nil
		}
		if _, exited := errors.AsType[*ExitError](err); !exited || attempt == pushAttempts {
			return err
		}
		dc.em.warn(fmt.Sprintf("   Push failed, retrying (attempt %d of %d)...", attempt+1, pushAttempts))
	}
}

// resolvePushedImageDigest returns the pushed image as
// `repository@sha256:<hex>`, from the RepoDigests the local daemon records
// after a push. Without a matching digest it warns and returns the tagged
// reference.
func resolvePushedImageDigest(dc *deployContext, runner *Runner, remoteImage string) (string, error) {
	reference, err := parseImageReference(remoteImage)
	if err != nil {
		return "", err
	}
	stdout, _, err := runner.Exec(dc.ctx, ExecOptions{Verbose: dc.verbose}, "docker", "image", "inspect", "--format", "{{json .RepoDigests}}", remoteImage)
	if err != nil {
		return "", err
	}
	var digests []any
	_ = json.Unmarshal([]byte(stdout), &digests)
	for _, entry := range digests {
		if digest, ok := entry.(string); ok && reference.matchesDigest(digest) {
			return digest, nil
		}
	}
	dc.em.warn(fmt.Sprintf("Could not resolve image digest for %s; falling back to the tag-based reference. Re-run with --verbose for details.", remoteImage))
	return remoteImage, nil
}

// activeDockerHost is the daemon of the user's active Docker context. It is
// "" when DOCKER_HOST is set, which Docker honors with any config directory,
// and when the lookup fails or the context has no Docker endpoint, which
// leaves Docker's own default in place.
func activeDockerHost(dc *deployContext, runner *Runner) string {
	if os.Getenv("DOCKER_HOST") != "" {
		return ""
	}
	stdout, _, err := runner.Exec(dc.ctx, ExecOptions{}, "docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}")
	if err != nil {
		return ""
	}
	if host := pyStrip(stdout); strings.Contains(host, "://") {
		return host
	}
	return ""
}

func imageRevisionResult(resource map[string]any, noResultMessage string) buildResult {
	if resource == nil {
		resource = map[string]any{}
	}
	return buildResult{
		updated:         resource,
		progressMessage: "Deploying...",
		timeout:         300 * time.Second,
		pollInterval:    time.Second,
		noResultMessage: noResultMessage,
	}
}

// runLocalBuild builds with Docker (or takes the given image), pushes it to
// the registry LangSmith hosts, and starts a revision that runs it.
func runLocalBuild(dc *deployContext, deploymentID string, step int, source managedRegistrySource) (buildResult, error) {
	localTag := fmt.Sprintf("%s:%d", localBuildTagPrefix, time.Now().Unix())
	imageToPush := localTag
	runner := dc.io.runner()
	if source.prebuiltImage != "" {
		imageToPush = source.prebuiltImage
		dc.em.step(step, "Validating image "+source.prebuiltImage)
		if err := validatePrebuiltImage(dc, runner, source.prebuiltImage); err != nil {
			return buildResult{}, err
		}
	} else {
		dc.em.step(step, "Building image")
		if err := buildImage(dc, runner, localTag); err != nil {
			return buildResult{}, err
		}
	}
	step++

	dc.em.step(step, "Requesting push token")
	pushData, err := dc.client.requestPushToken(dc.ctx, deploymentID)
	if err != nil {
		if failure, ok := asHostBackendError(err); ok && failure.Status == 400 &&
			strings.Contains(failure.Message, "only available for 'internal_docker' source deployments") {
			return buildResult{}, fmt.Errorf("Agent Server '%s' was not created by 'langsmith agent-server deploy' "+
				"and cannot be updated with this command.\n"+
				"Please create a new Agent Server by running 'langsmith agent-server deploy' "+
				"without --agent-server-id, or use a different --name.", deploymentID)
		}
		return buildResult{}, err
	}
	token, _ := pushData["token"].(string)
	registryURL, _ := pushData["registry_url"].(string)
	if token == "" || registryURL == "" {
		return buildResult{}, errors.New("Push token response missing token or registry_url")
	}
	username, _ := pushData["username"].(string)
	if username == "" {
		username = defaultRegistryUsername
	}
	step++

	var repository string
	if repositoryURL, _ := pushData["repository_url"].(string); repositoryURL != "" {
		// The control plane chose the exact repository: an ECR repository is
		// a single image name, so nothing may be appended to it.
		repository = stripURLScheme(repositoryURL)
	} else {
		seed := source.imageName
		if seed == "" {
			seed = dc.selector.name
		}
		if seed == "" {
			seed = filepath.Base(filepath.Dir(dc.spec.configPath))
		}
		repository = stripURLScheme(registryURL) + "/" + normalizeName(seed)
	}
	remoteImage := imageReference{repository: repository, tag: source.tag, hasTag: true}.String()
	registryHost, _, _ := strings.Cut(repository, "/")

	configDir, err := dockerConfigForToken(registryHost, token, username)
	if err != nil {
		return buildResult{}, err
	}
	defer os.RemoveAll(configDir)
	// A config directory has no current context, so Docker would fall back to
	// its default socket; keep using the daemon the build used.
	docker := []string{"docker", "--config", configDir}
	if host := activeDockerHost(dc, runner); host != "" {
		docker = append(docker, "--host", host)
	}
	dc.em.step(step, "Logging into "+registryHost)
	tokenInput := token
	if !strings.HasSuffix(tokenInput, "\n") {
		tokenInput += "\n"
	}
	loginArgs := append(slices.Clone(docker[1:]), "login", "-u", username, "--password-stdin", registryHost)
	if _, _, err := runner.Exec(dc.ctx, ExecOptions{Input: tokenInput}, docker[0], loginArgs...); err != nil {
		return buildResult{}, err
	}
	step++

	dc.em.step(step, "Pushing image "+remoteImage)
	if _, _, err := runner.Exec(dc.ctx, ExecOptions{Verbose: dc.verbose}, "docker", "tag", imageToPush, remoteImage); err != nil {
		return buildResult{}, err
	}
	if err := pushImage(dc, runner, remoteImage, docker); err != nil {
		return buildResult{}, err
	}
	step++

	resolvedImage, err := resolvePushedImageDigest(dc, runner, remoteImage)
	if err != nil {
		return buildResult{}, err
	}
	dc.em.step(step, "Updating Agent Server "+deploymentID)
	updated, err := dc.client.updateDeployment(dc.ctx, deploymentID, resolvedImage, "internal_docker", dc.secrets, dc.trackedPackages)
	if err != nil {
		return buildResult{}, err
	}
	return imageRevisionResult(updated, "Agent Server updated"), nil
}

// uploadProgressReader reports how much of the archive has been sent.
type uploadProgressReader struct {
	file     io.Reader
	size     int64
	uploaded int64
	lastPct  int
	em       deployEmitter
	// progressed is called on every read.
	progressed func()
}

func (r *uploadProgressReader) Read(p []byte) (int, error) {
	n, err := r.file.Read(p)
	if r.progressed != nil {
		r.progressed()
	}
	if n > 0 {
		r.uploaded += int64(n)
		pct := 100
		if r.size > 0 {
			pct = int(r.uploaded * 100 / r.size)
		}
		if pct != r.lastPct {
			r.lastPct = pct
			r.em.uploadProgress(float64(r.size)/bytesPerMiB, pct)
		}
	}
	return n, err
}

// uploadSourceTarball sends the archive to a signed URL. The request carries
// no LangSmith credentials: the URL is the authorization.
func uploadSourceTarball(dc *deployContext, signedURL string, archive *sourceArchive, uploadHeaders map[string]any) error {
	file, err := os.Open(archive.Path)
	if err != nil {
		return err
	}
	defer file.Close()
	// The limit is on a stall, not on the transfer: a slow connection may
	// take as long as it needs while bytes keep going out.
	ctx, cancel := context.WithCancelCause(dc.ctx)
	defer cancel(nil)
	stalled := time.AfterFunc(uploadIdleTimeout, func() {
		cancel(fmt.Errorf("no progress for %s", uploadIdleTimeout))
	})
	defer stalled.Stop()
	body := &uploadProgressReader{file: file, size: archive.Size, lastPct: -1, em: dc.em,
		progressed: func() { stalled.Reset(uploadIdleTimeout) }}
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, signedURL, body)
	if err != nil {
		return err
	}
	request.ContentLength = archive.Size
	request.Header.Set("Content-Type", "application/gzip")
	// A control plane that returns no upload headers signs for the Cloud
	// Storage size range.
	if len(uploadHeaders) == 0 {
		request.Header.Set("X-Goog-Content-Length-Range", gcsSizeRange)
	}
	for name, value := range uploadHeaders {
		request.Header.Set(name, jsonValueText(value))
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		if dc.ctx.Err() != nil {
			return dc.ctx.Err()
		}
		if cause := context.Cause(ctx); cause != nil && ctx.Err() != nil {
			err = cause
		}
		return fmt.Errorf("Upload failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		detail, _ := io.ReadAll(io.LimitReader(response.Body, 1<<16))
		return fmt.Errorf("Upload failed with status %d: %s", response.StatusCode, strings.ToValidUTF8(string(detail), ""))
	}
	fmt.Fprintln(dc.io.stdout)
	return nil
}

// runRemoteBuild uploads the project's source and starts a build of it in
// LangSmith.
func runRemoteBuild(dc *deployContext, deploymentID string, step int) (buildResult, error) {
	em := dc.em
	em.step(step, "Creating source archive")
	archive, err := createArchive(dc.spec.configPath, dc.spec.config, func(message string) { fmt.Fprintln(dc.io.stdout, message) })
	if err != nil {
		return buildResult{}, err
	}
	defer archive.Remove()
	em.info(fmt.Sprintf("Archive created (%.1f MB)", float64(archive.Size)/bytesPerMiB))
	step++

	em.step(step, "Requesting upload URL")
	uploadData, err := dc.client.requestUploadURL(dc.ctx, deploymentID)
	if err != nil {
		return buildResult{}, err
	}
	signedURL, _ := uploadData["upload_url"].(string)
	objectPath, _ := uploadData["object_path"].(string)
	if signedURL == "" || objectPath == "" {
		return buildResult{}, errors.New("Upload URL response missing required fields")
	}
	step++

	em.step(step, "Uploading source")
	uploadHeaders, _ := uploadData["upload_headers"].(map[string]any)
	if err := uploadSourceTarball(dc, signedURL, archive, uploadHeaders); err != nil {
		return buildResult{}, err
	}
	step++

	em.step(step, "Triggering remote build")
	updated, err := dc.client.updateDeploymentInternalSource(dc.ctx, deploymentID, objectPath, archive.ConfigRel,
		dc.secrets, dc.spec.installCommand, dc.spec.buildCommand, dc.trackedPackages)
	if err != nil {
		return buildResult{}, err
	}
	if updated == nil {
		updated = map[string]any{}
	}

	var logOffset any
	logsHeaderPrinted := false
	streamBuildLogs := func(status, revisionID string, setProgress func(string)) {
		if !dc.verbose || (status != "AWAITING_BUILD" && status != "BUILDING") {
			return
		}
		payload := map[string]any{"order": "asc", "limit": 50}
		if pyTruthyJSON(logOffset) {
			payload["offset"] = logOffset
		}
		response, err := dc.client.getBuildLogs(dc.ctx, deploymentID, revisionID, payload)
		object, ok := response.(map[string]any)
		if err != nil || !ok {
			return
		}
		entries := logEntries(object)
		hasOutput := slices.ContainsFunc(entries, func(entry map[string]any) bool { return pyTruthyJSON(entry["message"]) })
		if hasOutput {
			setProgress("")
			if !logsHeaderPrinted {
				em.info(status + " (build logs):")
				logsHeaderPrinted = true
			}
		}
		for _, entry := range entries {
			if pyTruthyJSON(entry["message"]) {
				em.log(entryText(entry, "message"))
			}
		}
		if next := object["next_offset"]; pyTruthyJSON(next) {
			logOffset = next
		}
		if hasOutput {
			setProgress(status + "...")
		}
	}
	return buildResult{
		updated:         updated,
		timeout:         900 * time.Second,
		pollInterval:    3 * time.Second,
		noResultMessage: "Build triggered",
		onPoll:          streamBuildLogs,
		onInterrupt: func(revisionID string) {
			em.warn(fmt.Sprintf("\nInterrupted. Agent Server ID: %s, Revision ID: %s", deploymentID, revisionID))
			em.warn("The build will continue remotely.")
		},
		showBuildLogsOnFailure: true,
	}, nil
}
