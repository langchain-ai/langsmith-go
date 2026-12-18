package mda

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/procutil"
)

const chatTestThread = "11111111-1111-4111-8111-111111111111"

type chatTestResponse struct {
	status int
	body   string
}

type chatTestRequest struct {
	// line is "METHOD /path".
	line string
	// body is the decoded JSON body, nil when there was none.
	body any
}

// chatTestServer answers each request with the next of responses and records
// what it was asked.
type chatTestServer struct {
	*httptest.Server
	mu       sync.Mutex
	requests []chatTestRequest
}

func newChatTestServer(t *testing.T, responses ...chatTestResponse) (*agentServer, *chatTestServer) {
	t.Helper()
	recorded := &chatTestServer{}
	recorded.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		recorded.mu.Lock()
		defer recorded.mu.Unlock()
		request := chatTestRequest{line: r.Method + " " + r.URL.Path}
		if len(raw) > 0 {
			body, err := parseSerdeJSON(string(raw))
			if err != nil {
				t.Errorf("request body %q: %v", raw, err)
			}
			request.body = body
		}
		index := len(recorded.requests)
		recorded.requests = append(recorded.requests, request)
		if index >= len(responses) {
			t.Errorf("unexpected request %s", request.line)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(responses[index].status)
		_, _ = io.WriteString(w, responses[index].body)
	}))
	t.Cleanup(recorded.Close)
	return newAgentServer(recorded.URL, "test-agent"), recorded
}

func (s *chatTestServer) seen() []chatTestRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]chatTestRequest(nil), s.requests...)
}

func chatOK(body string) chatTestResponse { return chatTestResponse{200, body} }

// pendingInterruptFlag is an Interrupt nobody has raised.
func pendingInterruptFlag() *Interrupt {
	return procutil.InterruptFrom(context.Background(), func() {})
}

const chatPendingState = `{"values":{"messages":[]},"tasks":[{"interrupts":[
	{"id":"11111111111111111111111111111111","value":"Review this action"}]}]}`

func noReview(t *testing.T) func([]pendingInterrupt) (any, bool, error) {
	return func([]pendingInterrupt) (any, bool, error) {
		t.Fatal("nothing to review")
		return nil, false, nil
	}
}

func noFailure(t *testing.T) func(string) error {
	return func(message string) error {
		t.Fatalf("unexpected run failure: %s", message)
		return nil
	}
}

func bodyField(t *testing.T, body any, key string) any {
	t.Helper()
	value, _ := jsonField(body, key)
	return value
}

func TestRunStreamExposesTypedMessagesAndCurrentState(t *testing.T) {
	previous := `{"messages":[{"id":"old","type":"ai","content":"old reply"}]}`
	values := `{"messages":[{"id":"old","type":"ai","content":"old reply"},` +
		`{"id":"new","type":"ai","content":[{"type":"text","text":"new reply"}]}],` +
		`"__interrupt__":[{"id":"review","value":"Continue?"}]}`
	stream := "event: metadata\ndata: {}\n\n" +
		"event: messages\ndata: [{\"type\":\"AIMessageChunk\",\"content\":\"new\",\"tool_call_chunks\":[{\"id\":\"call\",\"name\":\"read\"}]},{}]\n\n" +
		"event: messages\ndata: [{\"type\":\"tool\",\"name\":\"read\",\"content\":\"result\"},{}]\n\n" +
		"event: values\ndata: " + values + "\n\n"
	server, _ := newChatTestServer(t, chatOK(`{"values":`+previous+`}`), chatOK(stream))
	run, err := server.streamRun(context.Background(), chatTestThread, orderedObjectOf("input", NewOrderedObject()))
	if err != nil {
		t.Fatal(err)
	}
	defer run.close()
	var events []runEvent
	for {
		event, more, err := run.next()
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			break
		}
		events = append(events, event)
	}
	want := []runEvent{
		{kind: runEventIgnored},
		{kind: runEventMessage, message: chatMessage{text: "new", toolCalls: []toolCall{{key: "call", name: "read"}}}},
		{kind: runEventMessage, message: chatMessage{tool: true, name: "read", text: "result"}},
		{kind: runEventValues, values: runState{reply: "new reply", hasReply: true, interrupts: []pendingInterrupt{{id: "review", hasID: true, value: "Continue?"}}}},
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("got %+v", events)
	}
}

func TestApprovalNoteCannotSendTerminalControlCommands(t *testing.T) {
	note := toolReviewNote(chatJSON(t, "{\"name\":\"read\\u001b[2J\",\"args\":{}}"))
	if strings.Contains(note, "\x1b[2J") {
		t.Fatalf("got %q", note)
	}
	if note != "read[2J\n{}" {
		t.Fatalf("got %q", note)
	}
}

