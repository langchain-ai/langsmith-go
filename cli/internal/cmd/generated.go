package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/cmdutil"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	generated "github.com/langchain-ai/langsmith-go/cli/internal/generated/pkg/cmd"
	"github.com/langchain-ai/langsmith-go/cli/internal/output"
	"github.com/langchain-ai/langsmith-go/cli/internal/usage"
	"github.com/spf13/cobra"
	"github.com/tidwall/gjson"
	"github.com/urfave/cli/v3"
)

// exitGenerated ends the process with the generated command's exit code after
// its error has been printed. Tests replace it.
var exitGenerated = os.Exit

// generatedResources returns the resource commands in the generated tree,
// which contains only the resources exposed by the generator's configuration.
func generatedResources() []*cli.Command {
	var resources []*cli.Command
	for _, c := range generated.Command.Commands {
		if c.Category == "API RESOURCE" {
			resources = append(resources, c)
		}
	}
	return resources
}

// generatedAnnotation holds the name of the generated resource a command runs.
const generatedAnnotation = "langsmith/generated-resource"

// generatedOperationNames gives a command name to generated operations named
// after an SDK method that reads badly as a command, or that doesn't match the
// hand-written group they mount under, keyed by "<resource> <operation>". The
// SDK method keeps its name.
var generatedOperationNames = map[string]string{
	"annotation-queues annotation-queues":          "create",
	"annotation-queues retrieve-annotation-queues": "list",
	"sessions create-v2":                           "create",
	"datasets:versions list-v2":                    "list",
}

// operationCommandName returns the command name of a generated operation.
// Operations the SDK names retrieve run as get, the verb hand-written
// commands use; retrieve stays as an alias.
func operationCommandName(resource, op string) string {
	if name, ok := generatedOperationNames[resource+" "+op]; ok {
		return name
	}
	if op == "retrieve" {
		return "get"
	}
	return op
}

// renameGeneratedOperations renames operations in the generated tree itself,
// so its help, errors and dispatch all use the command name.
func renameGeneratedOperations(resources []*cli.Command) {
	for _, r := range resources {
		for _, op := range r.Commands {
			if name := operationCommandName(r.Name, op.Name); name != op.Name {
				if op.Name == "retrieve" {
					op.Aliases = append(op.Aliases, op.Name)
				}
				op.Name = name
			}
		}
	}
}

func addGeneratedCommands(root *cobra.Command) {
	// The generated root validates every subcommand's flags on each run, so
	// drop its helpers (@manpages, __complete), which langsmith covers itself.
	resources := generatedResources()
	generated.Command.Commands = resources
	renameGeneratedOperations(resources)
	hideDeprecatedGeneratedOperations(resources)
	addGeneratedProjectFlags(resources)
	addGeneratedJQFlags(resources)
	addGeneratedOutputFlags(resources)
	addGeneratedIfNotExistsFlags(resources)
	addSQLQueryFlags(resources)
	addGeneratedOnePageDefaults(resources)
	addGeneratedPageSizeCaps(resources)
	mountGeneratedResources(root, resources)
}

// mountGeneratedResources mounts sessions:insights as `sessions insights`.
func mountGeneratedResources(root *cobra.Command, resources []*cli.Command) {
	parents := map[string]bool{}
	for _, r := range resources {
		path := strings.Split(r.Name, ":")
		for i := 1; i < len(path); i++ {
			parents[strings.Join(path[:i], ":")] = true
		}
	}
	for _, r := range resources {
		mountGenerated(root, r, parents[r.Name])
	}
}

// mountGenerated adds a free leaf resource as one command, otherwise one command
// per operation. Hand-written subcommands win.
func mountGenerated(root *cobra.Command, resource *cli.Command, hasSubresources bool) {
	path := strings.Split(resource.Name, ":")
	parent := root
	for _, name := range path[:len(path)-1] {
		parent = mountPoint(parent, name, resource)
	}
	name := path[len(path)-1]
	if subcommand(parent, name) == nil && !hasSubresources {
		parent.AddCommand(generatedCommand(name, resource, nil))
		return
	}
	group := mountPoint(parent, name, resource)
	for _, op := range resource.Commands {
		switch c := subcommand(group, op.Name); {
		case c == nil:
			group.AddCommand(generatedCommand(op.Name, resource, op))
		case c.Annotations[generatedAnnotation] != "":
			panic(fmt.Sprintf("generated %s %s clashes with generated %s", resource.Name, op.Name, c.Annotations[generatedAnnotation]))
		}
	}
}

// subcommand finds a subcommand by name or alias.
func subcommand(parent *cobra.Command, name string) *cobra.Command {
	for _, c := range parent.Commands() {
		if c.Name() == name || slices.Contains(c.Aliases, name) {
			return c
		}
	}
	return nil
}

