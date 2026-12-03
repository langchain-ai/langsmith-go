package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/urfave/cli/v3"
)

// The generated custom apps retrieve operation, mounted as `apps get`.
const (
	customAppsResource = "custom-apps"
	customAppsGetOp    = "get"
	customAppIDFlag    = "--custom-app-id"
)

// resolveGeneratedCustomApp lets `apps get` take an app name, as `apps pull`
// and `apps delete` do. A value that isn't a UUID is looked up and replaced with
// the app's ID, and the name is returned. Deployed apps are matched first, as
// for the other commands; an undeployed app, which `apps get` can read by ID,
// only when no deployed app has the name. A UUID, or a value read from a file
// (@path), is passed on unchanged, so `apps get <id>` sends one request.
func resolveGeneratedCustomApp(ctx context.Context, resource *cli.Command, args []string, opts client.Options) ([]string, string, error) {
	if resource.Name != customAppsResource || operationName(resource, args, generatedValueFlags()) != customAppsGetOp {
		return args, "", nil
	}
	i, inline := customAppIDArg(args, generatedArgValueFlags(resource, args))
	if i < 0 {
		return args, "", nil
	}
	value := args[i]
	if inline {
		value = strings.TrimPrefix(value, customAppIDFlag+"=")
	}
	if _, err := uuid.Parse(value); err == nil || value == "" || strings.HasPrefix(value, "@") {
		return args, "", nil
	}
	app, err := resolveCustomAppIncludingUndeployed(ctx, client.NewWithOptions(opts), value)
	if err != nil {
		return nil, "", err
	}
	resolved := append([]string(nil), args...)
	if inline {
		resolved[i] = customAppIDFlag + "=" + app.ID
	} else {
		resolved[i] = app.ID
	}
	return resolved, value, nil
}

// customAppIDArg returns the index of the app ID in args: the last
// --custom-app-id value, else the first positional after the operation name.
// inline is true for the --custom-app-id=VALUE form. It returns -1 when args
// have no ID, or when they hold "--".
func customAppIDArg(args []string, valueFlags map[string]bool) (index int, inline bool) {
	index, positional, positionals := -1, -1, 0
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			return -1, false
		case arg == customAppIDFlag && i+1 < len(args):
			index, inline = i+1, false
			i++
		case strings.HasPrefix(arg, customAppIDFlag+"="):
			index, inline = i, true
		case strings.HasPrefix(arg, "-"):
			if valueFlags[arg] {
				i++
			}
		default:
			// The first positional is the operation name.
			if positionals++; positionals == 2 && positional < 0 {
				positional = i
			}
		}
	}
	if index >= 0 {
		return index, inline
	}
	return positional, false
}

// customAppsGetNotFoundHint replaces the generic 404 hint for `apps get`. When
// the ID came from a name found through the v1 list, the app exists, so a 404
// means the server predates the v2 custom apps routes.
func customAppsGetNotFoundHint(hint string, err error, resource *cli.Command, args []string, resolvedName string) string {
	if resource.Name != customAppsResource || !isHTTP404(err) || operationName(resource, args, generatedValueFlags()) != customAppsGetOp {
		return hint
	}
	if resolvedName != "" {
		return fmt.Sprintf("custom app %q exists, but this server doesn't serve the v2 custom apps routes `apps get` uses; self-hosted releases from before those routes answer 404.", resolvedName)
	}
	return strings.TrimSpace(hint + " A self-hosted release from before the v2 custom apps routes also answers 404 here.")
}
