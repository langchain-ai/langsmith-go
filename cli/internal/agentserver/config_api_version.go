package agentserver

// Port of langgraph_cli/config.py, the part that turns an api_version range
// ("~=0.11.0", ">~=0.11.0") into the newest langgraph-api release it allows.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var apiVersionPartPattern = regexp.MustCompile(`^(\d+)(?:\.(\d+))?(?:\.(\d+))?(?:(?:\.|)(dev|rc)(\d+))?$`)

// parsedAPIVersion is a langgraph-api version: its release numbers and, for a
// prerelease, "dev" or "rc" with its number.
type parsedAPIVersion struct {
	release          []int
	prerelease       string
	prereleaseNumber int
}

func parseAPIVersion(text string) (parsedAPIVersion, bool) {
	match := apiVersionPartPattern.FindStringSubmatch(text)
	if match == nil {
		return parsedAPIVersion{}, false
	}
	var version parsedAPIVersion
	for _, part := range match[1:4] {
		if part != "" {
			number, _ := strconv.Atoi(part)
			version.release = append(version.release, number)
		}
	}
	version.prerelease = match[4]
	version.prereleaseNumber, _ = strconv.Atoi(match[5])
	return version, true
}

// prereleaseOrder sorts a dev release before an rc and both before the
// release itself.
func prereleaseOrder(prerelease string) int {
	switch prerelease {
	case "dev":
		return 0
	case "rc":
		return 1
	}
	return 2
}

func compareAPIVersions(a, b parsedAPIVersion) int {
	if c := slices.Compare(a.release, b.release); c != 0 {
		return c
	}
	if c := prereleaseOrder(a.prerelease) - prereleaseOrder(b.prerelease); c != 0 {
		return c
	}
	return a.prereleaseNumber - b.prereleaseNumber
}

// apiVersionUpperBound is where a compatible range ends: the next major for
// a floor of one or two numbers, the next minor for three.
func apiVersionUpperBound(floor parsedAPIVersion) []int {
	if len(floor.release) <= 2 {
		return []int{floor.release[0] + 1}
	}
	return []int{floor.release[0], floor.release[1] + 1}
}

// isCompatibleAPIVersion reports whether candidate is in the range that
// starts at floor. allowFutureStable (">~=") also takes releases past the
// upper bound, but no prereleases there. A dev floor matches only itself
// among dev releases.
func isCompatibleAPIVersion(candidate, floor parsedAPIVersion, allowFutureStable bool, upperBound []int) bool {
	if compareAPIVersions(candidate, floor) < 0 {
		return false
	}
	head := candidate.release[:min(len(candidate.release), len(upperBound))]
	if slices.Compare(head, upperBound) >= 0 && (!allowFutureStable || candidate.prerelease != "") {
		return false
	}
	if floor.prerelease == "dev" && candidate.prerelease == "dev" {
		return compareAPIVersions(candidate, floor) == 0 && len(candidate.release) == len(floor.release)
	}
	return true
}

// pypiVersions lists the releases of a package on PyPI. Tests replace it.
var pypiVersions = fetchPyPIVersions

func fetchPyPIVersions(packageName string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	fail := func(reason any) ([]string, error) {
		return nil, usageErrorf("Failed to fetch PyPI versions for %s: %v", packageName, reason)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://pypi.org/pypi/"+packageName+"/json", nil)
	if err != nil {
		return fail(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return fail(err)
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return fail(fmt.Sprintf("%s for url '%s'", response.Status, request.URL))
	}
	var payload struct {
		Releases map[string]json.RawMessage `json:"releases"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return fail("invalid response.")
	}
	versions := make([]string, 0, len(payload.Releases))
	for version := range payload.Releases {
		versions = append(versions, version)
	}
	// PyPI lists releases oldest first, which decides nothing here: two
	// spellings of one version cannot both be published.
	slices.Sort(versions)
	return versions, nil
}

// resolveCompatibleAPIVersion returns apiVersion as it is unless it is a
// range, and for a range the newest langgraph-api release on PyPI inside it.
func resolveCompatibleAPIVersion(apiVersion, baseImage, versionDistroTag string) (string, error) {
	match := apiVersionRangePattern.FindStringSubmatch(apiVersion)
	if match == nil {
		return apiVersion, nil
	}
	floor, ok := parseAPIVersion(strings.TrimSpace(match[2]))
	if !ok {
		return "", usageErrorf("Invalid compatible api_version range: %s.\n\n"+
			"Use a compatible version range, e.g.:\n"+
			"  \"api_version\": \"~=0.11.0.dev5\"\n"+
			"or a stable-floating range, e.g.:\n"+
			"  \"api_version\": \">~=0.11.0.dev5\"", apiVersion)
	}
	if strings.Contains(baseImage, ":") {
		return "", usageErrorf("Compatible api_version ranges cannot be used with a tagged base_image.")
	}
	versions, err := pypiVersions("langgraph-api")
	if err != nil {
		return "", err
	}
	upperBound := apiVersionUpperBound(floor)
	best, found := "", false
	var bestParsed parsedAPIVersion
	for _, text := range versions {
		candidate, ok := parseAPIVersion(text)
		if !ok || !isCompatibleAPIVersion(candidate, floor, match[1] == ">~=", upperBound) {
			continue
		}
		if !found || compareAPIVersions(candidate, bestParsed) > 0 {
			best, bestParsed, found = text, candidate, true
		}
	}
	if !found {
		return "", usageErrorf("No PyPI releases match compatible api_version range %s for %s with %s.",
			pyRepr(apiVersion), baseImage, pyRepr(versionDistroTag))
	}
	return best, nil
}
