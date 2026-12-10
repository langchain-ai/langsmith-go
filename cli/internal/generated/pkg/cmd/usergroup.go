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

var userGroupsCreate = cli.Command{
	Name:    "create",
	Usage:   "Creates an organization-wide user group. Needs organization:user-groups:manage.\nWorkspace scoped user groups are not created here: granting an organization-wide\nuser group access to a workspace creates its workspace scoped user group there,\nso workspace_id and parent_user_group_id return 400.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:     "name",
			Usage:    "Name of the user group. It must be unique among the organization's organization-wide user groups.",
			Required: true,
			BodyPath: "name",
		},
		&requestflag.Flag[string]{
			Name:     "description",
			Usage:    "Description of the user group. Defaults to empty.",
			BodyPath: "description",
		},
		&requestflag.Flag[string]{
			Name:     "parent-user-group-id",
			Usage:    "Rejected with 400 for the same reason as workspace_id.",
			BodyPath: "parent_user_group_id",
		},
		&requestflag.Flag[string]{
			Name:     "target-workspace-id",
			Usage:    "Rejected with 400, so a request for a workspace user group does not create an\norganization-wide user group. Granting a user group a workspace creates its workspace user group.",
			BodyPath: "workspace_id",
		},
	},
	Action:          handleUserGroupsCreate,
	HideHelpCommand: true,
}

var userGroupsRetrieve = cli.Command{
	Name:    "retrieve",
	Usage:   "Gets one user group in the organization. An organization scoped user group needs\norganization:user-groups:read. A workspace scoped user group needs\nworkspaces:user-groups:read in its workspace.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "user-group-id",
			Required:  true,
			PathParam: "user_group_id",
		},
	},
	Action:          handleUserGroupsRetrieve,
	HideHelpCommand: true,
}

var userGroupsUpdate = cli.Command{
	Name:    "update",
	Usage:   "Renames an organization-wide user group or changes its description or IdP group\nmapping. Omitted fields are left unchanged, and a null description or\nidp_group_name clears it. idp_sync_enabled needs an IdP group. A workspace\nscoped user group returns 400: its workspace grant creates and deletes it. Needs\norganization:user-groups:manage.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "user-group-id",
			Required:  true,
			PathParam: "user_group_id",
		},
		&requestflag.Flag[*string]{
			Name:     "description",
			Usage:    "Description is cleared by null.",
			BodyPath: "description",
		},
		&requestflag.Flag[*string]{
			Name:     "idp-group-name",
			Usage:    "IdpGroupName is cleared by null. Workspace scoped user groups cannot have one.",
			BodyPath: "idp_group_name",
		},
		&requestflag.Flag[bool]{
			Name:     "idp-sync-enabled",
			Usage:    "IdpSyncEnabled can be true only while the user group has an IdpGroupName.",
			BodyPath: "idp_sync_enabled",
		},
		&requestflag.Flag[string]{
			Name:     "name",
			Usage:    "Name is the new name. It must be unique among the organization's organization-wide user groups.",
			BodyPath: "name",
		},
	},
	Action:          handleUserGroupsUpdate,
	HideHelpCommand: true,
}

var userGroupsList = cli.Command{
	Name:    "list",
	Usage:   "Lists the organization's user groups in name order. A page carries next_cursor,\nwhich is the value to send back as cursor for the next page, and null once the\nlast page has been read. A cursor this endpoint did not issue, or one issued for\ndifferent filters, starts again at the first page. Organization scoped user\ngroups are listed when the caller has organization:user-groups:read. Workspace\nscoped user groups are listed only in workspaces where the caller has\nworkspaces:user-groups:read. With workspace_id, the list has the workspace's own\nuser groups and the organization scoped user groups granted into it, each with\nrole_id and role_name; granted user groups are also listed when the caller has\nworkspaces:user-groups:read in that workspace.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "cursor",
			Usage:     "Where to resume, taken from the previous page",
			QueryPath: "cursor",
		},
		&requestflag.Flag[string]{
			Name:      "identity-id",
			Usage:     "Only return user groups this organization identity is a direct member of",
			QueryPath: "identity_id",
		},
		&requestflag.Flag[int64]{
			Name:      "page-size",
			Usage:     "User Groups per page",
			Default:   20,
			QueryPath: "page_size",
		},
		&requestflag.Flag[string]{
			Name:      "parent-user-group-id",
			Usage:     "Only return workspace user groups under this organization-wide user group",
			QueryPath: "parent_user_group_id",
		},
		&requestflag.Flag[string]{
			Name:      "target-workspace-id",
			Usage:     "Only return user groups that belong to or are granted into this workspace",
			QueryPath: "workspace_id",
		},
		&requestflag.Flag[int64]{
			Name:  "max-items",
			Usage: "The maximum number of items to return (use -1 for unlimited).",
		},
	},
	Action:          handleUserGroupsList,
	HideHelpCommand: true,
}

var userGroupsDelete = cli.Command{
	Name:    "delete",
	Usage:   "Deletes an organization-wide user group with its members, workspace grants and\naccess policies, and the workspace scoped user groups under it. A workspace\nscoped user group returns 400: removing its parent's grant in the workspace\ndeletes it. Returns 204 also when the user group does not exist. Needs\norganization:user-groups:manage.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "user-group-id",
			Required:  true,
			PathParam: "user_group_id",
		},
	},
	Action:          handleUserGroupsDelete,
	HideHelpCommand: true,
}

func handleUserGroupsCreate(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.UserGroupNewParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.UserGroups.New(ctx, params, options...)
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
		Title:          "user-groups create",
		Transform:      transform,
	})
}

func handleUserGroupsRetrieve(ctx context.Context, cmd *cli.Command) error {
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

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.UserGroups.Get(ctx, cmd.Value("user-group-id").(string), options...)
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
		Title:          "user-groups retrieve",
		Transform:      transform,
	})
}

func handleUserGroupsUpdate(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.UserGroupUpdateParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.UserGroups.Update(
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
		Title:          "user-groups update",
		Transform:      transform,
	})
}

func handleUserGroupsList(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.UserGroupListParams{}

	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	if format == "raw" {
		var res []byte
		options = append(options, option.WithResponseBodyInto(&res))
		_, err = client.UserGroups.List(ctx, params, options...)
		if err != nil {
			return err
		}
		obj := gjson.ParseBytes(res)
		return ShowJSON(obj, ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      cmd.Root().Bool("raw-output"),
			Title:          "user-groups list",
			Transform:      transform,
		})
	} else {
		iter := client.UserGroups.ListAutoPaging(ctx, params, options...)
		maxItems := int64(-1)
		if cmd.IsSet("max-items") {
			maxItems = cmd.Value("max-items").(int64)
		}
		return ShowJSONIterator(iter, maxItems, ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      cmd.Root().Bool("raw-output"),
			Title:          "user-groups list",
			Transform:      transform,
		})
	}
}

func handleUserGroupsDelete(ctx context.Context, cmd *cli.Command) error {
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

	return client.UserGroups.Delete(ctx, cmd.Value("user-group-id").(string), options...)
}
