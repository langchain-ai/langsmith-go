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

var workspaceSecretsList = cli.Command{
	Name:    "list",
	Usage:   "List the current workspace's secret keys in ascending key order. Secret values\nare never returned. Set include_configs to include allowed hosts and header\nconfiguration. Pass next_cursor as cursor to retrieve the next page, keeping\ninclude_configs unchanged. Pagination reflects the current secrets on each\nrequest, rather than a snapshot.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "cursor",
			Usage:     "Opaque cursor from a previous response",
			QueryPath: "cursor",
		},
		&requestflag.Flag[bool]{
			Name:      "include-configs",
			Usage:     "Include the hosts each secret may be sent to",
			Default:   false,
			QueryPath: "include_configs",
		},
		&requestflag.Flag[int64]{
			Name:      "page-size",
			Usage:     "Number of secrets per page",
			Default:   20,
			QueryPath: "page_size",
		},
		&requestflag.Flag[int64]{
			Name:  "max-items",
			Usage: "The maximum number of items to return (use -1 for unlimited).",
		},
	},
	Action:          handleWorkspaceSecretsList,
	HideHelpCommand: true,
}

var workspaceSecretsDelete = cli.Command{
	Name:    "delete",
	Usage:   "Delete a workspace secret and its allowed hosts.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "key",
			Required:  true,
			PathParam: "key",
		},
	},
	Action:          handleWorkspaceSecretsDelete,
	HideHelpCommand: true,
}

var workspaceSecretsUpsert = requestflag.WithInnerFlags(cli.Command{
	Name:    "upsert",
	Usage:   "Create or update a workspace secret and the hosts it may be sent to.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "key",
			Required:  true,
			PathParam: "key",
		},
		&requestflag.Flag[any]{
			Name:     "config",
			Usage:    "Full replacement of the allowed hosts. Omitted or empty removes custom hosts so the built-in defaults, if any, apply.",
			BodyPath: "configs",
		},
		&requestflag.Flag[*string]{
			Name:     "value",
			Usage:    "Secret value. Required to create a secret or add a host to it; omit to keep the current value.",
			BodyPath: "value",
		},
	},
	Action:          handleWorkspaceSecretsUpsert,
	HideHelpCommand: true,
}, map[string][]requestflag.HasOuterFlag{
	"config": {
		&requestflag.InnerFlag[string]{
			Name:                  "config.host-pattern",
			Usage:                 "Exact host or a leading '*.' wildcard, e.g. 'api.openai.com'.",
			InnerField:            "host_pattern",
			OuterIsArrayOfObjects: true,
		},
		&requestflag.InnerFlag[*string]{
			Name:                  "config.header-name",
			Usage:                 "HTTP header the secret is sent in. Null leaves it to the consumer.",
			InnerField:            "header_name",
			OuterIsArrayOfObjects: true,
		},
		&requestflag.InnerFlag[*string]{
			Name:                  "config.header-value-template",
			Usage:                 "Header value with '{value}' replaced by the secret, e.g. 'Bearer {value}'. Null sends the raw secret.",
			InnerField:            "header_value_template",
			OuterIsArrayOfObjects: true,
		},
	},
})

func handleWorkspaceSecretsList(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.WorkspaceSecretListParams{}

	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	if format == "raw" {
		var res []byte
		options = append(options, option.WithResponseBodyInto(&res))
		_, err = client.WorkspaceSecrets.List(ctx, params, options...)
		if err != nil {
			return err
		}
		obj := gjson.ParseBytes(res)
		return ShowJSON(obj, ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      cmd.Root().Bool("raw-output"),
			Title:          "workspace-secrets list",
			Transform:      transform,
		})
	} else {
		iter := client.WorkspaceSecrets.ListAutoPaging(ctx, params, options...)
		maxItems := int64(-1)
		if cmd.IsSet("max-items") {
			maxItems = cmd.Value("max-items").(int64)
		}
		return ShowJSONIterator(iter, maxItems, ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      cmd.Root().Bool("raw-output"),
			Title:          "workspace-secrets list",
			Transform:      transform,
		})
	}
}

func handleWorkspaceSecretsDelete(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("key") && len(unusedArgs) > 0 {
		cmd.Set("key", unusedArgs[0])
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

	return client.WorkspaceSecrets.Delete(ctx, cmd.Value("key").(string), options...)
}

func handleWorkspaceSecretsUpsert(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("key") && len(unusedArgs) > 0 {
		cmd.Set("key", unusedArgs[0])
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

	params := langsmith.WorkspaceSecretUpsertParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.WorkspaceSecrets.Upsert(
		ctx,
		cmd.Value("key").(string),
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
		Title:          "workspace-secrets upsert",
		Transform:      transform,
	})
}
