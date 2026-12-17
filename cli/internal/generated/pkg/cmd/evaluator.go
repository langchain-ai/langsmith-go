// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package cmd

import (
	"context"
	"fmt"

	"github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/generated/internal/apiquery"
	"github.com/langchain-ai/langsmith-go/cli/internal/generated/internal/requestflag"
	"github.com/langchain-ai/langsmith-go/option"
	"github.com/tidwall/gjson"
	"github.com/urfave/cli/v3"
)

var evaluatorsCreateDecisionModel = cli.Command{
	Name:    "create-decision-model",
	Usage:   "Create a decision-model evaluator (Jev, SemIf or OpenAI Decisions) from its\nprompt and questions, and attach it to a project or dataset. Each question's key\nbecomes a feedback key.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:     "display-name",
			Usage:    "The evaluator's name.",
			Required: true,
			BodyPath: "display_name",
		},
		&requestflag.Flag[[]any]{
			Name:     "prompt",
			Usage:    "The prompt the model reads, as (role, template) pairs.",
			Required: true,
			BodyPath: "prompt",
		},
		&requestflag.Flag[map[string]any]{
			Name:     "questions",
			Usage:    "The questions, keyed by feedback key, in the order to ask them.",
			Required: true,
			BodyPath: "questions",
		},
		&requestflag.Flag[*string]{
			Name:     "model-base-url",
			Usage:    "Call this endpoint directly instead of through the LangSmith gateway, with the workspace's TYPESAFE_API_KEY or OPENAI_API_KEY secret. Required for typesafe_compatible. For azure_openai_decisions, the Azure OpenAI resource endpoint (required), called with the AZURE_OPENAI_API_KEY secret.",
			BodyPath: "base_url",
		},
		&requestflag.Flag[*string]{
			Name:     "dataset-id",
			Usage:    "The dataset whose experiments to evaluate.",
			BodyPath: "dataset_id",
		},
		&requestflag.Flag[*string]{
			Name:     "filter",
			Usage:    "Only evaluate runs that match this filter.",
			BodyPath: "filter",
		},
		&requestflag.Flag[*string]{
			Name:     "group-by",
			Usage:    "Set to thread_id to evaluate each thread once it goes idle, instead of each run. Requires session_id. Decision models don't support trajectory_id.",
			BodyPath: "group_by",
		},
		&requestflag.Flag[*int64]{
			Name:     "max-retries",
			Usage:    "How many times to retry a failed model call. openai_decisions and azure_openai_decisions only.",
			BodyPath: "max_retries",
		},
		&requestflag.Flag[*string]{
			Name:     "model",
			Usage:    "Defaults to jev-latest for typesafe and gpt-6-luna for openai_decisions. Use semif-qwen3.5-4b for SemIf. For azure_openai_decisions, the deployment name (required).",
			BodyPath: "model",
		},
		&requestflag.Flag[map[string]any]{
			Name:     "model-headers",
			Usage:    "Headers sent with each model call. They are saved in the evaluator's prompt as given, so do not put API keys here.",
			BodyPath: "model_headers",
		},
		&requestflag.Flag[*string]{
			Name:     "playground-settings-id",
			Usage:    "A saved model configuration to start from: its model, endpoint, key and settings apply unless set here.",
			BodyPath: "playground_settings_id",
		},
		&requestflag.Flag[string]{
			Name:     "provider",
			Usage:    "typesafe for Jev and SemIf, typesafe_compatible for a TypeSafe-compatible endpoint, openai_decisions, or azure_openai_decisions for the Decisions API on an Azure OpenAI resource.",
			Default:  "typesafe",
			BodyPath: "provider",
		},
		&requestflag.Flag[float64]{
			Name:     "sampling-rate",
			Usage:    "The fraction of runs to evaluate.",
			Default:  1,
			BodyPath: "sampling_rate",
		},
		&requestflag.Flag[*string]{
			Name:     "session-id",
			Usage:    "The tracing project to evaluate.",
			BodyPath: "session_id",
		},
		&requestflag.Flag[string]{
			Name:     "template-format",
			Usage:    `Allowed values: "mustache", "f-string".`,
			Default:  "mustache",
			BodyPath: "template_format",
		},
		&requestflag.Flag[*int64]{
			Name:     "timeout-seconds",
			Usage:    "Seconds to wait for each model call. openai_decisions and azure_openai_decisions only.",
			BodyPath: "timeout_seconds",
		},
		&requestflag.Flag[map[string]any]{
			Name:     "variable-mapping",
			Usage:    "Maps the prompt's variables to run fields.",
			BodyPath: "variable_mapping",
		},
	},
	Action:          handleEvaluatorsCreateDecisionModel,
	HideHelpCommand: true,
}

