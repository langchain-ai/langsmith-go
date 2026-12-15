package mda

// Port of crates/mda/src/init/sandbox.rs: source text for
// `sandbox/__init__.py` or `sandbox/index.ts`.
//
// The starter template keeps its docstring and import line; this file fills in
// its placeholders: `import os` when Python reads env vars, the extra names to
// import, and the arguments to `define_sandbox(...)` / `defineSandbox({...})`.
// With no SandboxOptions, the output is exactly the starter `mda init` has
// always written.
//
// Key casing follows the SDKs. Top-level arguments use each language's own
// casing (`idle_ttl_seconds` / `idleTtlSeconds`), while everything inside
// `proxy_config` and `run_config` stays snake_case in both languages: those
// objects are LangSmith's sandbox API shapes, which the SDKs pass on as
// written. Keys inside them are quoted so one renderer serves both languages.
//
// Every Fleet string goes through sourceLit, so nothing from Fleet reaches the
// source unescaped, and commented-out lines also go through sourceInComment.
//
// Env var values are never written here: they go into `.env` (see
// init_env.go), and `sandbox/` reads each by name when the agent runs. The
// build only reads `sandbox/` for string literals, so nothing evaluates these
// lookups before `.env` is loaded.

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

const (
	// sandboxStdlibPlaceholder in the Python template is replaced with
	// `import os` when env vars are read, or nothing.
	sandboxStdlibPlaceholder = "__MDA_SANDBOX_STDLIB__"
	// sandboxImportsPlaceholder in sandbox templates is replaced with the
	// names imported next to `define_sandbox` / `defineSandbox`.
	sandboxImportsPlaceholder = "__MDA_SANDBOX_IMPORTS__"
	// sandboxOptionsPlaceholder in sandbox templates is replaced with the
	// sandbox's arguments.
	sandboxOptionsPlaceholder = "__MDA_SANDBOX_OPTIONS__"
	// sandboxDefaultIdleTTLSeconds is the idle seconds before the starter's
	// sandbox is reclaimed.
	sandboxDefaultIdleTTLSeconds = 600
)

// sandboxModule is template with its arguments filled in from options, or the
// starter's when options is nil. template is the language's starter.
func sandboxModule(template string, options *SandboxOptions, language Language) string {
	if options == nil {
		options = &SandboxOptions{}
	}
	stdlib := ""
	if language == Python && len(options.EnvVars) > 0 {
		stdlib = "import os\n\n"
	}
	template = strings.ReplaceAll(template, sandboxStdlibPlaceholder, stdlib)
	template = strings.ReplaceAll(template, sandboxImportsPlaceholder, sandboxImports(options, language))
	return strings.ReplaceAll(template, sandboxOptionsPlaceholder, sandboxArguments(options, language))
}

// sandboxImports is the names to import before `define_sandbox` /
// `defineSandbox`, each followed by `, `, or nothing. Only what the arguments
// use is imported, so the starter's import line is unchanged and no generated
// file trips an unused-import lint. Commented-out rules count too, so
// uncommenting one just works.
func sandboxImports(options *SandboxOptions, language Language) string {
	connections := false
	used := map[ConnectionFormatKind]bool{}
	for _, rule := range options.Rules {
		for _, header := range rule.Headers {
			if header.Value.Kind == HeaderValueConnection {
				connections = true
				used[header.Value.Format.Kind] = true
			}
		}
	}
	if !connections {
		return ""
	}
	var names []string
	if used[ConnectionFormatBasic] {
		names = append(names, "basic")
	}
	if used[ConnectionFormatBearer] {
		names = append(names, "bearer")
	}
	// Every connection-backed header reads its credential through
	// `connections.get`, whatever its format.
	names = append(names, "connections")
	if used[ConnectionFormatTemplate] {
		names = append(names, language.ident("credentialTemplate", "credential_template"))
	}
	return strings.Join(names, ", ") + ", "
}

