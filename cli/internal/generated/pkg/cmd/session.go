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

var sessionsUpdate = cli.Command{
	Name:    "update",
	Usage:   "Update a project.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "session-id",
			Required:  true,
			PathParam: "session_id",
		},
		&requestflag.Flag[*string]{
			Name:     "default-dataset-id",
			BodyPath: "default_dataset_id",
		},
		&requestflag.Flag[*string]{
			Name:     "description",
			BodyPath: "description",
		},
		&requestflag.Flag[any]{
			Name:     "end-time",
			BodyPath: "end_time",
		},
		&requestflag.Flag[map[string]any]{
			Name:     "extra",
			BodyPath: "extra",
		},
		&requestflag.Flag[*int64]{
			Name:     "longlived-ttl-days",
			Usage:    "Retention in days for traces while trace_tier is longlived. One of the deployment's allowed values (allowed_longlived_ttl_days in /info), up to the maximum of the deployment. The value is kept while trace_tier is shortlived. Null means the project uses the workspace retention. Omit the field to keep the current value.",
			BodyPath: "longlived_ttl_days",
		},
		&requestflag.Flag[*string]{
			Name:     "name",
			BodyPath: "name",
		},
		&requestflag.Flag[*string]{
			Name:     "trace-tier",
			Usage:    `Allowed values: "longlived", "shortlived".`,
			BodyPath: "trace_tier",
		},
	},
	Action:          handleSessionsUpdate,
	HideHelpCommand: true,
}

var sessionsCreateV2 = cli.Command{
	Name:    "create-v2",
	Usage:   "Create a session, or update an existing session with the same name when upsert\nis true. Returns the refreshed session representation without optional run\nstatistics.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:     "type",
			Usage:    "Type identifies a tracing project, Agent tracing project, or experiment.",
			Required: true,
			BodyPath: "type",
		},
		&requestflag.Flag[bool]{
			Name:      "upsert",
			Usage:     "Update an existing session with the same name",
			QueryPath: "upsert",
		},
		&requestflag.Flag[string]{
			Name:     "id",
			BodyPath: "id",
		},
		&requestflag.Flag[string]{
			Name:     "default-dataset-id",
			BodyPath: "default_dataset_id",
		},
		&requestflag.Flag[string]{
			Name:     "description",
			BodyPath: "description",
		},
		&requestflag.Flag[any]{
			Name:     "end-time",
			BodyPath: "end_time",
		},
		&requestflag.Flag[[]string]{
			Name:     "evaluator-key",
			BodyPath: "evaluator_keys",
		},
		&requestflag.Flag[map[string]any]{
			Name:     "extra",
			BodyPath: "extra",
		},
		&requestflag.Flag[string]{
			Name:     "kicked-off-by",
			BodyPath: "kicked_off_by",
		},
		&requestflag.Flag[*int64]{
			Name:     "longlived-ttl-days",
			Usage:    "LonglivedTTLDays overrides long-lived trace retention. Null restores the workspace default.",
			BodyPath: "longlived_ttl_days",
		},
		&requestflag.Flag[string]{
			Name:     "name",
			BodyPath: "name",
		},
		&requestflag.Flag[int64]{
			Name:     "num-examples",
			BodyPath: "num_examples",
		},
		&requestflag.Flag[int64]{
			Name:     "num-repetitions",
			BodyPath: "num_repetitions",
		},
		&requestflag.Flag[string]{
			Name:     "reference-dataset-id",
			BodyPath: "reference_dataset_id",
		},
		&requestflag.Flag[any]{
			Name:     "start-time",
			BodyPath: "start_time",
		},
		&requestflag.Flag[[]string]{
			Name:     "tag-value-id",
			BodyPath: "tag_value_ids",
		},
		&requestflag.Flag[string]{
			Name:     "trace-tier",
			Usage:    `Allowed values: "LONG_LIVED", "SHORT_LIVED".`,
			BodyPath: "trace_tier",
		},
	},
	Action:          handleSessionsCreateV2,
	HideHelpCommand: true,
}

var sessionsDashboard = requestflag.WithInnerFlags(cli.Command{
	Name:    "dashboard",
	Usage:   "GET with body payload — no resources created. Returns the prebuilt dashboard for\nthe tracing project matching the query passed as the request payload.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "session-id",
			Required:  true,
			PathParam: "session_id",
		},
		&requestflag.Flag[any]{
			Name:     "end-time",
			BodyPath: "end_time",
		},
		&requestflag.Flag[map[string]any]{
			Name:     "group-by",
			Usage:    "Group by param for run stats.",
			BodyPath: "group_by",
		},
		&requestflag.Flag[bool]{
			Name:     "omit-data",
			Default:  false,
			BodyPath: "omit_data",
		},
		&requestflag.Flag[any]{
			Name:     "start-time",
			BodyPath: "start_time",
		},
		&requestflag.Flag[map[string]any]{
			Name:     "stride",
			Usage:    "Timedelta input.",
			BodyPath: "stride",
		},
		&requestflag.Flag[string]{
			Name:     "timezone",
			Default:  "UTC",
			BodyPath: "timezone",
		},
	},
	Action:          handleSessionsDashboard,
	HideHelpCommand: true,
}, map[string][]requestflag.HasOuterFlag{
	"group-by": {
		&requestflag.InnerFlag[string]{
			Name:       "group-by.attribute",
			Usage:      `Allowed values: "name", "run_type", "tag", "metadata".`,
			InnerField: "attribute",
		},
		&requestflag.InnerFlag[int64]{
			Name:       "group-by.max-groups",
			InnerField: "max_groups",
		},
		&requestflag.InnerFlag[*string]{
			Name:       "group-by.path",
			InnerField: "path",
		},
	},
	"stride": {
		&requestflag.InnerFlag[int64]{
			Name:       "stride.days",
			InnerField: "days",
		},
		&requestflag.InnerFlag[int64]{
			Name:       "stride.hours",
			InnerField: "hours",
		},
		&requestflag.InnerFlag[int64]{
			Name:       "stride.minutes",
			InnerField: "minutes",
		},
	},
})