// handWritten finds a hand-written subcommand by name or alias.
func handWritten(parent *cobra.Command, name string) *cobra.Command {
	for _, c := range parent.Commands() {
		if c.Annotations[generatedAnnotation] == "" && (c.Name() == name || slices.Contains(c.Aliases, name)) {
			return c
		}
	}
	return nil
}

// mountPoint finds or adds the group resource mounts under. Nesting under a
// generated command is a clash.
func mountPoint(parent *cobra.Command, name string, resource *cli.Command) *cobra.Command {
	if c := subcommand(parent, name); c != nil {
		if other := c.Annotations[generatedAnnotation]; other != "" {
			panic(fmt.Sprintf("generated %s clashes with generated %s at %s", resource.Name, other, c.CommandPath()))
		}
		return c
	}
	group := &cobra.Command{
		Use:         name,
		Short:       manageShort(name),
		Args:        unknownSubcommandArgs,
		RunE:        func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
		Annotations: map[string]string{cmdutil.NoJSONOutputAnnotation: "true"},
	}
	parent.AddCommand(group)
	return group
}

func manageShort(name string) string {
	return "Manage " + strings.ReplaceAll(name, "-", " ")
}

// generatedCommand runs the generated resource, or only op when set.
func generatedCommand(name string, resource, op *cli.Command) *cobra.Command {
	c := &cobra.Command{
		Use:                name,
		Short:              manageShort(name),
		DisableFlagParsing: true,
		Annotations:        map[string]string{generatedAnnotation: resource.Name},
	}
	if op != nil {
		c.Short, c.Aliases, c.Hidden = op.Usage, op.Aliases, op.Hidden
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		path := cmd.CommandPath()
		if op != nil {
			path = cmd.Parent().CommandPath()
			args = append([]string{op.Name}, args...)
		}
		return forwardGenerated(cmd, resource, path, args)
	}
	return c
}

func forwardGenerated(cmd *cobra.Command, resource *cli.Command, path string, args []string) error {
	// A dry run must never change anything, however its flags are ordered or
	// combined, so once --dry-run is on the command line every request this
	// command sends is limited to reads, whichever path it takes below.
	if _, dryRun, err := extractBoolFlag(args, "--dry-run"); err == nil && dryRun {
		defer readOnlyDefaultTransport()()
	}
	// Cobra does not parse a generated command's flags, so record whether
	// they ask for JSON for the errors returned to ExitCode.
	generatedJSON = argsRequestJSON(args)
	rest, flags, err := translateGlobalFlags(args)
	if err != nil {
		return err
	}
	usage.SetSkill(flags.Skill)
	rest, renamed := renameGeneratedFlags(resource, rest)
	warnRenamedGeneratedFlags(cmd.ErrOrStderr(), renamed, argsRequestJSON(args) || GetFormat() == "json")
	if rest, err = applyGeneratedJSONFlag(rest, generatedArgValueFlags(resource, rest)); err != nil {
		return err
	}
	rest, jq, err := extractGeneratedJQ(rest)
	if err != nil {
		return err
	}
	rest, outputFile, err := extractGeneratedOutput(rest)
	if err != nil {
		return err
	}
	// --jq and --output come out first: their values could otherwise be read
	// as the operation.
	warnDeprecatedGeneratedOperation(cmd.ErrOrStderr(), resource, path, rest, jq != "" || argsRequestJSON(args) || noticesAsJSON())
	args, _, _ = extractValueFlag(args, "--jq")
	rest, ifNotExists := extractGeneratedIfNotExists(resource, rest)
	help := hasHelpFlag(rest, generatedArgValueFlags(resource, rest))
	if outputFile != "" && !help {
		if err := checkOutputPath(outputFile); err != nil {
			return err
		}
	}
	if ifNotExists && !help {
		if _, ok := ifNotExistsLookupArgs(resource, rest); !ok {
			spec := generatedIfNotExists[resource.Name+" "+operationName(resource, rest, generatedValueFlags())]
			return fmt.Errorf("--if-not-exists needs the id as a literal %s value on the command line, so the existing resource can be looked up", spec.idFlag)
		}
	}
	// --yes and --dry-run belong to delete operations only; elsewhere the generated tree
	// rejects it as an unknown flag.
	if isDeleteInvocation(resource, rest, generatedValueFlags()) {
		var yes, dryRun bool
		rest, yes = extractFlag(rest, "--yes")
		args, _ = extractFlag(args, "--yes")
		if rest, dryRun, err = extractBoolFlag(rest, "--dry-run"); err != nil {
			return err
		}
		args, _, _ = extractBoolFlag(args, "--dry-run")
		if dryRun && !help {
			// The preview returns before runGenerated, so resolve the project
			// here: a dry run against a project that doesn't exist fails like
			// the real delete would.
			// Configuration errors such as an unknown profile fail as they
			// would on the real delete. Missing credentials only matter when
			// the project has to be looked up, which resolveGeneratedProject
			// refuses without them; its local checks run either way.
			opts, err := resolveClientOptionsFor(flags)
			if err != nil {
				return err
			}
			if _, err := resolveGeneratedProject(cmd.Context(), resource, rest, opts); err != nil {
				return err
			}
		}
		if (!yes || dryRun) && !help {
			noun := strings.ReplaceAll(strings.TrimPrefix(path, cmd.Root().Name()+" "), "-", " ")
			if err := confirmDelete(cmd, deleteConfirmation{
				target:     "the " + noun + " below",
				identity:   "Command: " + path + " " + strings.Join(redactCredentials(args), " "),
				jsonOutput: jq != "" || argsRequestJSON(args),
				dryRun:     dryRun,
				jq:         jq,
			}); err != nil {
				return err
			}
		}
	}
	return runGenerated(cmd, resource, path, rest, flags, jq, outputFile, ifNotExists)
}

