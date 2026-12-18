// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package cmd

import (
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/generated/internal/mocktest"
)

func TestRunsUsersQuery(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"runs:users", "query",
			"--project-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--cursor", "cursor",
			"--filter", "status:error",
			"--max-start-time", "'2019-12-27T18:11:19.117Z'",
			"--min-start-time", "'2019-12-27T18:11:19.117Z'",
			"--page-size", "1",
			"--stats-wait-ms", "1",
			"--trace-filter", "trace_filter",
		)
	})

	t.Run("piping data", func(t *testing.T) {
		// Test piping YAML data over stdin
		pipeData := []byte("" +
			"project_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n" +
			"cursor: cursor\n" +
			"filter: status:error\n" +
			"max_start_time: '2019-12-27T18:11:19.117Z'\n" +
			"min_start_time: '2019-12-27T18:11:19.117Z'\n" +
			"page_size: 1\n" +
			"stats_wait_ms: 1\n" +
			"trace_filter: trace_filter\n")
		mocktest.TestRunMockTestWithPipeAndFlags(
			t, pipeData,
			"--api-key", "string",
			"--tenant-id", "string",
			"runs:users", "query",
		)
	})
}
