package mda

// Port of crates/mda/src/compile/exports.rs: compile-time checks that
// discovered MCP and channel modules expose the export shape the runtime
// collector requires, plus the channel ingress heuristic that decides whether
// the identity gate applies.
//
// Channel discovery is name-agnostic. Modules without the required named
// `channel` export are skipped so helpers and co-located unit tests are not
// imported at startup. Brand validation still happens in the runtime
// collector.
//
// "Has no such export" and "could not be read" must stay distinguishable: a
// module that fails to parse is reported, never quietly skipped, or a typo'd
// brace would drop a connector from the deployment without a word.

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// channelsNamespace is the named export that holds the first-party channel
// providers.
const channelsNamespace = "channels"

// ingressChannelProviders are the first-party channel factories that mount
// Events ingress.
var ingressChannelProviders = []string{"slack", "github", "linear"}

// channelKind is a first-party channel provider (crates/mda/src/channel).
type channelKind struct {
	// label is the provider's name, as messages show it.
	label string
	// command is the channel's name on the command line.
	command string
	// experimental says the channel may still change in a minor release.
	experimental bool
}

var channelKinds = []channelKind{
	{label: "Slack", command: "slack"},
	{label: "GitHub", command: "github", experimental: true},
	{label: "Linear", command: "linear", experimental: true},
}

// channelIngress is what the exported `channel` binding resolves to, as far
// as compile can tell.
type channelIngress struct {
	// ingress is false when the binding is not a first-party ingress factory.
	ingress bool
	// provider is the first-party `channels.<provider>(...)` provider; "" with
	// ingress set is a binding compile cannot resolve.
	provider string
}

var (
	channelIngressNone       = channelIngress{}
	channelIngressUnresolved = channelIngress{ingress: true}
)

func channelIngressProvider(provider string) channelIngress {
	return channelIngress{ingress: true, provider: provider}
}

// needsPublicURL reports whether local delivery needs a public HTTPS URL.
// GitHub and Linear channels do not run under `mda dev`, so only Slack (or an
// unknown factory) counts.
func (c channelIngress) needsPublicURL() bool {
	return c.ingress && (c.provider == "" || c.provider == "slack")
}

// channelScan is the result of scanning channels/ once for exports and
// ingress.
type channelScan struct {
	// entries are the modules with a named `channel` export.
	entries []string
	// requiresIdentity says an exported module declares Events ingress.
	requiresIdentity bool
	// needsPublicURL says an exported module needs a public Events URL under
	// `mda dev`.
	needsPublicURL bool
	// providers are the first-party ingress providers declared by exported
	// modules, sorted.
	providers []string
	// slackChannelService says an exported Python module declares a Slack
	// channel on the Channel Service.
	slackChannelService bool
}

// scanExportedConnectors is the connector modules collected into
// `_mda_connectors`: the tools/mcp.{ts,py} declaration when the project has
// one.
//
// It fails when a module under the removed connectors/ layout still exports a
// `connector` (or has a default export), so an old MCP declaration is not
// silently dropped from the deployment.
func scanExportedConnectors(project *Project) ([]string, error) {
	if err := rejectLegacyConnectorModules(project); err != nil {
		return nil, err
	}
	rel, ok := findMcpEntry(project)
	if !ok {
		return nil, nil
	}
	source, err := readUTF8File(filepath.Join(project.Root, rel))
	if err != nil {
		return nil, err
	}
	var exported bool
	if project.Language == Python {
		exported, err = pythonHasModuleBinding(source, rel, "mcp")
	} else {
		exported, err = typescriptHasNamedMCPExport(source, rel)
	}
	if err != nil {
		return nil, err
	}
	if !exported {
		return nil, fmt.Errorf("%s must export a named `mcp` declaration: write `export const mcp = defineMcp(...)` (TypeScript) or `mcp = define_mcp(...)` (Python).", rel)
	}
	return []string{rel}, nil
}

