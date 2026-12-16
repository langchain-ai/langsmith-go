package mda

// The deployment runtime (`agent_runtime`) a thread program's image runs, taken
// from langchainplus source instead of the published runtime image.
//
// MDA_DEPLOYMENT_RUNTIME_SOURCE names the source, for internal builds only:
//
//   - `git+<url>@<commit>[#subdirectory=<dir>]`: the runtime at one commit,
//     fetched with the caller's own git credentials. The commit is a full SHA,
//     so the build is pinned; `<dir>` is the runtime's project directory, by
//     default `deployment-runtime`.
//   - a local path: a checkout's runtime project directory, or the root of a
//     checkout that holds one, as it is on disk.
//
// The runtime's `py/agent_runtime` package is copied into the build as
// vendoredDeploymentRuntimeDir, so the builder needs no access to langchainplus
// or to the runtime image. Unset, the image copies the runtime from its
// published image.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	// deploymentRuntimeSourceEnv names the runtime's source; see above.
	deploymentRuntimeSourceEnv = "MDA_DEPLOYMENT_RUNTIME_SOURCE"

	// vendoredDeploymentRuntimeDir is where the build holds the vendored
	// runtime, relative to langgraph.json.
	vendoredDeploymentRuntimeDir = "__deployment_runtime__"

	// deploymentRuntimeSubdirectory is the runtime's project directory in
	// langchainplus.
	deploymentRuntimeSubdirectory = "deployment-runtime"

	// deploymentRuntimePackagePath is the package, under the runtime's
	// project directory.
	deploymentRuntimePackagePath = "py/agent_runtime"

	// deploymentRuntimeCompleteMarker marks a cache entry fetched completely.
	deploymentRuntimeCompleteMarker = ".mda-complete"
)

// deploymentRuntimeSource is a parsed MDA_DEPLOYMENT_RUNTIME_SOURCE: a git
// source when url is set, otherwise the local path.
type deploymentRuntimeSource struct {
	url          string
	commit       string
	subdirectory string
	local        string
}

// parseDeploymentRuntimeSource reads the variable's value; nil means unset.
func parseDeploymentRuntimeSource(value string) (*deploymentRuntimeSource, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	spec, isGit := strings.CutPrefix(value, "git+")
	if !isGit {
		return &deploymentRuntimeSource{local: value}, nil
	}
	location, subdirectory := spec, deploymentRuntimeSubdirectory
	if before, fragment, found := strings.Cut(spec, "#"); found {
		dir, ok := strings.CutPrefix(fragment, "subdirectory=")
		if !ok {
			return nil, fmt.Errorf("%s: the only fragment it takes is `#subdirectory=<dir>`", deploymentRuntimeSourceEnv)
		}
		location, subdirectory = before, dir
	}
	at := strings.LastIndex(location, "@")
	if at < 0 {
		return nil, fmt.Errorf("%s: a git source names its commit: git+<url>@<commit>", deploymentRuntimeSourceEnv)
	}
	url, commit := location[:at], location[at+1:]
	if len(commit) != 40 || strings.Trim(commit, "0123456789abcdefABCDEF") != "" {
		return nil, fmt.Errorf("%s: `%s` is not a full commit SHA; pin the runtime to one", deploymentRuntimeSourceEnv, commit)
	}
	if url == "" || strings.HasPrefix(url, "-") || strings.ContainsAny(url, " \t\r\n\v\f") {
		return nil, fmt.Errorf("%s: `%s` is not a git URL", deploymentRuntimeSourceEnv, url)
	}
	subdirectory = strings.Trim(subdirectory, "/")
	valid := subdirectory != "" && !strings.HasPrefix(subdirectory, "-")
	for _, part := range strings.Split(subdirectory, "/") {
		if part == "" || part == "." || part == ".." {
			valid = false
		}
	}
	if !valid {
		return nil, fmt.Errorf("%s: `%s` is not a directory in the repository", deploymentRuntimeSourceEnv, subdirectory)
	}
	return &deploymentRuntimeSource{url: url, commit: strings.ToLower(commit), subdirectory: subdirectory}, nil
}

