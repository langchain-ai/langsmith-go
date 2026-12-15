package mda

// Ports the tests of crates/mda/src/connection/mod.rs that cover what
// `connections create` reads from the project: the declared owner of a slug
// and the MCP server a user-owned slug names.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

func TestExplicitTargetsPreserveManifestOwnershipAndConflicts(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "agent.py", "agent = None")
	agent, user := OwnerAgent, OwnerUser
	cases := []struct {
		requirements map[string]any
		authorize    bool
		isOAuth      bool
		want         *ConnectionOwnerPolicy
	}{
		{map[string]any{"agentConnections": []any{"service"}}, true, true, &agent},
		{map[string]any{"userConnections": []any{"service"}}, false, true, &user},
		{map[string]any{"agentConnections": []any{"service"}}, false, true, nil},
		{map[string]any{"userConnections": []any{"service"}}, false, false, nil},
		{map[string]any{"agentConnections": []any{"service"}, "userConnections": []any{"service"}}, true, true, nil},
	}
	invalid := func(*Project, ConnectionTarget) (ConnectorRequirements, error) {
		return nil, errors.New("invalid project")
	}
	for _, deploymentTarget := range []bool{false, true} {
		for _, tc := range cases {
			opts := CreateConnectionOptions{Target: ConnectionTarget{Path: dir}, Slug: "service", Authorize: tc.authorize}
			if deploymentTarget {
				opts.DeploymentID = "deployment"
			} else {
				opts.Target.WorkspaceID = "workspace"
			}
			called := false
			got, err := resolveCreateOwnerPolicyWith(opts, tc.isOAuth, func(*Project, ConnectionTarget) (ConnectorRequirements, error) {
				called = true
				return ConnectorRequirements{"connector": tc.requirements}, nil
			})
			if !called {
				t.Errorf("%v: the project's requirements were not read", tc.requirements)
			}
			if tc.want != nil {
				if err != nil || got != *tc.want {
					t.Errorf("%v: owner = %q, %v, want %q", tc.requirements, got, err, *tc.want)
				}
			} else if err == nil || exitcode.For(err) != exitcode.Input {
				t.Errorf("%v: err = %v, want a user-input error", tc.requirements, err)
			}
			if got, err := resolveCreateOwnerPolicyWith(opts, true, invalid); err != nil || got != OwnerUser {
				t.Errorf("explicit target with an invalid project: owner = %q, %v", got, err)
			}
			implicit := opts
			implicit.Target.WorkspaceID = ""
			implicit.DeploymentID = ""
			if _, err := resolveCreateOwnerPolicyWith(implicit, true, invalid); err == nil {
				t.Error("an implicit target ignored an invalid project")
			}
		}
	}
}

func TestExplicitWorkspaceCreationIgnoresInvalidLocalAgent(t *testing.T) {
	for _, name := range []string{InstallChannelEnv, BundledRuntimePathEnv, "MDA_RUNTIME_VERSION", "VIRTUAL_ENV"} {
		old, set := os.LookupEnv(name)
		os.Unsetenv(name)
		if set {
			t.Cleanup(func() { os.Setenv(name, old) })
		}
	}
	dir := t.TempDir()
	writeTestFile(t, dir, "agent.py", "invalid agent")
	writeTestFile(t, dir, "memory.py", "memory = None")
	clientID := "client"
	opts := CreateConnectionOptions{
		ConnectionIO: ConnectionIO{Terminal: &Terminal{Stdin: strings.NewReader(""), Stderr: &strings.Builder{}}},
		Target:       ConnectionTarget{Path: dir, WorkspaceID: "workspace"},
		Slug:         "doordash",
		Authorize:    true,
		OAuth:        OAuthCreateOptions{ClientID: &clientID},
	}
	ctx := context.Background()
	if got, err := resolveCreateOwnerPolicy(ctx, opts, true); err != nil || got != OwnerUser {
		t.Fatalf("explicit workspace: owner = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".mda")); err == nil {
		t.Fatal("the unusable project was built")
	}

	opts.Target.WorkspaceID = ""
	opts.DeploymentID = "deployment"
	if got, err := resolveCreateOwnerPolicy(ctx, opts, true); err != nil || got != OwnerUser {
		t.Fatalf("explicit deployment: owner = %q, %v", got, err)
	}
	err := CreateConnection(ctx, opts)
	if err == nil || !strings.Contains(err.Error(), "OAuth create requires --oauth") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".mda")); err == nil {
		t.Fatal("the unusable project was built")
	}
}

func TestSelectUserOwnedMCPConnection(t *testing.T) {
	notion := McpConnectionEntry{ConnectorName: "mcp", ServerName: "notion", URL: "https://mcp.notion.com/mcp", Slug: "my-notion", OwnerPolicy: "user"}
	docs := McpConnectionEntry{ConnectorName: "mcp", ServerName: "docs", URL: "https://docs.langchain.com/mcp", Slug: "docs-token", OwnerPolicy: "agent"}
	selected, err := selectUserOwnedMCPConnection([]McpConnectionEntry{notion, docs}, "my-notion")
	if err != nil || selected == nil || !reflect.DeepEqual(*selected, notion) {
		t.Errorf("unique user-owned connection: %v, %v", selected, err)
	}

	agentOwned := McpConnectionEntry{ConnectorName: "mcp", ServerName: "x", URL: "https://api.x.com/mcp", Slug: "x-api", OwnerPolicy: "agent"}
	if selected, err := selectUserOwnedMCPConnection([]McpConnectionEntry{agentOwned}, "x-api"); err != nil || selected != nil {
		t.Errorf("agent-owned connection: %v, %v", selected, err)
	}

	linear := McpConnectionEntry{ConnectorName: "mcp", ServerName: "linear", URL: "https://mcp.linear.app/mcp", Slug: "linear", OwnerPolicy: "user"}
	subagent := linear
	subagent.ConnectorName = "issue_triager_subagent_mcp"
	selected, err = selectUserOwnedMCPConnection([]McpConnectionEntry{linear, subagent}, "linear")
	if err != nil || selected == nil || !reflect.DeepEqual(*selected, linear) {
		t.Errorf("one server in several definitions: %v, %v", selected, err)
	}

	first := McpConnectionEntry{ConnectorName: "first", ServerName: "notion", URL: "https://mcp.notion.com/mcp", Slug: "shared", OwnerPolicy: "user"}
	second := McpConnectionEntry{ConnectorName: "second", ServerName: "linear", URL: "https://mcp.linear.app/mcp", Slug: "shared", OwnerPolicy: "user"}
	_, err = selectUserOwnedMCPConnection([]McpConnectionEntry{first, second}, "shared")
	if err == nil || !strings.Contains(err.Error(), "multiple user-owned MCP servers") ||
		!strings.Contains(err.Error(), "first::notion, second::linear") {
		t.Errorf("err = %v", err)
	}
}
