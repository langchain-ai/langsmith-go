// Package hostbackend is the JSON client the CLI's project commands use for
// LangSmith's host backend (the Deployments API) and the platform APIs beside
// it. It is shared by internal/mda and internal/agentserver.
//
// The langsmith CLI calls LangSmith through the generated Go SDK. These
// endpoints are the tracked exception: the generated SDK is built from the
// platform API's OpenAPI document, which does not contain the host backend's
// routes, and several of them (upload-url, push-token, the /v1/projects log
// routes) are registered with include_in_schema=False. Requests still go
// through the SDK client, which attaches and refreshes auth. Each package's
// doc.go lists the endpoints it calls.
package hostbackend
