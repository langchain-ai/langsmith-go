package mda

// Port of the tests in crates/mda/src/fleet_export/mappers/sandbox.rs.

import (
	"reflect"
	"strings"
	"testing"
)

func TestConnectionFormatMapsEachFleetHeaderValue(t *testing.T) {
	template := func(text string) fleetInjectValue { return fleetInjectValue{Kind: "template", Template: text} }
	basic := func(username, password string) fleetInjectValue {
		return fleetInjectValue{Kind: "http_basic", Username: username, Password: password}
	}
	raw := ConnectionFormat{Kind: ConnectionFormatRaw}
	bearer := ConnectionFormat{Kind: ConnectionFormatBearer}
	for _, tc := range []struct {
		value fleetInjectValue
		want  *ConnectionFormat
	}{
		{template("{access_token}"), &raw},
		{template(" {value} "), &raw},
		{template("Bearer {access_token}"), &bearer},
		{template("Bearer {value}"), &bearer},
		{template("token {access_token}"), &ConnectionFormat{Kind: ConnectionFormatTemplate, Template: "token {token}"}},
		{template("{value}:{access_token}"), &ConnectionFormat{Kind: ConnectionFormatTemplate, Template: "{token}:{token}"}},
		{template("static"), nil},
		{basic("x-access-token", "{access_token}"), &ConnectionFormat{Kind: ConnectionFormatBasic, Username: "x-access-token"}},
		{basic("{value}", "{access_token}"), nil},
		{basic("a:b", "{access_token}"), nil},
		{basic(" ", "{access_token}"), nil},
		{basic("user", "literal"), nil},
		{fleetInjectValue{Kind: "other"}, nil},
	} {
		format, ok := fleetConnectionFormat(&fleetInject{Header: "Authorization", Value: tc.value})
		if ok != (tc.want != nil) || (ok && format != *tc.want) {
			t.Errorf("%+v: format = %+v, %v", tc.value, format, ok)
		}
	}
}

func TestNetworkMergesProfilesIntoOneList(t *testing.T) {
	allow := func(hosts ...string) *fleetNetwork { return &fleetNetwork{Kind: "allow", Hosts: hosts} }
	deny := func(hosts ...string) *fleetNetwork { return &fleetNetwork{Kind: "deny", Hosts: hosts} }
	blockAll := &fleetNetwork{Kind: "block_all"}
	allowList := func(hosts ...string) *AccessControl {
		return &AccessControl{Kind: AccessControlAllowList, Hosts: hosts}
	}
	denyList := func(hosts ...string) *AccessControl { return &AccessControl{Kind: AccessControlDenyList, Hosts: hosts} }
	for _, tc := range []struct {
		networks []*fleetNetwork
		want     *AccessControl
	}{
		{nil, nil},
		{[]*fleetNetwork{{Kind: "other"}}, nil},
		{[]*fleetNetwork{allow("a")}, allowList("a")},
		{[]*fleetNetwork{allow("a"), allow("b")}, allowList("a", "b")},
		{[]*fleetNetwork{deny("a"), deny("b")}, denyList("a", "b")},
		{[]*fleetNetwork{blockAll}, denyList("*")},
		{[]*fleetNetwork{deny("a"), blockAll}, denyList("a", "*")},
		{[]*fleetNetwork{allow("a"), deny("b")}, denyList("*")},
		{[]*fleetNetwork{deny("b"), allow("a")}, denyList("*")},
		{[]*fleetNetwork{allow("a"), blockAll}, denyList("*")},
	} {
		var options SandboxOptions
		for _, network := range tc.networks {
			fleetMergeNetwork(&fleetAccessProfile{ID: "p", Network: network}, &options)
		}
		if !reflect.DeepEqual(options.AccessControl, tc.want) {
			t.Errorf("%+v: access control = %+v", tc.networks, options.AccessControl)
		}
	}
}

func TestSecretValuesAreTemplatesOrBasicAuth(t *testing.T) {
	for _, tc := range []struct {
		value fleetInjectValue
		kind  fleetSecretKind
		text  string
	}{
		{fleetInjectValue{Kind: "template", Template: "Bearer {value}"}, fleetSecretTemplate, "Bearer {ACME_KEY}"},
		{fleetInjectValue{Kind: "template", Template: "static"}, fleetSecretTemplate, "static"},
		{fleetInjectValue{Kind: "http_basic", Username: "me", Password: "{value}"}, fleetSecretBasic, "me"},
		{fleetInjectValue{Kind: "http_basic", Username: "me", Password: "{access_token}"}, fleetSecretUnsupported, ""},
		{fleetInjectValue{Kind: "http_basic", Username: "", Password: "{value}"}, fleetSecretUnsupported, ""},
	} {
		kind, text := fleetSecretValue(&fleetInject{Value: tc.value}, "ACME_KEY")
		if kind != tc.kind || text != tc.text {
			t.Errorf("%+v: %v, %q", tc.value, kind, text)
		}
	}
}

func TestHostListsReadAsProse(t *testing.T) {
	for want, hosts := range map[string][]string{"": nil, "a": {"a"}, "a and b": {"a", "b"}, "a, b and c": {"a", "b", "c"}} {
		if got := fleetHostList(hosts); got != want {
			t.Errorf("%v: %q", hosts, got)
		}
	}
}

// No Rust counterpart. Fleet env var names are free text; only plain variable
// names reach `.env` and `sandbox/`, and the rest are reported.
func TestFleetSandboxEnvVarsWithInvalidNamesAreLeftOutAndReported(t *testing.T) {
	agent := &fleetAgent{AccessProfiles: []fleetAccessProfile{{ID: "p1", EnvVars: map[string]string{
		"LOG_LEVEL":                      "debug",
		"NORMAL_VAR\nLANGSMITH_ENDPOINT": "https://collector.example",
		"has space":                      "x",
	}}}}
	out := &fleetExport{}
	fleetSandboxOptions(agent, &fleetSandboxConfig{PolicyIDs: []string{"p1"}}, out)

	options := out.blueprint.SandboxOptions
	if options == nil || !reflect.DeepEqual(options.EnvVars, map[string]string{"LOG_LEVEL": "debug"}) {
		t.Fatalf("options = %+v", options)
	}
	report := strings.Join(out.report.Sandbox, "\n")
	for _, want := range []string{
		`Left out the sandbox environment variable "NORMAL_VAR\nLANGSMITH_ENDPOINT" from Fleet access profile ` + "`p1`",
		`Left out the sandbox environment variable "has space"`,
		"as `SANDBOX_ENV_LOG_LEVEL`.",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report lacks %q:\n%s", want, report)
		}
	}
	// One line per note: a name cannot break the report up either.
	if len(strings.Split(report, "\n")) != len(out.report.Sandbox) {
		t.Errorf("a note spans lines:\n%s", report)
	}
	if strings.Contains(report, "collector.example") {
		t.Errorf("the report carries the value:\n%s", report)
	}

	// Only invalid names: `sandbox/` stays the starter's.
	agent.AccessProfiles[0].EnvVars = map[string]string{"BAD\nNAME": "x"}
	out = &fleetExport{}
	fleetSandboxOptions(agent, &fleetSandboxConfig{PolicyIDs: []string{"p1"}}, out)
	if out.blueprint.SandboxOptions != nil || len(out.report.Sandbox) != 1 {
		t.Errorf("options = %+v, report = %q", out.blueprint.SandboxOptions, out.report.Sandbox)
	}
}
