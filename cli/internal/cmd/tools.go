package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/output"
	"github.com/langchain-ai/langsmith-go/cli/internal/structured"
	"github.com/langchain-ai/langsmith-go/cli/internal/toolgateway"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

// toolsConnectPollInterval is how often `tools connect` checks whether the
// user finished connecting.
var toolsConnectPollInterval = 3 * time.Second

var toolsCommand = structured.Parent{
	Use:   "tools",
	Short: "List and call MCP tools through LangSmith Tool Gateway (experimental)",
	Long: `List and call the MCP tools your workspace has in LangSmith Tool Gateway, from
a shell or a script, with no MCP client or per-server setup.

Calls run as you, with the accounts you connected. LangSmith stores each
server's credentials and applies your workspace's policies, so this machine
needs only your LangSmith login. A workspace API key names no user; use
'langsmith auth login' or a personal API key.

  langsmith tools list                                  # servers you can use
  langsmith tools list linear                           # one server's tools
  langsmith tools call linear.list_issues limit=5       # call a tool
  langsmith tools connect linear                        # connect your account
  langsmith tools search "create a calendar event"      # find a tool by task`,
	Children: []func() *cobra.Command{
		withSafeErrors(newToolsListCmd),
		withSafeErrors(newToolsSearchCmd),
		withSafeErrors(newToolsCallCmd),
		withSafeErrors(newToolsConnectCmd),
	},
}

// Servers control their tools' names, descriptions, results and errors, so
// none of those reach a terminal with control characters in them.

// withSafeErrors strips control characters from the errors a command returns.
func withSafeErrors(newCmd func() *cobra.Command) func() *cobra.Command {
	return func() *cobra.Command {
		cmd := newCmd()
		run := cmd.RunE
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if err := run(cmd, args); err != nil {
				return safeError{err}
			}
			return nil
		}
		return cmd
	}
}

type safeError struct{ err error }

func (e safeError) Error() string { return output.SanitizeTerminal(e.err.Error()) }

func (e safeError) Unwrap() error { return e.err }

// renderTools renders model as the other commands do, and strips control
// characters from text written to a terminal. Piped text stays exact.
func renderTools(cmd *cobra.Command, model any, spec structured.Spec) error {
	return structured.Render(cmd, model, terminalSafe{spec})
}

type terminalSafe struct{ structured.Spec }

func (s terminalSafe) RenderText(w io.Writer, model any) error {
	if !outputIsTerminal(w) {
		return s.Spec.RenderText(w, model)
	}
	var text strings.Builder
	if err := s.Spec.RenderText(&text, model); err != nil {
		return err
	}
	_, err := io.WriteString(w, output.SanitizeTerminal(text.String()))
	return err
}

// toolsServer is one row of `tools list`.
type toolsServer struct {
	// Server is the selector other tools commands take.
	Server      string `json:"server"`
	Name        string `json:"name"`
	ID          string `json:"id"`
	Description string `json:"description,omitempty"`
	Owner       string `json:"owner"`
	Scope       string `json:"scope,omitempty"`
	Auth        string `json:"auth"`
	Status      string `json:"status"`
}

func newToolsListCmd() *cobra.Command {
	var connected, schema bool
	cmd := &cobra.Command{
		Use:   "list [<server>[.<tool>]]",
		Short: "List the servers you can use, or one server's tools",
		Long: `List the MCP servers and built-in integrations you can use, or with <server>,
that server's tools and their arguments. <server> is the Server column, or the
server's name or ID.

  langsmith tools list --connected
  langsmith tools list linear
  langsmith tools list linear.create_issue
  langsmith tools list linear --jq '.[].name'`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && schema {
				return errors.New("--schema needs a <server>")
			}
			if len(args) == 1 && connected {
				return errors.New("--connected lists servers, so it takes no <server>")
			}
			gateway, err := newToolGateway()
			if err != nil {
				return err
			}
			if len(args) == 0 {
				return listToolsServers(cmd, gateway, connected)
			}
			return listServerTools(cmd, gateway, args[0], schema)
		},
	}
	cmd.Flags().BoolVar(&connected, "connected", false, "Only list servers whose tools you can call now")
	cmd.Flags().BoolVar(&schema, "schema", false, "Print each tool's full description and input schema (JSON output always has them)")
	return cmd
}

