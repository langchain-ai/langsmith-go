package mda

// Port of crates/mda/src/compile/identity.rs (and the identity entry lookup in
// compile/discovery.rs): detect whether a project's identity declaration
// requires MDA_INGRESS_SECRET at runtime (`backend` HTTP ingress), and extract
// a static summary of its isolation scope.
//
// Detection is AST-based and scoped to the exported `identity` binding, so
// comments and unrelated string literals cannot false-trigger the deploy gate.
// Constructor recognition follows imports: `defineIdentity as di` /
// `define_identity as di` and namespace imports still count as the managed
// constructor.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// IdentityScopeAxes is the resolved isolation axes of a static
// `defineIdentity` / `define_identity` call. Threads are always user-owned and
// durable memory has its own declaration, so neither is part of the summary.
type IdentityScopeAxes struct {
	Credentials string `json:"credentials"`
}

// IdentityAuthMode is how callers authenticate over HTTP.
type IdentityAuthMode int

const (
	// IdentityAuthUnknown means the mode could not be resolved statically.
	IdentityAuthUnknown IdentityAuthMode = iota
	// IdentityAuthBackend is reserved ingress headers from a backend the
	// author operates.
	IdentityAuthBackend
	// IdentityAuthLangSmithAPIKey is a LangSmith workspace API key.
	IdentityAuthLangSmithAPIKey
	// IdentityAuthValidatedToken is a token MDA verifies (IdP providers).
	IdentityAuthValidatedToken
)

// Label is the mode's name in CLI summaries.
func (m IdentityAuthMode) Label() string {
	switch m {
	case IdentityAuthBackend:
		return "backend"
	case IdentityAuthLangSmithAPIKey:
		return "langsmith_api_key"
	case IdentityAuthValidatedToken:
		return "validated_token"
	}
	return ""
}

// IdentitySummary is the root identity declaration of a project, with its
// static scope when known.
type IdentitySummary struct {
	// Path is relative to the project root (identity.ts, identity.py, …).
	Path string
	// Auth is the HTTP ingress auth mode, IdentityAuthUnknown when it cannot be
	// resolved statically.
	Auth IdentityAuthMode
	// AuthOmitted is true when the constructor call definitely omits the
	// required `auth` option.
	AuthOmitted bool
	// Scope is the credentials axis when the scope is statically resolvable.
	Scope *IdentityScopeAxes
	// DeclaresMemory is true when the declaration still sets the retired
	// `scope.memory` axis. Memory moved to memory.{ts,py}, so its presence is a
	// migration error.
	DeclaresMemory bool
}

// IngressSecretEnv is the env var the managed auth handler reads for `backend`
// ingress.
const IngressSecretEnv = "MDA_INGRESS_SECRET"

// tsDefineIdentity is the canonical TypeScript export name of the identity
// constructor.
const tsDefineIdentity = "defineIdentity"

// identityEntryCandidates is the candidate root `identity` modules for a
// language, in priority order.
func identityEntryCandidates(language Language) []string {
	if language == Python {
		return []string{"identity.py"}
	}
	return []string{"identity.ts", "identity.tsx", "identity.mts", "identity.cts"}
}

// findProjectEntry is the first candidate the project carries.
func findProjectEntry(project *Project, candidates []string) (string, bool) {
	for _, candidate := range candidates {
		if slices.Contains(project.Files, candidate) {
			return candidate, true
		}
	}
	return "", false
}

// findIdentityEntry locates the root `identity` module, if the project opts
// into managed identity.
func findIdentityEntry(project *Project) (string, bool) {
	return findProjectEntry(project, identityEntryCandidates(project.Language))
}

// ReadIdentitySummary reads the project's identity declaration. It returns nil
// when there is no identity module.
func ReadIdentitySummary(project *Project) (*IdentitySummary, error) {
	rel, ok := findIdentityEntry(project)
	if !ok {
		return nil, nil
	}
	path := filepath.Join(project.Root, rel)
	source, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}
	var extracted identityExtraction
	if project.Language == Python {
		extracted, err = extractIdentitySummaryPython(string(source), rel)
	} else {
		extracted, err = extractIdentitySummaryTypeScript(string(source), rel)
	}
	if err != nil {
		return nil, err
	}
	return &IdentitySummary{
		Path:           rel,
		Auth:           extracted.auth,
		AuthOmitted:    extracted.authOmitted,
		Scope:          extracted.scope,
		DeclaresMemory: extracted.declaresMemory,
	}, nil
}

// IdentityRequiresIngressSecret reports whether the project's identity
// declaration needs IngressSecretEnv.
//
// It is false when the project has no identity module or the `identity`
// binding's HTTP ingress cannot be resolved to a static `backend`. An identity
// module that does not parse is an error: silently reading it as "no secret
// required" would deploy an ingress the author cannot authenticate against.
func IdentityRequiresIngressSecret(project *Project) (bool, error) {
	summary, err := ReadIdentitySummary(project)
	if err != nil {
		return false, err
	}
	return summary != nil && summary.Auth == IdentityAuthBackend, nil
}

// identityExtraction is the static identity facts read in one pass.
type identityExtraction struct {
	auth           IdentityAuthMode
	authOmitted    bool
	scope          *IdentityScopeAxes
	declaresMemory bool
}

// managedUserScope is the managed user-isolation policy (mirrors both package
// runtimes): credentials are the only axis left to report.
func managedUserScope() *IdentityScopeAxes {
	return &IdentityScopeAxes{Credentials: "user"}
}

