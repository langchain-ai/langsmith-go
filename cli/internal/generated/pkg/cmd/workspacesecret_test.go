// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package cmd

import (
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/generated/internal/mocktest"
	"github.com/langchain-ai/langsmith-go/cli/internal/generated/internal/requestflag"
)

func TestWorkspaceSecretsList(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"workspace-secrets", "list",
			"--max-items", "10",
			"--cursor", "cursor",
			"--include-configs=true",
			"--page-size", "1",
		)
	})
}

func TestWorkspaceSecretsDelete(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"workspace-secrets", "delete",
			"--key", "key",
		)
	})
}

func TestWorkspaceSecretsUpsert(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"workspace-secrets", "upsert",
			"--key", "key",
			"--config", "[{host_pattern: host_pattern, header_name: header_name, header_value_template: header_value_template}]",
			"--value", "x",
		)
	})

	t.Run("inner flags", func(t *testing.T) {
		// Check that inner flags have been set up correctly
		requestflag.CheckInnerFlags(workspaceSecretsUpsert)

		// Alternative argument passing style using inner flags
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"workspace-secrets", "upsert",
			"--key", "key",
			"--config.host-pattern", "host_pattern",
			"--config.header-name", "header_name",
			"--config.header-value-template", "header_value_template",
			"--value", "x",
		)
	})

	t.Run("piping data", func(t *testing.T) {
		// Test piping YAML data over stdin
		pipeData := []byte("" +
			"configs:\n" +
			"  - host_pattern: host_pattern\n" +
			"    header_name: header_name\n" +
			"    header_value_template: header_value_template\n" +
			"value: x\n")
		mocktest.TestRunMockTestWithPipeAndFlags(
			t, pipeData,
			"--api-key", "string",
			"--tenant-id", "string",
			"workspace-secrets", "upsert",
			"--key", "key",
		)
	})
}
