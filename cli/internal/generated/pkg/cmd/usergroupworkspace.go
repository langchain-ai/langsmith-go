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

var userGroupsWorkspacesCreate = cli.Command{
	Name:    "create",
	Usage:   "Gives an organization-wide user group a role in a workspace. User Group members\nwho are members of the workspace get the role's permissions there, and their\nworkspace identities are recorded as the user group's members in the workspace.\nThe grant also creates the user group's workspace scoped user group in the\nworkspace, named after the user group and the workspace id, with no members or\naccess policies. A user group has at most one grant per workspace. A workspace\nscoped user group's grant is set when it is created, so it cannot be granted.\nNeeds organization:user-groups:manage-grants.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "user-group-id",
			Required:  true,
			PathParam: "user_group_id",
		},
		&requestflag.Flag[string]{
			Name:     "role-id",
			Usage:    "RoleID is a workspace role: a built-in one, or a custom one in this organization.",
			Required: true,
			BodyPath: "role_id",
		},
		&requestflag.Flag[string]{
			Name:     "target-workspace-id",
			Usage:    "WorkspaceID is a workspace in this organization that the user group has no access to yet.",
			Required: true,
			BodyPath: "workspace_id",
		},
	},
	Action:          handleUserGroupsWorkspacesCreate,
	HideHelpCommand: true,
}

var userGroupsWorkspacesRetrieve = cli.Command{
	Name:    "retrieve",
	Usage:   "Gets an organization-wide user group's grant in one workspace. A workspace\nscoped user group returns 400, since its access to its own workspace is set when\nit is created. Needs organization:user-groups:read, or\nworkspaces:user-groups:read in the workspace.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "user-group-id",
			Required:  true,
			PathParam: "user_group_id",
		},
		&requestflag.Flag[string]{
			Name:      "target-workspace-id",
			Required:  true,
			PathParam: "workspace_id",
		},
	},
	Action:          handleUserGroupsWorkspacesRetrieve,
	HideHelpCommand: true,
}

var userGroupsWorkspacesUpdate = cli.Command{
	Name:    "update",
	Usage:   "Changes an organization-wide user group's role in a workspace it has access to.\nUser Group members get the new role's permissions there in place of the old\nrole's. Access policies attached to the user group for the workspace stay\nattached. Needs organization:user-groups:manage-grants.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "user-group-id",
			Required:  true,
			PathParam: "user_group_id",
		},
		&requestflag.Flag[string]{
			Name:      "target-workspace-id",
			Required:  true,
			PathParam: "workspace_id",
		},
		&requestflag.Flag[string]{
			Name:     "role-id",
			Usage:    "RoleID is a workspace role: a built-in one, or a custom one in this organization.",
			Required: true,
			BodyPath: "role_id",
		},
	},
	Action:          handleUserGroupsWorkspacesUpdate,
	HideHelpCommand: true,
}

var userGroupsWorkspacesList = cli.Command{
	Name:    "list",
	Usage:   "Lists the workspaces an organization-wide user group has access to and its role\nin each. A workspace scoped user group returns 400, since its access to its own\nworkspace is set when it is created. A page carries next_cursor, which is the\nvalue to send back as cursor for the next page, and null once the last page has\nbeen read. A cursor this endpoint did not issue for this user group starts again\nat the first page. Needs organization:user-groups:read.",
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
			Usage:     "Grants per page",
			Default:   20,
			QueryPath: "page_size",
		},
		&requestflag.Flag[int64]{
			Name:  "max-items",
			Usage: "The maximum number of items to return (use -1 for unlimited).",
		},
	},
	Action:          handleUserGroupsWorkspacesList,
	HideHelpCommand: true,
}

var userGroupsWorkspacesDelete = cli.Command{
	Name:    "delete",
	Usage:   "Removes an organization-wide user group's grant in a workspace. This also\ndetaches the user group's access policies attached for that workspace and\ndeletes the user group's workspace scoped user group there. Policies attached\nfor every workspace stay. Returns 204 also when the user group had no access to\nthe workspace. Needs organization:user-groups:manage-grants.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "user-group-id",
			Required:  true,
			PathParam: "user_group_id",
		},
		&requestflag.Flag[string]{
			Name:      "target-workspace-id",
			Required:  true,
			PathParam: "workspace_id",
		},
	},
	Action:          handleUserGroupsWorkspacesDelete,
	HideHelpCommand: true,
}

func handleUserGroupsWorkspacesCreate(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.UserGroupWorkspaceNewParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.UserGroups.Workspaces.New(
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
		Title:          "user-groups:workspaces create",
		Transform:      transform,
	})
}

func handleUserGroupsWorkspacesRetrieve(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("user-group-id") && len(unusedArgs) > 0 {
		cmd.Set("user-group-id", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
	if !cmd.IsSet("target-workspace-id") && len(unusedArgs) > 0 {
		cmd.Set("target-workspace-id", unusedArgs[0])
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
	_, err = client.UserGroups.Workspaces.Get(
		ctx,
		cmd.Value("user-group-id").(string),
		cmd.Value("target-workspace-id").(string),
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
		Title:          "user-groups:workspaces retrieve",
		Transform:      transform,
	})
}

func handleUserGroupsWorkspacesUpdate(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("user-group-id") && len(unusedArgs) > 0 {
		cmd.Set("user-group-id", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
	if !cmd.IsSet("target-workspace-id") && len(unusedArgs) > 0 {
		cmd.Set("target-workspace-id", unusedArgs[0])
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

	params := langsmith.UserGroupWorkspaceUpdateParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.UserGroups.Workspaces.Update(
		ctx,
		cmd.Value("user-group-id").(string),
		cmd.Value("target-workspace-id").(string),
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
		Title:          "user-groups:workspaces update",
		Transform:      transform,
	})
}

func handleUserGroupsWorkspacesList(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.UserGroupWorkspaceListParams{}

	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	if format == "raw" {
		var res []byte
		options = append(options, option.WithResponseBodyInto(&res))
		_, err = client.UserGroups.Workspaces.List(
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
			Title:          "user-groups:workspaces list",
			Transform:      transform,
		})
	} else {
		iter := client.UserGroups.Workspaces.ListAutoPaging(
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
			Title:          "user-groups:workspaces list",
			Transform:      transform,
		})
	}
}

func handleUserGroupsWorkspacesDelete(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("user-group-id") && len(unusedArgs) > 0 {
		cmd.Set("user-group-id", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
	if !cmd.IsSet("target-workspace-id") && len(unusedArgs) > 0 {
		cmd.Set("target-workspace-id", unusedArgs[0])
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

	return client.UserGroups.Workspaces.Delete(
		ctx,
		cmd.Value("user-group-id").(string),
		cmd.Value("target-workspace-id").(string),
		options...,
	)
}
