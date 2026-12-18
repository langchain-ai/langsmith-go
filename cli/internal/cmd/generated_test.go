package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	generated "github.com/langchain-ai/langsmith-go/cli/internal/generated/pkg/cmd"
	"github.com/spf13/cobra"
	"github.com/urfave/cli/v3"
)

func TestGeneratedCommandsAreRegistered(t *testing.T) {
	root := NewRootCmd("dev", "dev")
	for _, resource := range generatedResources() {
		for _, op := range resource.Commands {
			args := append(strings.Split(resource.Name, ":"), op.Name)
			c, _, err := root.Find(args)
			if err != nil || c.Annotations[generatedAnnotation] != resource.Name {
				t.Errorf("langsmith %s does not reach generated %s", strings.Join(args, " "), resource.Name)
			}
		}
	}
}

func TestNoGeneratedOperationIsShadowed(t *testing.T) {
	if shadowed := shadowedGeneratedOperations(NewRootCmd("dev", "dev")); len(shadowed) > 0 {
		t.Errorf("hand-written commands hide these generated operations; add skip: [cli] to them in stainless.yml:\n%s",
			strings.Join(shadowed, "\n"))
	}
}

// handWrittenProjects returns a root with a hand-written `projects` command,
// aliased sessions, that has a `list` subcommand.
func handWrittenProjects() *cobra.Command {
	root := &cobra.Command{Use: "langsmith"}
	projects := &cobra.Command{Use: "projects", Aliases: []string{"project", "sessions"}}
	projects.AddCommand(&cobra.Command{Use: "list", Run: func(*cobra.Command, []string) {}})
	root.AddCommand(projects)
	return root
}

func resource(name string, ops ...string) *cli.Command {
	r := &cli.Command{Name: name, Category: "API RESOURCE"}
	for _, op := range ops {
		r.Commands = append(r.Commands, &cli.Command{Name: op, Usage: op + " things"})
	}
	return r
}

// commandPath resolves args from root and returns the matched command's path
// and the generated resource it runs, if any.
func commandPath(t *testing.T, root *cobra.Command, args ...string) (path, resource string) {
	t.Helper()
	c, rest, err := root.Find(args)
	if err != nil || len(rest) > 0 {
		t.Fatalf("Find(%q) = %v, rest %q", args, err, rest)
	}
	return c.CommandPath(), c.Annotations[generatedAnnotation]
}

func TestMountGeneratedMergesIntoHandWrittenCommand(t *testing.T) {
	root := handWrittenProjects()
	mountGeneratedResources(root, []*cli.Command{resource("sessions", "list", "create")})

	if path, r := commandPath(t, root, "projects", "create"); path != "langsmith projects create" || r != "sessions" {
		t.Errorf("projects create = %q (%q), want the generated sessions create", path, r)
	}
	if _, r := commandPath(t, root, "projects", "list"); r != "" {
		t.Errorf("projects list runs generated %q, want the hand-written command", r)
	}
	if got := len(root.Commands()); got != 1 {
		t.Errorf("root has %d commands, want 1", got)
	}
}

func TestMountGeneratedNestsSubresources(t *testing.T) {
	root := handWrittenProjects()
	mountGeneratedResources(root, []*cli.Command{resource("sessions:insights", "list"), resource("datasets:versions", "diff")})

	for _, args := range [][]string{{"projects", "insights"}, {"project", "insights"}, {"sessions", "insights"}} {
		if path, r := commandPath(t, root, args...); path != "langsmith projects insights" || r != "sessions:insights" {
			t.Errorf("%q = %q (%q), want langsmith projects insights", args, path, r)
		}
	}
	if path, r := commandPath(t, root, "datasets", "versions"); path != "langsmith datasets versions" || r != "datasets:versions" {
		t.Errorf("datasets versions = %q (%q)", path, r)
	}
}

func TestMountGeneratedIgnoresOrder(t *testing.T) {
	queues, items := resource("queues", "list"), resource("queues:items", "list")
	for _, order := range [][]*cli.Command{{queues, items}, {items, queues}} {
		root := &cobra.Command{Use: "langsmith"}
		mountGeneratedResources(root, order)
		if path, r := commandPath(t, root, "queues", "list"); path != "langsmith queues list" || r != "queues" {
			t.Errorf("order %s: queues list = %q (%q)", order[0].Name, path, r)
		}
		if path, r := commandPath(t, root, "queues", "items"); path != "langsmith queues items" || r != "queues:items" {
			t.Errorf("order %s: queues items = %q (%q)", order[0].Name, path, r)
		}
	}
}