var evaluatorsCreateRule = requestflag.WithInnerFlags(cli.Command{
	Name:    "create-rule",
	Usage:   "Create a run rule (automation) on a tracing project or dataset.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:     "display-name",
			Usage:    "Name of the rule.",
			Required: true,
			BodyPath: "display_name",
		},
		&requestflag.Flag[float64]{
			Name:     "sampling-rate",
			Usage:    "Fraction of matching runs the rule processes, from 0 to 1. 1 processes every matching run; 0 processes none.",
			Required: true,
			BodyPath: "sampling_rate",
		},
		&requestflag.Flag[*string]{
			Name:     "add-to-annotation-queue-id",
			Usage:    "ID of an annotation queue to add matching runs to.",
			BodyPath: "add_to_annotation_queue_id",
		},
		&requestflag.Flag[*string]{
			Name:     "add-to-dataset-id",
			Usage:    "ID of a dataset to add matching runs to as examples.",
			BodyPath: "add_to_dataset_id",
		},
		&requestflag.Flag[bool]{
			Name:     "add-to-dataset-prefer-correction",
			Usage:    "Whether examples added to add_to_dataset_id use a run's corrected output when it has one. Needs add_to_dataset_id.",
			Default:  false,
			BodyPath: "add_to_dataset_prefer_correction",
		},
		&requestflag.Flag[any]{
			Name:     "alert",
			Usage:    "No longer supported. A non-empty list is rejected.",
			BodyPath: "alerts",
		},
		&requestflag.Flag[any]{
			Name:     "backfill-from",
			Usage:    "Start time (RFC 3339) of a one-time backfill over runs that already exist. Unset processes only runs that arrive after the rule is created. A backfill starts only when the rule is created.",
			BodyPath: "backfill_from",
		},
		&requestflag.Flag[any]{
			Name:     "code-evaluator",
			Usage:    "An inline code evaluator for the rule, as a list of one item with code and language (python or javascript).",
			BodyPath: "code_evaluators",
		},
		&requestflag.Flag[bool]{
			Name:     "create-alignment-queue",
			Usage:    "Whether to create an annotation queue for aligning the evaluator with human judgments. Needs an LLM evaluator.",
			Default:  false,
			BodyPath: "create_alignment_queue",
		},
		&requestflag.Flag[*string]{
			Name:     "dataset-id",
			Usage:    "ID of the dataset whose experiment runs the rule processes. Set exactly one of session_id and dataset_id.",
			BodyPath: "dataset_id",
		},
		&requestflag.Flag[*string]{
			Name:     "evaluator-id",
			Usage:    "ID of an existing evaluator to attach to the rule, instead of an inline evaluator.",
			BodyPath: "evaluator_id",
		},
		&requestflag.Flag[*int64]{
			Name:     "evaluator-version",
			Usage:    "Version of the evaluator format. Ignored on create, where the server picks the version; on update, unset keeps the stored version.",
			BodyPath: "evaluator_version",
		},
		&requestflag.Flag[any]{
			Name:     "evaluator",
			Usage:    "An inline LLM-as-judge evaluator for the rule, as a list of one item with a structured key (prompt, model, schema, variable_mapping). A rule has at most one evaluator across evaluators, code_evaluators and evaluator_id.",
			BodyPath: "evaluators",
		},
		&requestflag.Flag[*bool]{
			Name:     "extend-annotation-queue-trace-retention",
			Usage:    "Whether traces the rule adds to an annotation queue upgrade to extended retention. Unset means true, or false on a transient rule.",
			BodyPath: "extend_annotation_queue_trace_retention",
		},
		&requestflag.Flag[*bool]{
			Name:     "extend-dataset-trace-retention",
			Usage:    "Whether traces the rule adds to a dataset upgrade to extended retention. Unset means false.",
			BodyPath: "extend_dataset_trace_retention",
		},
		&requestflag.Flag[bool]{
			Name:     "extend-evaluator-trace-retention",
			Usage:    "Whether traces the evaluator scores upgrade to extended retention. Needs an evaluator; not allowed on dataset rules. On a project rule with an evaluator, omitting it turns it on.",
			Default:  false,
			BodyPath: "extend_evaluator_trace_retention",
		},
		&requestflag.Flag[bool]{
			Name:     "extend-only",
			Usage:    "Whether the rule upgrades matching traces to extended retention. With no evaluator or other action set, that is all it does.",
			Default:  false,
			BodyPath: "extend_only",
		},
		&requestflag.Flag[*bool]{
			Name:     "extend-webhook-trace-retention",
			Usage:    "Whether traces the rule sends to a webhook upgrade to extended retention. Unset means false.",
			BodyPath: "extend_webhook_trace_retention",
		},
		&requestflag.Flag[*string]{
			Name:     "filter",
			Usage:    "Run filter in the LangSmith filter query language, for example eq(is_root, true). Only runs that match are processed. Empty matches every run.",
			BodyPath: "filter",
		},
		&requestflag.Flag[*string]{
			Name:     "group-by",
			Usage:    "Process whole threads (thread_id) or agent trajectories (trajectory_id) instead of each run. Unset processes each run. Ignored on dataset rules.",
			BodyPath: "group_by",
		},
		&requestflag.Flag[bool]{
			Name:     "include-extended-stats",
			Usage:    "Whether to give the evaluator and webhooks per-type token and cost details for each run. Not for thread or trajectory rules.",
			Default:  false,
			BodyPath: "include_extended_stats",
		},
		&requestflag.Flag[bool]{
			Name:     "is-enabled",
			Usage:    "Whether the rule processes new runs. A disabled rule does nothing.",
			Default:  true,
			BodyPath: "is_enabled",
		},
		&requestflag.Flag[bool]{
			Name:     "is-tracing-disabled",
			Usage:    "Whether to skip tracing the evaluator's own runs. Set to false to record each evaluation as a trace.",
			Default:  true,
			BodyPath: "is_tracing_disabled",
		},
		&requestflag.Flag[*int64]{
			Name:     "num-few-shot-examples",
			Usage:    "How many examples from the corrections dataset to include in the evaluator prompt. Used with use_corrections_dataset.",
			BodyPath: "num_few_shot_examples",
		},
		&requestflag.Flag[*string]{
			Name:     "session-id",
			Usage:    "ID of the tracing project whose runs the rule processes. Set exactly one of session_id and dataset_id.",
			BodyPath: "session_id",
		},
		&requestflag.Flag[map[string]any]{
			Name:     "spend-limit",
			Usage:    "Model spend cap for the rule's evaluator, with limit_usd and window (weekly).",
			BodyPath: "spend_limit",
		},
		&requestflag.Flag[*string]{
			Name:     "thread-filter",
			Usage:    "Filter applied to threads. Only for rules with group_by set to thread_id or trajectory_id.",
			BodyPath: "thread_filter",
		},
		&requestflag.Flag[*string]{
			Name:     "trace-filter",
			Usage:    "Filter applied to the root run of each run's trace. Only runs whose trace root matches are processed.",
			BodyPath: "trace_filter",
		},
		&requestflag.Flag[*string]{
			Name:     "tracer-session-issue-id",
			Usage:    "ID of an issue in the project that this rule's evaluator was created for. Records the evaluator on the issue. Needs session_id.",
			BodyPath: "tracer_session_issue_id",
		},
		&requestflag.Flag[bool]{
			Name:     "transient",
			Usage:    "Whether the rule is a one-off backfill, deleted once it has processed the runs up to its creation time.",
			Default:  false,
			BodyPath: "transient",
		},
		&requestflag.Flag[*string]{
			Name:     "tree-filter",
			Usage:    "Filter applied to the other runs in each run's trace. Only runs whose trace contains a matching run are processed.",
			BodyPath: "tree_filter",
		},
		&requestflag.Flag[bool]{
			Name:     "use-corrections-dataset",
			Usage:    "Whether to store human corrections of the evaluator's feedback in a corrections dataset and use them as few-shot examples. Needs an LLM evaluator with a single feedback key.",
			Default:  false,
			BodyPath: "use_corrections_dataset",
		},
		&requestflag.Flag[any]{
			Name:     "webhook",
			Usage:    "Webhooks to POST matching runs to, each with a url and optional headers.",
			BodyPath: "webhooks",
		},
	},
	Action:          handleEvaluatorsCreateRule,
	HideHelpCommand: true,
}, map[string][]requestflag.HasOuterFlag{
	"alert": {
		&requestflag.InnerFlag[string]{
			Name:                  "alert.routing-key",
			InnerField:            "routing_key",
			OuterIsArrayOfObjects: true,
		},
		&requestflag.InnerFlag[*string]{
			Name:                  "alert.severity",
			Usage:                 "Enum for severity.",
			InnerField:            "severity",
			OuterIsArrayOfObjects: true,
		},
		&requestflag.InnerFlag[*string]{
			Name:                  "alert.summary",
			InnerField:            "summary",
			OuterIsArrayOfObjects: true,
		},
		&requestflag.InnerFlag[*string]{
			Name:                  "alert.type",
			Usage:                 "Enum for alert types.",
			InnerField:            "type",
			OuterIsArrayOfObjects: true,
		},
	},
	"code-evaluator": {
		&requestflag.InnerFlag[string]{
			Name:                  "code-evaluator.code",
			InnerField:            "code",
			OuterIsArrayOfObjects: true,
		},
		&requestflag.InnerFlag[bool]{
			Name:                  "code-evaluator.advanced-features-enabled",
			InnerField:            "advanced_features_enabled",
			OuterIsArrayOfObjects: true,
		},
		&requestflag.InnerFlag[*string]{
			Name:                  "code-evaluator.code-evaluator-input",
			Usage:                 "Input provided to a code evaluator.",
			InnerField:            "code_evaluator_input",
			OuterIsArrayOfObjects: true,
		},
		&requestflag.InnerFlag[*string]{
			Name:                  "code-evaluator.language",
			Usage:                 `Allowed values: "python", "javascript".`,
			InnerField:            "language",
			OuterIsArrayOfObjects: true,
		},
		&requestflag.InnerFlag[bool]{
			Name:                  "code-evaluator.require-attachments",
			InnerField:            "require_attachments",
			OuterIsArrayOfObjects: true,
		},
	},
	"evaluator": {
		&requestflag.InnerFlag[map[string]any]{
			Name:                  "evaluator.structured",
			Usage:                 "Evaluator structured output schema.",
			InnerField:            "structured",
			OuterIsArrayOfObjects: true,
		},
	},
	"spend-limit": {
		&requestflag.InnerFlag[any]{
			Name:       "spend-limit.limit-usd",
			InnerField: "limit_usd",
		},
		&requestflag.InnerFlag[string]{
			Name:       "spend-limit.window",
			Usage:      `Allowed values: "weekly".`,
			InnerField: "window",
		},
	},
	"webhook": {
		&requestflag.InnerFlag[string]{
			Name:                  "webhook.url",
			InnerField:            "url",
			OuterIsArrayOfObjects: true,
		},
		&requestflag.InnerFlag[map[string]any]{
			Name:                  "webhook.headers",
			InnerField:            "headers",
			OuterIsArrayOfObjects: true,
		},
	},
})

