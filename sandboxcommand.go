// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package langsmith

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/langchain-ai/langsmith-go/internal/apijson"
	"github.com/langchain-ai/langsmith-go/internal/param"
	"github.com/langchain-ai/langsmith-go/internal/requestconfig"
	"github.com/langchain-ai/langsmith-go/option"
)

// SandboxCommandService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewSandboxCommandService] method instead.
type SandboxCommandService struct {
	Options []option.RequestOption
}

// NewSandboxCommandService generates a new service that applies the given options
// to each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewSandboxCommandService(opts ...option.RequestOption) (r *SandboxCommandService) {
	r = &SandboxCommandService{}
	r.Options = opts
	return
}

// Start a non-blocking detached command inside a sandbox and return immediately
// with its command ID and PID. Output is captured to command history without
// pausing when no stream client is attached. Set keep_alive=true (with
// timeout_seconds between 1 and 86400) to hold the sandbox's idle timeout while
// the command runs; keep_alive defaults to false. When on_exit is provided,
// LangSmith POSTs a signed command.exited webhook (with X-LangSmith-Signature-JWT,
// verifiable via SandboxTokenVerifier) when the command finishes or if the sandbox
// stops before completion. Inspect status and output with GET
// /commands/{command_id} and GET /commands/{command_id}/output, or terminate with
// POST /execute/stream/kill.
func (r *SandboxCommandService) New(ctx context.Context, sandboxID string, body SandboxCommandNewParams, opts ...option.RequestOption) (res *SandboxCommandNewResponse, err error) {
	opts = slices.Concat(r.Options, []option.RequestOption{option.WithMaxRetries(0)}, opts)
	if sandboxID == "" {
		err = errors.New("missing required sandbox_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("sandbox_id", sandboxID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v2/sandboxes/%s/commands", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

type SandboxCommandNewResponse struct {
	// CommandID uniquely identifies the command within the sandbox.
	CommandID string `json:"command_id" api:"required"`
	// Created is true when a new process was started and false when an existing
	// command_id was matched.
	Created bool `json:"created" api:"required"`
	// PID is the process ID inside the sandbox.
	Pid int64 `json:"pid" api:"required"`
	// StartedAt is when the command started.
	StartedAt time.Time `json:"started_at" api:"required" format:"date-time"`
	// Status is RUNNING, SUCCEEDED, or FAILED.
	Status SandboxCommandNewResponseStatus `json:"status" api:"required"`
	// ExitCode is set when the command has already exited.
	ExitCode int64                         `json:"exit_code"`
	JSON     sandboxCommandNewResponseJSON `json:"-"`
}

// sandboxCommandNewResponseJSON contains the JSON metadata for the struct
// [SandboxCommandNewResponse]
type sandboxCommandNewResponseJSON struct {
	CommandID   apijson.Field
	Created     apijson.Field
	Pid         apijson.Field
	StartedAt   apijson.Field
	Status      apijson.Field
	ExitCode    apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *SandboxCommandNewResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sandboxCommandNewResponseJSON) RawJSON() string {
	return r.raw
}

// Status is RUNNING, SUCCEEDED, or FAILED.
type SandboxCommandNewResponseStatus string

const (
	SandboxCommandNewResponseStatusRunning   SandboxCommandNewResponseStatus = "RUNNING"
	SandboxCommandNewResponseStatusSucceeded SandboxCommandNewResponseStatus = "SUCCEEDED"
	SandboxCommandNewResponseStatusFailed    SandboxCommandNewResponseStatus = "FAILED"
	SandboxCommandNewResponseStatusUnknown   SandboxCommandNewResponseStatus = "UNKNOWN"
)

func (r SandboxCommandNewResponseStatus) IsKnown() bool {
	switch r {
	case SandboxCommandNewResponseStatusRunning, SandboxCommandNewResponseStatusSucceeded, SandboxCommandNewResponseStatusFailed, SandboxCommandNewResponseStatusUnknown:
		return true
	}
	return false
}

type SandboxCommandNewParams struct {
	// Command accepts either a shell command string or an argv string array.
	Command param.Field[SandboxCommandNewParamsCommandUnion] `json:"command" api:"required"`
	// CommandID optionally sets a client-chosen command identifier. Passing an
	// already-running or recently finished command_id returns that command without
	// starting a second process. A UUIDv7 is generated when omitted.
	CommandID param.Field[string] `json:"command_id"`
	// KeepAlive prevents the sandbox from idle-stopping while this command is running.
	// Defaults to false (opt-in) and requires timeout_seconds between 1 and 86400 (24
	// hours) so a hung command cannot keep a sandbox awake indefinitely.
	KeepAlive param.Field[bool] `json:"keep_alive"`
	// OnExit configures an HTTPS webhook notified when this command exits or when the
	// sandbox stops before an exit code is observed.
	OnExit param.Field[SandboxCommandNewParamsOnExit] `json:"on_exit"`
	// RunConfig overrides user, working directory, and environment variables for this
	// command only.
	RunConfig param.Field[SandboxCommandNewParamsRunConfig] `json:"run_config"`
	// Shell overrides the default shell when command is a shell string.
	Shell param.Field[string] `json:"shell"`
	// Stdin is written to the process as it spawns (base64-encoded on the wire), after
	// which stdin is closed.
	Stdin param.Field[string] `json:"stdin" format:"byte"`
	// TimeoutSeconds bounds wall-clock execution time in seconds (0 means no timeout).
	// Required (1-86400 seconds) when keep_alive is true.
	TimeoutSeconds param.Field[int64] `json:"timeout_seconds"`
}

func (r SandboxCommandNewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Command accepts either a shell command string or an argv string array.
//
// Satisfied by [shared.UnionString], [SandboxCommandNewParamsCommandArray].
type SandboxCommandNewParamsCommandUnion interface {
	ImplementsSandboxCommandNewParamsCommandUnion()
}

type SandboxCommandNewParamsCommandArray []string

func (r SandboxCommandNewParamsCommandArray) ImplementsSandboxCommandNewParamsCommandUnion() {}

// OnExit configures an HTTPS webhook notified when this command exits or when the
// sandbox stops before an exit code is observed.
type SandboxCommandNewParamsOnExit struct {
	// URL is the HTTPS endpoint receiving the signed exit notification POST.
	URL param.Field[string] `json:"url" api:"required"`
	// Headers are optional static HTTP headers sent on the webhook request. Reserved
	// headers (Content-Type, Host, Content-Length, Transfer-Encoding, and
	// X-LangSmith-Signature-JWT) are rejected.
	Headers param.Field[map[string]string] `json:"headers"`
	// Metadata is an optional JSON object echoed back in the webhook payload for
	// caller correlation (at most 4 KiB JSON-encoded).
	Metadata param.Field[map[string]interface{}] `json:"metadata"`
}

func (r SandboxCommandNewParamsOnExit) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// RunConfig overrides user, working directory, and environment variables for this
// command only.
type SandboxCommandNewParamsRunConfig struct {
	EnvVars param.Field[map[string]string] `json:"env_vars"`
	User    param.Field[string]            `json:"user"`
	WorkDir param.Field[string]            `json:"work_dir"`
}

func (r SandboxCommandNewParamsRunConfig) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}
