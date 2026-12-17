// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package cmd

import (
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/generated/internal/mocktest"
	"github.com/langchain-ai/langsmith-go/cli/internal/generated/internal/requestflag"
)

func TestEvaluatorsCreateDecisionModel(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"evaluators", "create-decision-model",
			"--display-name", "display_name",
			"--prompt", "[{}, {}]",
			"--questions", "{foo: {instructions: instructions, type: noul, levels: [string], 'no': 'no', options: [string], 'yes': 'yes'}}",
			"--model-base-url", "base_url",
			"--dataset-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--filter", "filter",
			"--group-by", "thread_id",
			"--max-retries", "0",
			"--model", "model",
			"--model-headers", "{foo: string}",
			"--playground-settings-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--provider", "typesafe",
			"--sampling-rate", "0",
			"--session-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--template-format", "mustache",
			"--timeout-seconds", "0",
			"--variable-mapping", "{foo: string}",
		)
	})

	t.Run("piping data", func(t *testing.T) {
		// Test piping YAML data over stdin
		pipeData := []byte("" +
			"display_name: display_name\n" +
			"prompt:\n" +
			"  - - {}\n" +
			"    - {}\n" +
			"questions:\n" +
			"  foo:\n" +
			"    instructions: instructions\n" +
			"    type: noul\n" +
			"    levels:\n" +
			"      - string\n" +
			"    'no': 'no'\n" +
			"    options:\n" +
			"      - string\n" +
			"    'yes': 'yes'\n" +
			"base_url: base_url\n" +
			"dataset_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n" +
			"filter: filter\n" +
			"group_by: thread_id\n" +
			"max_retries: 0\n" +
			"model: model\n" +
			"model_headers:\n" +
			"  foo: string\n" +
			"playground_settings_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n" +
			"provider: typesafe\n" +
			"sampling_rate: 0\n" +
			"session_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n" +
			"template_format: mustache\n" +
			"timeout_seconds: 0\n" +
			"variable_mapping:\n" +
			"  foo: string\n")
		mocktest.TestRunMockTestWithPipeAndFlags(
			t, pipeData,
			"--api-key", "string",
			"--tenant-id", "string",
			"evaluators", "create-decision-model",
		)
	})
}