func newToolGateway() (*toolgateway.Client, error) {
	c, err := getClient()
	if err != nil {
		return nil, err
	}
	return toolgateway.New(c, isCloudAPIURL(c.APIURL())), nil
}

func listToolsServers(cmd *cobra.Command, gateway *toolgateway.Client, connected bool) error {
	servers, err := gateway.Servers(cmd.Context())
	if err != nil {
		return err
	}
	rows := make([]toolsServer, 0, len(servers))
	for i, selector := range toolgateway.Selectors(servers) {
		s := servers[i]
		if connected && s.CredentialStatus != toolgateway.StatusConnected {
			continue
		}
		rows = append(rows, toolsServer{
			Server: selector, Name: s.Name, ID: s.ID, Description: s.Description,
			Owner: s.Owner, Scope: s.Scope, Auth: s.Connection.Type, Status: s.CredentialStatus,
		})
	}
	return renderTools(cmd, rows, structured.Table{
		Rows: ".",
		Columns: []structured.Column{
			{Header: "Server", Template: "{{.Server}}"},
			{Header: "Name", Template: "{{.Name}}"},
			{Header: "Status", Template: "{{.Status}}"},
			{Header: "Auth", Template: "{{dash .Auth}}"},
			{Header: "Owner", Template: "{{.Owner}}"},
		},
	})
}

func listServerTools(cmd *cobra.Command, gateway *toolgateway.Client, selector string, schema bool) error {
	ctx := cmd.Context()
	session, name, err := gateway.Open(ctx, selector, nil)
	if err != nil {
		return err
	}
	defer session.Close()
	var tools []*mcp.Tool
	if name == "" {
		tools, err = session.Tools(ctx)
	} else {
		var tool *mcp.Tool
		tool, err = session.Tool(ctx, name)
		tools = []*mcp.Tool{tool}
	}
	if err != nil {
		return err
	}
	docs := toolDocs{full: schema || name != "", schema: schema}
	if name != "" {
		docs.selector = selector
	}
	return renderTools(cmd, tools, docs)
}

// toolDocs renders tools as signatures, each with its first line of
// description, or in full with its arguments or schema. selector, set for a
// single tool, adds an example call.
type toolDocs struct {
	full, schema bool
	selector     string
}

func (d toolDocs) RenderText(w io.Writer, model any) error {
	tools, ok := model.([]*mcp.Tool)
	if !ok {
		return fmt.Errorf("rendering tools: unexpected %T", model)
	}
	for i, tool := range tools {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintln(w, toolgateway.Signature(tool))
		description := strings.TrimSpace(tool.Description)
		if !d.full {
			description = toolgateway.FirstLine(description)
		}
		writeIndented(w, description)
		switch {
		case d.schema:
			raw, err := json.MarshalIndent(tool.InputSchema, "", "  ")
			if err != nil {
				return err
			}
			writeIndented(w, string(raw))
		case d.full:
			for _, p := range toolgateway.Parameters(tool) {
				detail := p.Type
				if p.Required {
					detail += ", required"
				}
				if p.Default != "" {
					detail += ", default " + p.Default
				}
				writeIndented(w, strings.TrimSpace(fmt.Sprintf("- %s (%s) %s", p.Name, detail, toolgateway.FirstLine(p.Description))))
			}
		}
		if d.selector != "" {
			fmt.Fprintf(w, "\nExample:\n  %s\n", exampleToolCall(d.selector, tool))
		}
	}
	return nil
}