var evaluatorsCreateTrajectoryModel = cli.Command{
	Name:    "create-trajectory-model",
	Usage:   "Create a raven-1 trajectory model evaluator from its questions, and attach it to\na project to evaluate each thread's trajectory once the thread goes idle. Each\nquestion's key becomes a feedback key. Requires an organization admin to turn on\nraven-1.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:     "display-name",
			Usage:    "The evaluator's name.",
			Required: true,
			BodyPath: "display_name",
		},
		&requestflag.Flag[map[string]any]{
			Name:     "questions",
			Usage:    "The questions, keyed by feedback key, in the order to ask them. Choice questions take up to 16 options.",
			Required: true,
			BodyPath: "questions",
		},
		&requestflag.Flag[string]{
			Name:     "session-id",
			Usage:    "The tracing project whose threads to evaluate.",
			Required: true,
			BodyPath: "session_id",
		},
		&requestflag.Flag[*string]{
			Name:     "filter",
			Usage:    "Only evaluate threads whose runs match this filter.",
			BodyPath: "filter",
		},
		&requestflag.Flag[float64]{
			Name:     "sampling-rate",
			Usage:    "The fraction of threads to evaluate.",
			Default:  1,
			BodyPath: "sampling_rate",
		},
	},
	Action:          handleEvaluatorsCreateTrajectoryModel,
	HideHelpCommand: true,
}

