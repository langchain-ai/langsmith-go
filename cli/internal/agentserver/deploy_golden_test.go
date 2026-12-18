package agentserver

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// deployGoldenCase is one case of testdata/deploy_golden.json: what a pure
// piece of the Python CLI's deploy returns or raises for an input.
type deployGoldenCase map[string]any

func (c deployGoldenCase) text(key string) string {
	text, _ := c[key].(string)
	return text
}

// optional is a Python argument that may be None.
func (c deployGoldenCase) optional(key string) *string {
	if text, ok := c[key].(string); ok {
		return &text
	}
	return nil
}

func (c deployGoldenCase) strings(key string) []string {
	list, _ := c[key].([]any)
	var out []string
	for _, item := range list {
		out = append(out, item.(string))
	}
	return out
}

func (c deployGoldenCase) objects(key string) []map[string]any {
	list, _ := c[key].([]any)
	out := []map[string]any{}
	for _, item := range list {
		out = append(out, item.(map[string]any))
	}
	return out
}

// pythonNames puts the Go command's name where the Python CLI's message has
// its own.
func pythonNames(message string) string {
	return strings.NewReplacer(
		"langgraph deploy", "langsmith agent-server deploy",
		"from your API key", "from your credentials",
		"send your API key", "send your LangSmith credentials",
	).Replace(message)
}

func endpointsGolden(endpoints controlPlaneEndpoints) map[string]any {
	var infoURL any
	if endpoints.InfoURL != "" {
		infoURL = endpoints.InfoURL
	}
	return map[string]any{
		"control_plane_url": endpoints.ControlPlaneURL,
		"dashboard_url":     endpoints.DashboardURL,
		"info_url":          infoURL,
		"is_cloud":          endpoints.isCloud(),
	}
}

func listenersGolden(t *testing.T, resources []map[string]any) ([]listener, error) {
	t.Helper()
	var listeners []listener
	for _, resource := range resources {
		l, err := listenerFromResource(resource)
		if err != nil {
			return nil, err
		}
		listeners = append(listeners, l)
	}
	return listeners, nil
}

func archiveMembers(t *testing.T, path string) []string {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	unzipped, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	members := []string{}
	for reader := tar.NewReader(unzipped); ; {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		members = append(members, header.Name)
	}
	sort.Strings(members)
	return members
}

