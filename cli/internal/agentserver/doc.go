// Package agentserver is the LangGraph CLI (the Python package langgraph_cli,
// libs/cli in langchain-ai/langgraph) ported to Go, behind `langsmith
// agent-server`. It reads the same langgraph.json and is meant to print what
// the Python CLI prints.
//
// The port follows langgraph_cli 0.5.2, commit
// e9711e6a0177877dde3ba2dfa08dbba69f678a7e. Each Go file ports one Python
// module and names it in its header comment; a file without a counterpart
// says so.
//
// # Parity
//
// testdata holds goldens made by running the Python CLI
// (testdata/regen_goldens.py), and the tests compare this package's output
// with them. testdata/projects holds copies of the Python CLI's example
// projects and test fixtures, and both implementations run on those and on
// the cases written out in testdata/*_cases.json. Compared are validation
// results and messages, the Dockerfile with its additional build contexts,
// the Compose service and file, what the dockerfile command prints and
// writes, and every error.
//
// langgraph.json is read with this package's own JSON reader (pyjson.go)
// rather than encoding/json, because the Python CLI depends on three things
// encoding/json does not give: object keys keep their order, which decides
// the order of what is written into the Dockerfile; a file that is not JSON
// is reported with Python's message and position; and values are written back
// out as json.dumps writes them.
//
// # Deliberate differences
//
//   - A config whose shape the Python CLI does not check fails there with a
//     traceback (a `graphs` that is a list, a `dependencies` that is null, a
//     langgraph.json holding an array). Here it is a one-line error.
//   - The Python CLI colours `validate`'s output on a terminal. This one
//     prints it plain.
//   - A usage error exits 1, as every langsmith command's does. click exits 2
//     and prints the command's usage first.
//   - Generated files end their lines with "\n" on every platform. The
//     Python CLI uses the platform's line ending.
//   - Where the Python CLI reads a directory's entries in the order the
//     filesystem gives them, they are read here in sorted order.
//   - `build` passes arguments to `docker build` only after "--". The Python
//     CLI also passes every flag it does not know, so a mistyped flag of its
//     own goes to docker.
//   - `dockerfile --add-docker-compose` asks Docker what it supports before
//     it writes docker-compose.yml. The Python CLI creates the file first and
//     leaves it empty when Docker is missing.
//   - A pyproject.toml that is not TOML is reported with go-toml's message
//     instead of tomllib's, and a .dockerignore pattern Python's `re` cannot
//     compile (a reversed range such as `[z-a]`) is an "Invalid git pattern"
//     error instead of a traceback.
//   - `dev` does not run the server in its own process. It checks the
//     options and the langgraph.json, then runs `langgraph dev` with the
//     options the user set, as `mda dev` does (internal/langgraphdev): `uv
//     run --with langgraph-cli[inmem] langgraph dev` on the langgraph-api
//     release this CLI is pinned to, whatever the project installs, and in
//     the langgraph.json's project (`--project`) when that is not the
//     working directory. uv is required.
//     For a JavaScript project, which the Python CLI refuses, it runs
//     `npx @langchain/langgraph-cli dev`; options that CLI does not have are
//     refused.
//   - `new` writes its messages without colour, does not extract symbolic
//     links from a template archive, and refuses an archive holding a path
//     outside the project.
//   - `deploy` and its subcommands never ask for an API key or a workspace
//     ID. An organization-scoped credential without a workspace is an error
//     naming --workspace and LANGSMITH_WORKSPACE_ID, where the Python CLI
//     prompts.
//   - The shell's LANGSMITH_ENDPOINT and LANGSMITH_API_KEY win over the
//     project's env file, as for every langsmith command. The Python CLI
//     reads the env file first.
//   - The .env is read as python-dotenv reads it (dotenv.go), so a deploy's
//     secrets are the Python CLI's. The endpoint, key and workspace are read
//     from it with one difference: a ${NAME} the file does not set is empty
//     rather than taken from the shell, so a project's env file cannot name
//     a variable of the user's shell as the key to send to the endpoint it
//     chose. A LANGSMITH_TENANT_ID in it is read as LANGSMITH_WORKSPACE_ID.
//   - A `dockerfile_lines` that is not a list is an error. The Python CLI
//     writes a string's characters as one line each.
//   - A uv workspace member that resolves outside the workspace root is
//     refused when the workspace is read.
//   - No request follows a redirect, which would resend the credentials and
//     the request's body to where it points. A 3xx is reported as a failure,
//     as httpx's raise_for_status reports it for the Python CLI.
//   - `deploy` asks for a name only on a terminal, and --no-input skips the
//     question. The name is still saved to the env file as
//     LANGSMITH_DEPLOYMENT_NAME; no credential is ever written there.
//   - `deploy` sends arguments to `docker build` only after "--", as `build`
//     does.
//   - There is no --json mode that prints one JSON object per line. `deploy
//     list`, `deploy listeners list` and `deploy metrics` take the CLI's
//     --format json and --jq.
//   - `deploy delete` asks for confirmation and takes --yes and --dry-run
//     like the CLI's other deleting commands. The Python CLI's --force is
//     gone.
//   - The warning about a missing env file is printed once, upload progress
//     is printed when the percentage changes, hard links are archived as
//     separate files, and nothing is coloured.
//   - Messages name `langsmith agent-server deploy` where the Python CLI's
//     name `langgraph deploy`.
//
// # Signing in
//
// No command here asks for, creates or stores an API key. Each uses what the
// langsmith CLI resolved: --api-key, LANGSMITH_API_KEY, or the profile from
// `langsmith auth login`. The profile's credentials go only to the
// installation the profile names (internal/projectauth).
//
// `dev` never gives the server the profile's access token. With an OAuth
// profile and no API key the child gets LANGSMITH_PROFILE,
// LANGSMITH_CONFIG_FILE (when one is set), LANGSMITH_ENDPOINT and
// LANGSMITH_WORKSPACE_ID, and the LangSmith SDK in the server reads the
// profile and refreshes the session. The server sets the langgraph.json's
// `env` over its own environment (langgraph_api/cli.py:296-302), so that env
// is read first: when it names another LANGSMITH_ENDPOINT without a
// LANGSMITH_API_KEY, `dev` stops before starting anything. --api-url and
// --profile do not change that, since they choose the installation for
// langsmith's own requests and the server follows its configuration.
//
// What the server still needs an API key for under `langgraph dev`, where a
// profile is not enough, each with the change that would close it:
//
//   - Tracing turns itself on only when a key is found
//     (langgraph_api/config/__init__.py:813-815). `dev` sets
//     LANGSMITH_TRACING=true with a profile unless the user chose a value.
//     Upstream: enable it whenever the LangSmith client can authenticate.
//   - `/info` reports `flags.langsmith` from the key alone
//     (langgraph_api/api/meta.py:81-82). Upstream: the same check.
//   - Studio's "Deploy" reads the key to call the control plane
//     (langgraph_api/runtime/routes.py:299-305). Upstream: use the LangSmith
//     client's own credentials.
//   - Thread text search sends the key itself
//     (langgraph_api/thread_text_search.py:190-191). Upstream: build the
//     request with langsmith.Client().
//   - langgraph_sdk looks only for a key when it calls LangSmith
//     (langgraph_sdk/_shared/utilities.py:27-68). Upstream: fall back to the
//     profile, as the langsmith SDK does.
//
// # Deploying
//
// `deploy` and its subcommands send every request with the shared langsmith
// client, which attaches the profile's OAuth token and refreshes it. The
// deployment service authorizes each route used here with a bearer token as
// well as with an API key (host-backend
// host/api/v2/endpoints/deployments.py:2067-2076, 2233-2246, 2371-2380,
// 2914-2925, 3177-3203, 3269, 3496, 3610-3618, 4043-4053, 4135-4147;
// listeners.py:154-285; host/api/v1/endpoints/projects.py:234-238, 860-865,
// 883-888).
//
// The workspaces of the credentials are listed with the generated SDK
// (Workspaces.ListV1). The deployment service is not in the public OpenAPI,
// so these are plain HTTP requests through internal/hostbackend, as
// `langsmith mda` makes them:
//
//   - GET, POST /v2/deployments; GET, PATCH, DELETE /v2/deployments/{id}
//   - GET /v2/deployments/{id}/revisions and /revisions/{revision_id}
//   - GET /v2/deployments/{id}/metrics
//   - POST /v2/deployments/{id}/push-token and /upload-url
//   - GET /v2/listeners and /v2/listeners/{id}
//   - POST /v1/projects/{id}/deploy_logs,
//     /v1/projects/{id}/revisions/{revision_id}/deploy_logs and
//     /v1/projects/{id}/revisions/{revision_id}/build_logs
//   - GET /api/v1/info on a data plane
//
// The source archive of a remote build is uploaded to the signed URL the
// service returns, with no LangSmith credential.
//
// Where an OAuth profile is not enough:
//
//   - A workspace with its own data plane. The session of `langsmith auth
//     login` is not bound to a data plane (smith-go/oauth/handler.go:
//     1967-1987), and a data plane's URL is set by an organization's admins
//     (smith-go/data_planes/handler.go:606-624), so the session is not sent
//     there: the command stops and asks for an API key of that workspace.
//     With an API key the request goes to the data plane, as in the Python
//     CLI. Upstream: let the CLI obtain a token bound to the data plane
//     (an OAuth `resource` for it) and send that.
//   - GET /api/v1/workspaces takes a bearer token only with an organization
//     (smith-go/auth/langsmith_jwt.go:663-679). The login's token is issued
//     for one (smith-go/oauth/handler.go:974-999), but this was not run
//     against a live server. When the lookup fails the command says so and
//     uses the installation's own control plane.
//
// # Kept as the Python CLI has it
//
// These are the Python CLI's behaviour, kept so the two write the same
// Dockerfile, Compose file and archive for a project:
//
//   - A PyPI dependency is written into its `RUN` line unquoted, so the
//     shell reads the `>` or `<` of a version specifier such as
//     `langchain_openai>=0.1` as a redirection (config.py,
//     python_config_to_docker).
//   - The archive of a remote build holds the langgraph.json's directory and
//     the local `dependencies` outside it. The workspace root of a uv
//     `source` above the langgraph.json is not added (archive.py,
//     create_archive).
//   - A tag is appended to --base-image even when it has one, except for a
//     `langgraph-server` image (config.py, docker_tag).
//   - Local `dependencies` and `env` may name paths outside the
//     langgraph.json's directory, which is how a monorepo shares a package
//     or an env file. They are read from wherever they point.
//   - The Compose file publishes its Postgres on host port 5433 with the
//     password `postgres` (docker.py, compose_as_dict).
//
// # Not ported
//
//   - analytics.py: the Python CLI reports each command it runs to LangChain.
//     Nothing here does.
//   - `langgraph up` and what only it uses (the Compose launch, the
//     healthcheck wait, --watch). It is being retired; `dockerfile
//     --add-docker-compose` still writes the Compose file.
//   - The API key and workspace prompts of deploy.py and host_backend.py,
//     and their LANGGRAPH_HOST_API_KEY and LANGCHAIN_API_KEY lookups. A
//     LANGCHAIN_API_KEY without a LANGSMITH_API_KEY is an error that names
//     the new variable (internal/projectauth).
//   - deploy's --json output mode and `deploy delete --force`.
package agentserver
