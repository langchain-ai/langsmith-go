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

var userGroupsMembersList = cli.Command{
	Name:    "list",
	Usage:   "Lists the members of a user group. A page carries next_cursor, which is the\nvalue to send back as cursor for the next page, and null once the last page has\nbeen read. A cursor this endpoint did not issue for this user group starts again\nat the first page. An organization scoped user group needs\norganization:user-groups:read. A workspace scoped user group needs\nworkspaces:user-groups:read in its workspace.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "user-group-id",
			Required:  true,
			PathParam: "user_group_id",
		},
		&requestflag.Flag[string]{
			Name:      "cursor",
			Usage:     "Where to resume, taken from the previous page",
			QueryPath: "cursor",
		},
		&requestflag.Flag[int64]{
			Name:      "page-size",
			Usage:     "Members per page",
			Default:   20,
			QueryPath: "page_size",
		},
		&requestflag.Flag[int64]{
			Name:  "max-items",
			Usage: "The maximum number of items to return (use -1 for unlimited).",
		},
	},
	Action:          handleUserGroupsMembersList,
	HideHelpCommand: true,
}

var userGroupsMembersDelete = cli.Command{
	Name:    "delete",
	Usage:   "Removes an organization member from a user group, along with the workspace\nidentities the user group recorded for them. Returns 204 also when the identity\nwas not a member. Needs the same permissions as adding members.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "user-group-id",
			Required:  true,
			PathParam: "user_group_id",
		},
		&requestflag.Flag[string]{
			Name:      "identity-id",
			Required:  true,
			PathParam: "identity_id",
		},
	},
	Action:          handleUserGroupsMembersDelete,
	HideHelpCommand: true,
}

var userGroupsMembersAdd = cli.Command{
	Name:    "add",
	Usage:   "Adds organization members to a user group and returns a status for each\nidentity: CREATED when it was added, UNCHANGED when it was already a member, and\nFAILED when it is not an organization identity in this organization. A workspace\nscoped user group only takes people who are members of its workspace, and also\nrecords their workspace identity. An organization scoped user group records each\nperson's workspace identity in every workspace it is granted into. The other\nidentities are still added. A workspace scoped user group needs\nworkspaces:user-groups:manage-members in its workspace, and an organization\nscoped user group needs organization:user-groups:manage-members.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "user-group-id",
			Required:  true,
			PathParam: "user_group_id",
		},
		&requestflag.Flag[[]string]{
			Name:     "identity-id",
			Usage:    "IdentityIDs are the organization identities of the users to add.",
			Required: true,
			BodyPath: "identity_ids",
		},
	},
	Action:          handleUserGroupsMembersAdd,
	HideHelpCommand: true,
}

var userGroupsMembersListWorkspace = cli.Command{
	Name:    "list-workspace",
	Usage:   "Lists the workspace identities of a workspace scoped user group's members. A\npage carries next_cursor, which is the value to send back as cursor for the next\npage, and null once the last page has been read. A cursor this endpoint did not\nissue for this user group starts again at the first page. Needs\nworkspaces:user-groups:read in the user group's workspace.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "user-group-id",
			Required:  true,
			PathParam: "user_group_id",
		},
		&requestflag.Flag[string]{
			Name:      "cursor",
			Usage:     "Where to resume, taken from the previous page",
			QueryPath: "cursor",
		},
		&requestflag.Flag[int64]{
			Name:      "page-size",
			Usage:     "Members per page",
			Default:   20,
			QueryPath: "page_size",
		},
		&requestflag.Flag[int64]{
			Name:  "max-items",
			Usage: "The maximum number of items to return (use -1 for unlimited).",
		},
	},
	Action:          handleUserGroupsMembersListWorkspace,
	HideHelpCommand: true,
}

func handleUserGroupsMembersList(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("user-group-id") && len(unusedArgs) > 0 {
		cmd.Set("user-group-id", unusedArgs[0])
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

	params := langsmith.UserGroupMemberListParams{}

	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	if format == "raw" {
		var res []byte
		options = append(options, option.WithResponseBodyInto(&res))
		_, err = client.UserGroups.Members.List(
			ctx,
			cmd.Value("user-group-id").(string),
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
			Title:          "user-groups:members list",
			Transform:      transform,
		})
	} else {
		iter := client.UserGroups.Members.ListAutoPaging(
			ctx,
			cmd.Value("user-group-id").(string),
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
			Title:          "user-groups:members list",
			Transform:      transform,
		})
	}
}

func handleUserGroupsMembersDelete(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("user-group-id") && len(unusedArgs) > 0 {
		cmd.Set("user-group-id", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
	if !cmd.IsSet("identity-id") && len(unusedArgs) > 0 {
		cmd.Set("identity-id", unusedArgs[0])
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

	return client.UserGroups.Members.Delete(
		ctx,
		cmd.Value("user-group-id").(string),
		cmd.Value("identity-id").(string),
		options...,
	)
}

func handleUserGroupsMembersAdd(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("user-group-id") && len(unusedArgs) > 0 {
		cmd.Set("user-group-id", unusedArgs[0])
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

	params := langsmith.UserGroupMemberAddParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.UserGroups.Members.Add(
		ctx,
		cmd.Value("user-group-id").(string),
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
		Title:          "user-groups:members add",
		Transform:      transform,
	})
}

func handleUserGroupsMembersListWorkspace(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("user-group-id") && len(unusedArgs) > 0 {
		cmd.Set("user-group-id", unusedArgs[0])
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

	params := langsmith.UserGroupMemberListWorkspaceParams{}

	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	if format == "raw" {
		var res []byte
		options = append(options, option.WithResponseBodyInto(&res))
		_, err = client.UserGroups.Members.ListWorkspace(
			ctx,
			cmd.Value("user-group-id").(string),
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
			Title:          "user-groups:members list-workspace",
			Transform:      transform,
		})
	} else {
		iter := client.UserGroups.Members.ListWorkspaceAutoPaging(
			ctx,
			cmd.Value("user-group-id").(string),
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
			Title:          "user-groups:members list-workspace",
			Transform:      transform,
		})
	}
}