// runDeployGoldenCase computes in Go what the Python CLI computed for the
// case, as the JSON value the golden holds.
func runDeployGoldenCase(t *testing.T, c deployGoldenCase) (any, error) {
	t.Helper()
	switch kind := c.text("kind"); kind {
	case "control_plane":
		return endpointsGolden(resolveControlPlane(c.text("host_url"), c.text("endpoint"))), nil
	case "for_workspace":
		endpoints, err := controlPlaneForWorkspace(c.text("data_plane_url"), c.text("endpoint"))
		if err != nil {
			return nil, err
		}
		return endpointsGolden(endpoints), nil
	case "langsmith_api_url":
		return langSmithAPIURL(c.text("endpoint")), nil
	case "normalize_name":
		return normalizeName(c.text("value")), nil
	case "normalize_image_tag":
		return normalizeImageTag(c.text("value"))
	case "image_reference":
		reference, err := parseImageReference(c.text("reference"))
		if err != nil {
			return nil, err
		}
		var tag any
		if reference.hasTag {
			tag = reference.tag
		}
		matches := []any{}
		for _, digest := range c.strings("digests") {
			matches = append(matches, reference.matchesDigest(digest))
		}
		return map[string]any{
			"repository": reference.repository,
			"tag":        tag,
			"text":       reference.String(),
			"with_tag":   reference.withTag("new").String(),
			"matches":    matches,
		}, nil
	case "push_reference":
		reference, err := pushReference(c.text("push_to"), c.optional("tag"))
		if err != nil {
			return nil, err
		}
		return reference.String(), nil
	case "validate_image_uri":
		return validateImageURI(c.text("image_uri"))
	case "table":
		var cells [][]string
		switch c.text("table") {
		case "deployments":
			for _, resource := range c.objects("resources") {
				row, err := deploymentRowOf(resource)
				if err != nil {
					return nil, err
				}
				cells = append(cells, row.cells())
			}
			return deploymentsTable.render(cells), nil
		case "listeners":
			listeners, err := listenersGolden(t, c.objects("resources"))
			if err != nil {
				return nil, err
			}
			for _, l := range listeners {
				cells = append(cells, l.cells())
			}
			return listenersTable.render(cells), nil
		}
		for _, revision := range withReplacedStatus(c.objects("resources")) {
			cells = append(cells, []string{resourceText(revision, "id"), resourceText(revision, "status"), resourceText(revision, "created_at")})
		}
		return revisionsTable.render(cells), nil
	case "log_entry":
		return formatLogEntry(c["entry"].(map[string]any)), nil
	case "placement":
		listeners, err := listenersGolden(t, c.objects("listeners"))
		if err != nil {
			return nil, err
		}
		where, err := requestedPlacement{c.optional("listener_id"), c.optional("k8s_namespace")}.among(listeners)
		if err != nil {
			return nil, err
		}
		summary := ""
		if where.onListener() {
			summary = where.summary()
		}
		return map[string]any{"summary": summary, "source_config": where.sourceConfig()}, nil
	case "ensure_unchanged":
		settings, err := newCreateOnlySettings(requestedPlacement{c.optional("listener_id"), c.optional("k8s_namespace")}, c.strings("image_pull_secrets"))
		if err != nil {
			return nil, err
		}
		if err := settings.ensureUnchanged(existingFromResource("d-1", c["resource"].(map[string]any))); err != nil {
			return nil, err
		}
		return "unchanged", nil
	case "create_only":
		settings, err := newCreateOnlySettings(requestedPlacement{listenerID: c.optional("listener_id")}, c.strings("image_pull_secrets"))
		if err != nil {
			return nil, err
		}
		if err := settings.ensureCreatable(c.optional("push_to"), c.optional("image_uri")); err != nil {
			return nil, err
		}
		return map[string]any{"resource_spec": resourceSpec(settings.imagePullSecrets)}, nil
	case "discover_target":
		var workspaces []workspace
		for _, w := range c.objects("workspaces") {
			dataPlaneURL, _ := w["data_plane_url"].(string)
			workspaces = append(workspaces, workspace{ID: w["id"].(string), DataPlaneURL: dataPlaneURL})
		}
		tenantID, dataPlaneURL, err := discoverTarget(workspaces, c.text("tenant_id"))
		if err != nil {
			return nil, err
		}
		orNil := func(text string) any {
			if text == "" {
				return nil
			}
			return text
		}
		return map[string]any{"tenant_id": orNil(tenantID), "data_plane_url": orNil(dataPlaneURL)}, nil
	case "source_config":
		var flags *instanceFlags
		if given, ok := c["flags"].(map[string]any); ok {
			flags = &instanceFlags{ScaleToZero: given["scale_to_zero"] == true, Dedicated: given["dedicated"] == true, CLIBuilds: given["cli_builds"] == true}
		}
		return newDeploymentSourceConfig(flags, c.optional("agent_server_type"))
	case "secrets":
		vars := projectEnvVars{values: map[string]string{}}
		for _, raw := range c["env"].([]any) {
			pair := raw.([]any)
			vars.names = append(vars.names, pair[0].(string))
			vars.values[pair[0].(string)] = pair[1].(string)
		}
		var printed strings.Builder
		secrets := secretsFromEnv(vars, deployEmitter{out: &printed}.note)
		return map[string]any{"secrets": secrets, "printed": printed.String()}, nil
	case "dotenv":
		environ := c["environ"].(map[string]any)
		values, names, unparsed := parseDotenv(c.text("content"), func(name string) (string, bool) {
			value, ok := environ[name].(string)
			return value, ok
		})
		pairs := [][]string{}
		for _, name := range names {
			pairs = append(pairs, []string{name, values[name]})
		}
		if unparsed == nil {
			unparsed = []int{}
		}
		return map[string]any{"values": pairs, "unparsed": unparsed}, nil
	case "set_key":
		path := filepath.Join(t.TempDir(), ".env")
		if content := c.optional("content"); content != nil {
			if err := os.WriteFile(path, []byte(*content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := setEnvKey(path, deploymentNameEnv, c.text("value")); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(path)
		return string(data), err
	case "select_source":
		flags := deployGoldenCase(c["flags"].(map[string]any))
		var remote *bool
		if given, ok := flags["remote_build_flag"].(bool); ok {
			remote = &given
		}
		source, err := selectSource(context.Background(), deployEmitter{out: io.Discard}, sourceFlags{
			pushTo:           flags.optional("push_to"),
			image:            flags.optional("image"),
			imageURI:         flags.optional("image_uri"),
			imageName:        flags.text("image_name"),
			tag:              flags.optional("tag"),
			remote:           remote,
			placement:        requestedPlacement{flags.optional("listener_id"), flags.optional("k8s_namespace")},
			imagePullSecrets: flags.strings("image_pull_secrets"),
		})
		if err != nil {
			return nil, err
		}
		orNil := func(text string) any {
			if text == "" {
				return nil
			}
			return text
		}
		switch source := source.(type) {
		case managedRegistrySource:
			return map[string]any{"type": "ManagedRegistrySource", "prebuilt_image": orNil(source.prebuiltImage), "image_name": orNil(source.imageName), "tag": source.tag}, nil
		case customerRegistrySource:
			if source.image.publishedURI != "" {
				return map[string]any{"type": "CustomerRegistrySource", "image_uri": source.image.publishedURI}, nil
			}
			return map[string]any{"type": "CustomerRegistrySource", "reference": source.image.reference.String(), "prebuilt_image": orNil(source.image.prebuiltImage)}, nil
		}
		return map[string]any{"type": "RemoteBuildSource"}, nil
	case "metrics":
		data, err := os.ReadFile(filepath.Join("testdata", "deployment_metrics.json"))
		if err != nil {
			t.Fatal(err)
		}
		response, err := ParseJSON(string(data))
		if err != nil {
			t.Fatal(err)
		}
		compact, err := compactDeploymentMetrics(response.(*Object), "deployment-id", c.text("start_time"), c.text("end_time"), c["summary"] == true)
		if err != nil {
			return nil, err
		}
		return DumpJSONCompact(compact), nil
	case "archive":
		configPath, err := filepath.Abs(filepath.Join("testdata", "projects", filepath.FromSlash(c.text("config"))))
		if err != nil {
			t.Fatal(err)
		}
		config, err := ValidateConfigFile(configPath)
		if err != nil {
			t.Fatal(err)
		}
		archive, err := createArchive(configPath, config, func(string) {})
		if err != nil {
			return nil, err
		}
		defer archive.Remove()
		members := []any{}
		for _, member := range archiveMembers(t, archive.Path) {
			members = append(members, member)
		}
		return map[string]any{"config_rel": archive.ConfigRel, "members": members}, nil
	case "tracked_packages":
		root := filepath.Join(resolvePath(t.TempDir()), "project")
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, content := range c["files"].(map[string]any) {
			path := filepath.Join(root, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content.(string)), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		config := NewObject()
		if dependencies, ok := c["dependencies"].([]any); ok {
			config.Set("dependencies", dependencies)
		}
		found := []any{}
		for _, pkg := range findTrackedPackages(filepath.Join(root, "langgraph.json"), config) {
			found = append(found, pkg)
		}
		return found, nil
	case "emitter":
		var printed strings.Builder
		em := deployEmitter{out: &printed}
		for _, raw := range c["calls"].([]any) {
			call := raw.([]any)
			text := func(i int) string {
				value, _ := call[i].(string)
				return value
			}
			switch call[0] {
			case "note":
				em.note(text(1))
			case "step":
				em.step(int(call[1].(float64)), text(2))
			case "info":
				em.info(text(1))
			case "warn":
				em.warn(text(1))
			case "error":
				em.errorLine(text(1))
			case "log":
				em.log(text(1))
			case "status_url":
				em.statusURL(text(1))
			case "status_change":
				em.statusChange(text(1), time.Duration(call[2].(float64)*float64(time.Second)))
			case "result":
				em.result(text(1), text(3), text(4), "Check status in the LangSmith Agent Server dashboard.")
			}
		}
		return printed.String(), nil
	default:
		t.Fatalf("unknown golden kind %q", kind)
	}
	return nil, nil
}

// TestDeployMatchesThePythonCLI holds the pure pieces of the deploy port to
// what langgraph_cli returns for the same inputs.
func TestDeployMatchesThePythonCLI(t *testing.T) {
	original := canBuildLocally
	canBuildLocally = func(context.Context) (bool, string) { return false, "Docker is not installed." }
	t.Cleanup(func() { canBuildLocally = original })

	for _, c := range loadGolden[deployGoldenCase](t, "deploy_golden.json") {
		input := map[string]any{}
		for key, value := range c {
			if key != "output" && key != "error" && key != "usage" {
				input[key] = value
			}
		}
		name, _ := json.Marshal(input)
		got, err := runDeployGoldenCase(t, c)
		wantError, failed := c["error"].(string)
		switch {
		case failed && err == nil:
			t.Errorf("%s\n got %v\nwant error %q", name, got, wantError)
		case failed:
			// The messages about credentials are this CLI's own.
			if c.text("kind") == "discover_target" {
				continue
			}
			if want := pythonNames(wantError); err.Error() != want {
				t.Errorf("%s\n got error %q\nwant error %q", name, err.Error(), want)
			}
			if _, usage := errors.AsType[*UsageError](err); usage != (c["usage"] == true) {
				t.Errorf("%s\nusage error = %v, want %v", name, usage, c["usage"])
			}
		case err != nil:
			t.Errorf("%s\n got error %q\nwant %v", name, err.Error(), c["output"])
		default:
			// Through JSON, so that both sides hold the same kinds of value.
			encoded, _ := json.Marshal(got)
			var normalized any
			_ = json.Unmarshal(encoded, &normalized)
			if !reflect.DeepEqual(normalized, c["output"]) {
				want, _ := json.Marshal(c["output"])
				t.Errorf("%s\n got %s\nwant %s", name, encoded, want)
			}
		}
	}
}
