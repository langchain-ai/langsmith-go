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

var datasetsVersionsListV2 = cli.Command{
	Name:    "list-v2",
	Usage:   "Returns one page of the versions of a dataset, newest first. A version is the\nstate of the dataset after a change to its examples; its as_of is the time of\nthat change, and its tags are the tags pointing at it. Pass the next_cursor of a\nresponse as cursor, with the same search and example_id, to get the next page.\nnext_cursor is null on the last page. Requires permission to read the dataset.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "dataset-id",
			Required:  true,
			PathParam: "dataset_id",
		},
		&requestflag.Flag[string]{
			Name:      "cursor",
			Usage:     "The next_cursor of the previous response. Omit it for the first page.",
			QueryPath: "cursor",
		},
		&requestflag.Flag[string]{
			Name:      "example-id",
			Usage:     "Return only versions in which the example with this ID was created, changed, or deleted.",
			QueryPath: "example_id",
		},
		&requestflag.Flag[int64]{
			Name:      "page-size",
			Usage:     "Maximum number of versions to return.",
			Default:   20,
			QueryPath: "page_size",
		},
		&requestflag.Flag[string]{
			Name:      "search",
			Usage:     "Return only versions with a tag that contains this text, ignoring case.",
			QueryPath: "search",
		},
		&requestflag.Flag[int64]{
			Name:  "max-items",
			Usage: "The maximum number of items to return (use -1 for unlimited).",
		},
	},
	Action:          handleDatasetsVersionsListV2,
	HideHelpCommand: true,
}

var datasetsVersionsRetrieveDiff = cli.Command{
	Name:    "retrieve-diff",
	Usage:   "Get diff between two dataset versions.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "dataset-id",
			Required:  true,
			PathParam: "dataset_id",
		},
		&requestflag.Flag[any]{
			Name:      "from-version",
			Required:  true,
			QueryPath: "from_version",
		},
		&requestflag.Flag[any]{
			Name:      "to-version",
			Required:  true,
			QueryPath: "to_version",
		},
	},
	Action:          handleDatasetsVersionsRetrieveDiff,
	HideHelpCommand: true,
}

func handleDatasetsVersionsListV2(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("dataset-id") && len(unusedArgs) > 0 {
		cmd.Set("dataset-id", unusedArgs[0])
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

	params := langsmith.DatasetVersionListV2Params{}

	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	if format == "raw" {
		var res []byte
		options = append(options, option.WithResponseBodyInto(&res))
		_, err = client.Datasets.Versions.ListV2(
			ctx,
			cmd.Value("dataset-id").(string),
			params,
			options...,
		)
		if err != nil {
			return err
		}
		obj := gjson.ParseBytes(res)
		return ShowJSON(obj, ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      cmd.Root().Bool("raw-output"),
			Title:          "datasets:versions list-v2",
			Transform:      transform,
		})
	} else {
		iter := client.Datasets.Versions.ListV2AutoPaging(
			ctx,
			cmd.Value("dataset-id").(string),
			params,
			options...,
		)
		maxItems := int64(-1)
		if cmd.IsSet("max-items") {
			maxItems = cmd.Value("max-items").(int64)
		}
		return ShowJSONIterator(iter, maxItems, ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      cmd.Root().Bool("raw-output"),
			Title:          "datasets:versions list-v2",
			Transform:      transform,
		})
	}
}

func handleDatasetsVersionsRetrieveDiff(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("dataset-id") && len(unusedArgs) > 0 {
		cmd.Set("dataset-id", unusedArgs[0])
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

	params := langsmith.DatasetVersionGetDiffParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Datasets.Versions.GetDiff(
		ctx,
		cmd.Value("dataset-id").(string),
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
		Title:          "datasets:versions retrieve-diff",
		Transform:      transform,
	})
}