func rejectLegacyConnectorModules(project *Project) error {
	for _, rel := range findLegacyConnectorEntries(project) {
		source, err := readUTF8File(filepath.Join(project.Root, rel))
		if err != nil {
			return err
		}
		// A default export counts too: before the removal it was a hard error
		// here, so treating it as a helper would drop the MCP tools silently.
		var exported bool
		if project.Language == Python {
			exported, err = pythonHasModuleBinding(source, rel, "connector")
		} else {
			exported, err = typescriptHasConnectorExport(source, rel)
		}
		if err != nil {
			return err
		}
		if exported {
			return fmt.Errorf("%s uses the removed `connectors/` MCP layout. Move the declaration to `tools/mcp.ts` or `tools/mcp.py` and export it as `mcp`: write `export const mcp = defineMcp(...)` (TypeScript) or `mcp = define_mcp(...)` (Python).", rel)
		}
	}
	return nil
}

func typescriptHasConnectorExport(source, fileName string) (bool, error) {
	file, err := parseTypeScript(source, fileName)
	if err != nil {
		return false, err
	}
	body := file.statements()
	return programHasNamedExport(body, "connector") || programHasDefaultExport(body), nil
}

func typescriptHasNamedMCPExport(source, fileName string) (bool, error) {
	file, err := parseTypeScript(source, fileName)
	if err != nil {
		return false, err
	}
	body := file.statements()
	named := programHasNamedExport(body, "mcp")
	if !named && programHasDefaultExport(body) {
		return false, fmt.Errorf("%s has a default export but no `mcp` export. MCP is collected by name: write `export const mcp = defineMcp(...)`.", fileName)
	}
	return named, nil
}

// scanExportedChannels scans channel modules once: export gate plus ingress
// heuristic per file.
func scanExportedChannels(project *Project) (channelScan, error) {
	var scan channelScan
	for _, rel := range findChannelEntries(project) {
		source, err := readUTF8File(filepath.Join(project.Root, rel))
		if err != nil {
			return channelScan{}, err
		}
		var (
			exported bool
			ingress  channelIngress
		)
		if project.Language == Python {
			exported, err = pythonHasModuleBinding(source, rel, "channel")
			if err == nil && exported {
				var channelService bool
				ingress, channelService, err = pythonChannelIngress(source, rel)
				scan.slackChannelService = scan.slackChannelService || channelService
			}
		} else {
			exported, ingress, err = scanTypeScriptChannel(source, rel)
		}
		if err != nil {
			return channelScan{}, err
		}
		if !exported {
			continue
		}
		scan.entries = append(scan.entries, rel)
		scan.requiresIdentity = scan.requiresIdentity || ingress.ingress
		scan.needsPublicURL = scan.needsPublicURL || ingress.needsPublicURL()
		if ingress.provider != "" && !slices.Contains(scan.providers, ingress.provider) {
			scan.providers = append(scan.providers, ingress.provider)
		}
	}
	slices.Sort(scan.providers)
	return scan, nil
}

// experimentalChannelWarnings is one build warning per declared experimental
// channel provider.
func experimentalChannelWarnings(providers []string) []string {
	var warnings []string
	for _, kind := range channelKinds {
		if kind.experimental && slices.Contains(providers, kind.command) {
			warnings = append(warnings, fmt.Sprintf(
				"the %s channel (`channels.%s`) is experimental and may change in a minor release",
				kind.label, kind.command))
		}
	}
	return warnings
}

// ProjectNeedsEventsPublicURL reports whether any channel declares Events
// ingress that needs a public HTTPS URL (Slack `on:`) for local delivery.
func ProjectNeedsEventsPublicURL(project *Project) (bool, error) {
	scan, err := scanExportedChannels(project)
	return scan.needsPublicURL, err
}

// scanTypeScriptChannel is one TypeScript parse: named `channel` export plus
// the ingress heuristic.
func scanTypeScriptChannel(source, fileName string) (bool, channelIngress, error) {
	file, err := parseTypeScript(source, fileName)
	if err != nil {
		return false, channelIngressNone, err
	}
	body := file.statements()
	if !programHasNamedExport(body, "channel") {
		if programHasDefaultExport(body) {
			return false, channelIngressNone, fmt.Errorf(
				"%s has a default export but no `channel` export. "+
					"Channels are collected by name: write "+
					"`export const channel = channels.<provider>(...)`.", fileName)
		}
		return false, channelIngressNone, nil
	}
	namespace := collectManagedExportBindings(body, channelsNamespace)
	expressions := collectTopLevelExpressionBindings(body)
	init, ok := findInitializer(body, expressions, "channel")
	if !ok {
		return true, channelIngressNone, nil
	}
	return true, expressionChannelIngress(init, namespace, expressions, 0), nil
}