// vendorConfiguredDeploymentRuntime copies the deployment runtime named by
// MDA_DEPLOYMENT_RUNTIME_SOURCE into the build, and says whether there was
// one. A git source is fetched once per commit, into the project's
// `.mda/deployment-runtime/`.
func vendorConfiguredDeploymentRuntime(project *Project, outDir string, keep map[string]bool) (bool, error) {
	source, err := parseDeploymentRuntimeSource(os.Getenv(deploymentRuntimeSourceEnv))
	if err != nil || source == nil {
		return false, err
	}
	if strings.TrimSpace(os.Getenv(deploymentRuntimeImageEnv)) != "" {
		return false, fmt.Errorf("set %s or %s, not both: each names where the deployment runtime comes from",
			deploymentRuntimeSourceEnv, deploymentRuntimeImageEnv)
	}
	// The project's own `.mda`, wherever the build goes: a build directory
	// named with `--out` may sit beside things that aren't mda's.
	cacheRoot := filepath.Join(project.Root, ".mda", "deployment-runtime")
	if err := vendorDeploymentRuntime(source, cacheRoot, outDir); err != nil {
		return false, err
	}
	keep[vendoredDeploymentRuntimeDir] = true
	return true, nil
}

// vendorDeploymentRuntime copies the runtime package from source into outDir's
// vendoredDeploymentRuntimeDir.
func vendorDeploymentRuntime(source *deploymentRuntimeSource, cacheRoot, outDir string) error {
	var pkg string
	var err error
	if source.url == "" {
		pkg, err = localDeploymentRuntimePackage(source.local)
	} else {
		pkg, err = fetchDeploymentRuntime(source.url, source.commit, source.subdirectory, cacheRoot)
	}
	if err != nil {
		return err
	}
	target := filepath.Join(outDir, vendoredDeploymentRuntimeDir, "agent_runtime")
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("failed to clear %s: %w", target, err)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return fmt.Errorf("failed to create %s: %w", target, err)
	}
	return copyDeploymentRuntimePackage(pkg, target)
}

// copyDeploymentRuntimePackage copies the package's sources, leaving out the
// bytecode a local checkout holds once its tests or tools have imported it.
func copyDeploymentRuntimePackage(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", src, err)
	}
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(src, name)
		// Follow links, as the published image's copy does.
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		switch {
		case info.IsDir():
			if name == "__pycache__" {
				continue
			}
			sub := filepath.Join(dst, name)
			if err := os.MkdirAll(sub, 0o755); err != nil {
				return fmt.Errorf("failed to create %s: %w", sub, err)
			}
			if err := copyDeploymentRuntimePackage(path, sub); err != nil {
				return err
			}
		case info.Mode().IsRegular():
			if ext := filepath.Ext(name); ext == ".pyc" || ext == ".pyo" {
				continue
			}
			if err := copyFileIfChanged(path, filepath.Join(dst, name)); err != nil {
				return err
			}
		}
	}
	return nil
}

// localDeploymentRuntimePackage finds the package in a local checkout: path is
// the runtime's project directory or a checkout root holding one.
func localDeploymentRuntimePackage(path string) (string, error) {
	pkg := filepath.FromSlash(deploymentRuntimePackagePath)
	for _, candidate := range []string{
		filepath.Join(path, pkg),
		filepath.Join(path, deploymentRuntimeSubdirectory, pkg),
	} {
		if isRegularFile(filepath.Join(candidate, "__init__.py")) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%s: %s holds no deployment runtime (%s or %s/%s)",
		deploymentRuntimeSourceEnv, path, deploymentRuntimePackagePath, deploymentRuntimeSubdirectory, deploymentRuntimePackagePath)
}

