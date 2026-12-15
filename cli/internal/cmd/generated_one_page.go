package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	generated "github.com/langchain-ai/langsmith-go/cli/internal/generated/pkg/cmd"
	"github.com/tidwall/gjson"
	"github.com/urfave/cli/v3"
)

// onePageListOperations are generated list operations that print one page by
// default instead of paging through every result, keyed by "<resource>
// <operation>". The value is the response field that holds the page's items.
// These lists can be large (public prompt repos, a repo's commit history), so
// a quick lookup should cost one request; --offset reads later pages and
// --max-items reads past the first page.
var onePageListOperations = map[string]string{
	"repos list":   "repos",
	"commits list": "commits",
}

const onePageMaxItemsUsage = "The maximum number of items to return, paging as needed; use -1 to read every page. Without it, one page (--limit items) is returned."

// addGeneratedOnePageDefaults makes the onePageListOperations send a single
// request unless --max-items is given.
func addGeneratedOnePageDefaults(resources []*cli.Command) {
	for _, r := range resources {
		for _, op := range r.Commands {
			itemsField, ok := onePageListOperations[r.Name+" "+op.Name]
			if !ok {
				continue
			}
			i := slices.IndexFunc(op.Flags, func(f cli.Flag) bool { return f.Names()[0] == "max-items" })
			if i < 0 {
				continue
			}
			// The generated tree is global, and each root command adds to it.
			if _, done := op.Flags[i].(*cli.Int64Flag); done {
				continue
			}
			// An Int64Flag reads back as the int64 the generated handler expects.
			op.Flags[i] = &cli.Int64Flag{Name: "max-items", Usage: onePageMaxItemsUsage, HideDefault: true}
			op.Action = onePageAction(op.Action, r.Name+" "+op.Name, itemsField)
		}
	}
}

// onePageAction runs the generated handler's single-request raw path, which
// sends the same request the paging path sends first, and prints that page's
// items the way the paging path prints items. The paging path can request a
// further page before it checks --max-items (after a short page, or when
// output streams to a pager or the explorer), so it runs only when --max-items
// is given.
func onePageAction(original cli.ActionFunc, title, itemsField string) cli.ActionFunc {
	return func(ctx context.Context, cmd *cli.Command) error {
		root := cmd.Root()
		format := root.String("format")
		if cmd.IsSet("max-items") || format == "raw" {
			return original(ctx, cmd)
		}
		explicitFormat := root.IsSet("format")
		transform := root.String("transform")
		rawOutput := root.Bool("raw-output")
		if err := root.Set("format", "raw"); err != nil {
			return err
		}
		if err := root.Set("transform", ""); err != nil {
			return err
		}
		page, err := captureGeneratedStdout(func() error { return original(ctx, cmd) })
		if err != nil {
			return err
		}
		items := gjson.GetBytes(page, itemsField)
		if !items.IsArray() {
			return fmt.Errorf("%s: response has no %s list", title, itemsField)
		}
		var raw []json.RawMessage
		for _, item := range items.Array() {
			raw = append(raw, json.RawMessage(item.Raw))
		}
		return generated.ShowJSONIterator[json.RawMessage](&sliceIterator[json.RawMessage]{items: raw, i: -1}, -1, generated.ShowJSONOpts{
			ExplicitFormat: explicitFormat,
			Format:         format,
			RawOutput:      rawOutput,
			Title:          title,
			Transform:      transform,
		})
	}
}

// sliceIterator iterates over items already in memory.
type sliceIterator[T any] struct {
	items []T
	i     int
}

func (it *sliceIterator[T]) Next() bool {
	it.i++
	return it.i < len(it.items)
}

func (it *sliceIterator[T]) Current() T { return it.items[it.i] }

func (it *sliceIterator[T]) Err() error { return nil }
