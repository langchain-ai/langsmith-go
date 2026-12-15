package cmd

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
	"github.com/spf13/cobra"
)

// mdaConnectionTargetFlags are the flags every connections verb but catalog
// takes. The connection slug is the only positional, so the project is named
// with a flag alongside the workspace.
type mdaConnectionTargetFlags struct {
	project, workspaceID, hostURL, envFile string
}

func (t *mdaConnectionTargetFlags) register(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringVar(&t.project, "project", ".", "Path to the Deep Agent project (defaults to the current directory)")
	f.StringVar(&t.workspaceID, "workspace-id", "", "Workspace ID (overrides LANGSMITH_WORKSPACE_ID)")
	f.StringVar(&t.hostURL, "host-url", "", "Host backend URL override (advanced)")
	f.StringVar(&t.envFile, "env-file", "", "Read environment variables from this file instead of the project .env")
	_ = f.MarkHidden("host-url")
}

// resolve returns the target and what every verb needs to run against it.
func (t *mdaConnectionTargetFlags) resolve(cmd *cobra.Command) (mda.ConnectionTarget, mda.ConnectionIO, error) {
	if err := mdaRejectEmptyFlags(cmd); err != nil {
		return mda.ConnectionTarget{}, mda.ConnectionIO{}, err
	}
	envFile, err := mda.ResolveEnvFileFlag(t.envFile)
	if err != nil {
		return mda.ConnectionTarget{}, mda.ConnectionIO{}, exitcode.WithCode(err, exitcode.Input)
	}
	auth, err := mdaCLIAuth()
	if err != nil {
		return mda.ConnectionTarget{}, mda.ConnectionIO{}, err
	}
	target := mda.ConnectionTarget{Path: t.project, WorkspaceID: t.workspaceID, HostURL: t.hostURL, EnvFile: envFile}
	io := mda.ConnectionIO{
		Auth:     auth,
		Stdout:   cmd.OutOrStdout(),
		Terminal: mda.NewTerminal(cmd.InOrStdin(), cmd.ErrOrStderr()),
	}
	return target, io, nil
}

// mdaFinish maps a cancelled prompt or Ctrl-C to a quiet, successful exit, as
// the mda command line does.
func mdaFinish(err error) error {
	if mda.IsCancellation(err) {
		return nil
	}
	return err
}

func newMDAConnectionsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "connections",
		Aliases: []string{"connection"},
		Short:   "Manage the connections (secrets and OAuth) a Deep Agent uses",
		Long: `Manage workspace connections: opaque secrets and OAuth connections a deployed
Deep Agent uses to reach other services.

A secret value only travels one way: nothing here reads one back.`,
		Example: `  # OAuth services --oauth recognizes
  langsmith mda connections catalog

  # General OAuth from the catalog
  langsmith mda connections create github --oauth github --client-id CLIENT_ID

  # Connections in the workspace
  langsmith mda connections list
  langsmith mda connections list --json

  # One connection's metadata
  langsmith mda connections get github

  # Delete a connection
  langsmith mda connections delete github
  langsmith mda connections delete github --yes`,
	}
	cmd.AddCommand(
		newMDAConnectionsCreateCmd(),
		newMDAConnectionsListCmd(),
		newMDAConnectionsGetCmd(),
		newMDAConnectionsDeleteCmd(),
		newMDAConnectionsCatalogCmd(),
	)
	return cmd
}

var (
	mdaGrantTypes  = []string{"authorization_code", "client_credentials"}
	mdaAuthMethods = []string{"client_secret_basic", "client_secret_post", "none"}
)

func mdaPossibleValue(flag, valueName, value string, possible []string) error {
	if slices.Contains(possible, value) {
		return nil
	}
	return exitcode.WithCode(fmt.Errorf("invalid value '%s' for '--%s <%s>' [possible values: %s]",
		value, flag, valueName, strings.Join(possible, ", ")), exitcode.Input)
}

