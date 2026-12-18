// Package mda is the Go implementation of the Managed Deep Agents CLI behind
// `langsmith mda`. It is a port of the Rust `mda` crate
// (sdks/managed-deepagents/crates/mda), moved command by command: each file
// names the Rust module it ports so the two can be read side by side. Every
// command runs here; the Rust binary is only reached through the explicit
// `langsmith mda -- ...` passthrough in the cmd package.
//
// Credentials come from the langsmith CLI, not from mda's own sign-in. An
// explicit LANGSMITH_API_KEY (shell or the project's env file) wins;
// otherwise the profile langsmith resolved is used, with an OAuth profile's
// token refreshed by the Go SDK under the lock every LangSmith SDK shares.
// The Rust CLI's device login, PAT minting and "paste a key" prompt have no
// counterpart here, and this package never writes a credential to a .env.
//
// The profile's credentials are the person's, not the project's, so they are
// only sent to an installation the person chose: the profile's api_url,
// --api-url, --host-url or LANGSMITH_ENDPOINT in the shell. When the project's
// env file names another installation and brings no key of its own, a command
// fails before its first request (ResolveContext). The same holds for the
// environment handed to the Rust binary (ResolveHandoff), and for the env
// file's LANGSMITH_SANDBOX_ENDPOINT, which `dev` and its server send the key
// to: with a profile's credentials it must be the profile's installation or
// come with a LANGSMITH_SANDBOX_API_KEY.
//
// A key the person supplied themselves (LANGSMITH_API_KEY in the shell, or
// --api-key) does go where the env file's LANGSMITH_ENDPOINT says, as it does
// under the Rust CLI: that is how a self-hosted project is set up. The command
// names that host on stderr once (projectauth.ResolveContext).
//
// The profile's workspace_id goes with the profile's credentials or to the
// profile's installation, and is left out when both the key and the
// installation are someone else's (projectauth.ProfileWorkspaceID).
//
// # dev and prepare
//
// `dev` runs `langgraph dev` as a child process for hours, so it is given an
// API key or nothing. Before staging, a key from --api-key or the profile is
// exported into this process together with the endpoint and workspace it
// belongs to (applyDevCredentials, the ResolveHandoff rules); the child
// inherits them, as it inherits a key the shell already had. A key in the
// project's env file reaches the child through the staged `.mda/dev/.env`,
// which is a filtered copy of that file. The Rust CLI also writes the key it
// resolved into the staged file and into the project's .env; this package
// writes it to neither. A profile signed in with `langsmith auth login` has
// no API key, and its short-lived access token is not handed to the child.
// The child is given the profile instead (projectauth.ResolveProfileHandoff):
// LANGSMITH_PROFILE, LANGSMITH_CONFIG_FILE when the CLI reads a non-default
// config file, and the endpoint and workspace by the ResolveHandoff rules, so
// a managed-deepagents runtime that supports it signs in from the profile
// under MDA_LOCAL_DEV=1 and refreshes the token itself. That only happens
// when the server talks to the profile's own installation; otherwise nothing
// is exported. The CLI's own dev requests (key check, developer principal,
// workspace connections, tracing project, sandbox bake) still use an API key,
// so they are skipped or fail as they do without one. `dev` says so in one
// line and names the env file to put LANGSMITH_API_KEY in for a runtime
// without profile sign-in.
//
// `chat` starts the same server in the background when none answers and
// --url is not given, and stops it when the session ends.
//
// `prepare` is the hosted build runner's command and takes its credentials
// from that environment alone: LANGSMITH_API_KEY and the workspace for
// provisioning, and MDA_BUILD_ARTIFACTS_TOKEN, sent as X-MDA-Build-Token, for
// the final PUT. No flag or profile is consulted.
//
// File watching uses github.com/fsnotify/fsnotify, where the Rust CLI uses
// the notify crate's native watcher.
//
// # Projects and static extraction
//
// A project's language comes from its entry file (agent.ts, agent.tsx or
// agent.py). The Rust CLI is started by an npm or PyPI launcher that fixes the
// language and bundles a runtime; this CLI has no launcher, so it honours
// MDA_INSTALL_CHANNEL, MDA_BUNDLED_RUNTIME_PATH and MDA_RUNTIME_VERSION when
// they are set and otherwise skips the checks that depend on them (the
// language/channel match and the authoring-package version pin).
//
// `init` has no project to read a language from: it takes --language, else
// MDA_INSTALL_CHANNEL, else asks on a terminal. It never copies a LangSmith
// API key from the shell into the new project's .env, as the Rust CLI does.
//
// `evals init` records, for the Harbor job plugin, the executable it runs as
// `<mda> evals compile`. The plugin is the Rust crate's, unchanged, so that is
// a launcher script written beside the settings (.mda/evals/mda) that runs
// `langsmith mda` with the plugin's arguments.
//
// Values are read from agent files without running them. TypeScript is parsed
// with tree-sitter (github.com/odvcencio/gotreesitter, pure Go) where the Rust
// CLI uses oxc; the extraction rules are the same. Two differences follow from
// the parser: a syntax error is reported as "<file>:<line>:<column>: syntax
// error" with no parser message or count of further errors, and its column can
// differ, since tree-sitter recovers differently. Python is read by python3
// running the Rust crate's own scripts (python_extract/, embedded).
//
// # Raw HTTP
//
// The langsmith CLI calls LangSmith through the generated Go SDK. This package
// is the tracked exception: the endpoints below are not in the public OpenAPI
// document (the deploy-logs route is registered with include_in_schema=False),
// so they cannot be generated yet. Requests still go through the SDK client,
// which attaches and refreshes auth. Move an endpoint to a generated method
// when it is published, and add to this list when a ported command needs
// another.
//
//   - GET, POST <host backend>/v2/deployments
//   - GET, PATCH, DELETE <host backend>/v2/deployments/{deployment_id}
//   - POST <host backend>/v2/deployments/{deployment_id}/upload-url
//   - GET  <host backend>/v2/deployments/{deployment_id}/revisions and
//     .../revisions/{revision_id}
//   - POST <host backend>/v1/projects/{deployment_id}/deploy_logs
//   - PUT  <host backend>/v2/managed-deep-agents/{deployment_id}/revisions/
//     {revision_id}/build-artifacts, with X-MDA-Build-Token and without
//     following redirects (`prepare`)
//   - GET  <platform>/auth/public (self-hosted: /v1/auth/public)
//   - GET  <platform>/auth (self-hosted: /v1/auth), for the owner of the key
//     `dev` runs with
//   - POST <platform>/v1/agent-auth/principals, the developer principal `dev`
//     stages
//   - GET  <platform>/v1/platform/workspaces/current/info
//   - GET  <platform>/api/v1/orgs/current
//   - GET  <platform>/api/v1/workspaces/current/secrets
//   - GET, POST <platform>/api/v1/agents
//   - GET  <platform>/api/v1/agents/{agent_id}
//   - POST <platform>/api/v1/agents/{agent_id}/environments
//   - GET, POST <platform>/v1/agent-auth/connections
//   - GET, DELETE <platform>/v1/agent-auth/connections/{connection_id}
//   - GET  <platform>/v1/agent-auth/credentials/{credential_id}
//   - GET  <platform>/v1/agent-auth/oauth-providers
//   - GET, PATCH <platform>/v1/agent-auth/oauth-providers/{provider_id}
//   - GET  <platform>/v1/agent-auth/oauth/client-metadata.json
//   - POST <platform>/v1/agent-auth/oauth-authorization-sessions
//   - GET  <platform>/v1/agent-auth/oauth-authorization-sessions/{session_id}
//   - GET, POST <platform>/v1/agent-auth/apps
//   - GET, PATCH, DELETE <platform>/v1/agent-auth/apps/{app_id}
//   - POST <platform>/v1/agent-auth/apps/{app_id}/existing
//   - GET  <platform>/v1/agent-auth/apps/{app_id}/installations
//   - GET, POST <platform>/v2/channels/subscriptions
//   - DELETE <platform>/v2/channels/subscriptions/{subscription_id}
//   - GET, POST <platform>/v1/channels
//   - GET  <platform>/v1/triggers/list
//   - GET  <platform>/v1/triggers/slack-custom-app/manifest and .../manager
//   - GET  <platform>/v1/fleet/agents/{agent_id} and .../schedules
//   - GET  <platform>/v1/fleet/access-profiles/{profile_id}
//   - GET  <platform>/v1/fleet/mcp-servers
//   - POST <platform>/v1/managed-tools/{servers,kits,gateways}/{id}/mcp, the
//     MCP endpoint a Fleet agent's tool names, only on the LangSmith origin
//     and without following redirects
//   - GET, POST <platform>/v2/sandboxes/boxes
//   - DELETE <platform>/v2/sandboxes/boxes/{name}
//   - POST <platform>/v2/sandboxes/boxes/{name}/snapshot
//   - POST <platform>/v2/sandboxes/boxes/batch-delete
//   - GET  <platform>/v2/sandboxes/functions/{name}
//   - GET, POST <platform>/v2/sandboxes/snapshots
//   - GET, DELETE <platform>/v2/sandboxes/snapshots/{snapshot_id}
//   - POST <platform>/api/v2/sandboxes/registries
//   - GET, PATCH, DELETE <platform>/api/v2/sandboxes/registries/{name}
//   - POST <sandbox dataplane>/execute and /upload, on the dataplane_url
//     LangSmith returns for a sandbox the bake created
//   - GET, POST <context hub>/api/v1/repos
//   - GET, PATCH <context hub>/api/v1/repos/-/{repo}
//   - POST <context hub>/api/v1/workspaces/current/taggings
//   - GET, DELETE <context hub>/v1/platform/hub/repos/-/{repo}/directories
//     (self-hosted: /api/v1/platform/hub/...)
//   - POST <context hub>/v1/platform/hub/repos/-/{repo}/directories/commits
//   - POST <agent server>/runs/crons, /runs/crons/search and
//     /threads/{thread_id}/runs/crons, and DELETE
//     <agent server>/runs/crons/{cron_id}, on the deployment's own URL
//
// GET <platform>/api/v1/workspaces is the generated SDK's Workspaces.List.
//
// `chat` talks to the local dev server, or the Agent Server --url names, and
// sends it no LangSmith credentials: GET /ok, POST /threads, GET
// /threads/{thread_id} and .../state, POST /threads/{thread_id}/runs/stream.
// `dev` reconciles schedules on the server it started, with the handoff
// secret it staged and no LangSmith credentials: GET /ok and /info, POST
// /runs/crons, /runs/crons/search and /threads/{thread_id}/runs/crons, and
// DELETE /runs/crons/{cron_id}.
//
// Two requests leave LangSmith and carry no LangSmith credentials: the deploy's
// PUT of the source archive to the signed upload URL, and the Linear channel's
// check of a Linear app's own client ID and secret at Linear's token endpoint.
//
// # Not ported
//
// Telemetry (the Rust crate's invocation facts and OTLP log export) is not
// ported: commands here send none. Neither is the Rust CLI's own state file
// (state.rs: its sign-in cache and telemetry id), nor the sign-in prompt `dev`
// shows there when it finds no key.
package mda
