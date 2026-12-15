package mda

import (
	"context"
	"net"
	"reflect"
	"testing"
	"time"
)

// route is one path a platform stub answers; other paths get a 404.
type route struct {
	path   string
	status int
	body   string
}

// platformRoutes serves routes from a platform API and returns a client for
// it, scoped to tenant when it is not "".
func platformRoutes(t *testing.T, tenant string, routes ...route) (*Client, *stubServer) {
	t.Helper()
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		for _, candidate := range routes {
			if r.Method == "GET" && r.Path == candidate.path {
				return candidate.status, candidate.body
			}
		}
		return 404, `{}`
	})
	return testClient(t, "http://unused.invalid", stub.URL, tenant), stub
}

const (
	twoWorkspaces = `[{"id":"ws-1","display_name":"Production"},{"id":"ws-2","display_name":"Development"}]`
	currentOrg    = `{"id":"org-1","display_name":"LangChain Inc."}`
)

func workspaceLabel(target DeployTarget) string {
	if target.Workspace == nil {
		return ""
	}
	return target.Workspace.Label()
}

func TestAScopedClientNamesItsOwnWorkspaceAndOrganization(t *testing.T) {
	c, stub := platformRoutes(t, "ws-2",
		route{"/api/v1/workspaces", 200, twoWorkspaces},
		route{"/api/v1/orgs/current", 200, currentOrg},
	)

	target := c.DescribeDeployTarget(context.Background())

	if target.Organization != "LangChain Inc." || workspaceLabel(target) != "Development" {
		t.Errorf("target = %q / %q", target.Organization, workspaceLabel(target))
	}
	for _, request := range stub.recorded() {
		if request.Header.Get("X-Api-Key") != "lsv2_pt_secret" || request.Header.Get("X-Tenant-Id") != "ws-2" {
			t.Errorf("%s headers = %v", request.Path, request.Header)
		}
	}
}

func TestACredentialThatSeesOneWorkspaceNamesItUnscoped(t *testing.T) {
	c, _ := platformRoutes(t, "",
		route{"/api/v1/workspaces", 200, `[{"id":"ws-1","display_name":"Production"}]`},
		route{"/api/v1/orgs/current", 200, currentOrg},
	)

	if target := c.DescribeDeployTarget(context.Background()); workspaceLabel(target) != "Production" {
		t.Errorf("workspace = %+v", target.Workspace)
	}
}

func TestAnUnscopedCredentialThatSeesSeveralWorkspacesNamesNone(t *testing.T) {
	// The host backend resolves the credential's default workspace itself, so
	// naming one of these would be a guess. The organization still holds.
	c, _ := platformRoutes(t, "",
		route{"/api/v1/workspaces", 200, twoWorkspaces},
		route{"/api/v1/orgs/current", 200, currentOrg},
	)

	target := c.DescribeDeployTarget(context.Background())

	if target.Workspace != nil || target.Organization != "LangChain Inc." {
		t.Errorf("target = %+v / %q", target.Workspace, target.Organization)
	}
}

func TestAScopedWorkspaceTheCredentialCannotListKeepsItsID(t *testing.T) {
	c, _ := platformRoutes(t, "ws-9",
		route{"/api/v1/workspaces", 403, `{}`},
		route{"/api/v1/orgs/current", 403, `{}`},
	)

	target := c.DescribeDeployTarget(context.Background())

	if target.Organization != "" || workspaceLabel(target) != "ws-9" {
		t.Errorf("target = %q / %q", target.Organization, workspaceLabel(target))
	}
}