// generatedFlagRenames maps an old flag name of a generated operation to its
// current one, keyed by "<resource> <operation>", so commands written for an
// earlier CLI release keep working.
var generatedFlagRenames = map[string]map[string]string{
	"datasets update": {"--transformations": "--transformation"},
}

// renameGeneratedFlags rewrites old flag names in args, in both the
// `--flag value` and `--flag=value` forms. It also returns each old name used,
// mapped to its new name.
func renameGeneratedFlags(resource *cli.Command, args []string) ([]string, map[string]string) {
	renames := generatedFlagRenames[resource.Name+" "+operationName(resource, args, generatedValueFlags())]
	if len(renames) == 0 {
		return args, nil
	}
	used := map[string]string{}
	renamed := make([]string, len(args))
	for i, arg := range args {
		if arg == "--" {
			copy(renamed[i:], args[i:])
			break
		}
		name, value, hasValue := strings.Cut(arg, "=")
		if to, ok := renames[name]; ok {
			used[name] = to
			arg = to
			if hasValue {
				arg += "=" + value
			}
		}
		renamed[i] = arg
	}
	return renamed, used
}

// generatedFlagRenamesRemovedIn is the major version that stops accepting the
// old names in generatedFlagRenames.
const generatedFlagRenamesRemovedIn = "1.0.0"

// warnRenamedGeneratedFlags writes a deprecation warning to w for each old
// flag name used, in the same form as the other deprecation warnings.
func warnRenamedGeneratedFlags(w io.Writer, used map[string]string, asJSON bool) {
	for _, old := range slices.Sorted(maps.Keys(used)) {
		warning := newDeprecationWarning("flag", old, Deprecation{RemovedIn: generatedFlagRenamesRemovedIn, Replacement: used[old]})
		writeDeprecationWarning(w, warning, asJSON)
	}
}

// generatedOperationDeprecations lists generated operations that a later major
// version removes, keyed by "<resource> <operation>" with the operation's
// command name. They are hidden from the generated help and keep working, with
// a deprecation warning on each run.
var generatedOperationDeprecations = map[string]Deprecation{
	// The API deprecates PUT /api/v1/datasets/{dataset_id}/splits.
	"datasets:splits create": {RemovedIn: "1.0.0", Replacement: "langsmith datasets examples update-metadata"},
	// projects update calls PATCH /api/v1/sessions/{session_id}, which the
	// server removes after Jul 1, 2027. projects update-v2 calls the v2
	// endpoint, whose output and null handling differ.
	"sessions update": {RemovedIn: "1.0.0", Replacement: "langsmith projects update-v2"},
}

// hideDeprecatedGeneratedOperations hides the operations in
// generatedOperationDeprecations from the generated help.
func hideDeprecatedGeneratedOperations(resources []*cli.Command) {
	for _, r := range resources {
		for _, op := range r.Commands {
			if _, ok := generatedOperationDeprecations[r.Name+" "+op.Name]; ok {
				op.Hidden = true
			}
		}
	}
}

// warnDeprecatedGeneratedOperation writes a deprecation warning to w when args
// run an operation in generatedOperationDeprecations. path is the command path
// of resource; the warning names it with the operation.
func warnDeprecatedGeneratedOperation(w io.Writer, resource *cli.Command, path string, args []string, asJSON bool) {
	valueFlags := generatedArgValueFlags(resource, args)
	op := operationName(resource, args, valueFlags)
	d, ok := generatedOperationDeprecations[resource.Name+" "+op]
	if !ok || hasHelpFlag(args, valueFlags) {
		return
	}
	writeDeprecationWarning(w, newDeprecationWarning("command", path+" "+op, d), asJSON)
}