// collectTopLevelExpressionBindings is the top-level `const name =
// <expression>` bindings, for one-hop resolution through aliases.
func collectTopLevelExpressionBindings(body []tsNode) map[string]tsNode {
	expressions := map[string]tsNode{}
	for _, statement := range body {
		for _, declarator := range statementDeclarators(statement) {
			if declarator.name == "" || !declarator.init.ok() {
				continue
			}
			expressions[declarator.name] = unwrapTypeExpression(declarator.init)
		}
	}
	return expressions
}

// findInitializer is the initializer of a local binding, following
// `export { x as binding }`.
func findInitializer(body []tsNode, expressions map[string]tsNode, binding string) (tsNode, bool) {
	for _, statement := range body {
		for _, declarator := range statementDeclarators(statement) {
			if declarator.name == binding {
				if !declarator.init.ok() {
					return tsNode{}, false
				}
				return unwrapTypeExpression(declarator.init), true
			}
		}
	}
	for _, statement := range body {
		if exportStatementSource(statement).ok() {
			continue
		}
		for _, specifier := range exportSpecifiers(statement) {
			if specifier.exported != binding {
				continue
			}
			init, ok := expressions[specifier.local]
			return init, ok
		}
	}
	return tsNode{}, false
}

func expressionChannelIngress(expression tsNode, namespace ManagedExportBindings, expressions map[string]tsNode, depth int) channelIngress {
	if depth > 8 {
		return channelIngressUnresolved
	}
	expression = unwrapTypeExpression(expression)
	switch {
	case expression.is("call_expression"):
		// Every `channels.slack(...)` / `channels.github(...)` declaration
		// mounts Events ingress.
		if provider, ok := channelProviderName(expression.field("function"), namespace); ok {
			return channelIngressProvider(provider)
		}
		return channelIngressNone
	case expression.is("identifier"):
		inner, ok := expressions[expression.text()]
		if !ok {
			return channelIngressUnresolved
		}
		return expressionChannelIngress(inner, namespace, expressions, depth+1)
	}
	return channelIngressNone
}

// staticMember splits `object.property`, a plain static member access.
// `object?.property` is a chain, not a static member.
func staticMember(expression tsNode) (object tsNode, property string, ok bool) {
	if !expression.is("member_expression") {
		return tsNode{}, "", false
	}
	for _, child := range expression.named() {
		if child.is("optional_chain") {
			return tsNode{}, "", false
		}
	}
	name := expression.field("property")
	if !name.is("property_identifier") {
		return tsNode{}, "", false
	}
	return expression.field("object"), name.text(), true
}

func channelProviderName(callee tsNode, bindings ManagedExportBindings) (string, bool) {
	object, name, ok := staticMember(callee)
	if !ok || !slices.Contains(ingressChannelProviders, name) {
		return "", false
	}
	if object.is("identifier") {
		return name, bindings.Aliases[object.text()]
	}
	inner, innerName, ok := staticMember(object)
	if ok && innerName == channelsNamespace && inner.is("identifier") && bindings.Namespaces[inner.text()] {
		return name, true
	}
	return "", false
}

// pythonChannelIngress is the module's ingress, and whether it is a Slack
// channel on the Channel Service.
func pythonChannelIngress(source, fileLabel string) (channelIngress, bool, error) {
	output, found, err := runPythonExtractor(pythonScriptChannelIngress, source, fileLabel, "channel ingress")
	if err != nil {
		return channelIngressNone, false, err
	}
	channelService := found && strings.TrimSpace(output) == "INGRESS slack channel_service"
	return parsePythonChannelIngress(output, found), channelService, nil
}

// parsePythonChannelIngress parses the extractor's
// `INGRESS [<provider> [channel_service]]` line.
func parsePythonChannelIngress(output string, found bool) channelIngress {
	rest, ok := strings.CutPrefix(output, "INGRESS")
	if !found || !ok {
		return channelIngressNone
	}
	provider := ""
	if fields := strings.Fields(rest); len(fields) > 0 {
		provider = fields[0]
	}
	if slices.Contains(ingressChannelProviders, provider) {
		return channelIngressProvider(provider)
	}
	return channelIngressUnresolved
}