func TestMountGeneratedEmptyGroupRejectsUnknownSubcommand(t *testing.T) {
	root := &cobra.Command{Use: "langsmith"}
	mountGeneratedResources(root, []*cli.Command{resource("datasets:versions", "diff")})
	root.SetArgs([]string{"datasets", "versionz"})
	root.SetOut(&bytes.Buffer{})
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), `unknown command "versionz"`) {
		t.Errorf("err = %v, want unknown command", err)
	}
}

func TestMountGeneratedKeepsOperationAliases(t *testing.T) {
	root := handWrittenProjects()
	r := resource("sessions", "remove")
	r.Commands[0].Aliases = []string{"rm"}
	mountGeneratedResources(root, []*cli.Command{r})
	if path, _ := commandPath(t, root, "projects", "rm"); path != "langsmith projects remove" {
		t.Errorf("projects rm = %q, want langsmith projects remove", path)
	}
}

func TestMountGeneratedRenamesOperations(t *testing.T) {
	root := &cobra.Command{Use: "langsmith"}
	queues := []*cli.Command{
		resource("annotation-queues", "annotation-queues", "retrieve-annotation-queues", "update"),
		resource("annotation-queues:items", "list"),
	}
	renameGeneratedOperations(queues)
	mountGeneratedResources(root, queues)
	for _, name := range []string{"create", "list", "update"} {
		if path, r := commandPath(t, root, "annotation-queues", name); path != "langsmith annotation-queues "+name || r != "annotation-queues" {
			t.Errorf("annotation-queues %s = %q (%q)", name, path, r)
		}
	}
	group := subcommand(root, "annotation-queues")
	for _, generatedName := range []string{"annotation-queues", "retrieve-annotation-queues"} {
		if subcommand(group, generatedName) != nil {
			t.Errorf("annotation-queues %s is mounted under its generated name", generatedName)
		}
	}
}

func TestMountGeneratedPanicsOnGeneratedClash(t *testing.T) {
	queues, items := resource("queues", "items"), resource("queues:items", "list")
	for _, order := range [][]*cli.Command{{queues, items}, {items, queues}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("order %s: want a panic when the items operation clashes with the items subresource", order[0].Name)
				}
			}()
			mountGeneratedResources(&cobra.Command{Use: "langsmith"}, order)
		}()
	}
}

func TestShadowedGeneratedOperations(t *testing.T) {
	root := handWrittenProjects()
	prev := generated.Command.Commands
	t.Cleanup(func() { generated.Command.Commands = prev })
	sessions := resource("sessions", "list", "create", "remove")
	sessions.Commands[2].Aliases = []string{"list"}
	generated.Command.Commands = []*cli.Command{sessions}
	mountGeneratedResources(root, generated.Command.Commands)

	if got := strings.Join(shadowedGeneratedOperations(root), ","); got != "langsmith projects list,langsmith projects list (alias of remove)" {
		t.Errorf("shadowed = %q, want the list operation and the list alias of remove", got)
	}
}

func TestTranslateGlobalFlags(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantRest  []string
		wantFlags globalFlags
		wantErr   string
	}{
		{
			name:      "extracts global flags",
			args:      []string{"list", "--workspace=ws", "--api-key", "k", "--format", "json"},
			wantRest:  []string{"list", "--format", "json"},
			wantFlags: globalFlags{APIKey: "k", WorkspaceID: "ws"},
		},
		{
			name:      "accepts the generated spellings",
			args:      []string{"--base-url", "https://host", "--tenant-id=ws", "list"},
			wantRest:  []string{"list"},
			wantFlags: globalFlags{APIURL: "https://host", WorkspaceID: "ws"},
		},
		{
			name:      "extracts --profile and --workspace-id",
			args:      []string{"--profile", "dev", "list", "--workspace-id", "ws"},
			wantRest:  []string{"list"},
			wantFlags: globalFlags{Profile: "dev", WorkspaceID: "ws"},
		},
		{
			name:      "extracts --skill",
			args:      []string{"list", "--skill", "langchain-agent-tracing"},
			wantRest:  []string{"list"},
			wantFlags: globalFlags{Skill: "langchain-agent-tracing"},
		},
		{
			name:     "passes other flags through",
			args:     []string{"delete", "--webhook-id", "1", "--url=https://example.com"},
			wantRest: []string{"delete", "--webhook-id", "1", "--url=https://example.com"},
		},
		{
			name:    "missing value",
			args:    []string{"list", "--profile"},
			wantErr: "flag needs an argument: --profile",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rest, flags, err := translateGlobalFlags(tt.args)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(rest, " ") != strings.Join(tt.wantRest, " ") {
				t.Errorf("rest = %q, want %q", rest, tt.wantRest)
			}
			if flags != tt.wantFlags {
				t.Errorf("flags = %+v, want %+v", flags, tt.wantFlags)
			}
		})
	}
}

