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

var userGroupsAccessPoliciesList = cli.Command{
	Name:    "list",
	Usage:   "Lists the access policies attached to a user group. A page carries next_cursor,\nwhich is the value to send back as cursor for the next page, and null once the\nlast page has been read. A cursor this endpoint did not issue for this user\ngroup starts again at the first page. An organization scoped user group needs\norganization:user-groups:read. A workspace scoped user group needs\nworkspaces:user-groups:read in its workspace.",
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
			Usage:     "Access policies per page",
			Default:   20,
			QueryPath: "page_size",
		},
		&requestflag.Flag[int64]{
			Name:  "max-items",
			Usage: "The maximum number of items to return (use -1 for unlimited).",
		},
	},
	Action:          handleUserGroupsAccessPoliciesList,
	HideHelpCommand: true,
}

var userGroupsAccessPoliciesDelete = cli.Command{
	Name:    "delete",
	Usage:   "Detaches an access policy from a user group. A workspace scoped user group's\npolicy is detached from its workspace. An organization-wide user group's policy\nis detached from the workspace_id given, or from every workspace the user group\nhas access to when it is omitted. Returns 204 also when the policy was not\nattached. Needs the same permissions as attaching the policy.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "user-group-id",
			Required:  true,
			PathParam: "user_group_id",
		},
		&requestflag.Flag[string]{
			Name:      "access-policy-id",
			Required:  true,
			PathParam: "access_policy_id",
		},
		&requestflag.Flag[string]{
			Name:      "target-workspace-id",
			Usage:     "Workspace the policy was attached in",
			QueryPath: "workspace_id",
		},
	},
	Action:          handleUserGroupsAccessPoliciesDelete,
	HideHelpCommand: true,
}

var userGroupsAccessPoliciesAttach = cli.Command{
	Name:    "attach",
	Usage:   "Attaches an existing access policy in the organization to a user group. A\nworkspace scoped user group's policy applies in its workspace. An\norganization-wide user group's policy applies in the workspace_id given, or in\nevery workspace the user group has access to when it is omitted. Returns 201\nwhen the policy is attached, or 200 when it was already attached. A workspace\nscoped user group needs workspaces:user-groups:manage-policies in its workspace.\nAn organization scoped user group needs\norganization:user-groups:manage-policies, and for a policy in one workspace the\ncaller must also be a member of that workspace.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "user-group-id",
			Required:  true,
			PathParam: "user_group_id",
		},
		&requestflag.Flag[string]{
			Name:     "access-policy-id",
			Usage:    "AccessPolicyID is an existing access policy in this organization. Attaching one that is already attached returns it with 200.",
			Required: true,
			BodyPath: "access_policy_id",
		},
		&requestflag.Flag[string]{
			Name:     "target-workspace-id",
			Usage:    "WorkspaceID limits an organization-wide user group's policy to one workspace. Omit it to apply\nthe policy in every workspace the user group has access to. A workspace user group's policy always\napplies in the user group's workspace, so this must be omitted or match it.",
			BodyPath: "workspace_id",
		},
	},
	Action:          handleUserGroupsAccessPoliciesAttach,
	HideHelpCommand: true,
}

func handleUserGroupsAccessPoliciesList(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.UserGroupAccessPolicyListParams{}

	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	if format == "raw" {
		var res []byte
		options = append(options, option.WithResponseBodyInto(&res))
		_, err = client.UserGroups.AccessPolicies.List(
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
			Title:          "user-groups:access-policies list",
			Transform:      transform,
		})
	} else {
		iter := client.UserGroups.AccessPolicies.ListAutoPaging(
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
			Title:          "user-groups:access-policies list",
			Transform:      transform,
		})
	}
}

func handleUserGroupsAccessPoliciesDelete(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("user-group-id") && len(unusedArgs) > 0 {
		cmd.Set("user-group-id", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
	if !cmd.IsSet("access-policy-id") && len(unusedArgs) > 0 {
		cmd.Set("access-policy-id", unusedArgs[0])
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

	params := langsmith.UserGroupAccessPolicyDeleteParams{}

	return client.UserGroups.AccessPolicies.Delete(
		ctx,
		cmd.Value("user-group-id").(string),
		cmd.Value("access-policy-id").(string),
		params,
		options...,
	)
}

func handleUserGroupsAccessPoliciesAttach(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.UserGroupAccessPolicyAttachParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.UserGroups.AccessPolicies.Attach(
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
		Title:          "user-groups:access-policies attach",
		Transform:      transform,
	})
}
