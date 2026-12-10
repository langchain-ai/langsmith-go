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

var modelPricesCreate = cli.Command{
	Name:    "create",
	Usage:   "Price a model for every workspace in the organization.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[any]{
			Name:     "completion-cost",
			Usage:    "Cost in US dollars per output (completion) token.",
			Required: true,
			BodyPath: "completion_cost",
		},
		&requestflag.Flag[string]{
			Name:     "name",
			Usage:    "Display name for the entry, usually the model name.",
			Required: true,
			BodyPath: "name",
		},
		&requestflag.Flag[any]{
			Name:     "prompt-cost",
			Usage:    "Cost in US dollars per input (prompt) token.",
			Required: true,
			BodyPath: "prompt_cost",
		},
		&requestflag.Flag[map[string]any]{
			Name:     "completion-cost-details",
			Usage:    "Cost in US dollars per output token for specific token types, keyed by the token detail name the run reports, for example `audio`. Output tokens not covered here are priced at `completion_cost`.",
			BodyPath: "completion_cost_details",
		},
		&requestflag.Flag[[]string]{
			Name:     "match-path",
			Usage:    "Invocation parameter keys checked, in order, for the model name when the run does not report `ls_model_name` metadata.",
			Default:  []string{"model", "model_name", "model_id", "model_path", "endpoint_name"},
			BodyPath: "match_path",
		},
		&requestflag.Flag[string]{
			Name:     "match-pattern",
			Usage:    "Regular expression matched against the run's model name, for example `^gpt-4o-mini$`.",
			BodyPath: "match_pattern",
		},
		&requestflag.Flag[*string]{
			Name:     "model-config-id",
			Usage:    "Saved model configuration this price belongs to. It prices only runs made through that configuration, such as LLM gateway requests, and takes precedence over prices matched by model name. Set exactly one of this and `match_pattern`; a request with both or neither is rejected with 422.",
			BodyPath: "model_config_id",
		},
		&requestflag.Flag[map[string]any]{
			Name:     "prompt-cost-details",
			Usage:    "Cost in US dollars per input token for specific token types, keyed by the token detail name the run reports, for example `cache_read`. Input tokens not covered here are priced at `prompt_cost`.",
			BodyPath: "prompt_cost_details",
		},
		&requestflag.Flag[*int64]{
			Name:     "prompt-tokens-above",
			Usage:    "Only price requests with more input tokens than this, for long-context pricing tiers. Null applies to every request.",
			BodyPath: "prompt_tokens_above",
		},
		&requestflag.Flag[*string]{
			Name:     "provider",
			Usage:    "Only price runs from this provider (the `ls_provider` metadata, case-insensitive), for example `openai` or `anthropic`. Null matches any provider.",
			BodyPath: "provider",
		},
		&requestflag.Flag[any]{
			Name:     "start-time",
			Usage:    "Only price runs that started at or after this time. Null applies to runs from any time.",
			BodyPath: "start_time",
		},
	},
	Action:          handleModelPricesCreate,
	HideHelpCommand: true,
}

var modelPricesRetrieve = cli.Command{
	Name:    "retrieve",
	Usage:   "Get one model price this organization has set.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "id",
			Required:  true,
			PathParam: "id",
		},
	},
	Action:          handleModelPricesRetrieve,
	HideHelpCommand: true,
}