func TestAWorkspaceNamedLaterComesFromTheSameListing(t *testing.T) {
	// The unscoped case above leaves Workspace unset; the id the host backend
	// later reports still resolves without a second lookup.
	c, stub := platformRoutes(t, "",
		route{"/api/v1/workspaces", 200, twoWorkspaces},
		route{"/api/v1/orgs/current", 200, currentOrg},
	)

	target := c.DescribeDeployTarget(context.Background())
	lookups := len(stub.recorded())

	if got := target.LabelFor("ws-1"); got != "Production" {
		t.Errorf("listed = %q", got)
	}
	if got := target.LabelFor("ws-unlisted"); got != "ws-unlisted" {
		t.Errorf("unlisted = %q", got)
	}
	if len(stub.recorded()) != lookups {
		t.Error("naming a workspace made another request")
	}
}

func TestWorkspaceLookupsKeepASelfHostedBasePath(t *testing.T) {
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		switch r.Path {
		case "/base/api/v1/workspaces":
			return 200, twoWorkspaces
		case "/base/api/v1/orgs/current":
			return 200, currentOrg
		}
		return 404, `{}`
	})
	c := testClient(t, "http://unused.invalid", stub.URL+"/base", "ws-1")

	target := c.DescribeDeployTarget(context.Background())

	if target.Organization != "LangChain Inc." || workspaceLabel(target) != "Production" {
		t.Errorf("target = %q / %q", target.Organization, workspaceLabel(target))
	}
}

func TestWorkspaceIDForLinks(t *testing.T) {
	// A scoped client answers with its own workspace, without a lookup.
	scoped := testClient(t, "http://unused.invalid", "http://unused.invalid", "ws-1")
	if id, ok := scoped.WorkspaceIDForLinks(context.Background()); !ok || id != "ws-1" {
		t.Errorf("scoped = %q, %v", id, ok)
	}

	c, _ := platformRoutes(t, "", route{"/api/v1/workspaces", 200, twoWorkspaces})
	if id, ok := c.WorkspaceIDForLinks(context.Background()); !ok || id != "ws-1" {
		t.Errorf("first listed = %q, %v", id, ok)
	}

	c, _ = platformRoutes(t, "", route{"/api/v1/workspaces", 403, `{}`})
	if id, ok := c.WorkspaceIDForLinks(context.Background()); ok {
		t.Errorf("unlistable = %q", id)
	}
}

func TestAWorkspaceWithoutANameIsLabeledByItsID(t *testing.T) {
	workspace, ok := newWorkspaceSummary("ws-1", "  ")
	if !ok || workspace.DisplayName != "" || workspace.Label() != "ws-1" {
		t.Errorf("workspace = %+v, %v", workspace, ok)
	}
}

func TestAWorkspaceWithoutAnIDIsNotAWorkspace(t *testing.T) {
	if workspace, ok := newWorkspaceSummary("", "Production"); ok {
		t.Errorf("workspace = %+v", workspace)
	}
}

func TestDashboardURLUsesTheAuthoritativeBYOCBase(t *testing.T) {
	c, _ := platformRoutes(t, "ws-1", route{"/v1/platform/workspaces/current/info", 200, `{"dashboard_url":"https://aws.smith.langchain.com/"}`})

	if got, err := c.DashboardURL(context.Background()); err != nil || got != "https://aws.smith.langchain.com" {
		t.Errorf("dashboard = %q, %v", got, err)
	}
}

// A self-hosted frontend routes the platform and /auth APIs only under
// /api/v1.
func TestSelfHostedLookupsUseTheRoutedAPIPrefix(t *testing.T) {
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		switch r.Path {
		case "/api/v1/auth/public":
			return 200, `{"tenant_id":"ws-1"}`
		case "/api/v1/platform/workspaces/current/info":
			return 200, `{"dashboard_url":"https://corp.example.com/langsmith/","config":{"agent_platform_workspace_ready":true}}`
		}
		return 404, `{}`
	})
	c := testClient(t, stub.URL+"/api-host", stub.URL, "ws-1")
	ctx := context.Background()

	if check, _ := c.CheckAPIKey(ctx); check != KeyAccepted {
		t.Errorf("check = %v", check)
	}
	if got, err := c.DashboardURL(ctx); err != nil || got != "https://corp.example.com/langsmith" {
		t.Errorf("dashboard = %q, %v", got, err)
	}
	if identity, ok := c.PreflightIdentity(ctx); !ok || identity.WorkspaceID != "ws-1" {
		t.Errorf("identity = %+v, %v", identity, ok)
	}
	if !c.AgentPlatformReady(ctx) {
		t.Error("agent platform not ready")
	}
	if c.PlatformAuthPath() != "/v1/auth" {
		t.Errorf("auth path = %q", c.PlatformAuthPath())
	}
}