// exampleToolCall is a tools call command with the tool's required arguments.
// It is meant to be pasted into a shell and the server chooses the argument
// names and enum values, so each word is quoted and none reads a file. A name
// that name=value can't carry turns the example into --args.
func exampleToolCall(selector string, tool *mcp.Tool) string {
	call := "langsmith tools call " + shellQuoteIfNeeded(selector)
	command := call
	for _, p := range toolgateway.Parameters(tool) {
		if !p.Required {
			continue
		}
		word, ok := toolgateway.Word(p.Name, p.Placeholder)
		if !ok {
			return call + " --args '<json>'"
		}
		command += " " + shellQuoteIfNeeded(word)
	}
	return command
}

func writeIndented(w io.Writer, text string) {
	if text == "" {
		return
	}
	for line := range strings.SplitSeq(text, "\n") {
		fmt.Fprintln(w, strings.TrimRight("  "+line, " "))
	}
}

func newToolsSearchCmd() *cobra.Command {
	var limit int
	var schema bool
	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Find tools across every server by what they do",
		Long: `Find tools across every server you can use by what they do, best match first.
Pass a result's Tool name to 'langsmith tools call' as it is.

  langsmith tools search "create a calendar event"
  langsmith tools search "send slack message" --limit 3 --schema --format json`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if limit < 1 || limit > 50 {
				return errors.New("--limit must be between 1 and 50")
			}
			gateway, err := newToolGateway()
			if err != nil {
				return err
			}
			session, err := gateway.OpenKit(cmd.Context(), nil)
			if err != nil {
				return err
			}
			defer session.Close()
			results, err := session.Search(cmd.Context(), strings.Join(args, " "), limit, schema)
			if err != nil {
				return err
			}
			return renderTools(cmd, results, structured.Template(
				"{{range .}}{{.Name}}\n  {{.Server}}{{if not .Connected}} (not connected){{end}}{{with .Summary}}: {{.}}{{end}}\n{{else}}No matching tools.\n{{end}}"))
		},
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 10, "Maximum number of tools (1-50)")
	cmd.Flags().BoolVar(&schema, "schema", false, "Include each tool's input schema in JSON output")
	return cmd
}

func newToolsCallCmd() *cobra.Command {
	var argsJSON, imageDir string
	var data bool
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "call <server>.<tool> [name=value ...]",
		Short: "Call a tool and print its result",
		Long: `Call a tool and print its result: its text, or with --format json the whole MCP
result (content, structuredContent, isError). The tool can also be a name from
'langsmith tools search'.

Pass arguments as name=value. Each value is read as the type the tool's schema
gives it, so objects and arrays are JSON; repeat a name to build an array.
name=@file reads the value from a file, and name=@@text starts it with a
literal @. Or pass every argument at once with --args.

--data prints only what the result holds, as JSON: its structuredContent, or its
text, parsed when the text is JSON.

The command exits non-zero when the tool reports an error. If you have not
connected your account to the server, it prints a link to connect it. It never
retries a call, and a call that times out may still have run.

  langsmith tools call linear.list_issues assignee=me limit=5
  langsmith tools call linear.create_comment issueId=LS-1 body=@comment.md
  langsmith tools call linear.list_issues --args '{"assignee": "me", "limit": 5}'
  langsmith tools call linear.list_issues assignee=me --data --jq keys
  echo '{"limit": 5}' | langsmith tools call linear.list_issues --args -`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("args") && len(args) > 1 {
				return errors.New("pass arguments either as name=value or with --args, not both")
			}
			if timeout <= 0 {
				return errors.New("--timeout must be positive")
			}
			words, err := toolgateway.ParseArguments(args[1:])
			if err != nil {
				return err
			}
			var arguments json.RawMessage
			if cmd.Flags().Changed("args") {
				if arguments, err = readArgsJSON(cmd.InOrStdin(), argsJSON); err != nil {
					return err
				}
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
			defer cancel()
			result, err := callTool(ctx, cmd, args[0], words, arguments)
			if err != nil {
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					return exitcode.WithCode(fmt.Errorf("%s did not finish within %s, and may still have run", args[0], timeout), exitcode.Timeout)
				}
				return err
			}
			var saveErr error
			if imageDir != "" {
				var paths []string
				paths, saveErr = toolgateway.SaveImages(result, imageDir, args[0])
				for _, path := range paths {
					fmt.Fprintf(cmd.ErrOrStderr(), "Saved image: %s\n", path)
				}
			}
			if data {
				if result.IsError {
					return fmt.Errorf("%s reported an error: %s", args[0], toolgateway.Text(result))
				}
				value, err := toolgateway.Data(result)
				if err != nil {
					return err
				}
				if err := structured.Render(cmd, value, nil); err != nil {
					return err
				}
			} else if err := renderTools(cmd, result, toolResult{}); err != nil {
				return err
			}
			if result.IsError {
				return fmt.Errorf("%s reported an error", args[0])
			}
			if saveErr != nil {
				return fmt.Errorf("%s ran, but saving its images failed: %w", args[0], saveErr)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&argsJSON, "args", "", "All arguments as a JSON object, @file, or - for stdin")
	cmd.Flags().BoolVar(&data, "data", false, "Print only the result's data, as JSON")
	cmd.Flags().StringVar(&imageDir, "save-images", "", "Save images in the result to new files in this directory")
	cmd.Flags().DurationVar(&timeout, "timeout", 5*time.Minute, "How long to wait for the result")
	return cmd
}

