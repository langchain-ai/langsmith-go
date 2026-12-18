package cmd

import (
	"context"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/langchain-ai/langsmith-go/cli/internal/cmdutil"
	"github.com/urfave/cli/v3"
)

// maxGeneratedPageSize is the largest page a generated list operation asks
// for. It is the API standard's page_size maximum (API.md), and every paged
// list the CLI generates accepts at least that many; a larger value fails
// with a 4xx on most of them.
const maxGeneratedPageSize = 100

// generatedPageSizeParams are the request fields that set a list's page size.
var generatedPageSizeParams = []string{"page_size", "limit"}

// singleResponseListOperations are generated list operations that stream one
// response instead of paging, keyed by "<resource> <operation>". The runs
// query accepts up to 1000 only while the server still applies its legacy
// limits, so all of them are capped at maxGeneratedPageSize. Streaming
// operations not listed here keep the page size they are given.
var singleResponseListOperations = map[string]bool{
	"runs:streaming query-v2": true,
	"threads:streaming query": true,
	"traces:streaming query":  true,
}

var (
	pageSizeCapsMu      sync.Mutex
	pageSizeCapsApplied = map[*cli.Command]bool{}
)

// addGeneratedPageSizeCaps keeps a generated list operation's page size at or
// below what the server accepts, so a larger --limit or --page-size reads
// several pages instead of failing:
//
//   - A list that reads every page (or --max-items) asks for pages of
//     maxGeneratedPageSize; it returns the same items in more requests.
//   - A onePageListOperations list without --max-items returns --limit items,
//     paging to reach them.
//   - --format raw prints a single response, so it cannot page: it asks for
//     maxGeneratedPageSize items and says so on stderr. So do the streaming
//     operations in singleResponseListOperations, and a onePageListOperations
//     list under --format explore, whose explorer keeps loading pages past
//     --max-items.
//
// It wraps the action set by addGeneratedOnePageDefaults, so it must run after.
func addGeneratedPageSizeCaps(resources []*cli.Command) {
	pageSizeCapsMu.Lock()
	defer pageSizeCapsMu.Unlock()
	for _, r := range resources {
		for _, op := range r.Commands {
			if pageSizeCapsApplied[op] {
				continue
			}
			flag := generatedPageSizeFlag(op)
			if flag == "" {
				continue
			}
			pageSizeCapsApplied[op] = true
			key := r.Name + " " + op.Name
			if singleResponseListOperations[key] {
				op.Action = pageSizeCapAction(op.Action, flag, maxGeneratedPageSize, false, true)
				capPageSizeUsage(op, flag, maxGeneratedPageSize)
				continue
			}
			if strings.HasSuffix(r.Name, ":streaming") {
				continue
			}
			_, onePage := onePageListOperations[key]
			op.Action = pageSizeCapAction(op.Action, flag, maxGeneratedPageSize, onePage, false)
		}
	}
}

// generatedPageSizeFlag returns the name of a list operation's page size
// flag, or "" when op is not a list.
func generatedPageSizeFlag(op *cli.Command) string {
	if !slices.ContainsFunc(op.Flags, func(f cli.Flag) bool { return f.Names()[0] == "max-items" }) {
		return ""
	}
	for _, f := range op.Flags {
		var param string
		if q, ok := f.(interface{ GetQueryPath() string }); ok && q.GetQueryPath() != "" {
			param = q.GetQueryPath()
		} else if b, ok := f.(interface{ GetBodyPath() string }); ok {
			param = b.GetBodyPath()
		}
		if slices.Contains(generatedPageSizeParams, param) {
			return f.Names()[0]
		}
	}
	return ""
}

// pageSizeRangeUsage matches the range a page size flag's help gives, as in
// "must be between 1 and 1000".
var pageSizeRangeUsage = regexp.MustCompile(`between 1 and (\d+)`)

// capPageSizeUsage lowers the upper bound in the help of op's page size flag
// to maxSize, so --help states the range the CLI sends. The generated flag
// types live in an internal package, so Usage is set through reflection.
func capPageSizeUsage(op *cli.Command, flag string, maxSize int64) {
	for _, f := range op.Flags {
		if f.Names()[0] != flag {
			continue
		}
		v := reflect.ValueOf(f)
		if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
			return
		}
		usage := v.Elem().FieldByName("Usage")
		if !usage.IsValid() || usage.Kind() != reflect.String || !usage.CanSet() {
			return
		}
		usage.SetString(pageSizeRangeUsage.ReplaceAllStringFunc(usage.String(), func(m string) string {
			if n, err := strconv.ParseInt(pageSizeRangeUsage.FindStringSubmatch(m)[1], 10, 64); err == nil && n > maxSize {
				return fmt.Sprintf("between 1 and %d", maxSize)
			}
			return m
		}))
		return
	}
}

// pageSizeCapAction lowers the page size flag to maxSize before running original.
// A singleResponse operation cannot page, so it says so on stderr.
func pageSizeCapAction(original cli.ActionFunc, flag string, maxSize int64, onePage, singleResponse bool) cli.ActionFunc {
	return func(ctx context.Context, cmd *cli.Command) error {
		requested, _ := cmd.Value(flag).(int64)
		if !cmd.IsSet(flag) || requested <= maxSize {
			return original(ctx, cmd)
		}
		switch {
		case singleResponse:
			cmdutil.Notice(cmdutil.NoticeLimitClamped, "warning",
				fmt.Sprintf("--%s %d is above the server maximum of %d; this command returns one response, so it has at most %d items", flag, requested, maxSize, maxSize),
				noticesAsJSON(), map[string]any{"limit": requested, "max": maxSize})
		// The generated list actions compare --format case-sensitively: only
		// exactly "raw" sends a single request (other spellings page like
		// json), and only exactly "explore" opens the explorer.
		case cmd.Root().String("format") == "raw",
			onePage && !cmd.IsSet("max-items") && cmd.Root().String("format") == "explore":
			format := cmd.Root().String("format")
			cmdutil.Notice(cmdutil.NoticeLimitClamped, "warning",
				fmt.Sprintf("--%s %d is above the server maximum of %d; --format %s shows one page, so it has at most %d items; use --format json to page", flag, requested, maxSize, format, maxSize),
				noticesAsJSON(), map[string]any{"limit": requested, "max": maxSize})
		case onePage && !cmd.IsSet("max-items"):
			if err := cmd.Set("max-items", strconv.FormatInt(requested, 10)); err != nil {
				return err
			}
		}
		if err := cmd.Set(flag, strconv.FormatInt(maxSize, 10)); err != nil {
			return err
		}
		return original(ctx, cmd)
	}
}
