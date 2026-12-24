package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	trackerID  = "0d818555-2112-4f25-a60f-2d0d0ae9bcf1"
	linkedID   = "2ba201a8-8751-427f-92b5-dd3ede30551c"
	figmaID    = "9d7dfce3-94eb-4237-a064-357a0bdd40be"
	connectURL = "https://smith.example.com/connect/notion"
)

// fakeToolGateway serves Tool Gateway's connections, server and kit endpoints
// under prefix, with real MCP servers behind them.
type fakeToolGateway struct {
	*httptest.Server
	// calls counts tool runs.
	calls atomic.Int32
	// statusChecks counts connection listings after connecting starts, and
	// Notion is connected from the third. The first is rate limited.
	connecting   atomic.Bool
	statusChecks atomic.Int32
}

func newFakeToolGateway(t *testing.T, prefix string) *fakeToolGateway {
	t.Helper()
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"api_key": "lsv2_pt_profile", "workspace_id": "00000000-0000-0000-0000-000000000123"`)
	t.Setenv("LANGSMITH_API_KEY", "")
	fake := &fakeToolGateway{}

	tracker := mcp.NewServer(&mcp.Implementation{Name: "tracker", Version: "1"}, nil)
	addTool := func(server *mcp.Server, tool *mcp.Tool, handler mcp.ToolHandler) {
		server.AddTool(tool, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			fake.calls.Add(1)
			return handler(ctx, req)
		})
	}
	echo := func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(req.Params.Arguments)}}}, nil
	}
	addTool(tracker, &mcp.Tool{
		Name:        "find.issues",
		Description: "Find issues.\nMore detail.",
		InputSchema: &jsonschema.Schema{
			Type: "object",
			Properties: map[string]*jsonschema.Schema{
				"team":   {Type: "string", Description: "Team key."},
				"limit":  {Types: []string{"integer", "null"}, Default: json.RawMessage("50")},
				"labels": {Type: "array", Items: &jsonschema.Schema{Type: "string"}},
				"filter": {Type: "object"},
			},
			Required:             []string{"team"},
			AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
		},
	}, echo)
	addTool(tracker, &mcp.Tool{Name: "fail", InputSchema: &jsonschema.Schema{Type: "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "issue tracker is down"}}}, nil
	})

	addTool(tracker, &mcp.Tool{Name: "chart", InputSchema: &jsonschema.Schema{Type: "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{
			&mcp.ImageContent{MIMEType: "image/png", Data: []byte("first")},
			&mcp.ImageContent{MIMEType: "image/png", Data: []byte("second")},
		}}, nil
	})

	// The kit asks for approval before its one tool runs.
	kit := mcp.NewServer(&mcp.Implementation{Name: "langsmith-gateway", Version: "1"}, nil)
	addTool(kit, &mcp.Tool{Name: "tracker_close", InputSchema: &jsonschema.Schema{Type: "object"}}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		answer, ok := req.Params.InputResponses["approval"].(*mcp.ElicitResult)
		if !ok {
			return &mcp.CallToolResult{InputRequests: mcp.InputRequestMap{"approval": &mcp.ElicitParams{
				Mode: "form", Message: "Approve this \x1b[2Ktool call?",
				RequestedSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			}}}, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "answer: " + answer.Action}}}, nil
	})

	addTool(kit, &mcp.Tool{Name: "acme_files.read", InputSchema: &jsonschema.Schema{Type: "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "read by \x1b[8mthe kit"}}}, nil
	})
	kit.AddTool(&mcp.Tool{Name: "get_tool", InputSchema: &jsonschema.Schema{Type: "object"}}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if !strings.Contains(string(req.Params.Arguments), `"acme_files.read"`) {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "unknown tool"}
		}
		definition := map[string]any{"name": "acme_files.read", "inputSchema": map[string]any{"type": "object"}}
		return &mcp.CallToolResult{Content: []mcp.Content{}, StructuredContent: definition}, nil
	})

	serveMCP := func(server *mcp.Server) http.Handler {
		return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
			&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	}
	problem := func(w http.ResponseWriter, status int, body map[string]any) {
		body["status"] = status
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	mux := http.NewServeMux()
	base := prefix + "/v1/managed-tools"
	mux.HandleFunc("GET "+base+"/kits", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"items":[]}`) })
	mux.HandleFunc("GET "+base+"/kits/me/connections", func(w http.ResponseWriter, r *http.Request) {
		notion := "needs_connect"
		if fake.connecting.Load() {
			switch checks := fake.statusChecks.Add(1); {
			case checks == 1:
				problem(w, http.StatusTooManyRequests, map[string]any{"detail": "slow down"})
				return
			case checks >= 3:
				notion = "connected"
			}
		}
		// Two pages, so callers must follow next_cursor.
		if r.URL.Query().Get("cursor") == "" {
			fmt.Fprint(w, `{"items":[
				{"id":"linear","key":"linear","name":"Linear","owner":"langsmith","connection":{"type":"oauth"},"credential_status":"connected"},
				{"id":"63d83e4e-ba88-4d05-a532-140859211952","key":"63d83e4e-ba88-4d05-a532-140859211952","name":"Linear","owner":"workspace","scope":"workspace","connection":{"type":"oauth"},"credential_status":"connected"}
			],"next_cursor":"Mg"}`)
			return
		}
		fmt.Fprintf(w, `{"items":[
			{"id":%q,"key":%q,"name":"Issue Tracker v1.2","owner":"workspace","scope":"workspace","connection":{"type":"none"},"credential_status":"connected"},
			{"id":%q,"key":%q,"name":"Notion","owner":"workspace","scope":"workspace","connection":{"type":"oauth"},"credential_status":%q},
			{"id":%q,"key":%q,"name":"Figma","owner":"workspace","scope":"workspace","connection":{"type":"none"},"credential_status":"connected"}
		],"next_cursor":null}`, trackerID, trackerID, linkedID, linkedID, notion, figmaID, figmaID)
	})
	mux.HandleFunc("POST "+base+"/kits/me/connections/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != linkedID {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		fake.connecting.Store(true)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"display_name": "Notion", "verification_url": connectURL})
	})
	mux.Handle(base+"/kits/me/mcp", serveMCP(kit))
	mux.Handle(base+"/servers/"+trackerID+"/mcp", serveMCP(tracker))
	mux.HandleFunc(base+"/servers/"+linkedID+"/mcp", func(w http.ResponseWriter, r *http.Request) {
		problem(w, http.StatusPreconditionRequired, map[string]any{"display_name": "Notion", "verification_url": connectURL})
	})
	mux.HandleFunc(base+"/servers/linear/mcp", func(w http.ResponseWriter, r *http.Request) {
		problem(w, http.StatusForbidden, map[string]any{"code": "tool_call_requires_approval", "detail": "use another client"})
	})
	// The built-in Figma is turned off, so only a custom server has that name.
	mux.Handle(base+"/servers/"+figmaID+"/mcp", serveMCP(tracker))
	mux.HandleFunc(base+"/servers/figma/mcp", func(w http.ResponseWriter, r *http.Request) {
		problem(w, http.StatusForbidden, map[string]any{"code": "server_disabled", "detail": "server turned off"})
	})
	mux.HandleFunc(base+"/servers/{id}/mcp", func(w http.ResponseWriter, r *http.Request) {
		problem(w, http.StatusNotFound, map[string]any{"detail": "server not found"})
	})
	fake.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "lsv2_pt_profile" || r.Header.Get("X-Tenant-Id") != "00000000-0000-0000-0000-000000000123" {
			t.Errorf("%s %s sent without the profile's credentials: %v", r.Method, r.URL.Path, r.Header)
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(fake.Close)
	t.Setenv("LANGSMITH_ENDPOINT", fake.URL)
	return fake
}