// sandboxArguments is the arguments, one per line and indented one level, in a
// fixed order: snapshot, idle TTL, delete-after-stop, timeout, env vars, then
// the proxy. Unset options are left out so the SDK's defaults apply.
func sandboxArguments(options *SandboxOptions, language Language) string {
	indent, assign := "  ", ": "
	if language == Python {
		indent, assign = "    ", "="
	}
	key := func(python, typescript string) string { return language.ident(typescript, python) }
	comment := sandboxComment(language)
	var out strings.Builder
	if options.SnapshotID != nil {
		out.WriteString(indent + key("snapshot_id", "snapshotId") + assign + sourceLit(*options.SnapshotID) + ",\n")
	}
	idle := key("idle_ttl_seconds", "idleTtlSeconds")
	if options.IdleTTLSeconds != nil {
		out.WriteString(indent + idle + assign + strconv.FormatUint(*options.IdleTTLSeconds, 10) + ",\n")
	} else {
		// The starter's value and comment, so an export without a Fleet TTL
		// writes the same file `mda init` does.
		out.WriteString(indent + comment + " Reclaim idle sandboxes after 10 minutes.\n" +
			indent + idle + assign + strconv.Itoa(sandboxDefaultIdleTTLSeconds) + ",\n")
	}
	if options.DeleteAfterStopSeconds != nil {
		out.WriteString(indent + key("delete_after_stop_seconds", "deleteAfterStopSeconds") + assign +
			strconv.FormatUint(*options.DeleteAfterStopSeconds, 10) + ",\n")
	}
	// Fleet has no per-command timeout, so the starter's always applies.
	out.WriteString(indent + comment + " Default per-command timeout, in seconds.\n" +
		indent + key("default_timeout", "defaultTimeout") + assign + "600,\n")
	// `run_config.env_vars` is set for every command in the sandbox; the rest
	// of `run_config` (user, working directory) has no Fleet source. Values
	// are read from `.env` under a prefix (see sandboxEnvKey); a missing one
	// becomes "" in both languages.
	if len(options.EnvVars) > 0 {
		var vars [][2]string
		for _, name := range slices.Sorted(maps.Keys(options.EnvVars)) {
			env := sourceLit(sandboxEnvKey(name))
			read := "process.env[" + env + "] ?? \"\""
			if language == Python {
				read = "os.environ.get(" + env + ", \"\")"
			}
			vars = append(vars, [2]string{sourceLit(name), read})
		}
		env := sandboxObject(vars, language)
		out.WriteString(indent + key("run_config", "runConfig") + assign +
			sandboxObject([][2]string{{sourceLit("env_vars"), env}}, language) + ",\n")
	}
	if proxy := sandboxProxyConfig(options, language); proxy != "" {
		out.WriteString(indent + key("proxy_config", "proxyConfig") + assign + "{\n" + proxy + indent + "},\n")
	}
	return out.String()
}

// sandboxProxyConfig is the body of `proxy_config` / `proxyConfig`, indented
// two levels, or empty when there is no network list and no rule (the argument
// is then left out). Header rules keep Fleet's order and come before the AWS
// and GCP rules, since the proxy takes the first rule that matches a request.
func sandboxProxyConfig(options *SandboxOptions, language Language) string {
	step := sandboxStep(language)
	indent := strings.Repeat(step, 2)
	var out strings.Builder
	if control := options.AccessControl; control != nil {
		name := "allow_list"
		if control.Kind == AccessControlDenyList {
			name = "deny_list"
		}
		out.WriteString(indent + sourceLit("access_control") + ": " +
			sandboxObject([][2]string{{sourceLit(name), sandboxList(control.Hosts)}}, language) + ",\n")
	}
	// An empty `rules` list says nothing the proxy's default doesn't.
	if len(options.Rules) == 0 && len(options.ProviderRules) == 0 {
		return out.String()
	}
	out.WriteString(indent + sourceLit("rules") + ": [\n")
	for _, rule := range options.Rules {
		block := sandboxHeaderRule(rule, language)
		if rule.CommentedOut == nil {
			out.WriteString(block)
			continue
		}
		sourceCommentedOut(&out, *rule.CommentedOut, block, strings.Repeat(step, 3), sandboxComment(language)+" ")
	}
	// AWS and GCP rules are LangSmith's own shape, and their credentials are
	// workspace secret names, so they are written as Fleet stored them.
	for _, rule := range options.ProviderRules {
		out.WriteString(indent + step + sandboxValue(rule, language) + ",\n")
	}
	out.WriteString(indent + "],\n")
	return out.String()
}

