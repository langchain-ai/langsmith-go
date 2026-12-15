package mda

// Port of the unit tests in crates/mda/src/compile/exports.rs.
//
// The Python cases run the same python3 extractors as the Rust tests and are
// skipped when python3 is not available.

import (
	"slices"
	"strings"
	"testing"
)

func exportsTestRequirePython(t *testing.T) {
	t.Helper()
	if !python3Available() {
		t.Skip("python3 is not available")
	}
}

func exportsTestNamedMCPExport(t *testing.T, source, fileName string) bool {
	t.Helper()
	exported, err := typescriptHasNamedMCPExport(source, fileName)
	if err != nil {
		t.Fatalf("typescriptHasNamedMCPExport(%q): %v", source, err)
	}
	return exported
}

func exportsTestConnectorExport(t *testing.T, source, fileName string) bool {
	t.Helper()
	exported, err := typescriptHasConnectorExport(source, fileName)
	if err != nil {
		t.Fatalf("typescriptHasConnectorExport(%q): %v", source, err)
	}
	return exported
}

func exportsTestPythonBinding(t *testing.T, source, fileLabel, binding string) bool {
	t.Helper()
	present, err := pythonHasModuleBinding(source, fileLabel, binding)
	if err != nil {
		t.Fatalf("pythonHasModuleBinding(%q): %v", source, err)
	}
	return present
}

// exportsTestScanChannel is scan_typescript_channel(...).unwrap().
func exportsTestScanChannel(t *testing.T, source, fileName string) (bool, channelIngress) {
	t.Helper()
	exported, ingress, err := scanTypeScriptChannel(source, fileName)
	if err != nil {
		t.Fatalf("scanTypeScriptChannel(%q): %v", source, err)
	}
	return exported, ingress
}

// exportsTestTypeScriptDeclaresIngress is the Rust test-only
// typescript_declares_channel_ingress.
func exportsTestTypeScriptDeclaresIngress(t *testing.T, source, fileName string) bool {
	t.Helper()
	_, ingress := exportsTestScanChannel(t, source, fileName)
	return ingress.ingress
}

type exportsTestPythonIngressResult struct {
	ingress        channelIngress
	channelService bool
}

// exportsTestPythonIngress is python_channel_ingress(...).unwrap().
func exportsTestPythonIngress(t *testing.T, source, fileLabel string) exportsTestPythonIngressResult {
	t.Helper()
	ingress, channelService, err := pythonChannelIngress(source, fileLabel)
	if err != nil {
		t.Fatalf("pythonChannelIngress(%q): %v", source, err)
	}
	return exportsTestPythonIngressResult{ingress: ingress, channelService: channelService}
}

func TestTypescriptToolsMcpExportDetectsNamedDeclaration(t *testing.T) {
	if !exportsTestNamedMCPExport(t, "export const mcp = defineMcp({ servers: {} });\n", "tools/mcp.ts") {
		t.Fatal("expected a named `mcp` export")
	}
}

func TestTypescriptToolsMcpExportRejectsDefaultDeclaration(t *testing.T) {
	_, err := typescriptHasNamedMCPExport("export default defineMcp({ servers: {} });\n", "tools/mcp.ts")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "default export but no `mcp` export") {
		t.Fatal(err.Error())
	}
}

func TestTypescriptConnectorExportDetectsNamedAndDefaultExports(t *testing.T) {
	if !exportsTestConnectorExport(t, "export const connector = defineMcp({});\n", "connectors/mcp.ts") {
		t.Error("expected `export const connector` to count")
	}
	if !exportsTestConnectorExport(t, "const connector = defineMcp({});\nexport { connector };\n", "connectors/mcp.ts") {
		t.Error("expected `export { connector }` to count")
	}
	if !exportsTestConnectorExport(t, "export default defineMcp({ servers: {} });\n", "connectors/mcp.ts") {
		t.Error("expected a default export to count")
	}
	if exportsTestConnectorExport(t, "export const sharedUrl = \"https://docs.example.com/mcp\";\n", "connectors/helper.ts") {
		t.Error("expected a helper export not to count")
	}
}

func TestPythonModuleBindingDetectsPresenceAndTypos(t *testing.T) {
	exportsTestRequirePython(t)
	if !exportsTestPythonBinding(t, "connector = define_mcp(servers={})\n", "connectors/mcp.py", "connector") {
		t.Error("expected `connector` to be present")
	}
	if exportsTestPythonBinding(t, "mcp_connector = define_mcp(servers={})\n", "connectors/mcp.py", "connector") {
		t.Error("expected `mcp_connector` not to count as `connector`")
	}
}