func TestOperationName(t *testing.T) {
	resource := &cli.Command{Commands: []*cli.Command{{Name: "delete"}, {Name: "list"}}}
	valueFlags := generatedValueFlags()
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"operation first", []string{"delete", "--webhook-id", "1"}, "delete"},
		{"after --transform and its value", []string{"--transform", "id", "delete"}, "delete"},
		{"after --transform=value", []string{"--transform=id", "delete"}, "delete"},
		{"after --transform-error", []string{"--transform-error", "x", "delete"}, "delete"},
		{"after --format-error", []string{"--format-error", "json", "delete"}, "delete"},
		{"after --format", []string{"--format", "json", "list"}, "list"},
		{"after a boolean flag", []string{"--debug", "delete"}, "delete"},
		{"after a boolean short flag", []string{"-r", "list"}, "list"},
		{"flag value equal to an operation name", []string{"list", "--url", "delete"}, "list"},
		{"unknown first positional", []string{"other", "delete"}, ""},
		{"no positional", []string{"--help"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := operationName(resource, tt.args, valueFlags); got != tt.want {
				t.Errorf("operationName(%q) = %q, want %q", tt.args, got, tt.want)
			}
		})
	}
}

func TestIsDeleteOperation(t *testing.T) {
	for name, want := range map[string]bool{
		"delete":      true,
		"delete-all":  true,
		"bulk-delete": true,
		"list":        false,
		"undelete":    false,
		"deleted-at":  false,
	} {
		if got := isDeleteOperation(name); got != want {
			t.Errorf("isDeleteOperation(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestIsDeleteInvocationConfirmsBulkDelete(t *testing.T) {
	resource := &cli.Command{Commands: []*cli.Command{{Name: "bulk-delete"}, {Name: "list"}}}
	valueFlags := generatedValueFlags()
	if !isDeleteInvocation(resource, []string{"bulk-delete", "--evaluator-id", "1"}, valueFlags) {
		t.Error("bulk-delete runs without confirmation")
	}
	// An unrecognized flag hides the operation, so any delete operation named counts.
	if !isDeleteInvocation(resource, []string{"--unknown", "x", "bulk-delete"}, valueFlags) {
		t.Error("bulk-delete after an unknown flag runs without confirmation")
	}
	if isDeleteInvocation(resource, []string{"list"}, valueFlags) {
		t.Error("list asks for confirmation")
	}
}

// A renamed operation run by its old name, with "delete" as a flag value, reads
// rather than deletes, so it doesn't ask for confirmation.
func TestIsDeleteInvocationResolvesRenamedOperations(t *testing.T) {
	resource := &cli.Command{Commands: []*cli.Command{{Name: "get", Aliases: []string{"retrieve"}}, {Name: "delete"}}}
	valueFlags := generatedValueFlags()
	if got := operationName(resource, []string{"retrieve", "--agent-id", "delete"}, valueFlags); got != "get" {
		t.Errorf("operationName = %q, want get", got)
	}
	if isDeleteInvocation(resource, []string{"retrieve", "--agent-id", "delete"}, valueFlags) {
		t.Error("agents retrieve --agent-id delete asks for confirmation")
	}
}

// generatedRequest is a request a generated command sent to a fake API.
type generatedRequest struct {
	host, method, path, apiKey, tenant, authorization string
}

// fakeGeneratedAPI returns a server that records each request into requests.
func fakeGeneratedAPI(t *testing.T, requests *[]generatedRequest) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, generatedRequest{
			host: r.Host, method: r.Method, path: r.URL.Path,
			apiKey: r.Header.Get("X-Api-Key"), tenant: r.Header.Get("X-Tenant-Id"),
			authorization: r.Header.Get("Authorization"),
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
	}))
	t.Cleanup(ts.Close)
	return ts
}

// writeGeneratedConfig points the CLI and the SDK at a config file with the
// given profiles.
func writeGeneratedConfig(t *testing.T, config string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
}

// runGeneratedCommand runs `langsmith <args>` in-process and returns the
// command error and the generated tree's exit code.
func runGeneratedCommand(t *testing.T, stdin string, args ...string) (stderr string, exitCode int, err error) {
	t.Helper()
	prevExit := exitGenerated
	exitGenerated = func(code int) { exitCode = code }
	t.Cleanup(func() { exitGenerated = prevExit })

	root := NewRootCmd("dev", "dev")
	var errBuf bytes.Buffer
	root.SetArgs(args)
	root.SetIn(strings.NewReader(stdin))
	root.SetErr(&errBuf)
	captureStdout(t, func() { err = root.Execute() })
	return errBuf.String(), exitCode, err
}