func TestAgentPlatformReadyIsFalseWhenUnknown(t *testing.T) {
	for _, info := range []route{
		{"/v1/platform/workspaces/current/info", 200, `{"config":{}}`},
		{"/v1/platform/workspaces/current/info", 200, `{"config":{"agent_platform_workspace_ready":"yes"}}`},
		{"/v1/platform/workspaces/current/info", 500, `{}`},
	} {
		c, _ := platformRoutes(t, "ws-1", info)
		if c.AgentPlatformReady(context.Background()) {
			t.Errorf("%d %s: ready", info.status, info.body)
		}
	}
}

func TestPATServiceAndFailedLookupsReportOnlyVerifiedIDs(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   AuthIdentity
	}{
		{200, `{"ls_user_id":"person","organization_id":"org","tenant_id":"workspace","user_email":"excluded"}`,
			AuthIdentity{UserID: "person", OrgID: "org", WorkspaceID: "workspace"}},
		// A service key has no LangSmith user.
		{200, `{"user_id":"service","organization_id":"org","tenant_id":"workspace"}`,
			AuthIdentity{OrgID: "org", WorkspaceID: "workspace"}},
		// Another workspace's identity is not this client's.
		{200, `{"ls_user_id":"person","organization_id":"org","tenant_id":"other"}`, AuthIdentity{}},
		{401, `{}`, AuthIdentity{}},
		{200, `not json`, AuthIdentity{}},
		{200, `{"ls_user_id":7,"organization_id":"org","tenant_id":"workspace"}`, AuthIdentity{}},
		{200, `{"ls_user_id":" person ","organization_id":"or\ng","tenant_id":"workspace"}`,
			AuthIdentity{UserID: "person", WorkspaceID: "workspace"}},
	} {
		c, stub := platformRoutes(t, "workspace", route{"/auth/public", tc.status, tc.body})
		identity, ok := c.AuthIdentity(context.Background())
		if !reflect.DeepEqual(identity, tc.want) || ok != (tc.want != AuthIdentity{}) {
			t.Errorf("%d %s: identity = %+v, %v", tc.status, tc.body, identity, ok)
		}
		request := stub.recorded()[0]
		if request.Method != "GET" || request.Path != "/auth/public" || request.Header.Get("X-Tenant-Id") != "workspace" {
			t.Errorf("request = %s %s %v", request.Method, request.Path, request.Header)
		}
	}
}

func TestAnIdentityBoundForACleartextRemoteHostIsNotLookedUp(t *testing.T) {
	c := testClient(t, "http://langsmith.example.com", "http://langsmith.example.com", "")
	if identity, ok := c.PreflightIdentity(context.Background()); ok {
		t.Errorf("identity = %+v", identity)
	}
}

func TestLookupTimeoutDoesNotFailTheCommand(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	go func() {
		// Accept and never answer.
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		<-release
		_ = conn.Close()
	}()
	base := "http://" + listener.Addr().String()
	c := testClient(t, base, base, "")

	start := time.Now()
	if identity, ok := c.AuthIdentityWithin(context.Background(), time.Second); ok {
		t.Errorf("identity = %+v", identity)
	}
	if elapsed := time.Since(start); elapsed >= 1750*time.Millisecond {
		t.Errorf("lookup took %s", elapsed)
	}
}