func handleEvaluatorsCreateDecisionModel(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()

	if len(unusedArgs) > 0 {
		return fmt.Errorf("Unexpected extra arguments: %v", unusedArgs)
	}

	options, err := flagOptions(
		cmd,
		apiquery.NestedQueryFormatBrackets,
		apiquery.ArrayQueryFormatRepeat,
		ApplicationJSON,
		false,
	)
	if err != nil {
		return err
	}

	params := langsmith.EvaluatorNewDecisionModelParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Evaluators.NewDecisionModel(ctx, params, options...)
	if err != nil {
		return err
	}

	obj := gjson.ParseBytes(res)
	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	return ShowJSON(obj, ShowJSONOpts{
		ExplicitFormat: explicitFormat,
		Format:         format,
		RawOutput:      cmd.Root().Bool("raw-output"),
		Title:          "evaluators create-decision-model",
		Transform:      transform,
	})
}

func handleEvaluatorsCreateRule(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()

	if len(unusedArgs) > 0 {
		return fmt.Errorf("Unexpected extra arguments: %v", unusedArgs)
	}

	options, err := flagOptions(
		cmd,
		apiquery.NestedQueryFormatBrackets,
		apiquery.ArrayQueryFormatRepeat,
		ApplicationJSON,
		false,
	)
	if err != nil {
		return err
	}

	params := langsmith.EvaluatorNewRuleParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Evaluators.NewRule(ctx, params, options...)
	if err != nil {
		return err
	}

	obj := gjson.ParseBytes(res)
	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	return ShowJSON(obj, ShowJSONOpts{
		ExplicitFormat: explicitFormat,
		Format:         format,
		RawOutput:      cmd.Root().Bool("raw-output"),
		Title:          "evaluators create-rule",
		Transform:      transform,
	})
}

func handleEvaluatorsCreateTrajectoryModel(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()

	if len(unusedArgs) > 0 {
		return fmt.Errorf("Unexpected extra arguments: %v", unusedArgs)
	}

	options, err := flagOptions(
		cmd,
		apiquery.NestedQueryFormatBrackets,
		apiquery.ArrayQueryFormatRepeat,
		ApplicationJSON,
		false,
	)
	if err != nil {
		return err
	}

	params := langsmith.EvaluatorNewTrajectoryModelParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Evaluators.NewTrajectoryModel(ctx, params, options...)
	if err != nil {
		return err
	}

	obj := gjson.ParseBytes(res)
	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	return ShowJSON(obj, ShowJSONOpts{
		ExplicitFormat: explicitFormat,
		Format:         format,
		RawOutput:      cmd.Root().Bool("raw-output"),
		Title:          "evaluators create-trajectory-model",
		Transform:      transform,
	})
}