// exportSpecifier is one `local as exported` of an export clause.
type exportSpecifier struct {
	local, exported string
}

// exportStatementSource is the `from "..."` source of an export statement, or
// a zero node.
func exportStatementSource(statement tsNode) tsNode {
	if !statement.is("export_statement") {
		return tsNode{}
	}
	return statement.field("source")
}

// exportSpecifiers is the specifiers of `export { a, b as c }`, with or
// without a `from` source. Other statements have none.
func exportSpecifiers(statement tsNode) []exportSpecifier {
	if !statement.is("export_statement") {
		return nil
	}
	var out []exportSpecifier
	for _, child := range statement.named() {
		if !child.is("export_clause") {
			continue
		}
		for _, specifier := range child.named() {
			if !specifier.is("export_specifier") {
				continue
			}
			local := moduleExportName(specifier.field("name"))
			exported := local
			if alias := specifier.field("alias"); alias.ok() {
				exported = moduleExportName(alias)
			}
			out = append(out, exportSpecifier{local: local, exported: exported})
		}
	}
	return out
}

// programHasDefaultExport reports whether the module exposes a runtime
// `default` binding: `export default …` or a named re-export such as
// `export { x as default }` / `export { default } from "./impl"`.
func programHasDefaultExport(body []tsNode) bool {
	for _, statement := range body {
		if !statement.is("export_statement") {
			continue
		}
		if statement.field("value").ok() || exportDefaultDeclaration(statement) {
			return true
		}
		for _, specifier := range exportSpecifiers(statement) {
			if specifier.exported == "default" {
				return true
			}
		}
	}
	return false
}

// exportDefaultDeclaration reports `export default function …` and
// `export default class …`, which carry a declaration rather than a value.
func exportDefaultDeclaration(statement tsNode) bool {
	for index := 0; index < statement.n.ChildCount(); index++ {
		if child := statement.f.node(statement.n.Child(index)); child.is("default") {
			return true
		}
	}
	return false
}

func programHasNamedExport(body []tsNode, exportName string) bool {
	for _, statement := range body {
		if !statement.is("export_statement") || exportDefaultDeclaration(statement) {
			continue
		}
		for _, declarator := range statementDeclarators(statement) {
			if declarator.name == exportName {
				return true
			}
		}
		if declaration := statement.field("declaration"); declaration.is(
			"function_declaration", "generator_function_declaration", "class_declaration", "abstract_class_declaration",
		) && declaration.field("name").ok() && declaration.field("name").text() == exportName {
			return true
		}
		for _, specifier := range exportSpecifiers(statement) {
			if specifier.exported == exportName {
				return true
			}
		}
	}
	return false
}

func pythonHasModuleBinding(source, fileLabel, binding string) (bool, error) {
	script := "\nbinding = " + rustDebugString(binding) + `

for node in ast.iter_child_nodes(tree):
    if isinstance(node, ast.Assign):
        targets = node.targets
        if any(isinstance(target, ast.Name) and target.id == binding for target in targets):
            print("PRESENT")
            sys.exit(0)
    elif isinstance(node, ast.AnnAssign):
        if isinstance(node.target, ast.Name) and node.target.id == binding:
            print("PRESENT")
            sys.exit(0)
    elif isinstance(node, ast.ImportFrom):
        for alias in node.names:
            local = alias.asname or alias.name
            if local == binding:
                print("PRESENT")
                sys.exit(0)
    elif isinstance(node, ast.Import):
        for alias in node.names:
            local = alias.asname or alias.name
            # ` + "`import connector`" + ` binds the top-level name; dotted imports bind
            # only the first segment (` + "`import pkg.mod`" + ` → ` + "`pkg`" + `).
            top = local.split(".", 1)[0]
            if top == binding:
                print("PRESENT")
                sys.exit(0)

print("ABSENT")
`
	output, found, err := runPythonExtractor(script, source, fileLabel, fmt.Sprintf("the `%s` declaration", binding))
	if err != nil {
		return false, err
	}
	return found && output == "PRESENT", nil
}
