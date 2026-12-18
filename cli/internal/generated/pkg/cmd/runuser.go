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

var runsUsersQuery = cli.Command{
	Name:    "query",
	Usage:   "GET with body payload — no resources created. Returns users ordered by their\nmost recent matching finished root run, with cursor pagination. Costs and token\nusage aggregate the window's runs that carry the user's metadata.user_id. The\nactivity window defaults to seven days and must not exceed 31 days. Continuation\nkeeps a fixed activity window but does not provide a snapshot; concurrent\nactivity changes can cause skipped or repeated users. Users whose statistics are\nnot yet available have stats_status=pending and null trace_count and\nerror_count. Query again with the same project_id, filters, min_start_time and\nmax_start_time (set max_start_time explicitly, because it otherwise defaults to\nthe current time) to retrieve statistics; stats_status=ready means statistics\nwere returned, but they may still lag recent activity. Other unavailable metrics\nare omitted. Backend query failures still return an error.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:     "project-id",
			Usage:    "ID of the tracing project whose users to query.",
			Required: true,
			BodyPath: "project_id",
		},
		&requestflag.Flag[string]{
			Name:     "cursor",
			Usage:    "Opaque cursor from a previous response's next_cursor; omit for the first page.\nThe activity window stays fixed, but activity that changes between pages can cause skipped or repeated users.\nMaximum encoded length is 65536 bytes.",
			BodyPath: "cursor",
		},
		&requestflag.Flag[string]{
			Name:     "filter",
			Usage:    "LangSmith filter expression evaluated against each finished root run; only matching root runs count toward a user,\nand users with no matching root run are not returned. For example: status:error.\nSee https://docs.langchain.com/langsmith/filter-traces#query-syntax for syntax.",
			BodyPath: "filter",
		},
		&requestflag.Flag[any]{
			Name:     "max-start-time",
			Usage:    "Exclusive upper bound on root run start time, in RFC 3339 format. Defaults to the current time on the first page; continuation pages keep the original window.",
			BodyPath: "max_start_time",
		},
		&requestflag.Flag[any]{
			Name:     "min-start-time",
			Usage:    "Inclusive lower bound on root run start time, in RFC 3339 format. Defaults to seven days before max_start_time. The window must not exceed 31 days.",
			BodyPath: "min_start_time",
		},
		&requestflag.Flag[int64]{
			Name:     "page-size",
			Usage:    "Number of users per page, from 1 to 100. Defaults to 20. Changing it between pages keeps the cursor's position and activity window.",
			Default:  20,
			BodyPath: "page_size",
		},
		&requestflag.Flag[int64]{
			Name:     "stats-wait-ms",
			Usage:    "Milliseconds to wait for user statistics, from 1 to 60000. When the limit passes, users are returned\nwith stats_status=pending and null statistics. To get them, query again with the same project_id,\nfilters, min_start_time and max_start_time; set max_start_time explicitly, because it otherwise\ndefaults to the current time and the window moves. Omit to wait for statistics until the request deadline.",
			BodyPath: "stats_wait_ms",
		},
		&requestflag.Flag[string]{
			Name:     "trace-filter",
			Usage:    "LangSmith filter expression that restricts the traces used to find users and compute their statistics. Project and trace access restrictions always apply.",
			BodyPath: "trace_filter",
		},
	},
	Action:          handleRunsUsersQuery,
	HideHelpCommand: true,
}

func handleRunsUsersQuery(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.RunUserQueryParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Runs.Users.Query(ctx, params, options...)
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
		Title:          "runs:users query",
		Transform:      transform,
	})
}