func newMDAConnectionsCreateCmd() *cobra.Command {
	var (
		target                                   mdaConnectionTargetFlags
		secretFromEnv, secretFromFile            string
		oauthService, grantType, clientID        string
		authMethod, authorizeURL, tokenURL       string
		scopes, allowedScopes                    []string
		authorizationParams, tokenParams         []string
		tokenRequestHeaders                      []string
		authorize                                bool
		agentServerID, deploymentIDAlias, mcpURL string
	)
	cmd := &cobra.Command{
		Use:   "create SLUG",
		Short: "Create an opaque secret, general OAuth, or MCP OAuth connection",
		Long: `Create a connection in one of three modes:

  Opaque secret
    Store a fixed secret for the agent. Read it from an environment variable,
    a file, or stdin. Flags: --secret-from-env, --secret-from-file.

  General OAuth
    Register a BYOT OAuth app from the built-in service catalog, or provide
    custom authorization and token endpoints. Flags: --oauth, --grant-type,
    --client-id, --auth-method, --scope, --allowed-scope,
    --authorization-param, --token-param, --token-request-header,
    --authorize-url, --token-url, --authorize.

  MCP OAuth
    With only a slug, discover the MCP server URL from a unique user-owned
    connection in the project's connector declarations. Use --mcp to supply
    the server URL explicitly. Add --authorize to create an agent grant.

When --project is a Deep Agent project, its connector declarations decide who
owns the slug and which MCP server it names. Reading them compiles the project
into .mda/build, so managed-deepagents must be installed in the project.
Outside a project --agent-server-id names the agent.`,
		Example: `  # Opaque secret
  langsmith mda connections create acme-api --secret-from-env ACME_API_KEY --agent-server-id AGENT_SERVER_ID
  printf '%s' "$ACME_API_KEY" | langsmith mda connections create acme-api --agent-server-id AGENT_SERVER_ID

  # General OAuth from the catalog
  langsmith mda connections create google --oauth google --client-id CLIENT_ID

  # General OAuth with custom endpoints
  langsmith mda connections create acme --authorize-url https://auth.acme.com/authorize --token-url https://auth.acme.com/token --client-id CLIENT_ID --scope read

  # MCP OAuth discovered from this project's connector declarations
  langsmith mda connections create my-notion --authorize

  # MCP OAuth from an explicit server URL
  langsmith mda connections create my-notion --mcp https://mcp.notion.com/mcp --authorize

  # Authorize a deployed agent without a local project
  langsmith mda connections create my-notion --mcp https://mcp.notion.com/mcp --authorize --workspace-id WORKSPACE_ID --agent-server-id AGENT_SERVER_ID`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cmd.Flags()
			changed := func(name string) bool { return flags.Lookup(name).Changed }
			if changed("grant-type") {
				if err := mdaPossibleValue("grant-type", "GRANT", grantType, mdaGrantTypes); err != nil {
					return err
				}
			}
			if changed("auth-method") {
				if err := mdaPossibleValue("auth-method", "METHOD", authMethod, mdaAuthMethods); err != nil {
					return err
				}
			}

			connectionTarget, io, err := target.resolve(cmd)
			if err != nil {
				return err
			}
			optional := func(name string, value *string) *string {
				if changed(name) {
					return value
				}
				return nil
			}
			if changed("deployment-id") && !changed("agent-server-id") {
				agentServerID = deploymentIDAlias
			}
			return mdaFinish(mda.CreateConnection(cmd.Context(), mda.CreateConnectionOptions{
				ConnectionIO: io,
				Target:       connectionTarget,
				Slug:         args[0],
				Value:        mda.ValueSource{FromEnv: secretFromEnv, FromFile: secretFromFile},
				Authorize:    authorize,
				DeploymentID: agentServerID,
				MCP:          optional("mcp", &mcpURL),
				OAuth: mda.OAuthCreateOptions{
					Service:             optional("oauth", &oauthService),
					GrantType:           optional("grant-type", &grantType),
					ClientID:            optional("client-id", &clientID),
					Scopes:              scopes,
					AllowedScopes:       allowedScopes,
					AuthorizationParams: authorizationParams,
					TokenParams:         tokenParams,
					TokenRequestHeaders: tokenRequestHeaders,
					AuthMethod:          optional("auth-method", &authMethod),
					AuthorizeURL:        optional("authorize-url", &authorizeURL),
					TokenURL:            optional("token-url", &tokenURL),
				},
			}))
		},
	}
	target.register(cmd)
	f := cmd.Flags()
	f.StringVar(&secretFromEnv, "secret-from-env", "", "Opaque secret: name of an environment variable holding the value (shell or .env)")
	f.StringVar(&secretFromFile, "secret-from-file", "", "Opaque secret: file holding the value. Redirect or pipe to read stdin instead")
	f.StringVar(&oauthService, "oauth", "", "Catalog OAuth service. See 'langsmith mda connections catalog'")
	f.StringVar(&grantType, "grant-type", "", "OAuth grant type: "+strings.Join(mdaGrantTypes, " or ")+". Defaults to authorization_code")
	f.StringVar(&clientID, "client-id", "", "BYOT client id")
	f.StringVar(&authMethod, "auth-method", "", "How the client authenticates to the token endpoint: "+strings.Join(mdaAuthMethods, ", ")+". Defaults to the catalog service's method, or client_secret_basic")
	f.StringArrayVar(&scopes, "scope", nil, "OAuth scope to request (repeatable). Replaces the catalog defaults")
	f.StringArrayVar(&allowedScopes, "allowed-scope", nil, "The most any authorization flow may request (repeatable). Defaults to the --scope values")
	f.StringArrayVar(&authorizationParams, "authorization-param", nil, "Extra authorization query parameter, as KEY=VALUE (repeatable)")
	f.StringArrayVar(&tokenParams, "token-param", nil, "Extra token request parameter, as KEY=VALUE (repeatable)")
	f.StringArrayVar(&tokenRequestHeaders, "token-request-header", nil, "Extra token request header, as KEY=VALUE (repeatable). Sent to the token and revocation endpoints; values are stored encrypted and never returned")
	f.StringVar(&authorizeURL, "authorize-url", "", "OAuth authorization endpoint URL (manual provider registration)")
	f.StringVar(&tokenURL, "token-url", "", "OAuth token endpoint URL (manual provider registration)")
	f.BoolVar(&authorize, "authorize", false, "Sign in to the account that the deployed agent will use for this connection")
	f.StringVar(&agentServerID, "agent-server-id", "", "Agent Server ID for agent-owned secrets or OAuth grants, without a local project")
	f.StringVar(&deploymentIDAlias, "deployment-id", "", "Alias of --agent-server-id")
	_ = f.MarkHidden("deployment-id")
	f.StringVar(&mcpURL, "mcp", "", "MCP OAuth: MCP server URL. Discovers OAuth and registers a client automatically")
	cmd.MarkFlagsMutuallyExclusive("secret-from-env", "secret-from-file")
	cmd.MarkFlagsMutuallyExclusive("agent-server-id", "deployment-id")
	for _, other := range []string{
		"oauth", "grant-type", "client-id", "auth-method", "scope", "allowed-scope", "authorization-param",
		"token-param", "token-request-header", "authorize-url", "token-url", "secret-from-env", "secret-from-file",
	} {
		cmd.MarkFlagsMutuallyExclusive("mcp", other)
	}
	mdaPlainOutput(cmd)
	return cmd
}