// extractIdentitySummaryTypeScript classifies auth + scope from a TypeScript
// identity module in one parse.
func extractIdentitySummaryTypeScript(source, fileName string) (identityExtraction, error) {
	parsed, err := parseTypeScript(source, fileName)
	if err != nil {
		return identityExtraction{}, err
	}
	body := parsed.statements()
	bindings := collectManagedExportBindings(body, tsDefineIdentity)
	for _, statement := range body {
		for _, declarator := range statementDeclarators(statement) {
			if declarator.name != "identity" || !declarator.init.is("call_expression") {
				continue
			}
			call := declarator.init
			// Skip unrelated calls assigned to `identity` so a later
			// `defineIdentity(...)` declarator still wins.
			if !isManagedExportCall(call, bindings, tsDefineIdentity) {
				continue
			}
			return identityExtraction{
				auth:           callAuthMode(call),
				authOmitted:    callAuthOmitted(call),
				scope:          managedUserScope(),
				declaresMemory: callDeclaresScopeMemory(call),
			}, nil
		}
	}
	return identityExtraction{}, nil
}

// isManagedExportCall reports whether call's callee is a local alias of the
// managed export, or `<namespace>.<export>` on a managed-deepagents namespace
// import.
func isManagedExportCall(call tsNode, bindings ManagedExportBindings, export string) bool {
	callee := call.field("function")
	switch {
	case callee.is("identifier"):
		return bindings.Aliases[callee.text()]
	case callee.is("member_expression"):
		// Only a plain `ns.<export>`: `ns[...]` is a subscript_expression, and
		// oxc reads `ns?.<export>` as a chain, not a static member.
		for _, child := range callee.named() {
			if child.is("optional_chain") {
				return false
			}
		}
		property := callee.field("property")
		object := callee.field("object")
		return property.is("property_identifier") && property.text() == export &&
			object.is("identifier") && bindings.Namespaces[object.text()]
	}
	return false
}

// firstArgument is the call's first argument, or a zero node.
func firstArgument(call tsNode) tsNode {
	if arguments := callArguments(call); len(arguments) > 0 {
		return arguments[0]
	}
	return tsNode{}
}

func callAuthOmitted(call tsNode) bool {
	argument := firstArgument(call)
	if !argument.ok() {
		return true
	}
	if !argument.is("object") {
		return false
	}
	properties := objectProperties(argument)
	for _, property := range properties {
		if property.kind == tsPropertySpread || (property.hasKey && property.key == "auth") {
			return false
		}
	}
	return true
}

// callDeclaresScopeMemory reports whether a `defineIdentity(...)` call still
// sets the retired `scope.memory` axis. It is reported separately from the
// resolved axes so the migration error fires even when the rest of the scope
// cannot be resolved statically.
func callDeclaresScopeMemory(call tsNode) bool {
	options := firstArgument(call)
	if !options.is("object") {
		return false
	}
	scope, ok := findProperty(options, "scope")
	if !ok || scope.kind != tsPropertyValue || !scope.value.is("object") {
		return false
	}
	_, declares := findProperty(scope.value, "memory")
	return declares
}

// callAuthMode reads `auth` off a `defineIdentity(...)` options object literal.
func callAuthMode(call tsNode) IdentityAuthMode {
	options := firstArgument(call)
	if !options.is("object") {
		return IdentityAuthUnknown
	}
	property, ok := findProperty(options, "auth")
	if !ok || property.kind != tsPropertyValue {
		return IdentityAuthUnknown
	}
	auth := property.value
	if value, ok := staticStringExpression(auth); ok {
		if value == "backend" {
			return IdentityAuthBackend
		}
		return IdentityAuthUnknown
	}
	// A backend is only spellable as the string, so an `auth.*` call, a list of
	// them, or an inline provider is validated-token ingress. Anything else
	// could still evaluate to the string, so it stays unknown rather than being
	// assumed either way.
	switch {
	case auth.is("call_expression"):
		callee := auth.field("function")
		if callee.is("member_expression") {
			if property := callee.field("property"); property.is("property_identifier") && property.text() == "langsmithApiKey" {
				return IdentityAuthLangSmithAPIKey
			}
		}
		return IdentityAuthValidatedToken
	case auth.is("array", "object"):
		return IdentityAuthValidatedToken
	}
	return IdentityAuthUnknown
}

// pythonIdentitySummary is the JSON the identity summary script prints.
type pythonIdentitySummary struct {
	Auth           *string            `json:"auth"`
	AuthOmitted    bool               `json:"auth_omitted"`
	Scope          *IdentityScopeAxes `json:"scope"`
	DeclaresMemory bool               `json:"declares_memory"`
}

// extractIdentitySummaryPython classifies a Python identity module via
// python3 + ast (same pattern as model extraction).
func extractIdentitySummaryPython(source, fileLabel string) (identityExtraction, error) {
	output, found, err := runPythonExtractor(pythonScriptIdentitySummary, source, fileLabel, "identity summary")
	if err != nil {
		return identityExtraction{}, err
	}
	if !found {
		return identityExtraction{}, fmt.Errorf("identity summary extractor produced no output for %s", fileLabel)
	}
	var extracted pythonIdentitySummary
	if err := json.Unmarshal([]byte(output), &extracted); err != nil {
		return identityExtraction{}, fmt.Errorf("failed to parse identity summary JSON from %s: %w", fileLabel, err)
	}
	auth := IdentityAuthUnknown
	if extracted.Auth != nil {
		switch *extracted.Auth {
		case "backend":
			auth = IdentityAuthBackend
		case "langsmith_api_key":
			auth = IdentityAuthLangSmithAPIKey
		case "validated_token":
			auth = IdentityAuthValidatedToken
		}
	}
	return identityExtraction{
		auth:           auth,
		authOmitted:    extracted.AuthOmitted,
		scope:          extracted.Scope,
		declaresMemory: extracted.DeclaresMemory,
	}, nil
}
