package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"

	langsmith "github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	generated "github.com/langchain-ai/langsmith-go/cli/internal/generated/pkg/cmd"
	"github.com/langchain-ai/langsmith-go/option"
	"github.com/langchain-ai/langsmith-go/packages/ssestream"
	"github.com/urfave/cli/v3"
)

func addSQLQueryFlags(resources []*cli.Command) {
	for _, resource := range resources {
		if resource.Name != "sql" {
			continue
		}
		op := generatedOperation(resource, "query")
		if op != nil && !slices.ContainsFunc(op.Flags, func(f cli.Flag) bool { return f.Names()[0] == "stream" }) {
			op.Flags = append(op.Flags,
				&cli.StringFlag{Name: "project", Usage: projectFlagUsage},
				&cli.BoolFlag{Name: "stream", Usage: "Print one JSON Patch batch per line as results arrive"},
			)
		}
	}
}

func sqlQueryAction(original cli.ActionFunc, w io.Writer, opts client.Options, jq string) cli.ActionFunc {
	return func(ctx context.Context, cmd *cli.Command) error {
		if cmd.Bool("stream") {
			if cmd.Args().Len() != 0 {
				return fmt.Errorf("unexpected extra arguments: %v", cmd.Args().Slice())
			}
			if jq != "" || cmd.Bool("debug") || cmd.String("transform") != "" || cmd.Bool("raw-output") {
				return fmt.Errorf("--stream writes live JSON Patch batches; omit --jq, --debug, --transform and --raw-output")
			}
			if format := strings.ToLower(cmd.String("format")); format != "auto" && format != "jsonl" {
				return fmt.Errorf("--stream writes JSON Lines; omit --format or use --format=jsonl")
			}
		}
		if err := resolveSQLProject(ctx, cmd, opts); err != nil {
			return err
		}
		if !cmd.Bool("stream") {
			return original(ctx, cmd)
		}
		options, err := generated.JSONRequestOptions(cmd)
		if err != nil {
			return err
		}
		var resp *http.Response
		options = append(options, option.WithHeader("Accept", "text/event-stream"), option.WithResponseBodyInto(&resp))
		_, err = client.NewWithOptions(opts).SDK.Sql.Query(ctx, langsmith.SqlQueryParams{}, options...)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
		if mediaType != "text/event-stream" {
			return fmt.Errorf("expected a SQL event stream, got %q; omit --stream for a complete response", resp.Header.Get("Content-Type"))
		}
		return writeSQLPatches(w, ssestream.NewDecoder(resp))
	}
}

func resolveSQLProject(ctx context.Context, cmd *cli.Command, opts client.Options) error {
	if cmd.IsSet("project-id") {
		if cmd.IsSet("project") {
			return fmt.Errorf("--project and --project-id are mutually exclusive")
		}
		return nil
	}
	name := cmd.String("project")
	if name == "" && stdinMayHoldRequest() {
		return nil
	}
	if name = ResolveProject(name); name == "" {
		return nil
	}
	id, err := client.NewWithOptions(opts).ResolveSessionID(ctx, name)
	if err != nil {
		return err
	}
	return cmd.Set("project-id", id)
}

func writeSQLPatches(w io.Writer, stream ssestream.Decoder) error {
	enc := json.NewEncoder(w)
	for stream.Next() {
		event := stream.Event()
		switch event.Type {
		case "data":
			if err := enc.Encode(json.RawMessage(event.Data)); err != nil {
				return err
			}
		case "end":
			return nil
		case "error":
			var problem struct {
				Status int
				Detail string
			}
			if json.Unmarshal(event.Data, &problem) == nil && problem.Status >= 400 && problem.Detail != "" {
				return exitcode.WithCode(fmt.Errorf("SQL stream: %s", problem.Detail), exitcode.FromHTTPStatus(problem.Status))
			}
			return fmt.Errorf("SQL stream error: %s", event.Data)
		}
	}
	if err := stream.Err(); err != nil {
		return err
	}
	return exitcode.WithCode(fmt.Errorf("SQL stream closed before the end event: %w", io.ErrUnexpectedEOF), exitcode.Unavailable)
}