// generatedPathArg is a path parameter that can be any string, which the SDK
// puts into the request path as given. The generated command reads it from
// flag, or else from the next positional argument once the path flags in
// before have taken theirs.
type generatedPathArg struct {
	flag   string
	before []string
}

// generatedPathArgs lists those parameters, keyed by "<resource> <operation>".
// The API takes them URL-encoded, so they are escaped before the SDK sees them.
var generatedPathArgs = map[string]generatedPathArg{
	"sessions:users get":    {flag: "--user-id", before: []string{"--session-id"}},
	"sessions:users update": {flag: "--user-id", before: []string{"--session-id"}},
}

// escapeGeneratedPathArgs escapes the generatedPathArgs value in args, given
// as `--flag value`, `--flag=value` or a positional argument. A value the
// generated command would read from standard input can't be escaped, so it is
// refused.
func escapeGeneratedPathArgs(resource *cli.Command, args []string) ([]string, error) {
	valueFlags := generatedArgValueFlags(resource, args)
	op := operationName(resource, args, valueFlags)
	spec, ok := generatedPathArgs[resource.Name+" "+op]
	if !ok || hasHelpFlag(args, valueFlags) {
		return args, nil
	}
	escaped := slices.Clone(args)
	set := map[string]bool{}
	var positionals []int
	opSeen := false
	for i := 0; i < len(escaped); i++ {
		arg := escaped[i]
		if arg == "--" {
			for j := i + 1; j < len(escaped); j++ {
				positionals = append(positionals, j)
			}
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			// The first positional is the operation, under its name or an
			// alias such as "retrieve" for "get".
			if !opSeen {
				opSeen = true
			} else {
				positionals = append(positionals, i)
			}
			continue
		}
		name, value, hasValue := strings.Cut(arg, "=")
		set[name] = true
		if name == spec.flag {
			if !hasValue {
				if i+1 >= len(escaped) {
					return args, nil
				}
				i++
				value = escaped[i]
			}
			v, err := endUserPathValue(value)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", spec.flag, err)
			}
			if hasValue {
				escaped[i] = spec.flag + "=" + v
			} else {
				escaped[i] = v
			}
			continue
		}
		if !hasValue && valueFlags[name] {
			i++
		}
	}
	if set[spec.flag] {
		return escaped, nil
	}
	position := 0
	for _, flag := range spec.before {
		if !set[flag] {
			position++
		}
	}
	if position >= len(positionals) {
		return nil, fmt.Errorf("pass the user ID with %s or as an argument: one read from standard input can't be escaped for the request path", spec.flag)
	}
	v, err := endUserPathValue(escaped[positionals[position]])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", spec.flag, err)
	}
	escaped[positionals[position]] = v
	return escaped, nil
}