func newMDAConnectionsListCmd() *cobra.Command {
	var target mdaConnectionTargetFlags
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the connections in the workspace",
		Long: `List the connections in the workspace.

Prints a table. --json (or --format json) prints the connections as a JSON
array instead, and --jq filters that JSON.`,
		Example: `  langsmith mda connections list
  langsmith --profile dev mda connections list --json
  langsmith mda connections list --jq '.[].slug'`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			connectionTarget, connectionIO, err := target.resolve(cmd)
			if err != nil {
				return err
			}
			return mdaJSONOutput(cmd, func(out io.Writer) error {
				connectionIO.Stdout = out
				return mdaFinish(mda.ListConnections(cmd.Context(), mda.ListConnectionsOptions{ConnectionIO: connectionIO, Target: connectionTarget, JSON: mdaWantsJSON()}))
			})
		},
	}
	target.register(cmd)
	return cmd
}

func newMDAConnectionsGetCmd() *cobra.Command {
	var target mdaConnectionTargetFlags
	cmd := &cobra.Command{
		Use:   "get SLUG",
		Short: "Show one connection's metadata",
		Long: `Show one connection's metadata.

Prints a table. --json (or --format json) prints a JSON array holding the
connection instead, and --jq filters that JSON.`,
		Example: `  langsmith mda connections get github
  langsmith mda connections get github --json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			connectionTarget, connectionIO, err := target.resolve(cmd)
			if err != nil {
				return err
			}
			return mdaJSONOutput(cmd, func(out io.Writer) error {
				connectionIO.Stdout = out
				return mdaFinish(mda.GetConnection(cmd.Context(), mda.GetConnectionOptions{ConnectionIO: connectionIO, Target: connectionTarget, Slug: args[0], JSON: mdaWantsJSON()}))
			})
		},
	}
	target.register(cmd)
	return cmd
}

func newMDAConnectionsDeleteCmd() *cobra.Command {
	var (
		target mdaConnectionTargetFlags
		yes    bool
	)
	cmd := &cobra.Command{
		Use:   "delete SLUG",
		Short: "Delete a connection",
		Example: `  langsmith mda connections delete github
  langsmith mda connections delete github --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			connectionTarget, io, err := target.resolve(cmd)
			if err != nil {
				return err
			}
			return mdaFinish(mda.DeleteConnectionCommand(cmd.Context(), mda.DeleteConnectionOptions{ConnectionIO: io, Target: connectionTarget, Slug: args[0], Yes: yes}))
		},
	}
	target.register(cmd)
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Delete without asking for confirmation")
	mdaPlainOutput(cmd)
	return cmd
}

func newMDAConnectionsCatalogCmd() *cobra.Command {
	// Deliberately carries no workspace or host flags: the catalog is compiled in.
	cmd := &cobra.Command{
		Use:   "catalog",
		Short: "List the OAuth services --oauth recognizes",
		Long: `List the OAuth services --oauth recognizes.

Prints a table. --json (or --format json) prints the services as a JSON array
instead, and --jq filters that JSON.`,
		Example: `  langsmith mda connections catalog
  langsmith mda connections catalog --json
  langsmith mda connections catalog --jq '.[].service'`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return mdaJSONOutput(cmd, func(out io.Writer) error {
				return mda.ShowCatalog(out, mdaWantsJSON())
			})
		},
	}
	return cmd
}
