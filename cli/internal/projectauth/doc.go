// Package projectauth decides where a project command's LangSmith requests go
// and who they go as. It is shared by internal/mda and internal/agentserver,
// and began as the Go port of the Rust mda crate's langsmith_context.rs.
//
// Credentials come from the langsmith CLI: --api-key, then LANGSMITH_API_KEY
// in the shell or the project's env file, then the profile langsmith resolved
// (an API key it stores or references, or the OAuth session from `langsmith
// auth login`). Nothing here prompts for a key, mints one, or writes one to a
// file.
//
// A profile's credentials are the person's, not the project's, so they are
// only sent to an installation the person chose: the profile's api_url,
// --api-url, --host-url or LANGSMITH_ENDPOINT in the shell. When the
// project's env file names another installation and brings no key of its own,
// ResolveContext fails before the first request. A key the person supplied
// themselves does go where the env file says, with one warning naming the
// host. ResolveHandoff applies the same rules to the environment given to a
// child process.
package projectauth
