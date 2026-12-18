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

var annotationQueuesReviewersCreate = cli.Command{
	Name:    "create",
	Usage:   "Adds a workspace member, by identity ID, to the queue's assigned reviewers.\nAdding someone who is already a reviewer changes nothing and still returns 201.\nRequires permission to update the queue. When multi-reviewer queues are on for\nthe workspace and the queue is a single queue, the person must be an active\nworkspace member who can update the queue and create feedback, or the request\nfails with 400; if the queue's reviews per item is set, the new reviewer can be\ngiven pending reviews nobody has opened (see should_redistribute).",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "queue-id",
			Required:  true,
			PathParam: "queue_id",
		},
		&requestflag.Flag[string]{
			Name:     "identity-id",
			Usage:    "Identity ID of the workspace member to add: the id in a queue's assigned_reviewers, not a user ID.",
			Required: true,
			BodyPath: "identity_id",
		},
		&requestflag.Flag[bool]{
			Name:     "should-redistribute",
			Usage:    "Give the new reviewer pending reviews nobody has opened. Defaults to true. Only applies when the queue's reviews per item is a number.",
			BodyPath: "should_redistribute",
		},
	},
	Action:          handleAnnotationQueuesReviewersCreate,
	HideHelpCommand: true,
}

var annotationQueuesReviewersList = cli.Command{
	Name:    "list",
	Usage:   "List a queue's reviewers with how many reviews each has waiting, how many they\nhave completed, and when they last completed one. Includes everyone on the\nqueue's roster and anyone else who has reviewed on the queue, such as people\nremoved from the roster; is_on_roster tells them apart. name and email are left\nout when a reviewer cannot be looked up. Only single queues are supported, and\nthe endpoint returns 501 unless multi-reviewer is on for the workspace.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "queue-id",
			Required:  true,
			PathParam: "queue_id",
		},
		&requestflag.Flag[string]{
			Name:      "cursor",
			Usage:     "Opaque pagination cursor",
			QueryPath: "cursor",
		},
		&requestflag.Flag[int64]{
			Name:      "page-size",
			Usage:     "Page size (max 100)",
			Default:   20,
			QueryPath: "page_size",
		},
		&requestflag.Flag[int64]{
			Name:  "max-items",
			Usage: "The maximum number of items to return (use -1 for unlimited).",
		},
	},
	Action:          handleAnnotationQueuesReviewersList,
	HideHelpCommand: true,
}

var annotationQueuesReviewersDelete = cli.Command{
	Name:    "delete",
	Usage:   "Removes a person, by identity ID, from the queue's assigned reviewers. Removing\nsomeone who is not a reviewer changes nothing and still returns 204. Requires\npermission to update the queue. When multi-reviewer queues are on for the\nworkspace and the queue is a single queue, their unfinished reviews go to the\nremaining reviewers, and the request fails with 400 if it would leave fewer\nreviewers than the queue's reviews per item.",
	Suggest: true,
	Flags: []cli.Flag{
		&requestflag.Flag[string]{
			Name:      "queue-id",
			Required:  true,
			PathParam: "queue_id",
		},
		&requestflag.Flag[string]{
			Name:      "identity-id",
			Required:  true,
			PathParam: "identity_id",
		},
	},
	Action:          handleAnnotationQueuesReviewersDelete,
	HideHelpCommand: true,
}

func handleAnnotationQueuesReviewersCreate(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("queue-id") && len(unusedArgs) > 0 {
		cmd.Set("queue-id", unusedArgs[0])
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

	params := langsmith.AnnotationQueueReviewerNewParams{}

	var res []byte
	options = append(options, option.WithResponseBodyInto(&res))
	_, err = client.AnnotationQueues.Reviewers.New(
		ctx,
		cmd.Value("queue-id").(string),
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
		Title:          "annotation-queues:reviewers create",
		Transform:      transform,
	})
}

func handleAnnotationQueuesReviewersList(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("queue-id") && len(unusedArgs) > 0 {
		cmd.Set("queue-id", unusedArgs[0])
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

	params := langsmith.AnnotationQueueReviewerListParams{}

	format := cmd.Root().String("format")
	explicitFormat := cmd.Root().IsSet("format")
	transform := cmd.Root().String("transform")
	if format == "raw" {
		var res []byte
		options = append(options, option.WithResponseBodyInto(&res))
		_, err = client.AnnotationQueues.Reviewers.List(
			ctx,
			cmd.Value("queue-id").(string),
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
			Title:          "annotation-queues:reviewers list",
			Transform:      transform,
		})
	} else {
		iter := client.AnnotationQueues.Reviewers.ListAutoPaging(
			ctx,
			cmd.Value("queue-id").(string),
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
			Title:          "annotation-queues:reviewers list",
			Transform:      transform,
		})
	}
}

func handleAnnotationQueuesReviewersDelete(ctx context.Context, cmd *cli.Command) error {
	client := langsmith.NewClient(getDefaultRequestOptions(cmd)...)
	unusedArgs := cmd.Args().Slice()
	if !cmd.IsSet("queue-id") && len(unusedArgs) > 0 {
		cmd.Set("queue-id", unusedArgs[0])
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

	return client.AnnotationQueues.Reviewers.Delete(
		ctx,
		cmd.Value("queue-id").(string),
		cmd.Value("identity-id").(string),
		options...,
	)
}
