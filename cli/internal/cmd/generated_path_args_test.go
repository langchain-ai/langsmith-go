package cmd

import (
	"context"
	"slices"
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/urfave/cli/v3"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
)

// End-user IDs are any string. The Go SDK escapes each /-separated part of
// one for the request path and keeps the /, so the CLI passes the ID as given.
// These cases check that through the generated commands, from every place the
// ID can come from.
const generatedPathArgCases = `
- name: retrieve escapes the flag value
  op: retrieve
  args: [--session-id, 11111111-1111-1111-1111-111111111111, --user-id, "team/a#b?c%d"]
  response: {body: {user_id: "team/a#b?c%d", traits: {}}}
  want:
    method: GET
    path: "/api/v1/platform/sessions/11111111-1111-1111-1111-111111111111/users/team/a#b?c%d"

- name: get escapes the flag value
  op: get
  args: [--session-id, 11111111-1111-1111-1111-111111111111, --user-id, "a#b"]
  response: {body: {user_id: "a#b", traits: {}}}
  want:
    method: GET
    path: "/api/v1/platform/sessions/11111111-1111-1111-1111-111111111111/users/a#b"

- name: update escapes the flag=value form
  op: update
  args: [--session-id, 11111111-1111-1111-1111-111111111111, "--user-id=50%off#1", --traits, "{plan: pro}"]
  response: {body: {user_id: "50%off#1", traits: {}}}
  want:
    method: PATCH
    path: "/api/v1/platform/sessions/11111111-1111-1111-1111-111111111111/users/50%off#1"
    body: {traits: {plan: pro}}

- name: retrieve escapes a positional user ID after --session-id
  op: retrieve
  args: [--session-id, 11111111-1111-1111-1111-111111111111, "a#b"]
  response: {body: {user_id: "a#b", traits: {}}}
  want:
    method: GET
    path: "/api/v1/platform/sessions/11111111-1111-1111-1111-111111111111/users/a#b"

- name: retrieve escapes the second of two positional arguments
  op: retrieve
  args: [11111111-1111-1111-1111-111111111111, "a?b"]
  response: {body: {user_id: "a?b", traits: {}}}
  want:
    method: GET
    path: "/api/v1/platform/sessions/11111111-1111-1111-1111-111111111111/users/a?b"

- name: retrieve escapes a positional user ID after --project-id
  op: retrieve
  args: [--project-id, 11111111-1111-1111-1111-111111111111, "a#b"]
  response: {body: {user_id: "a#b", traits: {}}}
  want:
    method: GET
    path: "/api/v1/platform/sessions/11111111-1111-1111-1111-111111111111/users/a#b"

- name: update escapes a positional user ID after --project-id
  op: update
  args: [--project-id, 11111111-1111-1111-1111-111111111111, "50%off", --traits, "{plan: pro}"]
  response: {body: {user_id: "50%off", traits: {}}}
  want:
    method: PATCH
    path: "/api/v1/platform/sessions/11111111-1111-1111-1111-111111111111/users/50%off"
    body: {traits: {plan: pro}}

- name: update refuses a dot segment
  op: update
  args: [--session-id, 11111111-1111-1111-1111-111111111111, --user-id, a/../b, --traits, "{plan: pro}"]
  want: {requests: 0, exit_code: 1, stderr: "can't have a . or .. part"}

- name: retrieve refuses a leading slash
  op: retrieve
  args: [--session-id, 11111111-1111-1111-1111-111111111111, --user-id, /a]
  want: {requests: 0, exit_code: 1, stderr: "can't have a . or .. part"}

- name: retrieve takes the user ID only as a flag or argument
  op: retrieve
  args: [--session-id, 11111111-1111-1111-1111-111111111111]
  stdin: '{"user_id": "a#b"}'
  want: {requests: 0, exit_code: 1, stderr: 'Required flag "user-id" not set'}
`

func TestGeneratedPathArgsAreEscaped(t *testing.T) {
	var cases []generatedContractCase
	if err := yaml.Unmarshal([]byte(generatedPathArgCases), &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			inFreshProcess(t, func(t *testing.T) { runGeneratedContractCase(t, "sessions:users", c) })
		})
	}
}

// The contract runner appends its own flags after the arguments, so a case
// with "--" is checked here: the project flag resolves to a --session-id that
// stays before "--", so the ID after it is still the user ID.
func TestGeneratedProjectIDStaysBeforeTerminator(t *testing.T) {
	// As NewRootCmd does, so "retrieve" is the alias of "get".
	renameGeneratedOperations(generatedResources())
	idx := slices.IndexFunc(generatedResources(), func(c *cli.Command) bool { return c.Name == "sessions:users" })
	if idx < 0 {
		t.Fatal("sessions:users is not a generated resource")
	}
	resource := generatedResources()[idx]
	const session = "11111111-1111-1111-1111-111111111111"

	args, err := resolveGeneratedProject(context.Background(), resource,
		[]string{"retrieve", "--project-id", session, "--", "-a#b"}, client.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"retrieve", "--session-id=" + session, "--", "-a#b"}; !slices.Equal(args, want) {
		t.Fatalf("resolved args = %q, want %q", args, want)
	}
}