// sandboxHeaderRule is one header rule as a multi-line object, indented three
// levels inside the `rules` list:
//
//	{
//	    "name": "api-acme-dev",
//	    "match_hosts": ["api.acme.dev"],
//	    "headers": [
//	        {"name": "X-Api-Key", "type": "workspace_secret", "value": "{ACME_KEY}"},
//	        {"name": "Authorization", "value": bearer(connections.get("acme", {"type": "user"}))},
//	    ],
//	},
func sandboxHeaderRule(rule ProxyRule, language Language) string {
	step := sandboxStep(language)
	outer := strings.Repeat(step, 3)
	field := strings.Repeat(step, 4)
	headerIndent := strings.Repeat(step, 5)
	var out strings.Builder
	out.WriteString(outer + "{\n")
	out.WriteString(field + sourceLit("name") + ": " + sourceLit(rule.Name) + ",\n")
	out.WriteString(field + sourceLit("match_hosts") + ": " + sandboxList(rule.MatchHosts) + ",\n")
	out.WriteString(field + sourceLit("headers") + ": [\n")
	for _, header := range rule.Headers {
		fields := [][2]string{{sourceLit("name"), sourceLit(header.Name)}}
		switch header.Value.Kind {
		case HeaderValueWorkspaceSecret:
			// The proxy fills `{NAME}` in the template from the workspace
			// secret, so the credential never enters the sandbox.
			fields = append(fields,
				[2]string{sourceLit("type"), sourceLit("workspace_secret")},
				[2]string{sourceLit("value"), sourceLit(header.Value.WorkspaceSecret)})
		case HeaderValueConnection:
			// No `type`: the SDKs reject one on a connection-backed header,
			// and resolve the connection before each command instead.
			fields = append(fields, [2]string{sourceLit("value"),
				sandboxConnectionValue(header.Value.Connection, header.Value.Format, language)})
		}
		out.WriteString(headerIndent + sandboxObject(fields, language) + ",\n")
	}
	out.WriteString(field + "],\n" + outer + "},\n")
	return out.String()
}

// sandboxConnectionValue is `connections.get(slug, {type: owner})`, wrapped in
// `bearer` or `basic` for those formats. A raw reference writes the credential
// as the header value.
func sandboxConnectionValue(connection Connection, format ConnectionFormat, language Language) string {
	reference := "connections.get(" + sourceLit(connection.Slug) + ", { type: \"" + sourceOwner(connection.Owner) + "\" })"
	if language == Python {
		reference = "connections.get(" + sourceLit(connection.Slug) + ", {\"type\": \"" + sourceOwner(connection.Owner) + "\"})"
	}
	switch format.Kind {
	case ConnectionFormatBearer:
		return "bearer(" + reference + ")"
	case ConnectionFormatBasic:
		return "basic(" + sourceLit(format.Username) + ", " + reference + ")"
	case ConnectionFormatTemplate:
		return language.ident("credentialTemplate", "credential_template") + "(" + sourceLit(format.Template) + ", " + reference + ")"
	}
	return reference
}

// sandboxStep is one level of indentation.
func sandboxStep(language Language) string {
	return language.ident("  ", "    ")
}

// sandboxObject is a one-line object literal of already-rendered keys and
// values.
func sandboxObject(fields [][2]string, language Language) string {
	body := make([]string, len(fields))
	for i, field := range fields {
		body[i] = field[0] + ": " + field[1]
	}
	if language == Python {
		return "{" + strings.Join(body, ", ") + "}"
	}
	return "{ " + strings.Join(body, ", ") + " }"
}

// sandboxList is a one-line list of string literals.
func sandboxList(items []string) string {
	literals := make([]string, len(items))
	for i, item := range items {
		literals[i] = sourceLit(item)
	}
	return "[" + strings.Join(literals, ", ") + "]"
}

// sandboxValue is value, a decoded JSON value, as a Python or TypeScript
// literal. JSON is already valid TypeScript; Python only differs in `None`,
// `True` and `False`.
func sandboxValue(value any, language Language) string {
	switch value := value.(type) {
	case nil:
		return language.ident("null", "None")
	case bool:
		if value {
			return language.ident("true", "True")
		}
		return language.ident("false", "False")
	case string:
		return sourceLit(value)
	case json.Number:
		return serdeJSONNumber(value)
	case float64:
		return serdeJSONFloat(value)
	case []any:
		items := make([]string, len(value))
		for i, item := range value {
			items[i] = sandboxValue(item, language)
		}
		return "[" + strings.Join(items, ", ") + "]"
	case *OrderedObject:
		fields := make([][2]string, 0, len(value.keys))
		for _, key := range value.keys {
			fields = append(fields, [2]string{sourceLit(key), sandboxValue(value.values[key], language)})
		}
		return sandboxObject(fields, language)
	case map[string]any:
		fields := make([][2]string, 0, len(value))
		for _, key := range slices.Sorted(maps.Keys(value)) {
			fields = append(fields, [2]string{sourceLit(key), sandboxValue(value[key], language)})
		}
		return sandboxObject(fields, language)
	}
	return fmt.Sprint(value)
}

// sandboxComment is the line-comment marker for the starter's explanatory
// comments.
func sandboxComment(language Language) string {
	return language.ident("//", "#")
}