func TestApprovalMenuOnlyOffersAllowedDecisions(t *testing.T) {
	request := chatJSON(t, `{"review_configs":[
		{"action_name":"send","allowed_decisions":["approve"]},
		{"action_name":"remove","allowed_decisions":["reject","edit"]}]}`)
	if got, err := reviewChoices(request, "send"); err != nil || !reflect.DeepEqual(got, []string{"approve"}) {
		t.Fatalf("got %v, %v", got, err)
	}
	if got, err := reviewChoices(request, "remove"); err != nil || !reflect.DeepEqual(got, []string{"reject"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestApprovalMenuRefusesUnknownOrUnsupportedPolicies(t *testing.T) {
	for _, request := range []string{
		`{}`,
		`{"review_configs":[]}`,
		`{"review_configs":[{"action_name":"send","allowed_decisions":["edit"]}]}`,
		`{"review_configs":[{"action_name":"send","allowed_decisions":[]}]}`,
		`{"review_configs":[{"action_name":"send","allowed_decisions":"approve"}]}`,
	} {
		if got, err := reviewChoices(chatJSON(t, request), "send"); err == nil {
			t.Errorf("accepted %s: %v", request, got)
		}
	}
}

// chatPythonSchema is a per-call `response_schema` as Python publishes it: a
// `oneOf` of `$ref`s.
const chatPythonSchema = `{
	"oneOf":[{"$ref":"#/$defs/ApproveDecision"},{"$ref":"#/$defs/EditDecision"},{"$ref":"#/$defs/RejectDecision"}],
	"$defs":{
		"ApproveDecision":{"properties":{"type":{"const":"approve"}}},
		"EditDecision":{"properties":{"type":{"const":"edit"}}},
		"RejectDecision":{"properties":{"type":{"const":"reject"}}}}}`

func TestPerCallMenuFollowsTheResponseSchema(t *testing.T) {
	if got := decisionChoices(chatJSON(t, chatPythonSchema)); !reflect.DeepEqual(got, []string{"approve", "edit", "reject"}) {
		t.Fatalf("got %v", got)
	}
	inline := chatJSON(t, `{"anyOf":[{"properties":{"type":{"const":"reject"}}},{"properties":{"type":{"const":"approve"}}}]}`)
	if got := decisionChoices(inline); !reflect.DeepEqual(got, []string{"approve", "reject"}) {
		t.Fatalf("got %v", got)
	}
	one := chatJSON(t, `{"properties":{"type":{"const":"respond"}}}`)
	if got := decisionChoices(one); !reflect.DeepEqual(got, []string{"respond"}) {
		t.Fatalf("got %v", got)
	}
	// Only per-call values get this menu; batched and free-form ones keep theirs.
	if !isToolApproval(chatJSON(t, `{"type":"tool_approval"}`)) || isToolApproval(chatJSON(t, `{"action_requests":[]}`)) || isToolApproval("Continue?") {
		t.Fatal("tool approvals were told apart wrongly")
	}
}

func TestResumeCommandPreservesProjectAndResolvedConnection(t *testing.T) {
	options := ChatOptions{Path: "./my agent"}
	target := chatTarget{pinned: true, apiURL: "http://localhost:3030"}
	server := newAgentServer("http://localhost:3030", "other agent")
	command := chatResumeCommand(options, target, server, chatTestThread)
	for _, want := range []string{chatShellQuote("./my agent"), "--url " + chatShellQuote("http://localhost:3030"), "--assistant " + chatShellQuote("other agent"), chatTestThread} {
		if !strings.Contains(command, want) {
			t.Errorf("%q is missing %q", command, want)
		}
	}
}

// A server the session found is found again next time, so pinning its URL
// would only tie the next run to a port that may have moved.
func TestResumeCommandOmitsAConnectionTheUserDidNotPin(t *testing.T) {
	server := newAgentServer("http://localhost:2024", "agent")
	attached := chatTarget{apiURL: "http://localhost:2024"}
	command := chatResumeCommand(ChatOptions{Path: "."}, attached, server, chatTestThread)
	if !strings.HasPrefix(command, "mda chat --assistant ") || strings.Contains(command, "--url") {
		t.Fatalf("got %q", command)
	}
}

// A resumed session reads the same env file.
func TestResumeCommandRepeatsTheEnvFileForALocalServer(t *testing.T) {
	server := newAgentServer("http://localhost:2024", "agent")
	attached := chatTarget{apiURL: "http://localhost:2024"}
	command := chatResumeCommand(ChatOptions{Path: ".", EnvFile: "/work/secrets/.env.staging"}, attached, server, chatTestThread)
	if !strings.HasPrefix(command, "mda chat --env-file '/work/secrets/.env.staging' --assistant ") {
		t.Fatalf("got %q", command)
	}
	command = chatResumeCommand(ChatOptions{Path: "."}, attached, server, chatTestThread)
	if strings.Contains(command, "--env-file") {
		t.Fatalf("got %q", command)
	}
}

func TestAdoptingAThreadDoesNotCreateIt(t *testing.T) {
	server, recorded := newChatTestServer(t, chatOK(`{"thread_id":"`+chatTestThread+`"}`))
	thread := chatTestThread
	if _, err := server.ensureThread(context.Background(), &thread); err != nil {
		t.Fatal(err)
	}
	want := []chatTestRequest{{line: "GET /threads/" + chatTestThread}}
	if got := recorded.seen(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestPendingApprovalIsResumedBeforeAcceptingAMessage(t *testing.T) {
	server, recorded := newChatTestServer(t,
		chatOK(chatPendingState),
		chatOK(chatPendingState),
		chatOK("event: values\ndata: {\"messages\":[]}\n\nevent: end\ndata: null\n\n"),
	)
	reviewed := false
	thread := chatTestThread
	err := chatLoop(context.Background(), server, &thread, pendingInterruptFlag(), io.Discard,
		func() (string, bool, error) {
			if !reviewed {
				t.Fatal("requested input before resolving pending approval")
			}
			return "", false, nil
		},
		func(pending []pendingInterrupt) (any, bool, error) {
			if len(pending) != 1 || pending[0].value != "Review this action" {
				t.Fatalf("got %+v", pending)
			}
			reviewed = true
			return "approved", true, nil
		},
		noFailure(t),
	)
	if err != nil {
		t.Fatal(err)
	}
	requests := recorded.seen()
	if len(requests) != 3 || requests[0].line != "GET /threads/"+chatTestThread+"/state" || requests[1].line != requests[0].line {
		t.Fatalf("got %+v", requests)
	}
	if requests[2].line != "POST /threads/"+chatTestThread+"/runs/stream" {
		t.Fatalf("got %q", requests[2].line)
	}
	if got := bodyField(t, requests[2].body, "command"); !reflect.DeepEqual(got, chatJSON(t, `{"resume":"approved"}`)) {
		t.Fatalf("got %+v", got)
	}
	if _, has := jsonField(requests[2].body, "input"); has {
		t.Fatal("a resume carried an input")
	}
}

func TestCancellingRecoveredApprovalDoesNotStartARun(t *testing.T) {
	server, recorded := newChatTestServer(t, chatOK(chatPendingState))
	thread := chatTestThread
	err := chatLoop(context.Background(), server, &thread, pendingInterruptFlag(), io.Discard,
		func() (string, bool, error) {
			t.Fatal("must not request new input")
			return "", false, nil
		},
		func([]pendingInterrupt) (any, bool, error) { return nil, false, nil },
		noFailure(t),
	)
	if !IsCancellation(err) {
		t.Fatalf("got %v", err)
	}
	if got := len(recorded.seen()); got != 1 {
		t.Fatalf("saw %d requests", got)
	}
}

func TestAPIURLIsTrimmedAndMustBeHTTP(t *testing.T) {
	got, err := normalizeChatAPIURL(" https://agent.example.com/ ")
	if err != nil || got != "https://agent.example.com" {
		t.Fatalf("got %q, %v", got, err)
	}
	_, err = normalizeChatAPIURL("agent.example.com")
	if err == nil || err.Error() != `Agent Server URL must start with http:// or https:// (got "agent.example.com")` {
		t.Fatalf("got %v", err)
	}
}

func TestAssistantIDPrefersFlagThenStagedEnv(t *testing.T) {
	staged := map[string]string{mdaAssistantIDEnv: "staged-agent"}
	if got, err := resolveChatAssistantID(ChatOptions{Path: ".", Assistant: " flag-agent "}, staged); err != nil || got != "flag-agent" {
		t.Fatalf("got %q, %v", got, err)
	}
	if got, err := resolveChatAssistantID(ChatOptions{Path: "."}, staged); err != nil || got != "staged-agent" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestResumePayloadUnwrapsASingleAnswerAndKeysSeveral(t *testing.T) {
	single, err := resumePayload([]resumeAnswer{{id: "a", hasID: true, value: "x"}})
	if err != nil || single != "x" {
		t.Fatalf("got %v, %v", single, err)
	}
	several, err := resumePayload([]resumeAnswer{{id: "a", hasID: true, value: 1}, {id: "b", hasID: true, value: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if rendered, _ := serdeJSONCompact(several); rendered != `{"a":1,"b":2}` {
		t.Fatalf("got %s", rendered)
	}
}

func TestAmbiguousInterruptAnswersAreRejected(t *testing.T) {
	for _, answers := range [][]resumeAnswer{
		{{id: "a", hasID: true, value: 1}, {value: 2}},
		{{id: "a", hasID: true, value: 1}, {id: "a", hasID: true, value: 2}},
	} {
		if payload, err := resumePayload(answers); err == nil {
			t.Fatalf("accepted %+v: %v", answers, payload)
		}
	}
}

func answersOf(pending []pendingInterrupt) []resumeAnswer {
	answers := make([]resumeAnswer, 0, len(pending))
	for _, interrupt := range pending {
		answers = append(answers, resumeAnswer{id: interrupt.id, hasID: interrupt.hasID, value: interrupt.value})
	}
	return answers
}

func TestKeyedInterruptAnswersRetainTheServerKeys(t *testing.T) {
	pending := pendingInterrupts(chatJSON(t, `{"__interrupt__":{"task-a":[{"value":"first"}],"task-b":[{"value":"second"}]}}`))
	payload, err := resumePayload(answersOf(pending))
	if err != nil {
		t.Fatal(err)
	}
	if rendered, _ := serdeJSONCompact(payload); rendered != `{"task-a":"first","task-b":"second"}` {
		t.Fatalf("got %s", rendered)
	}
}

func TestTypeScriptAndPythonToolReviewsHaveTheSameChoices(t *testing.T) {
	typescript := chatJSON(t, `{
		"actionRequests":[{"name":"send","args":{"to":"test"}}],
		"reviewConfigs":[{"actionName":"send","allowedDecisions":["approve","edit"]}]}`)
	python := chatJSON(t, `{
		"action_requests":[{"name":"send","args":{"to":"test"}}],
		"review_configs":[{"action_name":"send","allowed_decisions":["approve","edit"]}]}`)
	fromTypeScript, present, err := toolActions(typescript)
	if err != nil || !present {
		t.Fatalf("got %v, %v", present, err)
	}
	fromPython, present, err := toolActions(python)
	if err != nil || !present || !reflect.DeepEqual(fromTypeScript, fromPython) {
		t.Fatalf("got %+v and %+v", fromTypeScript, fromPython)
	}
	for _, request := range []any{typescript, python} {
		if got, err := reviewChoices(request, "send"); err != nil || !reflect.DeepEqual(got, []string{"approve"}) {
			t.Fatalf("got %v, %v", got, err)
		}
	}
	if _, present, err := toolActions("A free-form question"); err != nil || present {
		t.Fatalf("got %v, %v", present, err)
	}
	if _, _, err := toolActions(chatJSON(t, `{"actionRequests":"malformed"}`)); err == nil {
		t.Fatal("malformed action requests were accepted")
	}
}

func TestResumeCommandQuotesShellMetacharactersAndLeadingDashPath(t *testing.T) {
	dangerous := "someone's $(command); `command`"
	quoted := `'someone'\''s $(command); ` + "`command`'"
	if runtime.GOOS == "windows" {
		quoted = "'someone''s $(command); `command`'"
	}
	if got := chatShellQuote(dangerous); got != quoted {
		t.Fatalf("got %q", got)
	}
	server := newAgentServer("http://localhost:3030", dangerous)
	command := chatResumeCommand(ChatOptions{Path: "-agent"}, chatTarget{apiURL: "http://localhost:3030"}, server, chatTestThread)
	if !strings.Contains(command, "--assistant "+quoted) || !strings.HasSuffix(command, " -- '-agent'") {
		t.Fatalf("got %q", command)
	}
}

func TestMissingThreadIsNotRecreated(t *testing.T) {
	server, recorded := newChatTestServer(t, chatTestResponse{404, `{"detail":"Thread not found"}`})
	thread := chatTestThread
	_, err := server.ensureThread(context.Background(), &thread)
	if err == nil || err.Error() != "Thread not found (HTTP 404)" {
		t.Fatalf("got %v", err)
	}
	want := []chatTestRequest{{line: "GET /threads/" + chatTestThread}}
	if got := recorded.seen(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestThreadMustBeAUUID(t *testing.T) {
	server, recorded := newChatTestServer(t)
	thread := " nope "
	_, err := server.ensureThread(context.Background(), &thread)
	if err == nil || err.Error() != `--thread must be a UUID (got "nope")` {
		t.Fatalf("got %v", err)
	}
	if got := len(recorded.seen()); got != 0 {
		t.Fatalf("saw %d requests", got)
	}
}

func TestStateReadFailureDoesNotAcceptInputOrStartARun(t *testing.T) {
	server, recorded := newChatTestServer(t, chatTestResponse{500, `{"detail":"Unavailable"}`})
	thread := chatTestThread
	err := chatLoop(context.Background(), server, &thread, pendingInterruptFlag(), io.Discard,
		func() (string, bool, error) {
			t.Fatal("state must be loaded before input")
			return "", false, nil
		},
		noReview(t), noFailure(t),
	)
	if err == nil {
		t.Fatal("a failed state read was accepted")
	}
	if got := len(recorded.seen()); got != 1 {
		t.Fatalf("saw %d requests", got)
	}
}

func TestFreshTurnCanInterruptThenResumeOnTheSameThread(t *testing.T) {
	server, recorded := newChatTestServer(t,
		chatOK(`{"values":null,"tasks":[]}`),
		chatOK(`{"values":{"messages":[]}}`),
		chatOK("event: values\ndata: {\"__interrupt__\":[{\"id\":\"review\",\"value\":\"Proceed?\"}]}\n\n"),
		chatOK(`{"values":{"messages":[],"__interrupt__":[{"id":"review","value":"Proceed?"}]}}`),
		chatOK(chatPendingState),
		chatOK("event: values\ndata: {\"messages\":[]}\n\nevent: end\ndata: null\n\n"),
	)
	reviewed := false
	messages := []string{"hello"}
	thread := chatTestThread
	err := chatLoop(context.Background(), server, &thread, pendingInterruptFlag(), io.Discard,
		func() (string, bool, error) {
			if len(messages) == 0 {
				if !reviewed {
					t.Fatal("asked for a second message before the review")
				}
				return "", false, nil
			}
			message := messages[0]
			messages = messages[1:]
			return message, true, nil
		},
		func(pending []pendingInterrupt) (any, bool, error) {
			if pending[0].value != "Proceed?" {
				t.Fatalf("got %+v", pending)
			}
			reviewed = true
			return "yes", true, nil
		},
		noFailure(t),
	)
	if err != nil {
		t.Fatal(err)
	}
	requests := recorded.seen()
	if len(requests) != 6 {
		t.Fatalf("saw %d requests", len(requests))
	}
	if requests[2].line != "POST /threads/"+chatTestThread+"/runs/stream" || requests[5].line != requests[2].line {
		t.Fatalf("got %q and %q", requests[2].line, requests[5].line)
	}
	if got := bodyField(t, requests[2].body, "input"); !reflect.DeepEqual(got, chatJSON(t, `{"messages":[{"role":"human","content":"hello"}]}`)) {
		t.Fatalf("got %+v", got)
	}
	if got := bodyField(t, requests[5].body, "command"); !reflect.DeepEqual(got, chatJSON(t, `{"resume":"yes"}`)) {
		t.Fatalf("got %+v", got)
	}
	if got := bodyField(t, requests[5].body, "assistant_id"); got != "test-agent" {
		t.Fatalf("got %+v", got)
	}
	if got := bodyField(t, requests[5].body, "stream_mode"); !reflect.DeepEqual(got, []any{"messages-tuple", "values"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestConcurrentInterruptsSendAnswersUnderTheOriginalKeys(t *testing.T) {
	state := `{"values":{"messages":[],"__interrupt__":{
		"task-a":[{"value":"first"}],
		"task-b":[{"id":"interrupt-b","value":"second"}]}}}`
	server, recorded := newChatTestServer(t, chatOK(state), chatOK(state), chatOK("event: values\ndata: {\"messages\":[]}\n\n"))
	thread := chatTestThread
	err := chatLoop(context.Background(), server, &thread, pendingInterruptFlag(), io.Discard,
		func() (string, bool, error) { return "", false, nil },
		func(pending []pendingInterrupt) (any, bool, error) {
			payload, err := resumePayload(answersOf(pending))
			return payload, err == nil, err
		},
		noFailure(t),
	)
	if err != nil {
		t.Fatal(err)
	}
	requests := recorded.seen()
	if len(requests) != 3 {
		t.Fatalf("saw %d requests", len(requests))
	}
	resume := bodyField(t, bodyField(t, requests[2].body, "command"), "resume")
	if rendered, _ := serdeJSONCompact(resume); rendered != `{"task-a":"first","interrupt-b":"second"}` {
		t.Fatalf("got %s", rendered)
	}
}

func TestFailedPreRunSnapshotDoesNotStartARun(t *testing.T) {
	server, recorded := newChatTestServer(t, chatTestResponse{500, `{"detail":"Unavailable"}`})
	_, err := streamChatTurn(context.Background(), server, chatTestThread, orderedObjectOf("input", NewOrderedObject()), pendingInterruptFlag(), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "Unavailable") {
		t.Fatalf("got %v", err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 500 {
		t.Fatalf("got %v", err)
	}
	want := []chatTestRequest{{line: "GET /threads/" + chatTestThread + "/state"}}
	if got := recorded.seen(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestFailedRunIsReportedAndTheSessionContinues(t *testing.T) {
	message := "Missing credentials. Please pass an `apiKey`, or set the `OPENAI_API_KEY` environment variable."
	server, recorded := newChatTestServer(t,
		chatOK(`{"values":null,"tasks":[]}`),
		chatOK(`{"values":{"messages":[]}}`),
		chatOK("event: error\ndata: {\"error\":\"Error\",\"message\":\""+message+"\"}\n\n"),
		chatOK(`{"values":{"messages":[]},"tasks":[]}`),
	)
	var failures []string
	messages := []string{"hello"}
	thread := chatTestThread
	err := chatLoop(context.Background(), server, &thread, pendingInterruptFlag(), io.Discard,
		func() (string, bool, error) {
			if len(messages) == 0 {
				return "", false, nil
			}
			next := messages[0]
			messages = messages[1:]
			return next, true, nil
		},
		noReview(t),
		func(failure string) error {
			failures = append(failures, failure)
			return nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(failures, []string{message}) {
		t.Fatalf("got %q", failures)
	}
	if got := len(recorded.seen()); got != 4 {
		t.Fatalf("saw %d requests", got)
	}
}

func TestRunErrorMessageKeepsPlainTextErrors(t *testing.T) {
	if got := runErrorMessage("boom\x1b[2J"); got != "boom[2J" {
		t.Fatalf("got %q", got)
	}
	if got := runErrorMessage(`"just text"`); got != "just text" {
		t.Fatalf("got %q", got)
	}
	if got := runErrorMessage(`{"error":"Error"}`); got != `{"error":"Error"}` {
		t.Fatalf("got %q", got)
	}
}

func TestRunErrorMessageNamesTheTypeWhenTheMessageIsRedacted(t *testing.T) {
	raw := `{"error":"OpenAIAuthenticationError","message":"An internal error occurred"}`
	if got := runErrorMessage(raw); got != "OpenAIAuthenticationError: An internal error occurred" {
		t.Fatalf("got %q", got)
	}
}

func TestRunFailureHintNamesTheKeyTheFailureMentions(t *testing.T) {
	hint := runFailureHint("set the `OPENAI_API_KEY` environment variable", "", "/work/my-agent/.env", "and `mda dev` reloads it on save.")
	if want := "Add `OPENAI_API_KEY=...` to /work/my-agent/.env, and `mda dev` reloads it on save."; hint != want {
		t.Fatalf("got %q", hint)
	}
}

func TestRunFailureHintPointsAnAuthenticationFailureAtTheModelKey(t *testing.T) {
	hint := runFailureHint("OpenAIAuthenticationError: An internal error occurred", "OPENAI_API_KEY", ".env", "then restart `mda chat`.")
	if want := "Set a valid `OPENAI_API_KEY` in .env, then restart `mda chat`."; hint != want {
		t.Fatalf("got %q", hint)
	}
}

func TestRunFailureHintIgnoresUnrelatedFailures(t *testing.T) {
	if hint := runFailureHint("MY_OPENAI_API_KEY_FILE is unreadable", "OPENAI_API_KEY", ".env", ""); hint != "" {
		t.Fatalf("got %q", hint)
	}
}

// chatTestTerminal reads answers from input, as a pipe would supply them.
func chatTestTerminal(input string) (*Terminal, *bytes.Buffer) {
	var out bytes.Buffer
	return &Terminal{Stdin: strings.NewReader(input), Stderr: &out}, &out
}

func TestMessagePromptSkipsBlankLinesAndEndsWithItsInput(t *testing.T) {
	term, out := chatTestTerminal("\n  hello there  \n")
	text, more, err := chatPromptMessage(term, pendingInterruptFlag())
	if err != nil || !more || text != "hello there" {
		t.Fatalf("got %q, %v, %v", text, more, err)
	}
	if want := "❯ \nType a message first\n\n❯   hello there  \n\n"; out.String() != want {
		t.Fatalf("got %q", out.String())
	}
	_, more, err = chatPromptMessage(term, pendingInterruptFlag())
	if err != nil || more {
		t.Fatalf("got %v, %v", more, err)
	}
	if !strings.HasSuffix(out.String(), "❯ \nOperation cancelled.\n\n") {
		t.Fatalf("got %q", out.String())
	}
}

func TestCtrlCLeavesAPromptThatIsWaitingForALine(t *testing.T) {
	reader, writer := io.Pipe()
	defer writer.Close()
	done := make(chan struct{})
	term := interruptibleTerminal(&Terminal{Stdin: reader, Stderr: io.Discard, StdinIsTerminal: true}, done)
	close(done)
	_, more, err := chatPromptMessage(term, pendingInterruptFlag())
	if err != nil || more {
		t.Fatalf("got %v, %v", more, err)
	}
	if _, answered, err := chatReadText(term, "Your reply", false); err != nil || answered {
		t.Fatalf("got %v, %v", answered, err)
	}
}

func TestInterruptibleReaderPassesLinesThrough(t *testing.T) {
	term := interruptibleTerminal(&Terminal{Stdin: strings.NewReader("one\ntwo"), Stderr: io.Discard, StdinIsTerminal: true}, make(chan struct{}))
	for _, want := range []string{"one", "two"} {
		if got, err := term.readLine(); err != nil || got != want {
			t.Fatalf("got %q, %v", got, err)
		}
	}
	if _, err := term.readLine(); !IsCancellation(err) {
		t.Fatalf("got %v", err)
	}
}

func resumeFor(t *testing.T, input, interrupts string) (string, bool, string) {
	t.Helper()
	term, out := chatTestTerminal(input)
	payload, answered, err := chatPromptResume(term, parseInterrupts(chatJSON(t, interrupts), nil))
	if err != nil {
		t.Fatal(err)
	}
	if !answered {
		return "", false, out.String()
	}
	rendered, err := serdeJSONCompact(payload)
	if err != nil {
		t.Fatal(err)
	}
	return rendered, true, out.String()
}

func TestToolApprovalAnswersAreTheDecisionObjectsTheSchemaAccepts(t *testing.T) {
	schema := `{"oneOf":[
		{"properties":{"type":{"const":"approve"}}},{"properties":{"type":{"const":"edit"}}},
		{"properties":{"type":{"const":"reject"}}},{"properties":{"type":{"const":"respond"}}}]}`
	interrupt := `[{"id":"i1","value":{"type":"tool_approval","name":"send","args":{"to":"bob","n":1.50}},"response_schema":` + schema + `}]`
	for input, want := range map[string]string{
		"\n":                        `{"type":"approve"}`,
		"1\n":                       `{"type":"approve"}`,
		"2\n\n":                     `{"type":"edit","edited_action":{"name":"send","args":{"to":"bob","n":1.5}}}`,
		"2\nnope\n[1]\n{\"a\":1}\n": `{"type":"edit","edited_action":{"name":"send","args":{"a":1}}}`,
		"3\n\n":                     `{"type":"reject"}`,
		"3\n  not now \n":           `{"type":"reject","message":"not now"}`,
		"4\n\ndone\n":               `{"type":"respond","message":"done"}`,
	} {
		got, answered, shown := resumeFor(t, input, interrupt)
		if !answered || got != want {
			t.Errorf("%q: got %s, want %s\n%s", input, got, want, shown)
		}
	}
	// Closing the prompt backs out instead of answering.
	for _, input := range []string{"", "2\n", "3\n", "4\n"} {
		if got, answered, _ := resumeFor(t, input, interrupt); answered {
			t.Errorf("%q: answered %s", input, got)
		}
	}
	_, _, shown := resumeFor(t, "2\nnope\n{}\n", interrupt)
	for _, want := range []string{
		"Allow it?\n  1. Approve (run the tool as proposed)\n  2. Edit (change the arguments, then run it)\n" +
			"  3. Reject (skip it and tell the agent why)\n  4. Respond (answer for the tool instead of running it)\nChoose 1-4 [1]: ",
		`New arguments as JSON [{"to":"bob","n":1.5}]: `,
		"Enter a JSON object, like {\"to\": \"bob\"}\n",
	} {
		if !strings.Contains(shown, want) {
			t.Errorf("missing %q in:\n%s", want, shown)
		}
	}
	term, _ := chatTestTerminal("")
	_, _, err := chatPromptResume(term, parseInterrupts(chatJSON(t, `[{"value":{"type":"tool_approval","name":"send"}}]`), nil))
	if err == nil || err.Error() != "mda chat can't answer this tool approval. Answer it in Studio." {
		t.Fatalf("got %v", err)
	}
}

func TestBatchedToolReviewResumesWithOneDecisionPerAction(t *testing.T) {
	interrupt := `[{"id":"i1","value":{
		"action_requests":[{"name":"send","args":{"to":"bob"}},{"name":"remove","args":{}}],
		"review_configs":[{"action_name":"send","allowed_decisions":["approve","reject"]},{"action_name":"remove","allowed_decisions":["reject"]}]}}]`
	got, answered, shown := resumeFor(t, "2\n\n", interrupt)
	if !answered || got != `{"decisions":[{"type":"reject"},{"type":"reject"}]}` {
		t.Fatalf("got %s\n%s", got, shown)
	}
	if !strings.Contains(shown, "  1. Approve (run the tool as proposed)\n  2. Reject (skip it and let the agent continue)\n") {
		t.Fatalf("got:\n%s", shown)
	}
	if got, answered, _ := resumeFor(t, "1\n", interrupt); answered {
		t.Fatalf("answered %s", got)
	}
}

func TestFreeFormInterruptsResumeWithTheReply(t *testing.T) {
	got, answered, shown := resumeFor(t, " yes \n", `[{"id":"i1","value":"Proceed?"}]`)
	if !answered || got != `"yes"` {
		t.Fatalf("got %s", got)
	}
	if !strings.Contains(shown, "│  Proceed?") || !strings.Contains(shown, "Your reply: ") {
		t.Fatalf("got:\n%s", shown)
	}
	got, answered, _ = resumeFor(t, "one\ntwo\n", `[{"id":"a","value":"first?"},{"id":"b","value":{"q":2}}]`)
	if !answered || got != `{"a":"one","b":"two"}` {
		t.Fatalf("got %s", got)
	}
}

func chatProject(t *testing.T, model string) string {
	t.Helper()
	dir := t.TempDir()
	agent := "import { defineDeepAgent } from \"managed-deepagents\";\n\nexport const agent = defineDeepAgent({\n  name: \"my-agent\",\n  model: \"" + model + "\",\n});\n"
	writeTestFile(t, dir, "agent.ts", agent)
	return dir
}

// runChatSession runs a whole chat against backend, with input as its stdin.
func runChatSession(t *testing.T, opts ChatOptions, input string) (string, error) {
	t.Helper()
	t.Setenv("NO_COLOR", "1")
	term, out := chatTestTerminal(input)
	opts.Terminal = term
	err := RunChat(context.Background(), opts)
	return out.String(), err
}

func chatBackend(t *testing.T) *httptest.Server {
	t.Helper()
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/ok":
			_, _ = io.WriteString(w, `{"ok":true}`)
		case r.URL.Path == "/threads":
			_, _ = io.WriteString(w, `{"thread_id":"`+chatTestThread+`"}`)
		case strings.HasSuffix(r.URL.Path, "/state"):
			_, _ = io.WriteString(w, `{"values":{"messages":[]},"tasks":[]}`)
		case strings.HasSuffix(r.URL.Path, "/runs/stream"):
			_, _ = io.WriteString(w, "event: messages\ndata: [{\"type\":\"AIMessageChunk\",\"content\":\"Hi!\"},{}]\n\nevent: values\ndata: {\"messages\":[]}\n\n")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(backend.Close)
	return backend
}

func TestChatSessionAgainstANamedServer(t *testing.T) {
	backend := chatBackend(t)
	dir := chatProject(t, "langsmith:openai/gpt-6-luna")
	shown, err := runChatSession(t, ChatOptions{Path: dir, URL: backend.URL + "/"}, "hello\n/exit\n")
	if err != nil {
		t.Fatal(err)
	}
	_, session, _ := strings.Cut(shown, "│\n")
	want := "◇  Connection\n│  Agent Server: " + backend.URL + "\n│  Assistant: my-agent\n│  \n" +
		"◇  Conversation\n│  Thread: " + chatTestThread + "\n└  Type a message, /new for a fresh thread, /exit to leave.\n\n" +
		"❯ hello\n\nHi!\n\n❯ /exit\n\n" +
		"Resume this conversation with mda chat --url " + chatShellQuote(backend.URL) + " --assistant 'my-agent' --thread '" + chatTestThread + "' -- " + chatShellQuote(dir) + "\n\n"
	if session != want {
		t.Fatalf("got:\n%s\nwant:\n%s", session, want)
	}
}

func TestChatSessionAttachesToTheStagedDevServer(t *testing.T) {
	backend := chatBackend(t)
	t.Setenv("OPENAI_API_KEY", "")
	dir := chatProject(t, "openai:gpt-6-luna")
	writeTestFile(t, dir, filepath.Join(".mda", "dev", ".env"), "MDA_PUBLIC_API_URL="+backend.URL+"\nMDA_ASSISTANT_ID=staged-agent\n")
	envFile := filepath.Join(dir, "staging.env")
	writeTestFile(t, dir, "staging.env", "X=1\n")
	shown, err := runChatSession(t, ChatOptions{Path: dir, EnvFile: envFile}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"▲  A dev server is already running at " + backend.URL + ", so --env-file " + envFile + " is not applied. Restart `mda dev --env-file …` to switch env files.\n",
		"▲  The agent model 'openai:gpt-6-luna' requires OPENAI_API_KEY in " + envFile + ". Add `OPENAI_API_KEY=...` to " + envFile + ", and `mda dev` reloads it on save. Messages fail until then.\n",
		"│  Assistant: staged-agent\n",
		"❯ \nOperation cancelled.\n\n",
		"Resume this conversation with mda chat --env-file " + chatShellQuote(envFile) + " --assistant 'staged-agent' --thread '" + chatTestThread + "' -- " + chatShellQuote(dir) + "\n\n",
	} {
		if !strings.Contains(shown, want) {
			t.Errorf("missing %q in:\n%s", want, shown)
		}
	}
}

// With no dev server up, chat starts one; a project whose runtime is not
// installed fails with that reason rather than a pointer at `mda dev`.
func TestChatSessionWithoutADevServerStartsOne(t *testing.T) {
	dir := chatProject(t, "openai:gpt-6-luna")
	url := closedLocalURL(t)
	writeTestFile(t, dir, filepath.Join(".mda", "dev", ".env"), "MDA_PUBLIC_API_URL="+url+"\n")
	server, err := FindChatDevServer(context.Background(), dir)
	if err != nil || server.Up || server.APIURL != url {
		t.Fatalf("got %+v, %v", server, err)
	}
	shown, err := runChatSession(t, ChatOptions{Path: dir}, "")
	if err == nil || !strings.Contains(err.Error(), "managed-deepagents is not installed for ") {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(shown, "No local dev server is running — starting one for this session") {
		t.Errorf("missing the starting line in:\n%s", shown)
	}
}

// The termination handler stays installed until the session ends, not just
// while a dev server starts: a SIGTERM or SIGHUP in the middle of the
// conversation has to take the server chat started down with it.
func TestChatKeepsTheTerminationHandlerForTheWholeSession(t *testing.T) {
	var installed, stopped atomic.Int32
	original := chatInstallTermination
	chatInstallTermination = func() func() {
		installed.Add(1)
		return func() { stopped.Add(1) }
	}
	t.Cleanup(func() { chatInstallTermination = original })

	var turns, unprotected atomic.Int32
	inner := chatBackend(t)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/runs/stream") {
			turns.Add(1)
			if installed.Load() != 1 || stopped.Load() != 0 {
				unprotected.Add(1)
			}
		}
		inner.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(backend.Close)

	dir := chatProject(t, "langsmith:openai/gpt-6-luna")
	if _, err := runChatSession(t, ChatOptions{Path: dir, URL: backend.URL}, "hello\n/exit\n"); err != nil {
		t.Fatal(err)
	}
	if turns.Load() != 1 {
		t.Fatalf("the session ran %d turns, want 1", turns.Load())
	}
	if unprotected.Load() != 0 {
		t.Error("a turn ran without the termination handler installed")
	}
	if installed.Load() != 1 || stopped.Load() != 1 {
		t.Errorf("installed %d times and stopped %d times, want once each", installed.Load(), stopped.Load())
	}
}
