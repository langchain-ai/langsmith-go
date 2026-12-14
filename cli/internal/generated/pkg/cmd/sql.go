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

var sqlQuery = cli.Command{
	Name:    "query",
	Usage:   "Beta: run a read-only SQL query against the specified tracing projects.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[[]string]{
			Name:     "project-id",
			Usage:    "ProjectIDs are the tracing projects the query can read.",
			Required: true,
			BodyPath: "project_ids",
		},
		&requestflag.Flag[string]{
			Name:     "query",
			Usage:    "Query is a single read-only SQL statement in PostgreSQL-style syntax. Queries over runs need a `start_time` lower bound.\nRead JSON fields such as metadata with `->` and `->>`, e.g. `metadata->>'key'`; `->>` also reads JSON stored as text,\ne.g. `(outputs->>'content')->>'status'`. Count conditionally with `count(*) FILTER (WHERE ...)`. inputs, outputs\nand error can be selected but not used in conditions; match text in them with `SEARCH(column, 'text')` in `WHERE`.",
			Required: true,
			BodyPath: "query",
		},
		&requestflag.Flag[bool]{
			Name:      "schema-only",
			Usage:     "Return the query's column names and types with zero result rows.",
			QueryPath: "schema_only",
		},
	},
	Action:          handleSqlQuery,
	HideHelpCommand: true,
}

func handleSqlQuery(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.SqlQueryParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Sql.Query(ctx, params, options...)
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
		Title:          "sql query",
		Transform:      transform,
	})
}