func TestGeneratedDeleteConfirmsAfterGeneratedValueFlags(t *testing.T) {
	fakeTerminal(t)
	isolateGeneratedAuth(t)
	var requests []generatedRequest
	ts := fakeGeneratedAPI(t, &requests)
	for _, transform := range [][]string{{"--transform", "id"}, {"--transform=id"}, {"--format-error", "json"}} {
		t.Run(strings.Join(transform, " "), func(t *testing.T) {
			requests = nil
			args := append([]string{"--api-url", ts.URL, "--api-key", "k", "prompt-webhooks"}, transform...)
			args = append(args, "delete", "--webhook-id", "11111111-1111-1111-1111-111111111111")
			_, _, err := runGeneratedCommand(t, "n\n", args...)
			if err == nil || !strings.Contains(err.Error(), "not confirmed") {
				t.Errorf("err = %v, want the delete to need confirmation", err)
			}
			if len(requests) != 0 {
				t.Errorf("sent %d requests without confirmation", len(requests))
			}
		})
	}
}

// The old --transformations flag of `datasets update` is kept by
// generatedFlagRenames, which the generated contract cases cannot cover: CI
// runs them against langsmith-cli main, before this code is exported there.
// Using it prints a deprecation warning that names the new flag.
func TestGeneratedDatasetsUpdateAcceptsOldTransformationsFlag(t *testing.T) {
	isolateGeneratedAuth(t)
	const value = "[{path: [inputs, messages], transformation_type: convert_to_openai_message}]"
	for _, tt := range []struct {
		name    string
		flag    []string
		warning string
	}{
		{"flag and value", []string{"--transformations", value},
			"warning: flag --transformations is deprecated and will be removed in 1.0.0; use --transformation instead."},
		{"flag=value", []string{"--transformations=" + value},
			"warning: flag --transformations is deprecated and will be removed in 1.0.0; use --transformation instead."},
		{"json output", []string{"--transformations", value, "--format", "json"},
			`{"deprecated":true,"kind":"flag","name":"--transformations","removed_in":"1.0.0","replacement":"--transformation"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var requests []recordedRequest
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				requests = append(requests, recordedRequest{method: r.Method, path: r.URL.Path, body: body})
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte("{}"))
			}))
			defer ts.Close()
			const path = "/api/v1/datasets/11111111-1111-1111-1111-111111111111"
			args := []string{"--api-url", ts.URL, "--api-key", "k", "datasets", "update",
				"--dataset-id", "11111111-1111-1111-1111-111111111111"}
			stderr, exitCode, err := runGeneratedCommand(t, "", append(args, tt.flag...)...)
			if err != nil || exitCode != 0 {
				t.Fatalf("err = %v, exit code = %d\nstderr: %s", err, exitCode, stderr)
			}
			if !strings.Contains(stderr, tt.warning) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, tt.warning)
			}
			if len(requests) != 1 {
				t.Fatalf("sent %d requests, want 1", len(requests))
			}
			if got := requests[0]; got.method != http.MethodPatch || got.path != path {
				t.Errorf("request = %s %s, want PATCH %s", got.method, got.path, path)
			}
			assertJSONBody(t, requests[0].body, map[string]any{"transformations": []any{
				map[string]any{"path": []any{"inputs", "messages"}, "transformation_type": "convert_to_openai_message"},
			}})
		})
	}
}

// `datasets splits create` calls an endpoint the API deprecates. It is hidden
// from help and still runs, with a deprecation warning on stderr that names
// the replacement; `datasets splits get` does not warn.
func TestGeneratedDatasetsSplitsCreateIsDeprecated(t *testing.T) {
	isolateGeneratedAuth(t)
	const datasetID = "11111111-1111-1111-1111-111111111111"
	const textWarning = "warning: command langsmith datasets splits create is deprecated and will be removed in 1.0.0; use langsmith datasets examples update-metadata instead."
	create := []string{"datasets", "splits", "create", "--dataset-id", datasetID,
		"--example", "22222222-2222-2222-2222-222222222222", "--split-name", "test"}
	for _, tt := range []struct {
		name    string
		args    []string
		method  string
		warning string
	}{
		{"create", create, http.MethodPut, textWarning},
		{"create json", append(slices.Clone(create), "--format", "json"), http.MethodPut,
			`{"deprecated":true,"kind":"command","name":"langsmith datasets splits create","removed_in":"1.0.0","replacement":"langsmith datasets examples update-metadata"`},
		{"jq before the operation", append([]string{"datasets", "splits", "--jq", "."}, create[2:]...), http.MethodPut,
			`{"deprecated":true,"kind":"command","name":"langsmith datasets splits create"`},
		{"get", []string{"datasets", "splits", "get", "--dataset-id", datasetID}, http.MethodGet, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var requests []recordedRequest
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, recordedRequest{method: r.Method, path: r.URL.Path})
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte("[]"))
			}))
			defer ts.Close()
			args := append([]string{"--api-url", ts.URL, "--api-key", "k"}, tt.args...)
			stderr, exitCode, err := runGeneratedCommand(t, "", args...)
			if err != nil || exitCode != 0 {
				t.Fatalf("err = %v, exit code = %d\nstderr: %s", err, exitCode, stderr)
			}
			if tt.warning == "" && strings.Contains(stderr, "deprecated") {
				t.Errorf("stderr = %q, want no deprecation warning", stderr)
			}
			if tt.warning != "" && !strings.Contains(stderr, tt.warning) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, tt.warning)
			}
			want := "/api/v1/datasets/" + datasetID + "/splits"
			if len(requests) != 1 || requests[0].method != tt.method || requests[0].path != want {
				t.Errorf("requests = %+v, want one %s %s", requests, tt.method, want)
			}
		})
	}

	for _, r := range generatedResources() {
		for _, op := range r.Commands {
			if r.Name == "datasets:splits" && op.Hidden != (op.Name == "create") {
				t.Errorf("datasets splits %s hidden = %v, want only create hidden", op.Name, op.Hidden)
			}
		}
	}
}

// projects update still calls the v1 endpoint and warns that it is
// deprecated in favor of projects update-v2, which calls v2 without a warning.
// The generated contract cases cannot cover the warning: CI runs them against
// langsmith-cli main, before this code is exported there.
func TestGeneratedProjectsUpdateIsDeprecated(t *testing.T) {
	isolateGeneratedAuth(t)
	const id = "11111111-1111-1111-1111-111111111111"
	for _, tt := range []struct {
		name     string
		args     []string
		wantPath string
		warning  string
	}{
		{"update", []string{"update"}, "/api/v1/sessions/" + id,
			"warning: command langsmith projects update is deprecated and will be removed in 1.0.0; use langsmith projects update-v2 instead."},
		{"update json output", []string{"update", "--format", "json"}, "/api/v1/sessions/" + id,
			`{"deprecated":true,"kind":"command","name":"langsmith projects update","removed_in":"1.0.0","replacement":"langsmith projects update-v2"`},
		{"update-v2", []string{"update-v2"}, "/api/v2/sessions/" + id, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var requests []recordedRequest
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				requests = append(requests, recordedRequest{method: r.Method, path: r.URL.Path, body: body})
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte("{}"))
			}))
			defer ts.Close()
			args := append([]string{"--api-url", ts.URL, "--api-key", "k", "projects"}, tt.args...)
			args = append(args, "--session-id", id, "--name", "renamed")
			stderr, exitCode, err := runGeneratedCommand(t, "", args...)
			if err != nil || exitCode != 0 {
				t.Fatalf("err = %v, exit code = %d\nstderr: %s", err, exitCode, stderr)
			}
			if tt.warning == "" && strings.Contains(stderr, "deprecated") {
				t.Errorf("stderr = %q, want no deprecation warning", stderr)
			}
			if !strings.Contains(stderr, tt.warning) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, tt.warning)
			}
			if len(requests) != 1 {
				t.Fatalf("sent %d requests, want 1", len(requests))
			}
			if got := requests[0]; got.method != http.MethodPatch || got.path != tt.wantPath {
				t.Errorf("request = %s %s, want PATCH %s", got.method, got.path, tt.wantPath)
			}
			assertJSONBody(t, requests[0].body, map[string]any{"name": "renamed"})
		})
	}
}

func TestGeneratedCommandAuth(t *testing.T) {
	tests := []struct {
		name string
		// config holds the profiles; {{profile}} is the profile server's URL.
		config  string
		env     map[string]string
		args    []string
		wantErr string
		// wantProfileHost says the request goes to the profile server rather
		// than the LANGSMITH_ENDPOINT server.
		wantProfileHost bool
		wantAPIKey      string
		wantTenant      string
		wantAuth        string
		wantExit        int
	}{
		{
			name:            "--profile ignores LANGSMITH_ENDPOINT",
			config:          `{"current_profile":"other","profiles":{"other":{"api_key":"other-key"},"dev":{"api_url":"{{profile}}","api_key":"dev-key","workspace_id":"dev-ws"}}}`,
			env:             map[string]string{"LANGSMITH_ENDPOINT": "{{endpoint}}"},
			args:            []string{"--profile", "dev"},
			wantProfileHost: true,
			wantAPIKey:      "dev-key",
			wantTenant:      "dev-ws",
		},
		{
			name:            "--profile with OAuth sends its token only to the profile host",
			config:          `{"profiles":{"dev":{"api_url":"{{profile}}","oauth":{"access_token":"dev-token","expires_at":"2999-01-01T00:00:00Z"}}}}`,
			env:             map[string]string{"LANGSMITH_ENDPOINT": "{{endpoint}}"},
			args:            []string{"--profile", "dev"},
			wantProfileHost: true,
			wantAuth:        "Bearer dev-token",
		},
		{
			name:    "missing --profile fails",
			config:  `{"profiles":{"dev":{"api_url":"{{profile}}","api_key":"dev-key"}}}`,
			env:     map[string]string{"LANGSMITH_API_KEY": "env-key", "LANGSMITH_ENDPOINT": "{{endpoint}}"},
			args:    []string{"--profile", "typo"},
			wantErr: "profile not found: typo",
		},
		{
			name:       "LANGSMITH_WORKSPACE_ID wins over LANGSMITH_TENANT_ID",
			env:        map[string]string{"LANGSMITH_API_KEY": "env-key", "LANGSMITH_ENDPOINT": "{{endpoint}}", "LANGSMITH_TENANT_ID": "tenant-env", "LANGSMITH_WORKSPACE_ID": "workspace-env"},
			wantAPIKey: "env-key",
			wantTenant: "workspace-env",
		},
		{
			name:       "--workspace wins over the environment",
			env:        map[string]string{"LANGSMITH_API_KEY": "env-key", "LANGSMITH_ENDPOINT": "{{endpoint}}", "LANGSMITH_TENANT_ID": "tenant-env", "LANGSMITH_WORKSPACE_ID": "workspace-env"},
			args:       []string{"--workspace", "flag-ws"},
			wantAPIKey: "env-key",
			wantTenant: "flag-ws",
		},
		{
			name:     "no credentials",
			env:      map[string]string{"LANGSMITH_ENDPOINT": "{{endpoint}}"},
			wantErr:  "not authenticated",
			wantExit: exitcode.Auth,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateGeneratedAuth(t)
			var profileRequests, endpointRequests []generatedRequest
			profileServer := fakeGeneratedAPI(t, &profileRequests)
			endpointServer := fakeGeneratedAPI(t, &endpointRequests)
			expand := strings.NewReplacer("{{profile}}", profileServer.URL, "{{endpoint}}", endpointServer.URL).Replace
			config := tt.config
			if config == "" {
				config = `{}`
			}
			writeGeneratedConfig(t, expand(config))
			for key, value := range tt.env {
				t.Setenv(key, expand(value))
			}

			args := append(append([]string{}, tt.args...), "prompt-webhooks", "list")
			stderr, exitCode, err := runGeneratedCommand(t, "", args...)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				if tt.wantExit != 0 && exitcode.For(err) != tt.wantExit {
					t.Errorf("exit code = %d, want %d", exitcode.For(err), tt.wantExit)
				}
				if n := len(profileRequests) + len(endpointRequests); n != 0 {
					t.Errorf("sent %d requests, want none", n)
				}
				return
			}
			if err != nil || exitCode != 0 {
				t.Fatalf("err = %v, exit code %d, stderr: %s", err, exitCode, stderr)
			}
			got, other := endpointRequests, profileRequests
			if tt.wantProfileHost {
				got, other = profileRequests, endpointRequests
			}
			if len(got) != 1 || len(other) != 0 {
				t.Fatalf("expected server got %d requests, the other %d; want 1 and 0", len(got), len(other))
			}
			if got[0].apiKey != tt.wantAPIKey {
				t.Errorf("X-Api-Key = %q, want %q", got[0].apiKey, tt.wantAPIKey)
			}
			if got[0].authorization != tt.wantAuth {
				t.Errorf("Authorization = %q, want %q", got[0].authorization, tt.wantAuth)
			}
			if got[0].tenant != tt.wantTenant {
				t.Errorf("X-Tenant-Id = %q, want %q", got[0].tenant, tt.wantTenant)
			}
		})
	}
}

func TestGeneratedDeletePromptRedactsAPIKey(t *testing.T) {
	fakeTerminal(t)
	isolateGeneratedAuth(t)
	var requests []generatedRequest
	ts := fakeGeneratedAPI(t, &requests)
	const secret = "secret-api-key-value"
	for _, keyArgs := range [][]string{{"--api-key", secret}, {"--api-key=" + secret}} {
		t.Run(keyArgs[0], func(t *testing.T) {
			args := append([]string{"--api-url", ts.URL}, keyArgs...)
			args = append(args, "prompt-webhooks", "delete", "--webhook-id", "11111111-1111-1111-1111-111111111111")
			stderr, _, err := runGeneratedCommand(t, "n\n", args...)
			if err == nil || !strings.Contains(err.Error(), "not confirmed") {
				t.Fatalf("err = %v, want the delete prompt", err)
			}
			if !strings.Contains(stderr, "Command: langsmith prompt-webhooks") {
				t.Errorf("stderr = %q, want the command echoed", stderr)
			}
			if strings.Contains(stderr, secret) || strings.Contains(err.Error(), secret) {
				t.Errorf("prompt output leaks the API key: %q", stderr)
			}
		})
	}
}

func TestGeneratedSandboxUsageRawOutput(t *testing.T) {
	isolateGeneratedAuth(t)
	const body = `{"items":[],"next_cursor":"next-page","totals":{"vcpu_hours":"1.25"},"daily":{"entries":[{"period_start":"2026-10-01T00:00:00Z","is_other":true,"vcpu_hours":"1.25"}]}}`
	requests := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if requests > 1 {
			http.Error(w, "raw output must stop after one page", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer ts.Close()
	previousExit := exitGenerated
	exitGenerated = func(code int) { t.Errorf("unexpected CLI exit: %d", code) }
	t.Cleanup(func() { exitGenerated = previousExit })
	root := NewRootCmd("dev", "dev")
	root.SetArgs([]string{"--api-url", ts.URL, "--api-key", "test-key", "sandboxes", "list-usage-costs",
		"--start-time", "2026-10-01T00:00:00Z", "--end-time", "2026-10-02T00:00:00Z",
		"--granularity", "RESOURCE", "--include-totals", "--include-daily", "--format", "raw"})
	stdout := captureStdout(t, func() {
		if err := root.Execute(); err != nil {
			t.Fatal(err)
		}
	})
	var got, want any
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}
	if err := json.Unmarshal([]byte(body), &want); err != nil {
		t.Fatal(err)
	}
	if requests != 1 || !reflect.DeepEqual(got, want) {
		t.Fatalf("raw output = %s after %d requests; want the complete single-page response", stdout, requests)
	}
}

func TestGeneratedCommandPrintsJSONWhenPiped(t *testing.T) {
	isolateGeneratedAuth(t)
	const body = `{"id":"11111111-1111-1111-1111-111111111111","name":"my-dataset","description":"two\nlines"}`
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer ts.Close()
	previousExit := exitGenerated
	exitGenerated = func(code int) { t.Errorf("unexpected CLI exit: %d", code) }
	t.Cleanup(func() { exitGenerated = previousExit })
	run := func(extra ...string) string {
		root := NewRootCmd("dev", "dev")
		root.SetArgs(append([]string{"--api-url", ts.URL, "--api-key", "test-key", "datasets", "update",
			"--dataset-id", "11111111-1111-1111-1111-111111111111", "--name", "my-dataset"}, extra...))
		return captureStdout(t, func() {
			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}
		})
	}

	stdout := run()
	var got, want any
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("piped output without --format is not JSON: %v\n%s", err, stdout)
	}
	if err := json.Unmarshal([]byte(body), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("output = %s, want %s", stdout, body)
	}
	if stdout = run("--format", "pretty"); json.Valid([]byte(stdout)) {
		t.Fatalf("--format pretty should win over the piped default, got JSON:\n%s", stdout)
	}
}

func TestGeneratedNotFoundNamesListCommand(t *testing.T) {
	isolateGeneratedAuth(t)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"detail":"Not found"}`))
	}))
	defer ts.Close()
	for _, tt := range []struct {
		name     string
		args     []string
		wantHint bool
		hint     string
	}{
		{"get by ID", []string{"datasets", "update", "--dataset-id", "11111111-1111-1111-1111-111111111111", "--name", "x"}, true, "Run `langsmith datasets list` to find valid IDs."},
		{"standalone resource", []string{"prompt-webhooks", "retrieve", "--webhook-id", "11111111-1111-1111-1111-111111111111"}, true, "Run `langsmith prompt-webhooks list` to find valid IDs."},
		{"list with required flags", []string{"annotation-queues", "items", "update", "--queue-id", "22222222-2222-2222-2222-222222222222", "--item-id", "11111111-1111-1111-1111-111111111111"}, true, "Run `langsmith annotation-queues items list --queue-id 22222222-2222-2222-2222-222222222222 --status <status>` to find valid IDs."},
		{"hand-written list", []string{"apps", "get", "--custom-app-id", "11111111-1111-1111-1111-111111111111"}, true, "Run `langsmith apps list` to find valid IDs. A self-hosted release from before the v2 custom apps routes also answers 404 here."},
		{"list", []string{"prompt-webhooks", "list"}, false, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"--api-url", ts.URL, "--api-key", "k"}, tt.args...)
			stderr, exitCode, err := runGeneratedCommand(t, "", args...)
			if err != nil || exitCode != 1 {
				t.Fatalf("err = %v, exit code = %d, want exit code 1\nstderr: %s", err, exitCode, stderr)
			}
			if !strings.Contains(stderr, "404") {
				t.Errorf("stderr = %q, want the API error", stderr)
			}
			if got := strings.Contains(stderr, "hint: "); got != tt.wantHint {
				t.Errorf("stderr = %q, want hint %v", stderr, tt.wantHint)
			}
			if tt.wantHint && !strings.Contains(stderr, tt.hint) {
				t.Errorf("stderr = %q, want %q", stderr, tt.hint)
			}
		})
	}
}

