// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package cmd

import (
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/generated/internal/mocktest"
)

func TestUserGroupsWorkspacesCreate(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"user-groups:workspaces", "create",
			"--user-group-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--role-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--target-workspace-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
		)
	})

	t.Run("piping data", func(t *testing.T) {
		// Test piping YAML data over stdin
		pipeData := []byte("" +
			"role_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n" +
			"workspace_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n")
		mocktest.TestRunMockTestWithPipeAndFlags(
			t, pipeData,
			"--api-key", "string",
			"--tenant-id", "string",
			"user-groups:workspaces", "create",
			"--user-group-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
		)
	})
}

func TestUserGroupsWorkspacesRetrieve(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"user-groups:workspaces", "retrieve",
			"--user-group-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--target-workspace-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
		)
	})
}

func TestUserGroupsWorkspacesUpdate(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"user-groups:workspaces", "update",
			"--user-group-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--target-workspace-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--role-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
		)
	})

	t.Run("piping data", func(t *testing.T) {
		// Test piping YAML data over stdin
		pipeData := []byte("role_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e")
		mocktest.TestRunMockTestWithPipeAndFlags(
			t, pipeData,
			"--api-key", "string",
			"--tenant-id", "string",
			"user-groups:workspaces", "update",
			"--user-group-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--target-workspace-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
		)
	})
}

func TestUserGroupsWorkspacesList(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"user-groups:workspaces", "list",
			"--max-items", "10",
			"--user-group-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--cursor", "cursor",
			"--page-size", "1",
		)
	})
}

func TestUserGroupsWorkspacesDelete(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"user-groups:workspaces", "delete",
			"--user-group-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--target-workspace-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
		)
	})
}