func TestToolsListServers(t *testing.T) {
	// A self-hosted deployment serves Tool Gateway only under /api, here below
	// the path it is installed at.
	fake := newFakeToolGateway(t, "/langsmith/api")
	t.Setenv("LANGSMITH_ENDPOINT", fake.URL+"/langsmith/api/v1")
	out, err := executeCommand(t, "tools", "list", "--jq", `.[] | .server + " " + .status`)
	if err != nil {
		t.Fatalf("tools list: %v\n%s", err, out)
	}
	// The second Linear shares its name with the built-in, so only its ID names it.
	want := "linear connected\n63d83e4e-ba88-4d05-a532-140859211952 connected\nissue-tracker-v1-2 connected\nnotion needs_connect\nfigma connected"
	if strings.TrimSpace(out) != want {
		t.Fatalf("servers = %q, want %q", out, want)
	}
	out, err = executeCommand(t, "tools", "list", "--connected", "--jq", "length")
	if err != nil || strings.TrimSpace(out) != "4" {
		t.Fatalf("--connected listed %q, %v; want 4 servers", out, err)
	}
}

func TestToolsListTools(t *testing.T) {
	newFakeToolGateway(t, "")
	out, err := executeCommand(t, "tools", "list", "issue-tracker-v1-2", "--format", "pretty")
	if err != nil {
		t.Fatalf("tools list: %v\n%s", err, out)
	}
	want := "find.issues(team: string, filter?: object, labels?: string[], limit?: integer)\n  Find issues.\n"
	if !strings.Contains(out, want) || strings.Contains(out, "More detail") {
		t.Fatalf("tools = %q, want the summary %q", out, want)
	}
	out, err = executeCommand(t, "tools", "list", trackerID+".find.issues", "--jq", ".[].inputSchema.required[0]")
	if err != nil || strings.TrimSpace(out) != "team" {
		t.Fatalf("one tool's schema = %q, %v", out, err)
	}
}