var modelPricesUpdate = cli.Command{
	Name:    "update",
	Usage:   "Replace every field of a model price this organization has set.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "id",
			Required:  true,
			PathParam: "id",
		},
		&requestflag.Flag[any]{
			Name:     "completion-cost",
			Usage:    "Cost in US dollars per output (completion) token.",
			Required: true,
			BodyPath: "completion_cost",
		},
		&requestflag.Flag[string]{
			Name:     "name",
			Usage:    "Display name for the entry, usually the model name.",
			Required: true,
			BodyPath: "name",
		},
		&requestflag.Flag[any]{
			Name:     "prompt-cost",
			Usage:    "Cost in US dollars per input (prompt) token.",
			Required: true,
			BodyPath: "prompt_cost",
		},
		&requestflag.Flag[map[string]any]{
			Name:     "completion-cost-details",
			Usage:    "Cost in US dollars per output token for specific token types, keyed by the token detail name the run reports, for example `audio`. Output tokens not covered here are priced at `completion_cost`.",
			BodyPath: "completion_cost_details",
		},
		&requestflag.Flag[[]string]{
			Name:     "match-path",
			Usage:    "Invocation parameter keys checked, in order, for the model name when the run does not report `ls_model_name` metadata.",
			Default:  []string{"model", "model_name", "model_id", "model_path", "endpoint_name"},
			BodyPath: "match_path",
		},
		&requestflag.Flag[string]{
			Name:     "match-pattern",
			Usage:    "Regular expression matched against the run's model name, for example `^gpt-4o-mini$`.",
			BodyPath: "match_pattern",
		},
		&requestflag.Flag[*string]{
			Name:     "model-config-id",
			Usage:    "Saved model configuration this price belongs to. It prices only runs made through that configuration, such as LLM gateway requests, and takes precedence over prices matched by model name. Set exactly one of this and `match_pattern`; a request with both or neither is rejected with 422.",
			BodyPath: "model_config_id",
		},
		&requestflag.Flag[map[string]any]{
			Name:     "prompt-cost-details",
			Usage:    "Cost in US dollars per input token for specific token types, keyed by the token detail name the run reports, for example `cache_read`. Input tokens not covered here are priced at `prompt_cost`.",
			BodyPath: "prompt_cost_details",
		},
		&requestflag.Flag[*int64]{
			Name:     "prompt-tokens-above",
			Usage:    "Only price requests with more input tokens than this, for long-context pricing tiers. Null applies to every request.",
			BodyPath: "prompt_tokens_above",
		},
		&requestflag.Flag[*string]{
			Name:     "provider",
			Usage:    "Only price runs from this provider (the `ls_provider` metadata, case-insensitive), for example `openai` or `anthropic`. Null matches any provider.",
			BodyPath: "provider",
		},
		&requestflag.Flag[any]{
			Name:     "start-time",
			Usage:    "Only price runs that started at or after this time. Null applies to runs from any time.",
			BodyPath: "start_time",
		},
	},
	Action:          handleModelPricesUpdate,
	HideHelpCommand: true,
}

var modelPricesList = cli.Command{
	Name:    "list",
	Usage:   "List the model prices set for this organization.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[*string]{
			Name:      "cursor",
			Usage:     "`next_cursor` from the previous page. Treat as opaque.",
			QueryPath: "cursor",
		},
		&requestflag.Flag[any]{
			Name:      "model-config-id",
			Usage:     "Only return the prices of these saved model configurations. Without it, prices that belong to a model configuration are left out.",
			QueryPath: "model_config_id",
		},
		&requestflag.Flag[int64]{
			Name:      "page-size",
			Usage:     "Maximum number of entries to return.",
			Default:   20,
			QueryPath: "page_size",
		},
		&requestflag.Flag[int64]{
			Name:  "max-items",
			Usage: "The maximum number of items to return (use -1 for unlimited).",
		},
	},
	Action:          handleModelPricesList,
	HideHelpCommand: true,
}

var modelPricesDelete = cli.Command{
	Name:    "delete",
	Usage:   "Delete an organization model price, whether or not it exists.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "id",
			Required:  true,
			PathParam: "id",
		},
	},
	Action:          handleModelPricesDelete,
	HideHelpCommand: true,
}

func handleModelPricesCreate(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.ModelPriceNewParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.ModelPrices.New(ctx, params, options...)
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
		Title:          "model-prices create",
		Transform:      transform,
	})
}

func handleModelPricesRetrieve(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("id") && len(unusedArgs) > 0 {
		cmd.Set("id", unusedArgs[0])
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
	_, err = client.ModelPrices.Get(ctx, cmd.Value("id").(string), options...)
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
		Title:          "model-prices retrieve",
		Transform:      transform,
	})
}

func handleModelPricesUpdate(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("id") && len(unusedArgs) > 0 {
		cmd.Set("id", unusedArgs[0])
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

	params := langsmith.ModelPriceUpdateParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.ModelPrices.Update(
		ctx,
		cmd.Value("id").(string),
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
		Title:          "model-prices update",
		Transform:      transform,
	})
}

func handleModelPricesList(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.ModelPriceListParams{}

	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	if format == "raw" {
		var res []byte
		options = append(options, option.WithResponseBodyInto(&res))
		_, err = client.ModelPrices.List(ctx, params, options...)
		if err != nil {
			return err
		}
		obj := gjson.ParseBytes(res)
		return ShowJSON(obj, ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      cmd.Root().Bool("raw-output"),
			Title:          "model-prices list",
			Transform:      transform,
		})
	} else {
		iter := client.ModelPrices.ListAutoPaging(ctx, params, options...)
		maxItems := int64(-1)
		if cmd.IsSet("max-items") {
			maxItems = cmd.Value("max-items").(int64)
		}
		return ShowJSONIterator(iter, maxItems, ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      cmd.Root().Bool("raw-output"),
			Title:          "model-prices list",
			Transform:      transform,
		})
	}
}

func handleModelPricesDelete(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("id") && len(unusedArgs) > 0 {
		cmd.Set("id", unusedArgs[0])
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

	return client.ModelPrices.Delete(ctx, cmd.Value("id").(string), options...)
}
