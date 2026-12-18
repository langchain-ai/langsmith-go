// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package cmd

import (
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/generated/internal/mocktest"
)

func TestAnnotationQueuesReviewersCreate(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"annotation-queues:reviewers", "create",
			"--queue-id", "queue_id",
			"--identity-id", "identity_id",
			"--should-redistribute=true",
		)
	})

	t.Run("piping data", func(t *testing.T) {
		// Test piping YAML data over stdin
		pipeData := []byte("" +
			"identity_id: identity_id\n" +
			"should_redistribute: true\n")
		mocktest.TestRunMockTestWithPipeAndFlags(
			t, pipeData,
			"--api-key", "string",
			"--tenant-id", "string",
			"annotation-queues:reviewers", "create",
			"--queue-id", "queue_id",
		)
	})
}

func TestAnnotationQueuesReviewersList(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"annotation-queues:reviewers", "list",
			"--max-items", "10",
			"--queue-id", "queue_id",
			"--cursor", "cursor",
			"--page-size", "0",
		)
	})
}

func TestAnnotationQueuesReviewersDelete(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"annotation-queues:reviewers", "delete",
			"--queue-id", "queue_id",
			"--identity-id", "identity_id",
		)
	})
}
