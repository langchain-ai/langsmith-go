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

var auditLogsList = cli.Command{
	Name:    "list",
	Usage:   "Retrieve audit log records for the authenticated user's organization in OCSF\nformat.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[any]{
			Name:      "end-time",
			Usage:     "End datetime (inclusive) in ISO 8601 format",
			Required:  true,
			QueryPath: "end_time",
		},
		&requestflag.Flag[any]{
			Name:      "start-time",
			Usage:     "Start datetime (inclusive) in ISO 8601 format",
			Required:  true,
			QueryPath: "start_time",
		},
		&requestflag.Flag[any]{
			Name:      "actor-api-key-id",
			Usage:     "Filter by API key actor (api_key_id).",
			QueryPath: "actor_api_key_ids",
		},
		&requestflag.Flag[any]{
			Name:      "actor-ls-user-id",
			Usage:     "Filter by human actor (ls_user_id).",
			QueryPath: "actor_ls_user_ids",
		},
		&requestflag.Flag[*string]{
			Name:      "cursor",
			Usage:     "The next_cursor value from the previous page.",
			QueryPath: "cursor",
		},
		&requestflag.Flag[int64]{
			Name:      "limit",
			Usage:     "Number of audit logs per page when page_size is omitted. Replaced by page_size.",
			Default:   10,
			QueryPath: "limit",
		},
		&requestflag.Flag[any]{
			Name:      "operation",
			Usage:     "Filter by operation names. If omitted, all operations are returned.",
			QueryPath: "operations",
		},
		&requestflag.Flag[*int64]{
			Name:      "page-size",
			Usage:     "Number of audit logs per page, 1 to 100. When omitted, limit is used, which defaults to 10.",
			QueryPath: "page_size",
		},
		&requestflag.Flag[any]{
			Name:      "resource-id",
			Usage:     "Filter by resource ID. Matches if any resource ID is present on the log.",
			QueryPath: "resource_ids",
		},
		&requestflag.Flag[*string]{
			Name:      "target-workspace-id",
			Usage:     "Filter by workspace ID",
			QueryPath: "workspace_id",
		},
		&requestflag.Flag[int64]{
			Name:  "max-items",
			Usage: "The maximum number of items to return (use -1 for unlimited).",
		},
	},
	Action:          handleAuditLogsList,
	HideHelpCommand: true,
}

var auditLogsListOperations = cli.Command{
	Name:            "list-operations",
	Usage:           "List all possible audit log operation names, for populating filter UI.",
	Suggest:         true,
	Flags:           []cli.Flag{},
	Action:          handleAuditLogsListOperations,
	HideHelpCommand: true,
}

func handleAuditLogsList(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.AuditLogListParams{}

	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	if format == "raw" {
		var res []byte
		options = append(options, option.WithResponseBodyInto(&res))
		_, err = client.AuditLogs.List(ctx, params, options...)
		if err != nil {
			return err
		}
		obj := gjson.ParseBytes(res)
		return ShowJSON(obj, ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      cmd.Root().Bool("raw-output"),
			Title:          "audit-logs list",
			Transform:      transform,
		})
	} else {
		iter := client.AuditLogs.ListAutoPaging(ctx, params, options...)
		maxItems := int64(-1)
		if cmd.IsSet("max-items") {
			maxItems = cmd.Value("max-items").(int64)
		}
		return ShowJSONIterator(iter, maxItems, ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      cmd.Root().Bool("raw-output"),
			Title:          "audit-logs list",
			Transform:      transform,
		})
	}
}

func handleAuditLogsListOperations(ctx context.Context, cmd *cli.Command) error {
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

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.AuditLogs.ListOperations(ctx, options...)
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
		Title:          "audit-logs list-operations",
		Transform:      transform,
	})
}