func TestPythonModuleBindingAcceptsImportReexports(t *testing.T) {
	exportsTestRequirePython(t)
	if !exportsTestPythonBinding(t, "from shared_connectors import connector\n", "connectors/mcp.py", "connector") {
		t.Error("expected `from ... import connector` to count")
	}
	if !exportsTestPythonBinding(t, "from shared_connectors import mcp as connector\n", "connectors/mcp.py", "connector") {
		t.Error("expected `import mcp as connector` to count")
	}
	if exportsTestPythonBinding(t, "from shared_connectors import mcp\n", "connectors/mcp.py", "connector") {
		t.Error("expected `import mcp` not to count as `connector`")
	}
}

func TestTypescriptSyntaxErrorIsReportedRatherThanReadAsMissingExport(t *testing.T) {
	_, err := typescriptHasNamedMCPExport("export const mcp = defineMcp({{});\n", "tools/mcp.ts")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.HasPrefix(err.Error(), "failed to parse tools/mcp.ts:") {
		t.Fatal(err.Error())
	}
}

func TestPythonSyntaxErrorIsReportedRatherThanReadAsMissingExport(t *testing.T) {
	exportsTestRequirePython(t)
	_, err := pythonHasModuleBinding("connector = define_mcp(servers={}\n", "connectors/mcp.py", "connector")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.HasPrefix(err.Error(), "failed to parse connectors/mcp.py:") {
		t.Fatal(err.Error())
	}
}

func TestTypescriptDetectsSlackIngressOnTheExportedChannel(t *testing.T) {
	for _, source := range []string{
		"export const channel = channels.slack({ name: \"Support Bot\" });\n",
		"export const channel = channels.slack({ name: \"Support Bot\", autoReply: false });\n",
		"const config = { name: \"Support Bot\", autoReply: true } as const;\n" +
			"export const channel = channels.slack(config);\n",
	} {
		if !exportsTestTypeScriptDeclaresIngress(t, source, "channels/slack.ts") {
			t.Errorf("expected ingress for %q", source)
		}
	}
}

func TestWarnsOnlyForExperimentalChannelProviders(t *testing.T) {
	got := experimentalChannelWarnings([]string{"github", "linear", "slack"})
	want := []string{
		"the GitHub channel (`channels.github`) is experimental and may change in a minor release",
		"the Linear channel (`channels.linear`) is experimental and may change in a minor release",
	}
	if !slices.Equal(got, want) {
		t.Errorf("warnings = %q, want %q", got, want)
	}
	if got := experimentalChannelWarnings([]string{"slack"}); len(got) != 0 {
		t.Errorf("expected no warnings for slack, got %q", got)
	}
}

func TestTypescriptDetectsGithubChannelProvider(t *testing.T) {
	exported, ingress := exportsTestScanChannel(t,
		"import { channels } from \"managed-deepagents\";\n"+
			"export const channel = channels.github({ onEvent: {} });\n",
		"channels/github.ts")
	if !exported {
		t.Error("expected the channel to be exported")
	}
	if ingress != channelIngressProvider("github") {
		t.Errorf("ingress = %+v, want provider github", ingress)
	}
	if !ingress.ingress {
		t.Error("expected is_ingress")
	}
	if ingress.needsPublicURL() {
		t.Error("expected github not to need a public URL")
	}
}

func TestDetectsLinearChannelProvider(t *testing.T) {
	exported, ingress := exportsTestScanChannel(t,
		"import { channels } from \"managed-deepagents\";\n"+
			"export const channel = channels.linear({ onEvent: {} });\n",
		"channels/linear.ts")
	if !exported {
		t.Error("expected the channel to be exported")
	}
	if ingress != channelIngressProvider("linear") {
		t.Errorf("ingress = %+v, want provider linear", ingress)
	}
	if ingress.needsPublicURL() {
		t.Error("expected linear not to need a public URL")
	}
	if got := parsePythonChannelIngress("INGRESS linear", true); got != channelIngressProvider("linear") {
		t.Errorf("parsePythonChannelIngress = %+v, want provider linear", got)
	}
}

func TestTypescriptResolvesGithubChannelThroughNamespaceAndBinding(t *testing.T) {
	_, ingress := exportsTestScanChannel(t,
		"import * as mda from \"managed-deepagents\";\n"+
			"const github = mda.channels.github({ onEvent: {} });\n"+
			"export const channel = github;\n",
		"channels/github.ts")
	if ingress != channelIngressProvider("github") {
		t.Errorf("ingress = %+v, want provider github", ingress)
	}
}

func TestTypescriptUnknownChannelFactoryIsNotIngress(t *testing.T) {
	_, ingress := exportsTestScanChannel(t,
		"export const channel = channels.http(adapter);\n",
		"channels/webhook.ts")
	if ingress != channelIngressNone {
		t.Errorf("ingress = %+v, want none", ingress)
	}
}