// callTool calls the tool target names. arguments, when set, is sent as it is;
// otherwise words are encoded with the tool's input schema.
func callTool(ctx context.Context, cmd *cobra.Command, target string, words []toolgateway.Argument, arguments json.RawMessage) (*mcp.CallToolResult, error) {
	gateway, err := newToolGateway()
	if err != nil {
		return nil, err
	}
	var approve toolgateway.Approve
	if inputIsTerminal(cmd.InOrStdin()) {
		approve = func(_ context.Context, message string) (bool, error) {
			fmt.Fprintf(cmd.ErrOrStderr(), "%s\n\nApprove? [y/N] ", output.SanitizeTerminal(message))
			answer, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				return false, err
			}
			answer = strings.ToLower(strings.TrimSpace(answer))
			return answer == "y" || answer == "yes", nil
		}
	}
	name := target
	var session *toolgateway.Session
	if strings.Contains(target, ".") {
		session, name, err = gateway.Open(ctx, target, approve)
		if errors.Is(err, client.ErrNotFound) {
			// A name from `tools search` has a dot when the tool's own name does.
			if kit, ok := openKitTool(ctx, gateway, target, approve); ok {
				session, name, err = kit, target, nil
			}
		}
	} else {
		session, err = gateway.OpenKit(ctx, approve)
	}
	if err != nil {
		return nil, err
	}
	defer session.Close()
	if name == "" {
		return nil, fmt.Errorf("%s is a server; name one of its tools as <server>.<tool> (run `langsmith tools list %s`)", target, target)
	}
	if arguments == nil {
		tool, err := session.Tool(ctx, name)
		if err != nil {
			return nil, err
		}
		if arguments, err = toolgateway.EncodeArguments(tool, words); err != nil {
			return nil, err
		}
	}
	return session.Call(ctx, name, arguments)
}

// openKitTool starts a session with the caller's tool kit when it has a tool
// called name.
func openKitTool(ctx context.Context, gateway *toolgateway.Client, name string, approve toolgateway.Approve) (*toolgateway.Session, bool) {
	session, err := gateway.OpenKit(ctx, approve)
	if err != nil {
		return nil, false
	}
	if _, err := session.Tool(ctx, name); err != nil {
		session.Close()
		return nil, false
	}
	return session, true
}