// endUserPathValue URL-encodes an end user's ID for the request path the way
// the API reads it: each "/"-separated part is escaped and the "/" between
// parts is kept, because proxies in front of the API reject "%2F". The SDK
// resolves "." and ".." parts and proxies merge "//", so those IDs would reach
// a different user and are refused.
func endUserPathValue(id string) (string, error) {
	parts := strings.Split(id, "/")
	for i, part := range parts {
		if part == "." || part == ".." || (part == "" && i < len(parts)-1) {
			return "", fmt.Errorf("a user ID with a . or .. part, // or a leading / can't be used in the path")
		}
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/"), nil
}

// shadowedGeneratedOperations lists generated operation names and aliases a
// hand-written subcommand hides; skip or rename them in stainless.yml.
func shadowedGeneratedOperations(root *cobra.Command) []string {
	var shadowed []string
	for _, resource := range generatedResources() {
		mount := root
		for _, name := range strings.Split(resource.Name, ":") {
			if mount = subcommand(mount, name); mount == nil {
				break
			}
		}
		if mount == nil || mount.Annotations[generatedAnnotation] == resource.Name {
			continue
		}
		for _, op := range resource.Commands {
			for _, name := range append([]string{op.Name}, op.Aliases...) {
				if handWritten(mount, name) == nil {
					continue
				}
				if name != op.Name {
					name += " (alias of " + op.Name + ")"
				}
				shadowed = append(shadowed, mount.CommandPath()+" "+name)
			}
		}
	}
	return shadowed
}

// redactCredentials returns args with the value of every --api-key replaced by
// ***, so the command can be echoed without leaking the key.
func redactCredentials(args []string) []string {
	redacted := make([]string, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		redacted[i] = arg
		if arg == "--" {
			copy(redacted[i:], args[i:])
			break
		}
		if strings.HasPrefix(arg, "--api-key=") {
			redacted[i] = "--api-key=***"
		} else if arg == "--api-key" && i+1 < len(args) {
			redacted[i+1] = "***"
			i++
		}
	}
	return redacted
}

// generatedValueFlags returns every spelling of the generated root's flags
// that takes a separate value argument. langsmith's own global flags are
// removed by translateGlobalFlags before operations are identified.
func generatedValueFlags() map[string]bool {
	names := map[string]bool{}
	for _, f := range generated.Command.Flags {
		// A flag that cannot say whether it takes a value is treated as taking
		// one, which at worst hides the operation and keeps the delete prompt.
		if v, ok := f.(interface{ TakesValue() bool }); ok && !v.TakesValue() {
			continue
		}
		for _, n := range f.Names() {
			if len(n) == 1 {
				names["-"+n] = true
			} else {
				names["--"+n] = true
			}
		}
	}
	return names
}

// operationName returns the generated operation named in args, for example
// "delete" in `prompt-webhooks delete --webhook-id x`: the first positional
// argument, skipping flags in valueFlags and their values.
func operationName(resource *cli.Command, args []string, valueFlags map[string]bool) string {
	arg, ok := firstPositional(args, valueFlags)
	if !ok {
		return ""
	}
	for _, op := range resource.Commands {
		// Renamed operations keep their old name as an alias, as in
		// "agents retrieve".
		if arg == op.Name || slices.Contains(op.Aliases, arg) {
			return op.Name
		}
	}
	return ""
}

// firstPositional returns the first argument that is neither a flag nor the
// value of a flag in valueFlags.
func firstPositional(args []string, valueFlags map[string]bool) (string, bool) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return "", false
		}
		if strings.HasPrefix(arg, "-") {
			if valueFlags[arg] {
				i++
			}
			continue
		}
		return arg, true
	}
	return "", false
}

// isDeleteInvocation reports whether args may run a delete operation. When the
// operation cannot be identified, any argument naming a delete operation counts,
// so an unrecognized flag can never skip the confirmation.
func isDeleteInvocation(resource *cli.Command, args []string, valueFlags map[string]bool) bool {
	if op := operationName(resource, args, valueFlags); op != "" {
		return isDeleteOperation(op)
	}
	for _, arg := range args {
		for _, op := range resource.Commands {
			if arg == op.Name && isDeleteOperation(op.Name) {
				return true
			}
		}
	}
	return false
}

// isDeleteOperation reports whether "delete" is a word of the operation name,
// as in delete, delete-all and bulk-delete. Generation fails for a DELETE, or a
// POST to .../delete, whose command name lacks it, so every one is confirmed.
func isDeleteOperation(name string) bool {
	return slices.Contains(strings.Split(name, "-"), "delete")
}

// hasHelpFlag reports whether args ask for help. An argument that is the value
// of a flag in valueFlags, as "--help" is in `--transform --help`, is that
// flag's value to the generated tree, not a request for help.
func hasHelpFlag(args []string, valueFlags map[string]bool) bool {
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--":
			return false
		case arg == "--help" || arg == "-h":
			return true
		case valueFlags[arg]:
			i++
		}
	}
	return false
}

// extractFlag removes a boolean flag the generated tree does not define and
// reports whether it was present.
// extractBoolFlag removes a boolean flag from args in the forms flag and
// flag=<bool>, and returns its value. A value strconv.ParseBool rejects is an
// error, so a typo isn't forwarded to the generated command.
func extractBoolFlag(args []string, flag string) ([]string, bool, error) {
	rest := make([]string, 0, len(args))
	value := false
	for i, arg := range args {
		if arg == "--" {
			// Everything after -- is positional, never a flag.
			return append(rest, args[i:]...), value, nil
		}
		if arg == flag {
			value = true
			continue
		}
		if raw, ok := strings.CutPrefix(arg, flag+"="); ok {
			v, err := strconv.ParseBool(raw)
			if err != nil {
				return nil, false, fmt.Errorf("invalid value %q for %s: want true or false", raw, flag)
			}
			value = v
			continue
		}
		rest = append(rest, arg)
	}
	return rest, value, nil
}

func extractFlag(args []string, flag string) ([]string, bool) {
	rest := make([]string, 0, len(args))
	found := false
	for i, arg := range args {
		if arg == "--" {
			// Everything after -- is positional, never a flag.
			return append(rest, args[i:]...), found
		}
		if arg == flag || arg == flag+"=true" {
			found = true
			continue
		}
		rest = append(rest, arg)
	}
	return rest, found
}