func TestEvaluatorsCreateRule(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"evaluators", "create-rule",
			"--display-name", "display_name",
			"--sampling-rate", "0",
			"--add-to-annotation-queue-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--add-to-dataset-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--add-to-dataset-prefer-correction=true",
			"--alert", "[{routing_key: routing_key, severity: critical, summary: summary, type: pagerduty}]",
			"--backfill-from", "'2019-12-27T18:11:19.117Z'",
			"--code-evaluator", "[{code: code, advanced_features_enabled: true, code_evaluator_input: thread, language: python, require_attachments: true}]",
			"--create-alignment-queue=true",
			"--dataset-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--evaluator-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--evaluator-version", "0",
			"--evaluator", "[{structured: {hub_ref: hub_ref, model: {foo: bar}, playground_settings_id: playground_settings_id, prompt: [[{}, {}]], schema: {foo: bar}, template_format: template_format, variable_mapping: {foo: string}}}]",
			"--extend-annotation-queue-trace-retention=true",
			"--extend-dataset-trace-retention=true",
			"--extend-evaluator-trace-retention=true",
			"--extend-only=true",
			"--extend-webhook-trace-retention=true",
			"--filter", "filter",
			"--group-by", "thread_id",
			"--include-extended-stats=true",
			"--is-enabled=true",
			"--is-tracing-disabled=true",
			"--num-few-shot-examples", "0",
			"--session-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--spend-limit", "{limit_usd: 1, window: weekly}",
			"--thread-filter", "thread_filter",
			"--trace-filter", "trace_filter",
			"--tracer-session-issue-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--transient=true",
			"--tree-filter", "tree_filter",
			"--use-corrections-dataset=true",
			"--webhook", "[{url: url, headers: {foo: string}}]",
		)
	})

	t.Run("inner flags", func(t *testing.T) {
		// Check that inner flags have been set up correctly
		requestflag.CheckInnerFlags(evaluatorsCreateRule)

		// Alternative argument passing style using inner flags
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"evaluators", "create-rule",
			"--display-name", "display_name",
			"--sampling-rate", "0",
			"--add-to-annotation-queue-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--add-to-dataset-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--add-to-dataset-prefer-correction=true",
			"--alert.routing-key", "routing_key",
			"--alert.severity", "critical",
			"--alert.summary", "summary",
			"--alert.type", "pagerduty",
			"--backfill-from", "'2019-12-27T18:11:19.117Z'",
			"--code-evaluator.code", "code",
			"--code-evaluator.advanced-features-enabled=true",
			"--code-evaluator.code-evaluator-input", "thread",
			"--code-evaluator.language", "python",
			"--code-evaluator.require-attachments=true",
			"--create-alignment-queue=true",
			"--dataset-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--evaluator-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--evaluator-version", "0",
			"--evaluator.structured", "{hub_ref: hub_ref, model: {foo: bar}, playground_settings_id: playground_settings_id, prompt: [[{}, {}]], schema: {foo: bar}, template_format: template_format, variable_mapping: {foo: string}}",
			"--extend-annotation-queue-trace-retention=true",
			"--extend-dataset-trace-retention=true",
			"--extend-evaluator-trace-retention=true",
			"--extend-only=true",
			"--extend-webhook-trace-retention=true",
			"--filter", "filter",
			"--group-by", "thread_id",
			"--include-extended-stats=true",
			"--is-enabled=true",
			"--is-tracing-disabled=true",
			"--num-few-shot-examples", "0",
			"--session-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--spend-limit.limit-usd", "1",
			"--spend-limit.window", "weekly",
			"--thread-filter", "thread_filter",
			"--trace-filter", "trace_filter",
			"--tracer-session-issue-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--transient=true",
			"--tree-filter", "tree_filter",
			"--use-corrections-dataset=true",
			"--webhook.url", "url",
			"--webhook.headers", "{foo: string}",
		)
	})

	t.Run("piping data", func(t *testing.T) {
		// Test piping YAML data over stdin
		pipeData := []byte("" +
			"display_name: display_name\n" +
			"sampling_rate: 0\n" +
			"add_to_annotation_queue_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n" +
			"add_to_dataset_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n" +
			"add_to_dataset_prefer_correction: true\n" +
			"alerts:\n" +
			"  - routing_key: routing_key\n" +
			"    severity: critical\n" +
			"    summary: summary\n" +
			"    type: pagerduty\n" +
			"backfill_from: '2019-12-27T18:11:19.117Z'\n" +
			"code_evaluators:\n" +
			"  - code: code\n" +
			"    advanced_features_enabled: true\n" +
			"    code_evaluator_input: thread\n" +
			"    language: python\n" +
			"    require_attachments: true\n" +
			"create_alignment_queue: true\n" +
			"dataset_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n" +
			"evaluator_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n" +
			"evaluator_version: 0\n" +
			"evaluators:\n" +
			"  - structured:\n" +
			"      hub_ref: hub_ref\n" +
			"      model:\n" +
			"        foo: bar\n" +
			"      playground_settings_id: playground_settings_id\n" +
			"      prompt:\n" +
			"        - - {}\n" +
			"          - {}\n" +
			"      schema:\n" +
			"        foo: bar\n" +
			"      template_format: template_format\n" +
			"      variable_mapping:\n" +
			"        foo: string\n" +
			"extend_annotation_queue_trace_retention: true\n" +
			"extend_dataset_trace_retention: true\n" +
			"extend_evaluator_trace_retention: true\n" +
			"extend_only: true\n" +
			"extend_webhook_trace_retention: true\n" +
			"filter: filter\n" +
			"group_by: thread_id\n" +
			"include_extended_stats: true\n" +
			"is_enabled: true\n" +
			"is_tracing_disabled: true\n" +
			"num_few_shot_examples: 0\n" +
			"session_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n" +
			"spend_limit:\n" +
			"  limit_usd: 1\n" +
			"  window: weekly\n" +
			"thread_filter: thread_filter\n" +
			"trace_filter: trace_filter\n" +
			"tracer_session_issue_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n" +
			"transient: true\n" +
			"tree_filter: tree_filter\n" +
			"use_corrections_dataset: true\n" +
			"webhooks:\n" +
			"  - url: url\n" +
			"    headers:\n" +
			"      foo: string\n")
		mocktest.TestRunMockTestWithPipeAndFlags(
			t, pipeData,
			"--api-key", "string",
			"--tenant-id", "string",
			"evaluators", "create-rule",
		)
	})
}

func TestEvaluatorsCreateTrajectoryModel(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	t.Run("regular flags", func(t *testing.T) {
		mocktest.TestRunMockTestWithFlags(
			t,
			"--api-key", "string",
			"--tenant-id", "string",
			"evaluators", "create-trajectory-model",
			"--display-name", "display_name",
			"--questions", "{foo: {instructions: instructions, type: noul, levels: [string], 'no': 'no', options: [string], 'yes': 'yes'}}",
			"--session-id", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
			"--filter", "filter",
			"--sampling-rate", "0",
		)
	})

	t.Run("piping data", func(t *testing.T) {
		// Test piping YAML data over stdin
		pipeData := []byte("" +
			"display_name: display_name\n" +
			"questions:\n" +
			"  foo:\n" +
			"    instructions: instructions\n" +
			"    type: noul\n" +
			"    levels:\n" +
			"      - string\n" +
			"    'no': 'no'\n" +
			"    options:\n" +
			"      - string\n" +
			"    'yes': 'yes'\n" +
			"session_id: 182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e\n" +
			"filter: filter\n" +
			"sampling_rate: 0\n")
		mocktest.TestRunMockTestWithPipeAndFlags(
			t, pipeData,
			"--api-key", "string",
			"--tenant-id", "string",
			"evaluators", "create-trajectory-model",
		)
	})
}
