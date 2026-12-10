// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package cmd

import (
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/generated/internal/mocktest"
)

func TestModelPricesCreate(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"model-prices", "create",
			"--completion-cost", "'0.000008'",
			"--name", "gpt-4o (negotiated rate)",
			"--prompt-cost", "'0.000002'",
			"--completion-cost-details", "{foo: 0}",
			"--match-path", "string",
			"--match-pattern", "^gpt-4o$",
			"--model-config-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--prompt-cost-details", "{cache_read: '0.000001'}",
			"--prompt-tokens-above", "0",
			"--provider", "openai",
			"--start-time", "'2019-12-27T18:11:19.117Z'",
		)
	})

	t.Run("piping data", func(t *testing.T) {
		// Test piping YAML data over stdin
		pipeData := []byte("" +
			"completion_cost: '0.000008'\n" +
			"name: gpt-4o (negotiated rate)\n" +
			"prompt_cost: '0.000002'\n" +
			"completion_cost_details:\n" +
			"  foo: 0\n" +
			"match_path:\n" +
			"  - string\n" +
			"match_pattern: ^gpt-4o$\n" +
			"model_config_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n" +
			"prompt_cost_details:\n" +
			"  cache_read: '0.000001'\n" +
			"prompt_tokens_above: 0\n" +
			"provider: openai\n" +
			"start_time: '2019-12-27T18:11:19.117Z'\n")
		mocktest.TestRunMockTestWithPipeAndFlags(
			t, pipeData,
			"--api-key", "string",
			"--tenant-id", "string",
			"model-prices", "create",
		)
	})
}

func TestModelPricesRetrieve(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"model-prices", "retrieve",
			"--id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
		)
	})
}

func TestModelPricesUpdate(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"model-prices", "update",
			"--id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--completion-cost", "'0.000008'",
			"--name", "gpt-4o (negotiated rate)",
			"--prompt-cost", "'0.000002'",
			"--completion-cost-details", "{foo: 0}",
			"--match-path", "string",
			"--match-pattern", "^gpt-4o$",
			"--model-config-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--prompt-cost-details", "{cache_read: '0.000001'}",
			"--prompt-tokens-above", "0",
			"--provider", "openai",
			"--start-time", "'2019-12-27T18:11:19.117Z'",
		)
	})

	t.Run("piping data", func(t *testing.T) {
		// Test piping YAML data over stdin
		pipeData := []byte("" +
			"completion_cost: '0.000008'\n" +
			"name: gpt-4o (negotiated rate)\n" +
			"prompt_cost: '0.000002'\n" +
			"completion_cost_details:\n" +
			"  foo: 0\n" +
			"match_path:\n" +
			"  - string\n" +
			"match_pattern: ^gpt-4o$\n" +
			"model_config_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n" +
			"prompt_cost_details:\n" +
			"  cache_read: '0.000001'\n" +
			"prompt_tokens_above: 0\n" +
			"provider: openai\n" +
			"start_time: '2019-12-27T18:11:19.117Z'\n")
		mocktest.TestRunMockTestWithPipeAndFlags(
			t, pipeData,
			"--api-key", "string",
			"--tenant-id", "string",
			"model-prices", "update",
			"--id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
		)
	})
}

func TestModelPricesList(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"model-prices", "list",
			"--max-items", "10",
			"--cursor", "cursor",
			"--model-config-id", "[182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e]",
			"--page-size", "1",
		)
	})
}

func TestModelPricesDelete(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"model-prices", "delete",
			"--id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
		)
	})
}