// generatedArgValueFlags returns the flags that take a value in args: the
// generated root's and those of the operation args name.
func generatedArgValueFlags(resource *cli.Command, args []string) map[string]bool {
	valueFlags := generatedValueFlags()
	name := operationName(resource, args, valueFlags)
	for _, op := range resource.Commands {
		if op.Name == name {
			return opValueFlags(op, valueFlags)
		}
	}
	return valueFlags
}

// applyGeneratedJSONFlag replaces --json in args with --format=json, which the
// generated tree understands, and rejects --json with any other --format.
// The value of a flag in valueFlags is never taken for --json.
func applyGeneratedJSONFlag(args []string, valueFlags map[string]bool) ([]string, error) {
	end := slices.Index(args, "--")
	if end < 0 {
		end = len(args)
	}
	rest := make([]string, 0, len(args)+1)
	found, asJSON, format := false, false, ""
	for i := 0; i < end; i++ {
		arg := args[i]
		name, value, hasValue := strings.Cut(arg, "=")
		if name == "--json" {
			found, asJSON = true, true
			if hasValue {
				v, err := strconv.ParseBool(value)
				if err != nil {
					return nil, fmt.Errorf("invalid argument %q for \"--json\" flag: %w", value, err)
				}
				asJSON = v
			}
			continue
		}
		if !hasValue && valueFlags[name] && i+1 < end {
			value = args[i+1]
			rest = append(rest, arg, value)
			i++
		} else {
			rest = append(rest, arg)
		}
		if name == "--format" {
			format = value
		}
	}
	if !found {
		return args, nil
	}
	if asJSON {
		f, err := cmdutil.ApplyJSONFlag(format, true)
		if err != nil {
			return nil, err
		}
		rest = append(rest, "--format="+f)
	}
	return append(rest, args[end:]...), nil
}

// runGenerated hands the arguments to the generated command tree. The mounted
// command disables Cobra's flag parsing, so translateGlobalFlags extracts
// langsmith's global flags from the arguments. They are resolved exactly as
// for hand-written commands and passed to the generated root as explicit
// --base-url, --tenant-id, and --api-key flags, which take precedence over
// anything the Go SDK reads from the environment or the config file.
//
// The generated root cannot take a bearer token, so a profile that
// authenticates with OAuth is selected through LANGSMITH_PROFILE and the SDK
// loads its token; the explicit --base-url still pins the host the token is
// sent to.
//
// With ifNotExists, a create operation the API rejects with 409 instead runs
// its lookup from generatedIfNotExists and prints the existing resource. When
// the lookup fails too, the 409 is reported.
//
// `apps get` also takes an app name, which resolveGeneratedCustomApp turns
// into its ID.
func runGenerated(cmd *cobra.Command, resource *cli.Command, path string, rest []string, flags globalFlags, jq, outputFile string, ifNotExists bool) error {
	argv := []string{"langsmith"}
	help := isHelpInvocation(resource, rest)
	customAppName := ""
	var opts client.Options
	if !help {
		var err error
		opts, err = resolveAuthenticatedOptions(flags)
		if err != nil {
			return err
		}
		argv = append(argv, "--base-url="+opts.APIURL)
		if opts.WorkspaceID != "" {
			argv = append(argv, "--tenant-id="+opts.WorkspaceID)
		}
		if opts.APIKey != "" {
			argv = append(argv, "--api-key="+opts.APIKey)
		}
		if opts.ProfileName != "" {
			if err := os.Setenv("LANGSMITH_PROFILE", opts.ProfileName); err != nil {
				return err
			}
		}
		if rest, err = resolveGeneratedProject(cmd.Context(), resource, rest, opts); err != nil {
			return err
		}
		// After resolveGeneratedProject, so --project and --project-id count
		// as the --session-id they become when positionals are matched.
		if rest, err = escapeGeneratedPathArgs(resource, rest); err != nil {
			return err
		}
		if rest, customAppName, err = resolveGeneratedCustomApp(cmd.Context(), resource, rest, opts); err != nil {
			return err
		}
	}
	if help {
		jq, outputFile = "", ""
	}
	if outputFile != "" {
		// As with hand-written commands, --output writes the full response
		// and --jq is ignored.
		jq = ""
	}
	list := jq != "" && isGeneratedListOperation(resource, rest)
	listFileArray := outputFile != "" && listOutputAsArray(rest) && isGeneratedListOperation(resource, rest)
	if jq != "" || listFileArray {
		rest = withJQOutputFlags(rest)
	}
	argv = append(argv, resource.Name)
	base := len(argv)
	argv = append(argv, rest...)

	defer usage.WrapDefaultTransport()()
	defer client.WrapDefaultTransportWithAuthHint()()

	runArgv := func(argv []string) ([]byte, error) {
		generated.CommandErrorBuffer.Reset()
		run := func() error { return generated.Command.Run(cmd.Context(), argv) }
		if jq != "" || outputFile != "" {
			return captureGeneratedStdout(run)
		}
		return nil, run()
	}
	if resource.Name == "sql" {
		if op := generatedOperation(resource, "query"); op != nil {
			original := op.Action
			var w io.Writer = cmd.OutOrStdout()
			if outputFile != "" {
				// captureGeneratedStdout replaces os.Stdout while the
				// operation runs, so look it up on each write.
				w = stdoutWriter{}
			}
			op.Action = sqlQueryAction(original, w, opts, jq)
			defer func() { op.Action = original }()
		}
	}
	out, err := runArgv(argv)
	if err != nil && ifNotExists && isHTTP409(err) {
		if lookup, ok := ifNotExistsLookupArgs(resource, rest); ok {
			if lookupOut, lookupErr := runArgv(append(slices.Clone(argv[:base]), lookup...)); lookupErr == nil {
				out, err = lookupOut, nil
			}
		}
	}
	if err != nil {
		printGeneratedError(cmd.ErrOrStderr(), err)
		hint := generatedNotFoundHint(cmd.Root(), err, resource, path, rest)
		if hint = customAppsGetNotFoundHint(hint, err, resource, rest, customAppName); hint != "" {
			fmt.Fprintln(cmd.ErrOrStderr(), "hint: "+hint)
		}
		if hint := oldServerHint(cmd.Context(), opts, err); hint != "" {
			fmt.Fprintln(cmd.ErrOrStderr(), "hint: "+hint)
		}
		if hint := planLimitHint(err, func() string { return opts.APIURL }); hint != "" {
			fmt.Fprintln(cmd.ErrOrStderr(), "hint: "+hint)
		}
		showFeedbackHint(cmd)
		exitGenerated(generatedExitCode(cmd.ErrOrStderr(), err, jq != "" || argsRequestJSON(rest)))
		return nil
	}
	if outputFile != "" {
		if listFileArray {
			if out, err = generatedListFileContents(out); err != nil {
				return err
			}
		}
		return writeOutputFile(outputFile, out, cmd.ErrOrStderr())
	}
	if jq == "" {
		return nil
	}
	model, err := jqModel(out, list)
	if err != nil {
		return err
	}
	return output.RenderJQ(os.Stdout, model, jq)
}

