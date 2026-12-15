package mda

// Port of crates/mda/src/version.rs, as far as it applies here.
//
// The Rust binary always ships inside a managed-deepagents package, so it has
// a runtime version to report: the launcher's MDA_RUNTIME_VERSION, or its own
// crate version. `langsmith mda` is not shipped with a runtime, so there is a
// version only when a launcher (or the user) supplies one.

import (
	"os"
	"strings"
)

// RuntimeVersionEnv is the environment variable the runtime launcher uses to
// advertise its version.
const RuntimeVersionEnv = "MDA_RUNTIME_VERSION"

// PackageVersion is the raw registry package version of the bundled runtime,
// without diagnostic build metadata, and whether one is known. Use it in
// generated dependency manifests and compatibility checks.
func PackageVersion() (string, bool) {
	return resolvePackageVersion(os.Getenv(RuntimeVersionEnv))
}

func resolvePackageVersion(runtimeVersion string) (string, bool) {
	if strings.TrimSpace(runtimeVersion) == "" {
		return "", false
	}
	return runtimeVersion, true
}
