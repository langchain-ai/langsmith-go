package mda

import (
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
)

func TestSelfHostedRoutesAuthUnderAPI(t *testing.T) {
	if pathAuth(false) != "/auth" || pathAuthPublic(false) != "/auth/public" {
		t.Errorf("SaaS = %q, %q", pathAuth(false), pathAuthPublic(false))
	}
	if pathAuth(true) != "/v1/auth" || pathAuthPublic(true) != "/v1/auth/public" {
		t.Errorf("self-hosted = %q, %q", pathAuth(true), pathAuthPublic(true))
	}
}

func TestDeploymentPaths(t *testing.T) {
	for got, want := range map[string]string{
		pathDeploymentUploadURL("dep-1"):         "/v2/deployments/dep-1/upload-url",
		pathDeploymentRevisions("dep-1"):         "/v2/deployments/dep-1/revisions",
		pathDeploymentRevision("dep-1", "rev-1"): "/v2/deployments/dep-1/revisions/rev-1",
		pathAgent("research"):                    "/api/v1/agents/research",
		pathAgentEnvironments("research"):        "/api/v1/agents/research/environments",
	} {
		if got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
	}
}

func TestDeploymentLinksUseTheResolvedSaaSDashboard(t *testing.T) {
	const base = "https://aws.smith.langchain.com"
	if got := deploymentDashboardURL(base, "workspace-1", "dep-1"); got != "https://aws.smith.langchain.com/o/workspace-1/host/deployments/dep-1" {
		t.Errorf("dashboard = %q", got)
	}
	got, ok := deploymentStudioChatURL(base, "workspace-1", "dep-1")
	if !ok || got != "https://aws.smith.langchain.com/o/workspace-1/studio/thread?hostProjectId=dep-1&organizationId=workspace-1&mode=chat" {
		t.Errorf("studio = %q, %v", got, ok)
	}
}

func TestStudioChatURLPreservesTheSelfHostedBasePath(t *testing.T) {
	got, ok := deploymentStudioChatURL("https://corp.example.com/langsmith/", "workspace-1", "dep-1")
	if !ok || got != "https://corp.example.com/langsmith/o/workspace-1/studio/thread?hostProjectId=dep-1&organizationId=workspace-1&mode=chat" {
		t.Errorf("studio = %q, %v", got, ok)
	}
}

func TestStudioChatURLRequiresBothIDs(t *testing.T) {
	const base = "https://smith.langchain.com"
	for _, ids := range [][2]string{{"", "dep-1"}, {"workspace-1", "  "}, {"..", "dep-1"}} {
		if got, ok := deploymentStudioChatURL(base, ids[0], ids[1]); ok {
			t.Errorf("ids %q: studio = %q", ids, got)
		}
	}
	if got, ok := deploymentStudioChatURL("smith.langchain.com", "workspace-1", "dep-1"); ok {
		t.Errorf("relative dashboard: studio = %q", got)
	}
}

func TestRestSuffixIsDroppedOnce(t *testing.T) {
	if got := projectauth.WithoutRestSuffix("/base/api/v1"); got != "/base" {
		t.Errorf("suffixed = %q", got)
	}
	if got := projectauth.WithoutRestSuffix("/base"); got != "/base" {
		t.Errorf("bare = %q", got)
	}
}