func TestPythonDetectsASlackChannelOnTheChannelService(t *testing.T) {
	exportsTestRequirePython(t)
	ingress := func(source string) exportsTestPythonIngressResult {
		t.Helper()
		return exportsTestPythonIngress(t, source, "channels/slack.py")
	}
	slack := channelIngressProvider("slack")
	onService := exportsTestPythonIngressResult{ingress: slack, channelService: true}
	offService := exportsTestPythonIngressResult{ingress: slack, channelService: false}

	for _, source := range []string{
		"from managed_deepagents import channels\n" +
			"channel = channels.slack(transport=\"channel_service\")\n",
		"import managed_deepagents as mda\n" +
			"slack = mda.channels.slack(transport=\"channel_service\", status=False)\n" +
			"channel = slack\n",
		"from managed_deepagents import channels\n" +
			"TRANSPORT = \"channel_service\"\n" +
			"channel = channels.slack(transport=TRANSPORT)\n",
	} {
		if got := ingress(source); got != onService {
			t.Errorf("ingress(%q) = %+v, want %+v", source, got, onService)
		}
	}
	// A transport that may end up another value is left to the startup check.
	for _, source := range []string{
		"import os\nfrom managed_deepagents import channels\n" +
			"transport = \"channel_service\"\n" +
			"if os.getenv(\"USE_TRIGGER_SERVER\") == \"1\":\n    transport = \"trigger_server\"\n" +
			"channel = channels.slack(transport=transport)\n",
		"from managed_deepagents import channels\n" +
			"transport = \"trigger_server\"\n" +
			"channel = channels.slack(transport=transport)\n" +
			"transport = \"channel_service\"\n",
		"from managed_deepagents import channels\nfrom config import TRANSPORT\n" +
			"channel = channels.slack(transport=TRANSPORT)\n",
	} {
		if got := ingress(source); got != offService {
			t.Errorf("ingress(%q) = %+v, want %+v", source, got, offService)
		}
	}
	if got := ingress("from managed_deepagents import channels\nchannel = channels.slack()\n"); got != offService {
		t.Errorf("ingress(no transport) = %+v, want %+v", got, offService)
	}
	if got := ingress("from managed_deepagents import channels\n" +
		"channel = channels.slack(transport=\"trigger_server\")\n"); got != offService {
		t.Errorf("ingress(trigger_server) = %+v, want %+v", got, offService)
	}
	if got := parsePythonChannelIngress("INGRESS slack channel_service", true); got != slack {
		t.Errorf("parsePythonChannelIngress = %+v, want provider slack", got)
	}
}

func TestPythonDetectsGithubChannelProvider(t *testing.T) {
	exportsTestRequirePython(t)
	want := exportsTestPythonIngressResult{ingress: channelIngressProvider("github"), channelService: false}
	for _, source := range []string{
		"from managed_deepagents import channels\n" +
			"channel = channels.github(on_event={})\n",
		"import managed_deepagents as mda\n" +
			"channel = mda.channels.github(on_event={})\n",
	} {
		if got := exportsTestPythonIngress(t, source, "channels/github.py"); got != want {
			t.Errorf("ingress(%q) = %+v, want %+v", source, got, want)
		}
	}
}

func TestPythonChannelIngressOutputParsing(t *testing.T) {
	// Rust's `None` output is Go's found == false.
	if got := parsePythonChannelIngress("", false); got != channelIngressNone {
		t.Errorf("None = %+v, want none", got)
	}
	cases := []struct {
		output string
		want   channelIngress
	}{
		{"INGRESS", channelIngressUnresolved},
		{"INGRESS slack", channelIngressProvider("slack")},
		{"INGRESS github", channelIngressProvider("github")},
		{"INGRESS unknown", channelIngressUnresolved},
	}
	for _, tc := range cases {
		if got := parsePythonChannelIngress(tc.output, true); got != tc.want {
			t.Errorf("parsePythonChannelIngress(%q) = %+v, want %+v", tc.output, got, tc.want)
		}
	}
}

func TestPythonDetectsSlackIngressOnTheChannelBinding(t *testing.T) {
	exportsTestRequirePython(t)
	// Rust's test-only python_declares_channel_ingress is
	// python_channel_ingress(...).0.is_ingress().
	for _, source := range []string{
		"channel = channels.slack(name=\"Support Bot\")\n",
		"channel = channels.slack(name=\"Support Bot\", auto_reply=False)\n",
	} {
		if !exportsTestPythonIngress(t, source, "channels/slack.py").ingress.ingress {
			t.Errorf("expected ingress for %q", source)
		}
	}
}
