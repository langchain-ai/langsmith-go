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

var tracingViewsCreate = cli.Command{
	Name:    "create",
	Usage:   "Creates a tracing custom view in the workspace or in the agent selected by\nagent_id. The request contains the editable component and the JavaScript\ncompiled for the selected runtime.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:     "compiled",
			Usage:    "CommonJS JavaScript produced by the custom view compiler.",
			Required: true,
			BodyPath: "compiled",
		},
		&requestflag.Flag[string]{
			Name:     "name",
			Usage:    "Display name for the view.",
			Required: true,
			BodyPath: "name",
		},
		&requestflag.Flag[string]{
			Name:     "source",
			Usage:    "Editable JSX or TSX component source.",
			Required: true,
			BodyPath: "source",
		},
		&requestflag.Flag[string]{
			Name:     "agent-id",
			Usage:    "Owning agent ID. Omit to create a workspace view.",
			BodyPath: "agent_id",
		},
		&requestflag.Flag[int64]{
			Name:     "runtime-version",
			Usage:    "Sandbox runtime version. Use 1 for Preact or 2 for React with Macaw. Defaults to 1.",
			BodyPath: "runtime_version",
		},
	},
	Action:          handleTracingViewsCreate,
	HideHelpCommand: true,
}

var tracingViewsRetrieve = cli.Command{
	Name:    "retrieve",
	Usage:   "Gets a saved workspace or agent view by ID.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "view-id",
			Required:  true,
			PathParam: "view_id",
		},
	},
	Action:          handleTracingViewsRetrieve,
	HideHelpCommand: true,
}

var tracingViewsUpdate = cli.Command{
	Name:    "update",
	Usage:   "Updates a tracing custom view in the workspace or agent that owns it. Omitted\nfields keep their current values. When editing the component, send the new\nsource and its compiled JavaScript together.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "view-id",
			Required:  true,
			PathParam: "view_id",
		},
		&requestflag.Flag[string]{
			Name:     "compiled",
			Usage:    "CommonJS JavaScript produced by the custom view compiler.",
			BodyPath: "compiled",
		},
		&requestflag.Flag[string]{
			Name:     "name",
			Usage:    "Display name for the view.",
			BodyPath: "name",
		},
		&requestflag.Flag[int64]{
			Name:     "runtime-version",
			Usage:    "Sandbox runtime version. Use 1 for Preact or 2 for React with Macaw. Send compiled JavaScript when changing the runtime.",
			BodyPath: "runtime_version",
		},
		&requestflag.Flag[string]{
			Name:     "source",
			Usage:    "Editable JSX or TSX component source.",
			BodyPath: "source",
		},
	},
	Action:          handleTracingViewsUpdate,
	HideHelpCommand: true,
}

var tracingViewsList = cli.Command{
	Name:    "list",
	Usage:   "Lists workspace tracing views. With agent_id, includes views owned by that agent\nand workspace views the caller can read.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "agent-id",
			Usage:     "Agent ID. Omit to use the workspace.",
			QueryPath: "agent_id",
		},
		&requestflag.Flag[string]{
			Name:      "cursor",
			Usage:     "Cursor returned by the previous page. Use the same workspace and agent scope.",
			QueryPath: "cursor",
		},
		&requestflag.Flag[int64]{
			Name:      "page-size",
			Usage:     "Maximum number of tracing views per page.",
			Default:   20,
			QueryPath: "page_size",
		},
		&requestflag.Flag[int64]{
			Name:  "max-items",
			Usage: "The maximum number of items to return (use -1 for unlimited).",
		},
	},
	Action:          handleTracingViewsList,
	HideHelpCommand: true,
}

var tracingViewsDelete = cli.Command{
	Name:    "delete",
	Usage:   "Deletes a tracing custom view from the workspace or agent that owns it.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "view-id",
			Required:  true,
			PathParam: "view_id",
		},
	},
	Action:          handleTracingViewsDelete,
	HideHelpCommand: true,
}

func handleTracingViewsCreate(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.TracingViewNewParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.TracingViews.New(ctx, params, options...)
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
		Title:          "tracing-views create",
		Transform:      transform,
	})
}

func handleTracingViewsRetrieve(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("view-id") && len(unusedArgs) > 0 {
		cmd.Set("view-id", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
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

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.TracingViews.Get(ctx, cmd.Value("view-id").(string), options...)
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
		Title:          "tracing-views retrieve",
		Transform:      transform,
	})
}

func handleTracingViewsUpdate(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("view-id") && len(unusedArgs) > 0 {
		cmd.Set("view-id", unusedArgs[0])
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

	params := langsmith.TracingViewUpdateParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.TracingViews.Update(
		ctx,
		cmd.Value("view-id").(string),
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
		Title:          "tracing-views update",
		Transform:      transform,
	})
}

func handleTracingViewsList(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.TracingViewListParams{}

	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	if format == "raw" {
		var res []byte
		options = append(options, option.WithResponseBodyInto(&res))
		_, err = client.TracingViews.List(ctx, params, options...)
		if err != nil {
			return err
		}
		obj := gjson.ParseBytes(res)
		return ShowJSON(obj, ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      cmd.Root().Bool("raw-output"),
			Title:          "tracing-views list",
			Transform:      transform,
		})
	} else {
		iter := client.TracingViews.ListAutoPaging(ctx, params, options...)
		maxItems := int64(-1)
		if cmd.IsSet("max-items") {
			maxItems = cmd.Value("max-items").(int64)
		}
		return ShowJSONIterator(iter, maxItems, ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      cmd.Root().Bool("raw-output"),
			Title:          "tracing-views list",
			Transform:      transform,
		})
	}
}

func handleTracingViewsDelete(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("view-id") && len(unusedArgs) > 0 {
		cmd.Set("view-id", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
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

	return client.TracingViews.Delete(ctx, cmd.Value("view-id").(string), options...)
}