var sessionsResolve = cli.Command{
	Name:    "resolve",
	Usage:   "Returns the tracing project (session) an address names. An address is an AGENT\n(`id` and `environment`), an EXPERIMENT (`id`), or an EVALUATOR (no `id`:\nevaluator traces share one project per workspace). Send `kind` and `environment`\nin upper case, as listed; they are matched case-insensitively, while the Agent\n`id` is case-sensitive. An address that does not exist, or whose project you\ncannot read, is a 404. Pass the returned `session_id` to any endpoint that takes\na project (session) ID. This is not supported on a BYOC data plane yet, and is a\n501 there. Self-hosted deployments need LangSmith v0.18 or later.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "kind",
			Usage:     "The kind of address.",
			Required:  true,
			QueryPath: "kind",
		},
		&requestflag.Flag[string]{
			Name:      "id",
			Usage:     "The Agent's user-assigned id for AGENT, or the experiment's id for EXPERIMENT. Not set for EVALUATOR.",
			QueryPath: "id",
		},
		&requestflag.Flag[string]{
			Name:      "environment",
			Usage:     "The Agent environment. Only set for AGENT.",
			QueryPath: "environment",
		},
	},
	Action:          handleSessionsResolve,
	HideHelpCommand: true,
}

var sessionsUpdateV2 = cli.Command{
	Name:    "update-v2",
	Usage:   "Updates the supplied fields of a tracing project or experiment and returns the\nrefreshed project without optional run statistics. Omitted fields remain\nunchanged. Null clears description, default_dataset_id, end_time, or extra.\nExtra merges top-level keys; null values remove keys.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "session-id",
			Required:  true,
			PathParam: "session_id",
		},
		&requestflag.Flag[*string]{
			Name:     "default-dataset-id",
			Usage:    "The project's default dataset, used when adding its runs to a dataset. Null clears it.",
			BodyPath: "default_dataset_id",
		},
		&requestflag.Flag[*string]{
			Name:     "description",
			Usage:    "Project description. Null clears it.",
			BodyPath: "description",
		},
		&requestflag.Flag[any]{
			Name:     "end-time",
			Usage:    "When the project ended, as an ISO 8601 timestamp. Null clears it.",
			BodyPath: "end_time",
		},
		&requestflag.Flag[any]{
			Name:     "extra",
			Usage:    "Project metadata. Its top-level keys are merged into the existing value; a key set to null is removed. Null clears all of it.",
			BodyPath: "extra",
		},
		&requestflag.Flag[*int64]{
			Name:     "longlived-ttl-days",
			Usage:    "Retention in days for traces while trace_tier is LONG_LIVED. One of the deployment's allowed values (allowed_longlived_ttl_days in /info). The value is kept while trace_tier is SHORT_LIVED. Null means the project uses the workspace retention.",
			BodyPath: "longlived_ttl_days",
		},
		&requestflag.Flag[string]{
			Name:     "name",
			Usage:    "New project name. Cannot be null.",
			BodyPath: "name",
		},
		&requestflag.Flag[string]{
			Name:     "trace-tier",
			Usage:    "Retention tier for new traces: LONG_LIVED or SHORT_LIVED. Changing it requires the permission to increase or decrease the project's trace tier.",
			BodyPath: "trace_tier",
		},
	},
	Action:          handleSessionsUpdateV2,
	HideHelpCommand: true,
}

func handleSessionsUpdate(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("session-id") && len(unusedArgs) > 0 {
		cmd.Set("session-id", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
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

	params := langsmith.SessionUpdateParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Sessions.Update(
		ctx,
		cmd.Value("session-id").(string),
		params,
		options...,
	)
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
		Title:          "sessions update",
		Transform:      transform,
	})
}

func handleSessionsCreateV2(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.SessionNewV2Params{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Sessions.NewV2(ctx, params, options...)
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
		Title:          "sessions create-v2",
		Transform:      transform,
	})
}

func handleSessionsDashboard(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("session-id") && len(unusedArgs) > 0 {
		cmd.Set("session-id", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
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

	params := langsmith.SessionDashboardParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Sessions.Dashboard(
		ctx,
		cmd.Value("session-id").(string),
		params,
		options...,
	)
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
		Title:          "sessions dashboard",
		Transform:      transform,
	})
}

func handleSessionsResolve(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()

	if len(unusedArgs) > 0 {
		return fmt.Errorf("Unexpected extra arguments: %v", unusedArgs)
	}

	options, err := flagOptions(
		cmd,
		apiquery.NestedQueryFormatBrackets,
		apiquery.ArrayQueryFormatRepeat,
		EmptyBody,
		false,
	)
	if err != nil {
		return err
	}

	params := langsmith.SessionResolveParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Sessions.Resolve(ctx, params, options...)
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
		Title:          "sessions resolve",
		Transform:      transform,
	})
}

func handleSessionsUpdateV2(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("session-id") && len(unusedArgs) > 0 {
		cmd.Set("session-id", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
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

	params := langsmith.SessionUpdateV2Params{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Sessions.UpdateV2(
		ctx,
		cmd.Value("session-id").(string),
		params,
		options...,
	)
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
		Title:          "sessions update-v2",
		Transform:      transform,
	})
}
