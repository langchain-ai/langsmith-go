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

var reposCreate = cli.Command{
	Name:    "create",
	Usage:   "Create an empty repo in the current workspace.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[bool]{
			Name:     "is-public",
			Usage:    "Whether anyone can read the repo. Public repos are refused when the organization disables public sharing.",
			Required: true,
			BodyPath: "is_public",
		},
		&requestflag.Flag[string]{
			Name:     "repo-handle",
			Usage:    "Name of the repo, unique in the workspace: lowercase letters, digits, hyphens and underscores, starting with a letter.",
			Required: true,
			BodyPath: "repo_handle",
		},
		&requestflag.Flag[*string]{
			Name:     "description",
			Usage:    "Short description of the repo.",
			BodyPath: "description",
		},
		&requestflag.Flag[*string]{
			Name:     "readme",
			Usage:    "Markdown readme shown on the repo page.",
			BodyPath: "readme",
		},
		&requestflag.Flag[string]{
			Name:     "repo-type",
			Usage:    "Kind of repo: prompt (the default), file, agent or skill.",
			Default:  "prompt",
			BodyPath: "repo_type",
		},
		&requestflag.Flag[*bool]{
			Name:     "restricted-mode",
			Usage:    "When true, only the repo's owners can manage its tags and owners or delete it. The creator becomes the first owner.",
			BodyPath: "restricted_mode",
		},
		&requestflag.Flag[*string]{
			Name:     "source",
			Usage:    "Where the repo comes from: internal or external.",
			BodyPath: "source",
		},
		&requestflag.Flag[any]{
			Name:     "tag-value-id",
			Usage:    "IDs of resource tag values to apply to the new repo. At most 100.",
			BodyPath: "tag_value_ids",
		},
		&requestflag.Flag[any]{
			Name:     "tag",
			Usage:    "Free-form labels stored on the repo, for example a use case or model.",
			BodyPath: "tags",
		},
	},
	Action:          handleReposCreate,
	HideHelpCommand: true,
}

var reposRetrieve = cli.Command{
	Name:    "retrieve",
	Usage:   "Get a repo by owner and handle, with its likes, downloads and latest commit\nhash.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "owner",
			Usage:     "Handle of the workspace that owns the repo, or - for the current workspace.",
			Required:  true,
			PathParam: "owner",
		},
		&requestflag.Flag[string]{
			Name:      "repo",
			Usage:     "Handle of the repo.",
			Required:  true,
			PathParam: "repo",
		},
	},
	Action:          handleReposRetrieve,
	HideHelpCommand: true,
}

var reposUpdate = cli.Command{
	Name:    "update",
	Usage:   "Update a repo's description, readme, tags, visibility, archive state or\nrestricted mode.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "owner",
			Usage:     "Handle of the workspace that owns the repo, or - for the current workspace.",
			Required:  true,
			PathParam: "owner",
		},
		&requestflag.Flag[string]{
			Name:      "repo",
			Usage:     "Handle of the repo.",
			Required:  true,
			PathParam: "repo",
		},
		&requestflag.Flag[*string]{
			Name:     "description",
			Usage:    "New description. Omitted fields keep their current value.",
			BodyPath: "description",
		},
		&requestflag.Flag[*bool]{
			Name:     "is-archived",
			Usage:    "Archive the repo (true) or restore it (false). Archived repos are hidden from lists by default.",
			BodyPath: "is_archived",
		},
		&requestflag.Flag[*bool]{
			Name:     "is-public",
			Usage:    "Make the repo public or private. Changing it requires the prompts:make-public permission.",
			BodyPath: "is_public",
		},
		&requestflag.Flag[*string]{
			Name:     "readme",
			Usage:    "New markdown readme.",
			BodyPath: "readme",
		},
		&requestflag.Flag[*bool]{
			Name:     "restricted-mode",
			Usage:    "Turn restricted mode on or off. Turning it on requires the prompts:tag permission; turning it off requires being an owner of the repo.",
			BodyPath: "restricted_mode",
		},
		&requestflag.Flag[any]{
			Name:     "tag",
			Usage:    "Labels for the repo, replacing the current list.",
			BodyPath: "tags",
		},
	},
	Action:          handleReposUpdate,
	HideHelpCommand: true,
}