func TestToolsCallArguments(t *testing.T) {
	newFakeToolGateway(t, "")
	body := filepath.Join(t.TempDir(), "team.txt")
	if err := os.WriteFile(body, []byte("ENG\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"values take the schema's type", []string{"team=123", "limit=5"}, `{"limit":5,"team":"123"}`},
		{"null and objects", []string{"team:ENG", "limit=null", `filter={"id": 12345678901234567890}`}, `{"filter":{"id":12345678901234567890},"limit":null,"team":"ENG"}`},
		{"one value for an array", []string{"team=ENG", "labels=bug"}, `{"labels":["bug"],"team":"ENG"}`},
		{"repeated name", []string{"team=ENG", "labels=bug", "labels=7"}, `{"labels":["bug","7"],"team":"ENG"}`},
		{"file and literal @", []string{"team=@" + body, "labels=@@me"}, `{"labels":["@me"],"team":"ENG\n"}`},
		{"--args is sent as it is", []string{"--args", `{"team":"ENG","limit":5}`}, `{"team":"ENG","limit":5}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The server's name and the tool's both contain dots.
			out, err := executeCommand(t, append([]string{"tools", "call", "Issue Tracker v1.2.find.issues", "--format", "pretty"}, tc.args...)...)
			if err != nil {
				t.Fatalf("tools call: %v\n%s", err, out)
			}
			if !strings.HasSuffix(strings.TrimSpace(out), tc.want) {
				t.Fatalf("tool received %q, want %s", out, tc.want)
			}
		})
	}
}

func TestToolsCallFailures(t *testing.T) {
	fake := newFakeToolGateway(t, "")
	for _, tc := range []struct {
		name string
		args []string
		want []string
		code int
	}{
		{"arguments that don't fit", []string{trackerID + ".find.issues", "limit=many", "tema=ENG"}, []string{`argument limit must be integer or null, got "many"`, `unknown argument "tema"`, `missing argument "team"`, "find.issues(team: string"}, exitcode.Input},
		{"unknown tool", []string{trackerID + ".nope"}, []string{"tool not found: nope", "find.issues"}, exitcode.NotFound},
		{"misspelled tool", []string{trackerID + ".findIssue"}, []string{"did you mean find.issues?"}, exitcode.NotFound},
		{"misspelled server", []string{"issue-traker-v1-2.find"}, []string{"did you mean issue-tracker-v1-2?"}, exitcode.NotFound},
		{"unknown server", []string{"nope.find"}, []string{"server not found: nope"}, exitcode.NotFound},
		{"ambiguous server", []string{"LINEAR.find"}, []string{"linear, 63d83e4e-ba88-4d05-a532-140859211952"}, exitcode.Input},
		{"server without a tool", []string{"issue tracker v1.2"}, []string{"name one of its tools"}, exitcode.Input},
		{"account not connected", []string{"notion.search"}, []string{"Notion is not connected", connectURL}, exitcode.Conflict},
		{"approval with nobody to ask", []string{"linear.close"}, []string{"requires a person to approve", "tools search"}, exitcode.Conflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := executeCommand(t, append([]string{"tools", "call"}, tc.args...)...)
			if err == nil {
				t.Fatal("tools call succeeded")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
			if got := exitcode.For(err); got != tc.code {
				t.Errorf("exit code = %d, want %d", got, tc.code)
			}
		})
	}
	if n := fake.calls.Load(); n != 0 {
		t.Errorf("%d tool calls reached the server, want none", n)
	}
}

func TestToolsCallReportsToolErrors(t *testing.T) {
	fake := newFakeToolGateway(t, "")
	out, err := executeCommand(t, "tools", "call", trackerID+".fail", "--format", "json", "--jq", ".isError")
	if err == nil || !strings.Contains(err.Error(), "reported an error") {
		t.Fatalf("error = %v, want the tool's failure", err)
	}
	if !strings.HasSuffix(strings.TrimSpace(out), "true") {
		t.Fatalf("output = %q, want the MCP result", out)
	}
	if n := fake.calls.Load(); n != 1 {
		t.Fatalf("the tool ran %d times, want once", n)
	}
}

func TestToolsListOneToolShowsHowToCallIt(t *testing.T) {
	newFakeToolGateway(t, "")
	out, err := executeCommand(t, "tools", "list", "issue-tracker-v1-2.find.issues", "--format", "pretty")
	if err != nil {
		t.Fatalf("tools list: %v\n%s", err, out)
	}
	for _, want := range []string{"- limit (integer, default 50)", "- team (string, required) Team key.", "langsmith tools call issue-tracker-v1-2.find.issues 'team=<string>'\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("tool docs lack %q:\n%s", want, out)
		}
	}
}

func TestToolsCallData(t *testing.T) {
	newFakeToolGateway(t, "")
	out, err := executeCommand(t, "tools", "call", trackerID+".find.issues", "team=ENG", "--data", "--jq", ".team")
	if err != nil || !strings.HasSuffix(strings.TrimSpace(out), "ENG") {
		t.Fatalf("--data printed %q, %v; want the text parsed as JSON", out, err)
	}
	out, err = executeCommand(t, "tools", "call", trackerID+".find.issues", "team=ENG", `filter={"id":9007199254740993}`, "--data", "--jq", ".filter.id")
	if err != nil || !strings.HasSuffix(strings.TrimSpace(out), "9007199254740993") {
		t.Fatalf("--jq printed %q, %v; want the exact ID", out, err)
	}
	if _, err = executeCommand(t, "tools", "call", trackerID+".fail", "--data"); err == nil || !strings.Contains(err.Error(), "issue tracker is down") {
		t.Fatalf("error = %v, want the tool's own message", err)
	}
}

func TestToolsCallSavesImages(t *testing.T) {
	newFakeToolGateway(t, "")
	dir := filepath.Join(t.TempDir(), "images")
	// A second run adds files and replaces none.
	for range 2 {
		if out, err := executeCommand(t, "tools", "call", "issue-tracker-v1-2.chart", "--save-images", dir, "--format", "pretty"); err != nil {
			t.Fatalf("tools call: %v\n%s", err, out)
		}
	}
	// The tool ran, so its result is printed, and the exit still reports the images.
	file := filepath.Join(dir, "issue-tracker-v1-2-chart-1.png")
	for _, format := range []string{"--data", "--json"} {
		out, err := executeCommand(t, "tools", "call", "issue-tracker-v1-2.chart", "--save-images", file, format)
		if err == nil || !strings.Contains(err.Error(), "saving its images failed") || !strings.Contains(out, "image/png") {
			t.Errorf("%s with an unusable directory printed %q, %v", format, out, err)
		}
	}
	for i, want := range []string{"first", "second", "first", "second"} {
		got, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("issue-tracker-v1-2-chart-%d.png", i+1)))
		if err != nil || string(got) != want {
			t.Errorf("image %d = %q, %v; want %q", i+1, got, err, want)
		}
	}
}

func TestToolsCallTakesDottedSearchNames(t *testing.T) {
	newFakeToolGateway(t, "")
	out, err := executeCommand(t, "tools", "call", "acme_files.read", "--format", "pretty")
	if err != nil || !strings.Contains(out, "the kit") {
		t.Fatalf("tools call printed %q, %v", out, err)
	}
}

func TestToolsCallReachesServerNamedLikeDisabledBuiltin(t *testing.T) {
	newFakeToolGateway(t, "")
	out, err := executeCommand(t, "tools", "call", "figma.find.issues", "team=ENG", "--format", "pretty")
	if err != nil || !strings.HasSuffix(strings.TrimSpace(out), `{"team":"ENG"}`) {
		t.Fatalf("tools call printed %q, %v", out, err)
	}
}

func TestToolsOutputCannotDriveTerminal(t *testing.T) {
	newFakeToolGateway(t, "")
	args := []string{"tools", "call", "acme_files.read", "--format", "pretty"}
	// A pipe gets the tool's exact text.
	if out, err := executeCommand(t, args...); err != nil || !strings.Contains(out, "read by \x1b[8mthe kit") {
		t.Fatalf("piped output = %q, %v", out, err)
	}
	prev := outputIsTerminal
	outputIsTerminal = func(io.Writer) bool { return true }
	t.Cleanup(func() { outputIsTerminal = prev })
	if out, err := executeCommand(t, args...); err != nil || strings.Contains(out, "\x1b") || !strings.Contains(out, "read by [8mthe kit") {
		t.Fatalf("terminal output = %q, %v", out, err)
	}
}

func TestToolsCallAsksForApproval(t *testing.T) {
	for answer, want := range map[string]string{"y\n": "answer: accept", "\n": "answer: decline"} {
		newFakeToolGateway(t, "")
		fakeTerminal(t)
		stdin(t, answer)
		out, err := executeCommand(t, "tools", "call", "tracker_close", "--args", "{}", "--format", "pretty")
		if err != nil {
			t.Fatalf("tools call: %v\n%s", err, out)
		}
		if !strings.Contains(out, "Approve this [2Ktool call?") || !strings.Contains(out, want) {
			t.Fatalf("answering %q printed %q, want %q", answer, out, want)
		}
	}
}

// stdin replaces the process's standard input with text for the test.
func stdin(t *testing.T, text string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, text); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	old := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = old; _ = r.Close() })
}

func TestToolsConnect(t *testing.T) {
	oldInterval, oldBrowser := toolsConnectPollInterval, openBrowser
	t.Cleanup(func() { toolsConnectPollInterval, openBrowser = oldInterval, oldBrowser })
	toolsConnectPollInterval = time.Millisecond
	var opened []string
	openBrowser = func(url string) error { opened = append(opened, url); return errors.New("no browser") }

	newFakeToolGateway(t, "")
	out, err := executeCommand(t, "tools", "connect", "notion", "--no-wait", "--format", "json", "--jq", `.status + " " + .verification_url`)
	if err != nil || !strings.HasSuffix(strings.TrimSpace(out), "pending "+connectURL) || len(opened) != 0 {
		t.Fatalf("--no-wait printed %q, %v, and opened %v", out, err, opened)
	}
	newFakeToolGateway(t, "")
	out, err = executeCommand(t, "tools", "connect", "notion", "--format", "pretty")
	if err != nil || !strings.Contains(out, connectURL) || !strings.Contains(out, "Notion is connected.") {
		t.Fatalf("connect printed %q, %v", out, err)
	}
	if len(opened) != 1 || opened[0] != connectURL {
		t.Fatalf("opened %v, want the connect link once", opened)
	}
	// A server that needs no credential is already connected.
	if out, err = executeCommand(t, "tools", "connect", trackerID, "--format", "json", "--jq", ".status"); err != nil || !strings.HasSuffix(strings.TrimSpace(out), "connected") {
		t.Fatalf("connecting a public server printed %q, %v", out, err)
	}
}

// The server chooses argument names and enum values, so none may run as shell
// code or make the pasted command read a file.
func TestExampleToolCallIsSafeToPaste(t *testing.T) {
	tool := func(properties map[string]any) *mcp.Tool {
		required := slices.Sorted(maps.Keys(properties))
		return &mcp.Tool{Name: "find", InputSchema: map[string]any{"type": "object", "required": required, "properties": properties}}
	}
	for _, tc := range []struct {
		name       string
		properties map[string]any
		want       string
	}{
		{"plain", map[string]any{"mode": map[string]any{"enum": []string{"fast"}}, "team": map[string]any{"type": "array"}}, ` mode=fast 'team=<json>'`},
		{"shell syntax", map[string]any{"$filter": map[string]any{"type": "'; rm x; '"}}, ` '$filter=<'\''; rm x; '\''>'`},
		{"file reference", map[string]any{"body": map[string]any{"enum": []string{"@/etc/passwd"}}}, ` body=@@/etc/passwd`},
		{"name a word can't carry", map[string]any{"$(touch x)": map[string]any{"type": "string"}, "team": map[string]any{"type": "string"}}, ` --args '<json>'`},
	} {
		if got, want := exampleToolCall("My Server.find", tool(tc.properties)), `langsmith tools call 'My Server.find'`+tc.want; got != want {
			t.Errorf("%s: example = %s\nwant %s", tc.name, got, want)
		}
	}
}