// generatedExitCode returns the exit code for a generated command's error: the
// generated tree's own code for its errors that carry one, and otherwise the
// shared mapping (see processExitCode), which may write a warning to w.
func generatedExitCode(w io.Writer, err error, asJSON bool) int {
	var exitErr cli.ExitCoder
	if exitcode.For(err) == exitcode.Input && errors.As(err, &exitErr) && exitErr.ExitCode() != 0 {
		return exitErr.ExitCode()
	}
	return processExitCode(w, err, asJSON)
}

// isHelpInvocation reports whether args only ask for help, which needs no
// credentials.
func isHelpInvocation(resource *cli.Command, args []string) bool {
	if hasHelpFlag(args, generatedArgValueFlags(resource, args)) {
		return true
	}
	arg, ok := firstPositional(args, generatedValueFlags())
	return !ok || arg == "help"
}

// translateGlobalFlags removes langsmith's global auth and routing flags from
// args and returns their values. The generated root's own spellings,
// --base-url and --tenant-id, are accepted as aliases of --api-url and
// --workspace.
func translateGlobalFlags(args []string) (rest []string, flags globalFlags, err error) {
	targets := map[string]*string{
		"--api-key":      &flags.APIKey,
		"--api-url":      &flags.APIURL,
		"--base-url":     &flags.APIURL,
		"--profile":      &flags.Profile,
		"--workspace":    &flags.WorkspaceID,
		"--workspace-id": &flags.WorkspaceID,
		"--tenant-id":    &flags.WorkspaceID,
		"--skill":        &flags.Skill,
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		flag, value, hasValue := strings.Cut(arg, "=")
		target, ok := targets[flag]
		if !ok {
			rest = append(rest, arg)
			continue
		}
		if !hasValue {
			if i+1 >= len(args) {
				return nil, flags, fmt.Errorf("flag needs an argument: %s", flag)
			}
			value = args[i+1]
			i++
		}
		*target = value
	}
	return rest, flags, nil
}