var reposList = cli.Command{
	Name:    "list",
	Usage:   "List the prompt, file, agent and skill repos the caller can read: the current\nworkspace's repos and public repos, sorted by likes by default. Only prompt\nrepos are returned unless repo_types is set, and archived repos are hidden\nunless is_archived is set.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[*bool]{
			Name:      "has-commits",
			Usage:     "When true, only repos with at least one published commit.",
			QueryPath: "has_commits",
		},
		&requestflag.Flag[bool]{
			Name:      "include-owners",
			Usage:     "Include each repo's owners.",
			Default:   false,
			QueryPath: "include_owners",
		},
		&requestflag.Flag[*string]{
			Name:      "is-archived",
			Usage:     "true returns only archived repos, allow returns archived and active repos, and false (the default) only active ones.",
			QueryPath: "is_archived",
		},
		&requestflag.Flag[*string]{
			Name:      "is-public",
			Usage:     "true returns only public repos and false only private ones. Omit for both.",
			QueryPath: "is_public",
		},
		&requestflag.Flag[int64]{
			Name:      "limit",
			Usage:     "Number of repos per page, 1 to 100. Defaults to 20.",
			Default:   20,
			QueryPath: "limit",
		},
		&requestflag.Flag[int64]{
			Name:      "offset",
			Usage:     "Number of repos to skip before the page starts.",
			Default:   0,
			QueryPath: "offset",
		},
		&requestflag.Flag[*string]{
			Name:      "query",
			Usage:     "Search text matched against the repo handle, description and owner handle. An owner/repo value searches that owner's repos by name.",
			QueryPath: "query",
		},
		&requestflag.Flag[*string]{
			Name:      "single-repo-type",
			Usage:     "Single repo type to include. Use repo_types to pass several.",
			QueryPath: "repo_type",
		},
		&requestflag.Flag[any]{
			Name:      "repo-type",
			Usage:     "Repo types to include: prompt, file, agent or skill. Defaults to prompt only.",
			QueryPath: "repo_types",
		},
		&requestflag.Flag[*string]{
			Name:      "sort-direction",
			Usage:     "Sort direction: asc or desc (the default).",
			QueryPath: "sort_direction",
		},
		&requestflag.Flag[*string]{
			Name:      "sort-field",
			Usage:     "Field to sort by: num_likes (the default), num_downloads, num_views, updated_at or relevance.",
			QueryPath: "sort_field",
		},
		&requestflag.Flag[*string]{
			Name:      "source",
			Usage:     "Only repos with this source: internal or external.",
			QueryPath: "source",
		},
		&requestflag.Flag[any]{
			Name:      "tag-value-id",
			Usage:     "Only repos with these resource tag value IDs.",
			QueryPath: "tag_value_id",
		},
		&requestflag.Flag[any]{
			Name:      "tag",
			Usage:     "Only repos that have every one of these tags (the repo's tags field, not resource tags).",
			QueryPath: "tags",
		},
		&requestflag.Flag[*string]{
			Name:      "tenant-handle",
			Usage:     "Only repos owned by the workspace with this handle. Ignored when tenant_id is set.",
			QueryPath: "tenant_handle",
		},
		&requestflag.Flag[*string]{
			Name:      "target-tenant-id",
			Usage:     "Only repos owned by this workspace ID.",
			QueryPath: "tenant_id",
		},
		&requestflag.Flag[*string]{
			Name:      "upstream-repo-handle",
			Usage:     "Only repos forked from the repo with this handle.",
			QueryPath: "upstream_repo_handle",
		},
		&requestflag.Flag[*string]{
			Name:      "upstream-repo-owner",
			Usage:     "Owner handle of the repo given in upstream_repo_handle. Defaults to the current workspace.",
			QueryPath: "upstream_repo_owner",
		},
		&requestflag.Flag[bool]{
			Name:      "with-latest-manifest",
			Usage:     "Include each repo's latest commit manifest.",
			Default:   false,
			QueryPath: "with_latest_manifest",
		},
		&requestflag.Flag[int64]{
			Name:  "max-items",
			Usage: "The maximum number of items to return (use -1 for unlimited).",
		},
	},
	Action:          handleReposList,
	HideHelpCommand: true,
}

var reposDelete = cli.Command{
	Name:    "delete",
	Usage:   "Delete a repo with all its commits and tags.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "owner",
			Usage:     "Handle of the workspace that owns the repo, or - for the current workspace.",
			Required:  true,
			PathParam: "owner",
		},
		&requestflag.Flag[string]{
			Name:      "repo",
			Usage:     "Handle of the repo.",
			Required:  true,
			PathParam: "repo",
		},
	},
	Action:          handleReposDelete,
	HideHelpCommand: true,
}

func handleReposCreate(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.RepoNewParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Repos.New(ctx, params, options...)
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
		Title:          "repos create",
		Transform:      transform,
	})
}

func handleReposRetrieve(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("owner") && len(unusedArgs) > 0 {
		cmd.Set("owner", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
	if !cmd.IsSet("repo") && len(unusedArgs) > 0 {
		cmd.Set("repo", unusedArgs[0])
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
	_, err = client.Repos.Get(
		ctx,
		cmd.Value("owner").(string),
		cmd.Value("repo").(string),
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
		Title:          "repos retrieve",
		Transform:      transform,
	})
}

func handleReposUpdate(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("owner") && len(unusedArgs) > 0 {
		cmd.Set("owner", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
	if !cmd.IsSet("repo") && len(unusedArgs) > 0 {
		cmd.Set("repo", unusedArgs[0])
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

	params := langsmith.RepoUpdateParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.Repos.Update(
		ctx,
		cmd.Value("owner").(string),
		cmd.Value("repo").(string),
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
		Title:          "repos update",
		Transform:      transform,
	})
}

func handleReposList(ctx context.Context, cmd *cli.Command) error {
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

	params := langsmith.RepoListParams{}

	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	if format == "raw" {
		var res []byte
		options = append(options, option.WithResponseBodyInto(&res))
		_, err = client.Repos.List(ctx, params, options...)
		if err != nil {
			return err
		}
		obj := gjson.ParseBytes(res)
		return ShowJSON(obj, ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      cmd.Root().Bool("raw-output"),
			Title:          "repos list",
			Transform:      transform,
		})
	} else {
		iter := client.Repos.ListAutoPaging(ctx, params, options...)
		maxItems := int64(-1)
		if cmd.IsSet("max-items") {
			maxItems = cmd.Value("max-items").(int64)
		}
		return ShowJSONIterator(iter, maxItems, ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      cmd.Root().Bool("raw-output"),
			Title:          "repos list",
			Transform:      transform,
		})
	}
}

func handleReposDelete(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("owner") && len(unusedArgs) > 0 {
		cmd.Set("owner", unusedArgs[0])
		unusedArgs = unusedArgs[1:]
	}
	if !cmd.IsSet("repo") && len(unusedArgs) > 0 {
		cmd.Set("repo", unusedArgs[0])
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
	_, err = client.Repos.Delete(
		ctx,
		cmd.Value("owner").(string),
		cmd.Value("repo").(string),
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
		Title:          "repos delete",
		Transform:      transform,
	})
}