// fetchDeploymentRuntime fetches subdirectory's package at commit into the
// cache, once, and returns its path there. The fetch goes to a directory of
// this run's own and is moved into place only once it's complete; an entry it
// didn't make complete is refused, never deleted.
func fetchDeploymentRuntime(url, commit, subdirectory, cacheRoot string) (string, error) {
	key := deploymentRuntimeCacheKey(commit, subdirectory)
	checkout := filepath.Join(cacheRoot, key)
	pkg := filepath.Join(checkout, filepath.FromSlash(subdirectory), filepath.FromSlash(deploymentRuntimePackagePath))
	complete := func() bool {
		return isRegularFile(filepath.Join(checkout, deploymentRuntimeCompleteMarker))
	}
	if _, err := os.Lstat(checkout); err == nil {
		if complete() && isRegularFile(filepath.Join(pkg, "__init__.py")) {
			return pkg, nil
		}
		return "", fmt.Errorf("%s: %s is not a deployment runtime mda fetched; move it away", deploymentRuntimeSourceEnv, checkout)
	}
	partial := filepath.Join(cacheRoot, fmt.Sprintf(".%s.%d.partial", key, os.Getpid()))
	if err := os.RemoveAll(partial); err != nil {
		return "", fmt.Errorf("failed to clear %s: %w", partial, err)
	}
	if err := os.MkdirAll(partial, 0o755); err != nil {
		return "", fmt.Errorf("failed to create %s: %w", partial, err)
	}
	if err := fetchDeploymentRuntimeInto(partial, url, commit, subdirectory); err != nil {
		// Best effort: the error is the fetch's, and the directory is this
		// run's own.
		_ = os.RemoveAll(partial)
		return "", err
	}
	if err := os.Rename(partial, checkout); err != nil {
		// Another run moved the same commit into place first.
		if complete() {
			_ = os.RemoveAll(partial)
			return pkg, nil
		}
		return "", fmt.Errorf("failed to move the runtime into %s: %w", checkout, err)
	}
	return pkg, nil
}

// deploymentRuntimeCacheKey names a cache entry: one per commit and runtime
// directory, which a source may name differently at the same commit. `/` and
// `%` are escaped, so two directories never share a name.
func deploymentRuntimeCacheKey(commit, subdirectory string) string {
	escaped := strings.ReplaceAll(strings.ReplaceAll(subdirectory, "%", "%25"), "/", "%2F")
	return commit + "-" + escaped
}

func fetchDeploymentRuntimeInto(dir, url, commit, subdirectory string) error {
	shown := redactedGitURL(url)
	pathspec := subdirectory + "/" + deploymentRuntimePackagePath
	if _, err := deploymentRuntimeGit(dir, url, "init", "--quiet"); err != nil {
		return err
	}
	if _, err := deploymentRuntimeGit(dir, url, "remote", "add", "origin", url); err != nil {
		return err
	}
	// Only the commit, and only the blobs the checkout below reads.
	if _, err := deploymentRuntimeGit(dir, url, "fetch", "--quiet", "--depth=1", "--filter=blob:none", "origin", commit); err != nil {
		return fmt.Errorf("%s: failed to fetch %s from %s: %w", deploymentRuntimeSourceEnv, commit, shown, err)
	}
	fetched, err := deploymentRuntimeGit(dir, url, "rev-parse", "FETCH_HEAD^{commit}")
	if err != nil {
		return err
	}
	if fetched != commit {
		return fmt.Errorf("%s: %s gave commit %s for %s", deploymentRuntimeSourceEnv, shown, fetched, commit)
	}
	if _, err := deploymentRuntimeGit(dir, url, "checkout", "--quiet", "FETCH_HEAD", "--", pathspec); err != nil {
		return fmt.Errorf("%s: %s has no %s: %w", deploymentRuntimeSourceEnv, commit, pathspec, err)
	}
	if !isRegularFile(filepath.Join(dir, filepath.FromSlash(pathspec), "__init__.py")) {
		return fmt.Errorf("%s: %s has no %s", deploymentRuntimeSourceEnv, commit, pathspec)
	}
	// The cache keeps no copy of the URL, and so of any credential in it.
	if _, err := deploymentRuntimeGit(dir, url, "remote", "remove", "origin"); err != nil {
		return err
	}
	marker := filepath.Join(dir, deploymentRuntimeCompleteMarker)
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", marker, err)
	}
	return nil
}

// redactedGitURL is url with any user and password in it replaced, for
// messages.
func redactedGitURL(url string) string {
	scheme, rest, found := strings.Cut(url, "://")
	if !found {
		return url
	}
	authority := rest
	if slash := strings.Index(rest, "/"); slash >= 0 {
		authority = rest[:slash]
	}
	at := strings.LastIndex(authority, "@")
	if at < 0 {
		return url
	}
	return scheme + "://***" + rest[at:]
}

// deploymentRuntimeGit runs git in dir and returns its trimmed output. url is
// the source's URL, which its messages show redacted.
func deploymentRuntimeGit(dir, url string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return "", fmt.Errorf("failed to run git: %w", err)
		}
		message := strings.TrimSpace(stderr.String())
		if url != "" {
			message = strings.ReplaceAll(message, url, redactedGitURL(url))
		}
		return "", fmt.Errorf("git %s failed: %s", args[0], message)
	}
	return strings.TrimSpace(string(out)), nil
}
