package mda

// Port of the `python_version_tests` module in crates/mda/src/compile/mod.rs.

import (
	"strings"
	"testing"
)

func TestMissingRequirementsUseTheNewestSupportedRuntime(t *testing.T) {
	for _, spec := range []optionalString{{}, someString(" ")} {
		resolved, err := resolvePythonVersion(spec, optionalString{}, optionalString{})
		if err != nil {
			t.Fatalf("%+v: %v", spec, err)
		}
		if resolved.version != "3.14" {
			t.Errorf("%+v: version = %q, want %q", spec, resolved.version, "3.14")
		}
		if resolved.warning != "" {
			t.Errorf("%+v: unexpected warning %q", spec, resolved.warning)
		}
	}
	if last := supportedPythonVersions[len(supportedPythonVersions)-1]; last != defaultPythonSeries {
		t.Errorf("default series %s is not the newest supported series %s", defaultPythonSeries, last)
	}
}

func TestRequirementsSelectTheNewestCompatibleSeriesAndWarnOnlyForPatchConstraints(t *testing.T) {
	cases := []struct {
		spec, version string
		warns         bool
	}{
		{">=3.11", "3.14", false},
		{">=3.9", "3.14", false},
		{">=3.12,<3.13", "3.12", false},
		{"==3.13.*", "3.13", false},
		{"~=3.12.0", "3.12", false},
		{">=3.11,!=3.14.*", "3.13", false},
		{">=3.11,!=3.14.*,!=3.13.*", "3.12", false},
		{">=3.11.0", "3.14", false},
		{">=3.13.2", "3.14", false},
		{">3.12,<3.13", "3.12", true},
		{">=3.13.2,<3.14", "3.13", true},
		{"<=3.12.1", "3.12", true},
		{">=3.11,<3.11.100", "3.11", true},
		{">=3.11.1,<3.11.100", "3.11", true},
		{">=3.11.10000,<3.12", "3.11", true},
		{"==3.13", "3.13", true},
		{"==3.11.16", "3.11", true},
		{">=3.11,!=3.14.16", "3.14", true},
	}
	for _, tc := range cases {
		resolved, err := resolvePythonVersion(someString(tc.spec), optionalString{}, optionalString{})
		if err != nil {
			t.Errorf("%s: %v", tc.spec, err)
			continue
		}
		if resolved.version != tc.version {
			t.Errorf("%s: version = %q, want %q", tc.spec, resolved.version, tc.version)
		}
		if warns := resolved.warning != ""; warns != tc.warns {
			t.Errorf("%s: warns = %v, want %v (warning %q)", tc.spec, warns, tc.warns, resolved.warning)
		}
	}
}

func TestEnvironmentOverridesProjectTargetAndBlankEnvironmentFallsBack(t *testing.T) {
	cases := []struct {
		configured, environment optionalString
		want                    string
	}{
		{someString("3.12"), optionalString{}, "3.12"},
		{someString("3.12"), someString("3.13"), "3.13"},
		{someString("3.12"), someString(" "), "3.12"},
		{optionalString{}, someString("3.13"), "3.13"},
		{optionalString{}, someString(" "), "3.14"},
	}
	for _, tc := range cases {
		resolved, err := resolvePythonVersion(someString(">=3.11"), tc.configured, tc.environment)
		if err != nil {
			t.Errorf("%+v, %+v: %v", tc.configured, tc.environment, err)
			continue
		}
		if resolved.version != tc.want {
			t.Errorf("%+v, %+v: version = %q, want %q", tc.configured, tc.environment, resolved.version, tc.want)
		}
	}
}

func TestExplicitTargetsObeyRequirementsAndPreservePatchWarnings(t *testing.T) {
	cases := []struct{ configured, environment optionalString }{
		{someString("3.13"), optionalString{}},
		{optionalString{}, someString("3.13")},
	}
	for _, tc := range cases {
		_, err := resolvePythonVersion(someString(">=3.14"), tc.configured, tc.environment)
		if err == nil {
			t.Fatalf("%+v, %+v: resolved a target that contradicts requires-python", tc.configured, tc.environment)
		}
		if !strings.Contains(err.Error(), "contradicts requires-python") {
			t.Errorf("%+v, %+v: unexpected error: %v", tc.configured, tc.environment, err)
		}
		resolved, err := resolvePythonVersion(someString(">=3.13.2"), tc.configured, tc.environment)
		if err != nil {
			t.Fatalf("%+v, %+v: %v", tc.configured, tc.environment, err)
		}
		for _, want := range []string{"constrains the patch level", "building Python 3.13"} {
			if !strings.Contains(resolved.warning, want) {
				t.Errorf("%+v, %+v: warning %q does not contain %q", tc.configured, tc.environment, resolved.warning, want)
			}
		}
	}
}

func TestInvalidOrUnsatisfiableRequirementsFail(t *testing.T) {
	cases := []struct{ spec, message string }{
		{"not a specifier", "failed to parse requires-python"},
		{">=3.9,<3.11", "3.11, 3.12, 3.13, 3.14"},
		{">3.11.1,<3.11.2", "allows no Python"},
	}
	for _, tc := range cases {
		_, err := resolvePythonVersion(someString(tc.spec), optionalString{}, optionalString{})
		if err == nil {
			t.Errorf("%s: resolved, want an error containing %q", tc.spec, tc.message)
			continue
		}
		if !strings.Contains(err.Error(), tc.message) {
			t.Errorf("%s: error %q does not contain %q", tc.spec, err, tc.message)
		}
	}
}

func TestExplicitTargetsRequireASupportedMinorVersion(t *testing.T) {
	for _, raw := range []string{
		"3.10",
		"3.15",
		"3.14.1",
		">=3.14",
		"3",
		"3.13-wolfi",
		"../3.13",
		"3.13:latest",
		"3.13@sha256:0000",
	} {
		cases := []struct {
			configured, environment optionalString
			source                  string
		}{
			{someString(raw), optionalString{}, "[tool.mda] python-version"},
			{optionalString{}, someString(raw), PythonVersionEnv},
		}
		for _, tc := range cases {
			_, err := resolvePythonVersion(optionalString{}, tc.configured, tc.environment)
			if err == nil {
				t.Errorf("%s from %s: resolved, want an error", raw, tc.source)
				continue
			}
			if !strings.Contains(err.Error(), tc.source) {
				t.Errorf("%s: error %q does not name %s", raw, err, tc.source)
			}
		}
	}
	if _, err := resolvePythonVersion(optionalString{}, someString(""), optionalString{}); err == nil {
		t.Error("an empty [tool.mda] python-version resolved, want an error")
	}
}