func TestGeneratedNotFoundNamesOldSelfHostedServer(t *testing.T) {
	isolateGeneratedAuth(t)
	for _, tt := range []struct {
		name     string
		version  string
		wantHint bool
	}{
		{"self-hosted release", "0.12.3", true},
		{"cloud", "dev", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/info" || r.URL.Path == "/api/v1/info" {
					_, _ = w.Write([]byte(`{"version":"` + tt.version + `"}`))
					return
				}
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"detail":"Not Found"}`))
			}))
			defer ts.Close()
			stderr, exitCode, err := runGeneratedCommand(t, "", "--api-url", ts.URL, "--api-key", "k",
				"datasets", "update", "--dataset-id", "11111111-1111-1111-1111-111111111111", "--name", "x")
			if err != nil || exitCode != 1 {
				t.Fatalf("err = %v, exit code = %d, want exit code 1\nstderr: %s", err, exitCode, stderr)
			}
			want := "this command may need a newer LangSmith server (this one is " + tt.version + ")"
			if got := strings.Contains(stderr, want); got != tt.wantHint {
				t.Errorf("stderr = %q, want old-server hint %v", stderr, tt.wantHint)
			}
		})
	}
}

func TestGeneratedCommandJSONFlag(t *testing.T) {
	isolateGeneratedAuth(t)
	const body = `{"id":"11111111-1111-1111-1111-111111111111","name":"my-dataset","description":"two\nlines"}`
	var description any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		description = req["description"]
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer ts.Close()
	previousExit := exitGenerated
	exitGenerated = func(code int) { t.Errorf("unexpected CLI exit: %d", code) }
	t.Cleanup(func() { exitGenerated = previousExit })
	run := func(extra ...string) (string, error) {
		root := NewRootCmd("dev", "dev")
		root.SetArgs(append([]string{"--api-url", ts.URL, "--api-key", "test-key", "datasets", "update",
			"--dataset-id", "11111111-1111-1111-1111-111111111111", "--name", "my-dataset"}, extra...))
		var err error
		stdout := captureStdout(t, func() { err = root.Execute() })
		return stdout, err
	}

	want, err := run("--format", "json")
	if err != nil {
		t.Fatal(err)
	}
	for _, extra := range [][]string{{"--json"}, {"--json=true"}, {"--format", "json", "--json"}, {"--format", "JSON", "--json"}} {
		got, err := run(extra...)
		if err != nil {
			t.Fatalf("%v: %v", extra, err)
		}
		if got != want {
			t.Fatalf("%v printed\n%s\nwant the --format json output\n%s", extra, got, want)
		}
	}
	for _, extra := range [][]string{{"--json", "--format", "pretty"}, {"--format=yaml", "--json"}} {
		if _, err := run(extra...); err == nil || !strings.Contains(err.Error(), "--json conflicts with --format") {
			t.Fatalf("%v: err = %v, want a --json/--format conflict", extra, err)
		}
	}
	if got, err := run("--json=false", "--format", "pretty"); err != nil || json.Valid([]byte(got)) {
		t.Fatalf("--json=false --format pretty = %q, %v; want pretty output", got, err)
	}
	// A flag value spelled --json is the value, not the flag.
	if got, err := run("--format", "pretty", "--description", "--json"); err != nil || json.Valid([]byte(got)) {
		t.Fatalf("--description --json = %q, %v; want pretty output", got, err)
	}
	if description != "--json" {
		t.Fatalf("description sent = %v, want --json", description)
	}
}

func TestIsCloudAPIURL(t *testing.T) {
	for url, want := range map[string]bool{
		"https://api.smith.langchain.com":         true,
		"https://eu.api.smith.langchain.com/api":  true,
		"https://API.SMITH.LANGCHAIN.COM":         true,
		"https://langsmith.example.com/api":       false,
		"http://localhost:1984":                   false,
		"https://api.smith.langchain.com.evil.io": false,
	} {
		if got := isCloudAPIURL(url); got != want {
			t.Errorf("isCloudAPIURL(%q) = %v, want %v", url, got, want)
		}
	}
}