// readArgsJSON reads --args: a JSON object, @file, or - for stdin.
func readArgsJSON(stdin io.Reader, value string) (json.RawMessage, error) {
	raw := []byte(value)
	var err error
	if value == "-" {
		raw, err = io.ReadAll(stdin)
	} else if path, ok := strings.CutPrefix(value, "@"); ok {
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, fmt.Errorf("reading --args: %w", err)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, errors.New("--args must be a JSON object")
	}
	return raw, nil
}

type toolResult struct{}

func (toolResult) RenderText(w io.Writer, model any) error {
	result, ok := model.(*mcp.CallToolResult)
	if !ok {
		return fmt.Errorf("rendering tool result: unexpected %T", model)
	}
	_, err := fmt.Fprintln(w, toolgateway.Text(result))
	return err
}

// toolsConnection is the output of `tools connect`.
type toolsConnection struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Status          string `json:"status"`
	VerificationURL string `json:"verification_url,omitempty"`
}

func newToolsConnectCmd() *cobra.Command {
	var noBrowser, noWait bool
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:     "connect <server>",
		Aliases: []string{"auth"},
		Short:   "Connect your account to a server",
		Long: `Connect your account to a server: open the page where you sign in or enter its
API key, and wait until you finish. LangSmith stores the credential; it never
reaches this machine. Does nothing when you are already connected.

  langsmith tools connect linear
  langsmith tools connect linear --no-wait --format json   # just get the link`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if timeout <= 0 {
				return errors.New("--timeout must be positive")
			}
			gateway, err := newToolGateway()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			server, tool, err := gateway.Resolve(ctx, args[0])
			if err != nil {
				return err
			}
			if tool != "" {
				return fmt.Errorf("connect takes a server, not a tool: %s", strings.TrimSuffix(args[0], "."+tool))
			}
			session, err := gateway.Connect(ctx, server.ID)
			if err != nil {
				return err
			}
			result := toolsConnection{ID: server.ID, Name: server.Name, Status: toolgateway.StatusConnected}
			if session != nil {
				result.Name = session.DisplayName
				if noWait {
					result.Status, result.VerificationURL = "pending", session.VerificationURL
				} else {
					fmt.Fprintf(cmd.ErrOrStderr(), "Open this link to connect %s:\n  %s\n", output.SanitizeTerminal(session.DisplayName), output.SanitizeTerminal(session.VerificationURL))
					if !noBrowser {
						_ = openBrowser(session.VerificationURL)
					}
					if err := waitForConnection(ctx, gateway, server.ID, timeout); err != nil {
						return err
					}
				}
			}
			return renderTools(cmd, result, structured.Template(
				"{{if .VerificationURL}}Open this link to connect {{.Name}}:\n  {{.VerificationURL}}{{else}}{{.Name}} is connected.{{end}}\n"))
		},
	}
	cmd.Flags().BoolVar(&noBrowser, "no-browser", false, "Print the link without opening it")
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "Print the link and exit without opening it or waiting")
	cmd.Flags().DurationVar(&timeout, "timeout", 10*time.Minute, "How long to wait for you to finish")
	return cmd
}

// waitForConnection returns once the caller is connected to a server.
func waitForConnection(ctx context.Context, gateway *toolgateway.Client, serverID string, timeout time.Duration) error {
	deadline := time.After(timeout)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline:
			return exitcode.WithCode(fmt.Errorf("timed out after %s waiting for you to connect; run the command again for a new link", timeout), exitcode.Timeout)
		case <-time.After(toolsConnectPollInterval):
		}
		status, err := gateway.Status(ctx, serverID)
		// A failed check says nothing about the connection, so keep waiting.
		if code := exitcode.For(err); err != nil && code != exitcode.Unavailable && code != exitcode.RateLimited {
			return err
		}
		if status == toolgateway.StatusConnected {
			return nil
		}
	}
}