// generatedNotFoundHint names the list command that finds valid IDs when an
// operation other than list gets a 404. path is the command path the
// resource's operations are mounted under; the list command there may be
// generated or hand-written. A generated list's required flags are spelled
// out so the command runs as printed.
func generatedNotFoundHint(root *cobra.Command, err error, resource *cli.Command, path string, args []string) string {
	if !isHTTP404(err) || operationName(resource, args, generatedValueFlags()) == "list" {
		return ""
	}
	list, _, findErr := root.Find(append(strings.Fields(path)[1:], "list"))
	if findErr != nil {
		return ""
	}
	// A resource mounted under a group has a cobra child for each operation;
	// a standalone one is a single forwarding command, so look in its
	// generated operations instead.
	mounted := list.Name() == "list" && list.Parent().CommandPath() == path
	standalone := list.CommandPath() == path && slices.ContainsFunc(resource.Commands, func(c *cli.Command) bool { return c.Name == "list" })
	if !mounted && !standalone {
		return ""
	}
	command := path + " list"
	if list.Annotations[generatedAnnotation] != "" {
		command += generatedListRequiredArgs(resource, args)
	}
	return fmt.Sprintf("the API found nothing at that ID in this workspace (HTTP 404). Run `%s` to find valid IDs.", command)
}

// generatedListRequiredArgs spells the flags resource's list operation
// requires, such as the parent queue ID of a queue item. A flag the failed
// operation was given keeps its value; any other gets a <name> placeholder.
func generatedListRequiredArgs(resource *cli.Command, args []string) string {
	idx := slices.IndexFunc(resource.Commands, func(c *cli.Command) bool { return c.Name == "list" })
	if idx < 0 {
		return ""
	}
	var b strings.Builder
	for _, f := range resource.Commands[idx].Flags {
		required, ok := f.(interface{ IsRequiredAsFlagOrStdin() bool })
		if !ok || !required.IsRequiredAsFlagOrStdin() {
			continue
		}
		name := f.Names()[0]
		value := "<" + name + ">"
		// A value read from a file (@path) is resolved only inside the
		// generated tree, so the hint can't name it.
		if _, v, err := extractValueFlag(args, "--"+name); err == nil && v != "" && !strings.HasPrefix(v, "@") {
			value = v
			if strings.ContainsFunc(v, func(r rune) bool {
				return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.:", r))
			}) {
				value = shellQuote(v)
			}
		}
		fmt.Fprintf(&b, " --%s %s", name, value)
	}
	return b.String()
}

func printGeneratedError(w io.Writer, err error) {
	var apiErr *langsmith.Error
	if errors.As(err, &apiErr) {
		fmt.Fprintf(w, "%s %q: %d %s\n", apiErr.Request.Method, apiErr.Request.URL, apiErr.Response.StatusCode, http.StatusText(apiErr.Response.StatusCode))
		if body := gjson.Parse(apiErr.JSON.RawJSON()); body.Exists() {
			fmt.Fprintln(w, body.Raw)
		}
		return
	}
	if generated.CommandErrorBuffer.Len() > 0 {
		_, _ = w.Write(generated.CommandErrorBuffer.Bytes())
		return
	}
	fmt.Fprintln(w, err.Error())
}

// oldServerHint explains a generated command's 404 on a self-hosted release:
// the server may predate the endpoint. Generated commands don't check the
// server version before the request, so a missing route and a missing ID both
// come back as 404. Cloud and an unknown version get no hint.
func oldServerHint(ctx context.Context, opts client.Options, err error) string {
	if !isHTTP404(err) || !opts.HasAuth() || isCloudAPIURL(opts.APIURL) {
		return ""
	}
	version, ok := client.NewWithOptions(opts).SelfHostedRelease(ctx)
	if !ok {
		return ""
	}
	return fmt.Sprintf("this command may need a newer LangSmith server (this one is %s).", version)
}

// isCloudAPIURL reports whether apiURL is a LangSmith Cloud API origin. Cloud
// builds can report a numeric version in /info, so the version alone doesn't
// show that a server is self-hosted.
func isCloudAPIURL(apiURL string) bool {
	u, err := url.Parse(apiURL)
	return err == nil && isCloudAPIHost(u.Hostname())
}

// readOnlyDefaultTransport makes http.DefaultTransport, which the generated
// tree sends its requests through, refuse every request that may change data,
// and returns a function that restores it.
func readOnlyDefaultTransport() (restore func()) {
	prev := http.DefaultTransport
	http.DefaultTransport = readOnlyTransport{base: prev}
	return func() { http.DefaultTransport = prev }
}

type readOnlyTransport struct{ base http.RoundTripper }

func (t readOnlyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	switch req.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return t.base.RoundTrip(req)
	}
	if req.Body != nil {
		_ = req.Body.Close()
	}
	return nil, fmt.Errorf("--dry-run: refusing to send %s %s; nothing was changed", req.Method, req.URL.Path)
}
