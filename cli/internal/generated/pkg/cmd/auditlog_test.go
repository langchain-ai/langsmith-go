// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package cmd

import (
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/generated/internal/mocktest"
)

func TestAuditLogsList(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"audit-logs", "list",
			"--max-items", "10",
			"--end-time", "'2019-12-27T18:11:19.117Z'",
			"--start-time", "'2019-12-27T18:11:19.117Z'",
			"--actor-api-key-id", "[182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e, 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e]",
			"--actor-ls-user-id", "[182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e, 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e]",
			"--cursor", "cursor",
			"--limit", "1",
			"--operation", "[create_api_key, delete_api_key]",
			"--page-size", "1",
			"--resource-id", "[string, string]",
			"--target-workspace-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
		)
	})
}

func TestAuditLogsListOperations(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"audit-logs", "list-operations",
		)
	})
}
