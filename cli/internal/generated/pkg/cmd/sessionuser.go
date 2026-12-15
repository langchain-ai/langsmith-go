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

var sessionsUsersCreate = cli.Command{
	Name:    "create",
	Usage:   "Stores a user of your application and its traits, such as `name` and `email`,\nfor one tracing project. `user_id` is the ID your runs send in\n`metadata.user_id`: 1 to 512 characters. `traits` is an optional JSON object of\nat most 50 keys per request and 16384 bytes as stored, with no null values;\n`name` and `email` must be strings. Creating a user that already exists returns\n409 and never changes the stored traits.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "session-id",
			Required:  true,
			PathParam: "session_id",
		},
		&requestflag.Flag[string]{
			Name:     "user-id",
			Usage:    "The user's ID, as sent in metadata.user_id on runs.",
			Required: true,
			BodyPath: "user_id",
		},
		&requestflag.Flag[any]{
			Name:     "traits",
			Usage:    "Traits to store, such as name and email. Defaults to an empty object.",
			BodyPath: "traits",
		},
	},
	Action:          handleSessionsUsersCreate,
	HideHelpCommand: true,
}

var sessionsUsersRetrieve = cli.Command{
	Name:    "retrieve",
	Usage:   "Returns one user of your application and its traits in a tracing project. Pass\n`user_id` as is, without URL-encoding it; it may contain `/`. A user ID with a\n`.` or `..` part, `//`, or a leading `/` cannot be used.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "session-id",
			Required:  true,
			PathParam: "session_id",
		},
		&requestflag.Flag[string]{
			Name:      "user-id",
			Usage:     "The user's ID as sent in metadata.user_id, not URL-encoded; it may contain /.",
			Required:  true,
			PathParam: "user_id",
		},
	},
	Action:          handleSessionsUsersRetrieve,
	HideHelpCommand: true,
}

var sessionsUsersUpdate = cli.Command{
	Name:    "update",
	Usage:   "Merges `traits` into the stored traits of an existing user of your application\nin a tracing project: keys you send overwrite stored values, keys you do not\nsend are kept, and a key sent as `null` is removed. `traits` is a JSON object of\nat most 50 keys per request; `name` and `email` must be strings or null. The\nmerged traits may be at most 16384 bytes as stored. Every successful update sets\n`updated_at`. Updating a user that does not exist returns 404 and never creates\nit. Because the response includes the stored traits, the caller needs permission\nto read runs as well as create them. Pass `user_id` as is, without URL-encoding\nit; it may contain `/`. A user ID with a `.` or `..` part, `//`, or a leading\n`/` cannot be used.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "session-id",
			Required:  true,
			PathParam: "session_id",
		},
		&requestflag.Flag[string]{
			Name:      "user-id",
			Usage:     "The user's ID as sent in metadata.user_id, not URL-encoded; it may contain /.",
			Required:  true,
			PathParam: "user_id",
		},
		&requestflag.Flag[any]{
			Name:     "traits",
			Usage:    "Traits to merge into the stored traits. A key with a null value is removed.",
			Required: true,
			BodyPath: "traits",
		},
	},
	Action:          handleSessionsUsersUpdate,
	HideHelpCommand: true,
}

var sessionsUsersList = cli.Command{
	Name:    "list",
	Usage:   "Returns one page of the users of your application in a tracing project, most\nrecently updated first. `page_size` sets the number of users per page. To get\nthe next page, pass the response's `next_cursor` as `cursor` with the same other\nparameters; `next_cursor` is null on the last page. `user_id_prefix` returns\nonly users whose `user_id` starts with it, matched literally and\ncase-sensitively.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "session-id",
			Required:  true,
			PathParam: "session_id",
		},
		&requestflag.Flag[string]{
			Name:      "cursor",
			Usage:     "next_cursor from the previous page",
			QueryPath: "cursor",
		},
		&requestflag.Flag[int64]{
			Name:      "page-size",
			Usage:     "Users per page",
			Default:   20,
			QueryPath: "page_size",
		},
		&requestflag.Flag[string]{
			Name:      "user-id-prefix",
			Usage:     "Return only users whose user_id starts with this text",
			QueryPath: "user_id_prefix",
		},
		&requestflag.Flag[int64]{
			Name:  "max-items",
			Usage: "The maximum number of items to return (use -1 for unlimited).",
		},
	},
	Action:          handleSessionsUsersList,
	HideHelpCommand: true,
}

func handleSessionsUsersCreate(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.SessionUserNewParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Sessions.Users.New(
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
		Title:          "sessions:users create",
		Transform:      transform,
	})
}

func handleSessionsUsersRetrieve(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("session-id") && len(unusedArgs) > 0 {
		cmd.Set("session-id", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
	if !cmd.IsSet("user-id") && len(unusedArgs) > 0 {
		cmd.Set("user-id", unusedArgs[0])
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
	_, err = client.Sessions.Users.Get(
		ctx,
		cmd.Value("session-id").(string),
		cmd.Value("user-id").(string),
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
		Title:          "sessions:users retrieve",
		Transform:      transform,
	})
}

func handleSessionsUsersUpdate(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("session-id") && len(unusedArgs) > 0 {
		cmd.Set("session-id", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
	if !cmd.IsSet("user-id") && len(unusedArgs) > 0 {
		cmd.Set("user-id", unusedArgs[0])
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

	params := langsmith.SessionUserUpdateParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Sessions.Users.Update(
		ctx,
		cmd.Value("session-id").(string),
		cmd.Value("user-id").(string),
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
		Title:          "sessions:users update",
		Transform:      transform,
	})
}

func handleSessionsUsersList(ctx context.Context, cmd *cli.Command) error {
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
		EmptyBody,
		false,
	)
	if err != nil {
		return err
	}

	params := langsmith.SessionUserListParams{}

	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	if format == "raw" {
		var res []byte
		options = append(options, option.WithResponseBodyInto(&res))
		_, err = client.Sessions.Users.List(
			ctx,
			cmd.Value("session-id").(string),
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
			Title:          "sessions:users list",
			Transform:      transform,
		})
	} else {
		iter := client.Sessions.Users.ListAutoPaging(
			ctx,
			cmd.Value("session-id").(string),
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
			Title:          "sessions:users list",
			Transform:      transform,
		})
	}
}
