package traceopenai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/langchain-ai/langsmith-go/instrumentation"
)

// fakeTransport returns a canned response, capturing the request for inspection.
type fakeTransport struct {
	body []byte
}

func (t *fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(bytes.NewReader(t.body)),
		Header:     make(http.Header),
		Request:    req,
	}, nil
}

// hasEvent reports whether any exported span contains an event with the given name.
func hasEvent(spans tracetest.SpanStubs, name string) bool {
	for _, s := range spans {
		for _, e := range s.Events {
			if e.Name == name {
				return true
			}
		}
	}
	return false
}

func newTracedClient(t *testing.T, body []byte) (*http.Client, *tracetest.InMemoryExporter) {
	t.Helper()
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	client := WrapClient(&http.Client{Transport: &fakeTransport{body: body}}, WithTracerProvider(tp))
	return client, exporter
}

// doStreamingChat sends a chat-completions stream request through client and
// drains the response body so the SSE chunks flow through the wrapper.
func doStreamingChat(t *testing.T, client *http.Client) {
	t.Helper()
	body := `{"model":"gpt-4","messages":[{"role":"user","content":"hello"}],"stream":true}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		"https://api.openai.com/v1/chat/completions", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func TestRoundTrip_StreamingEmitsNewTokenOnFirstContentDelta(t *testing.T) {
	// The role chunk is preamble — it must NOT trip new_token. Only the
	// content chunk that follows should.
	sse := "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n" +
		"data: [DONE]\n\n"
	client, exporter := newTracedClient(t, []byte(sse))
	doStreamingChat(t, client)

	if !hasEvent(exporter.GetSpans(), "new_token") {
		t.Fatalf("expected new_token event, got %v", exporter.GetSpans())
	}
}

func TestRoundTrip_StreamingEmitsNewTokenOnToolCallDelta(t *testing.T) {
	// A stream that only ever emits tool_calls (no text content) must still
	// register first-token time.
	sse := "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c\",\"function\":{\"name\":\"x\"}}]}}]}\n\n" +
		"data: [DONE]\n\n"
	client, exporter := newTracedClient(t, []byte(sse))
	doStreamingChat(t, client)

	if !hasEvent(exporter.GetSpans(), "new_token") {
		t.Fatalf("expected new_token event for tool_calls delta, got %v", exporter.GetSpans())
	}
}

func TestRoundTrip_StreamingPreambleOnlyDoesNotEmitNewToken(t *testing.T) {
	// Stream that contains only the role preamble and then ends — there's no
	// content, so new_token must NOT be emitted.
	sse := "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n" +
		"data: [DONE]\n\n"
	client, exporter := newTracedClient(t, []byte(sse))
	doStreamingChat(t, client)

	if hasEvent(exporter.GetSpans(), "new_token") {
		t.Errorf("preamble-only stream should not emit new_token, got %v", exporter.GetSpans())
	}
}

func TestRoundTrip_NonStreamingDoesNotEmitNewTokenEvent(t *testing.T) {
	resp := `{"choices":[{"message":{"role":"assistant","content":"hi"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`
	client, exporter := newTracedClient(t, []byte(resp))

	body := `{"model":"gpt-4","messages":[{"role":"user","content":"hello"}]}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		"https://api.openai.com/v1/chat/completions", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	httpResp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(httpResp.Body); err != nil {
		t.Fatal(err)
	}
	httpResp.Body.Close()

	if hasEvent(exporter.GetSpans(), "new_token") {
		t.Errorf("non-streaming span should not record a new_token event")
	}
}

// errStatusTransport returns a non-streaming JSON error body with a 429.
type errStatusTransport struct{ body []byte }

func (e *errStatusTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusTooManyRequests,
		Body:       io.NopCloser(bytes.NewReader(e.body)),
		Header:     make(http.Header),
		Request:    req,
	}, nil
}

// A streamed HTTP error body is still parsed, so content capture must keep any
// completion found in it off the span.
func TestRoundTrip_StreamingHTTPErrorWithoutContent(t *testing.T) {
	sse := `data: {"choices":[{"index":0,"delta":{"content":"secret answer"}}]}` + "\n\ndata: [DONE]\n\n"
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	client := WrapClient(&http.Client{Transport: &errStatusTransport{body: []byte(sse)}}, WithTracerProvider(tp), WithoutContent())

	body := `{"model":"gpt-4","messages":[{"role":"user","content":"secret question"}],"stream":true}`
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost,
		"https://api.openai.com/v1/chat/completions", strings.NewReader(body))
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	spans := exporter.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want 1", len(spans))
	}
	for _, attr := range spans[0].Attributes {
		if attr.Key == "gen_ai.prompt" || attr.Key == "gen_ai.completion" {
			t.Errorf("%s recorded without content capture", attr.Key)
		}
	}
}

func TestRoundTrip_StreamingHTTPErrorDoesNotEmitNewToken(t *testing.T) {
	// stream=true but the API returns an error JSON body — first-token time is
	// undefined and we must not record one.
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	client := WrapClient(&http.Client{
		Transport: &errStatusTransport{body: []byte(`{"error":{"message":"rate limited"}}`)},
	}, WithTracerProvider(tp))

	body := `{"model":"gpt-4","messages":[{"role":"user","content":"hello"}],"stream":true}`
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost,
		"https://api.openai.com/v1/chat/completions", strings.NewReader(body))
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if hasEvent(exporter.GetSpans(), "new_token") {
		t.Errorf("streamed HTTP error should not emit new_token, got %v", exporter.GetSpans())
	}
}

func TestRoundTrip_ResponsesAPIStreamingFirstTextDelta(t *testing.T) {
	// Responses API: lifecycle envelopes (response.created, output_item.added)
	// arrive before the first text delta. Only the delta should register.
	sse := "data: {\"type\":\"response.created\",\"response\":{}}\n\n" +
		"data: {\"type\":\"response.in_progress\",\"response\":{}}\n\n" +
		"data: {\"type\":\"response.output_item.added\",\"item\":{}}\n\n" +
		"data: {\"type\":\"response.output_text.delta\",\"delta\":\"Hi\"}\n\n" +
		"data: {\"type\":\"response.completed\",\"response\":{\"output\":[{\"type\":\"message\",\"content\":[{\"type\":\"output_text\",\"text\":\"Hi\"}]}]}}\n\n"
	client, exporter := newTracedClient(t, []byte(sse))

	body := `{"model":"gpt-4o","input":"hi","stream":true}`
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost,
		"https://api.openai.com/v1/responses", strings.NewReader(body))
	resp, _ := client.Do(req)
	io.ReadAll(resp.Body)
	resp.Body.Close()

	if !hasEvent(exporter.GetSpans(), "new_token") {
		t.Errorf("expected new_token on response.output_text.delta, got %v", exporter.GetSpans())
	}
}

func TestRoundTrip_ResponsesAPIStreamingLifecycleOnlyDoesNotEmit(t *testing.T) {
	// Responses API stream that never produces a delta event must not emit
	// new_token even though many bytes flow through.
	sse := "data: {\"type\":\"response.created\",\"response\":{}}\n\n" +
		"data: {\"type\":\"response.in_progress\",\"response\":{}}\n\n" +
		"data: {\"type\":\"response.output_item.added\",\"item\":{}}\n\n" +
		"data: {\"type\":\"response.completed\",\"response\":{\"output\":[]}}\n\n"
	client, exporter := newTracedClient(t, []byte(sse))

	body := `{"model":"gpt-4o","input":"hi","stream":true}`
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost,
		"https://api.openai.com/v1/responses", strings.NewReader(body))
	resp, _ := client.Do(req)
	io.ReadAll(resp.Body)
	resp.Body.Close()

	if hasEvent(exporter.GetSpans(), "new_token") {
		t.Errorf("lifecycle-only Responses stream should not emit new_token")
	}
}

func TestRoundTrip_ResponsesAPIStreamingCompleteIsNotError(t *testing.T) {
	// A Responses API stream that ends with response.completed must NOT be
	// marked as an incomplete/cancelled stream — it completed normally.
	sse := "data: {\"type\":\"response.created\",\"response\":{}}\n\n" +
		"data: {\"type\":\"response.output_text.delta\",\"delta\":\"Hi\"}\n\n" +
		"data: {\"type\":\"response.completed\",\"response\":{\"output\":[{\"type\":\"message\",\"content\":[{\"type\":\"output_text\",\"text\":\"Hi\"}]}],\"usage\":{\"input_tokens\":2,\"output_tokens\":1}}}\n\n"
	client, exporter := newTracedClient(t, []byte(sse))

	body := `{"model":"gpt-4o","input":"hi","stream":true}`
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost,
		"https://api.openai.com/v1/responses", strings.NewReader(body))
	resp, _ := client.Do(req)
	io.ReadAll(resp.Body)
	resp.Body.Close()

	spans := exporter.GetSpans()
	if len(spans) == 0 {
		t.Fatal("expected at least one span")
	}
	for _, s := range spans {
		if s.Status.Code == codes.Error {
			t.Errorf("span %q should not be errored, got status %v", s.Name, s.Status)
		}
	}
}

func TestRoundTrip_ResponsesCompactAPINonStreamingCompaction(t *testing.T) {
	responseBody := `{
		"object": "response.compaction",
		"output": [
			{
				"type": "message",
				"role": "user",
				"content": [{"type": "input_text", "text": "Create a simple landing page for a dog petting cafe."}]
			},
			{"type": "compaction", "encrypted_content": "gAAAAABencrypted"}
		],
		"usage": {"input_tokens": 139, "output_tokens": 438, "total_tokens": 577}
	}`
	client, exporter := newTracedClient(t, []byte(responseBody))

	body := `{"model":"gpt-5.1-codex-max","input":[{"role":"user","content":"Create a page"}]}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		"https://api.openai.com/v1/responses/compact", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	spans := exporter.GetSpans()
	if len(spans) == 0 {
		t.Fatal("expected at least one span")
	}
	span := spans[0]
	if span.Name != "openai.responses.compact" {
		t.Errorf("span name = %q, want openai.responses.compact", span.Name)
	}
	if span.Status.Code == codes.Error {
		t.Errorf("span %q should not be errored, got status %v", span.Name, span.Status)
	}

	var completion string
	for _, attr := range span.Attributes {
		if string(attr.Key) == "gen_ai.completion" {
			completion = attr.Value.AsString()
		}
	}
	wantCompletion := `{"messages":[{"content":"Create a simple landing page for a dog petting cafe.","role":"user"}]}`
	if completion != wantCompletion {
		t.Errorf("gen_ai.completion mismatch:\n got: %s\nwant: %s", completion, wantCompletion)
	}
}

func TestRoundTrip_ResponsesAPIStreamingIncompleteIsError(t *testing.T) {
	// A Responses API stream that ends WITHOUT response.completed should be
	// flagged as incomplete (e.g. cancelled or network failure).
	sse := "data: {\"type\":\"response.created\",\"response\":{}}\n\n" +
		"data: {\"type\":\"response.output_text.delta\",\"delta\":\"Hi\"}\n\n"
	client, exporter := newTracedClient(t, []byte(sse))

	body := `{"model":"gpt-4o","input":"hi","stream":true}`
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost,
		"https://api.openai.com/v1/responses", strings.NewReader(body))
	resp, _ := client.Do(req)
	io.ReadAll(resp.Body)
	resp.Body.Close()

	spans := exporter.GetSpans()
	if len(spans) == 0 {
		t.Fatal("expected at least one span")
	}
	found := false
	for _, s := range spans {
		if s.Status.Code == codes.Error {
			found = true
		}
	}
	if !found {
		t.Error("incomplete Responses stream should have error status")
	}
}

func TestIsFirstContentChat(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{"role preamble", `{"choices":[{"delta":{"role":"assistant"}}]}`, false},
		{"empty content", `{"choices":[{"delta":{"content":""}}]}`, false},
		{"content delta", `{"choices":[{"delta":{"content":"hi"}}]}`, true},
		{"tool_calls delta", `{"choices":[{"delta":{"tool_calls":[{"id":"x"}]}}]}`, true},
		{"legacy text", `{"choices":[{"text":"hi"}]}`, true},
		{"no choices", `{"id":"x"}`, false},
		{"empty choices", `{"choices":[]}`, false},
		{"n>1 content on second choice", `{"choices":[{"index":0,"delta":{"role":"assistant"}},{"index":1,"delta":{"content":"hi"}}]}`, true},
		{"n>1 all preamble", `{"choices":[{"index":0,"delta":{"role":"assistant"}},{"index":1,"delta":{"role":"assistant"}}]}`, false},
	}
	for _, tt := range tests {
		var c map[string]any
		_ = json.Unmarshal([]byte(tt.body), &c)
		if got := isFirstContentChat(c); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestIsFirstContentResponses(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{"created lifecycle", `{"type":"response.created"}`, false},
		{"in_progress", `{"type":"response.in_progress"}`, false},
		{"output_item.added", `{"type":"response.output_item.added"}`, false},
		{"output_text.delta", `{"type":"response.output_text.delta","delta":"hi"}`, true},
		{"function_call_arguments.delta", `{"type":"response.function_call_arguments.delta"}`, true},
		{"reasoning_summary_text.delta", `{"type":"response.reasoning_summary_text.delta"}`, true},
		{"completed lifecycle", `{"type":"response.completed"}`, false},
	}
	for _, tt := range tests {
		var c map[string]any
		_ = json.Unmarshal([]byte(tt.body), &c)
		if got := isFirstContentResponses(c); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestIsOpenAIEndpoint(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"/v1/chat/completions", true},
		{"/v1/completions", true},
		{"/v1/embeddings", true},
		{"/v1/responses", true},
		{"/v1/responses/compact", true},
		{"/openai/deployments/gpt-4/chat/completions", true},
		{"/v1/models", false},
		{"/v1/files", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := isOpenAIEndpoint(tt.path); got != tt.want {
			t.Errorf("isOpenAIEndpoint(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestGetSpanName(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"/v1/chat/completions", "openai.chat.completion"},
		{"/v1/completions", "openai.completion"},
		{"/v1/embeddings", "openai.embedding"},
		{"/v1/responses", "openai.responses"},
		{"/v1/responses/compact", "openai.responses.compact"},
		{"/v1/models", "openai.request"},
	}
	for _, tt := range tests {
		if got := getSpanName(tt.path); got != tt.want {
			t.Errorf("getSpanName(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestGetOperationName(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"/v1/chat/completions", "chat"},
		{"/v1/completions", "completion"},
		{"/v1/embeddings", "embedding"},
		{"/v1/responses", "responses"},
		{"/v1/responses/compact", "responses.compact"},
		{"/v1/models", "request"},
	}
	for _, tt := range tests {
		if got := getOperationName(tt.path); got != tt.want {
			t.Errorf("getOperationName(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestParseRequestBody_ChatCompletion(t *testing.T) {
	body := `{"model":"gpt-4","messages":[{"role":"user","content":"hello"}],"stream":true}`
	fields := parseRequestBody([]byte(body), false)

	if fields.model != "gpt-4" {
		t.Errorf("model = %q, want gpt-4", fields.model)
	}
	if !fields.streaming {
		t.Error("expected streaming=true")
	}
	if fields.inputMessages == "" {
		t.Fatal("expected non-empty inputMessages")
	}
	if !strings.Contains(fields.inputMessages, "hello") {
		t.Errorf("inputMessages should contain 'hello': %s", fields.inputMessages)
	}
}

func TestParseRequestBody_ResponsesAPI(t *testing.T) {
	body := `{"model":"gpt-4","input":"What is Go?"}`
	fields := parseRequestBody([]byte(body), false)

	if fields.model != "gpt-4" {
		t.Errorf("model = %q, want gpt-4", fields.model)
	}
	if fields.inputMessages == "" {
		t.Fatal("expected non-empty inputMessages")
	}
	if !strings.Contains(fields.inputMessages, "What is Go?") {
		t.Errorf("inputMessages should contain input text: %s", fields.inputMessages)
	}
}

func TestParseRequestBody_LegacyCompletion(t *testing.T) {
	body := `{"model":"text-davinci-003","prompt":"Once upon a time"}`
	fields := parseRequestBody([]byte(body), false)

	if fields.model != "text-davinci-003" {
		t.Errorf("model = %q, want text-davinci-003", fields.model)
	}
	if !strings.Contains(fields.inputMessages, "Once upon a time") {
		t.Errorf("inputMessages should contain prompt: %s", fields.inputMessages)
	}
}

func TestParseRequestBody_InvalidJSON(t *testing.T) {
	fields := parseRequestBody([]byte("not json"), false)
	if fields.model != "" || fields.streaming || fields.inputMessages != "" {
		t.Errorf("expected empty fields for invalid JSON, got %+v", fields)
	}
}

func TestMarshalMessages(t *testing.T) {
	msgs := []any{map[string]any{"role": "user", "content": "hi"}}
	result := marshalMessages(msgs)
	if result == "" {
		t.Fatal("expected non-empty result")
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(result), &parsed); err != nil {
		t.Fatalf("result is not valid JSON: %v", err)
	}
	if _, ok := parsed["messages"]; !ok {
		t.Error("expected 'messages' key in output")
	}
}

func TestExtractCompletionFromResponse_ChatCompletion(t *testing.T) {
	body := `{
		"choices": [{"message": {"role": "assistant", "content": "Hello!"}}],
		"usage": {"prompt_tokens": 10, "completion_tokens": 5}
	}`
	completion, usage := extractCompletionFromResponse([]byte(body), false)

	if !strings.Contains(completion, "Hello!") {
		t.Errorf("completion should contain 'Hello!': %s", completion)
	}
	if usage.InputTokens != 10 {
		t.Errorf("InputTokens = %d, want 10", usage.InputTokens)
	}
	if usage.OutputTokens != 5 {
		t.Errorf("OutputTokens = %d, want 5", usage.OutputTokens)
	}
}

func TestExtractCompletionFromResponse_WithToolCalls(t *testing.T) {
	body := `{
		"choices": [{"message": {"role": "assistant", "content": null, "tool_calls": [{"id": "call_1", "type": "function", "function": {"name": "get_weather", "arguments": "{\"city\":\"SF\"}"}}]}}],
		"usage": {"prompt_tokens": 15, "completion_tokens": 8}
	}`
	completion, usage := extractCompletionFromResponse([]byte(body), false)

	if !strings.Contains(completion, "get_weather") {
		t.Errorf("completion should contain tool call: %s", completion)
	}
	if usage.InputTokens != 15 {
		t.Errorf("InputTokens = %d, want 15", usage.InputTokens)
	}
}

func TestExtractCompletionFromResponse_LegacyCompletion(t *testing.T) {
	body := `{
		"choices": [{"text": "Once upon a time"}],
		"usage": {"prompt_tokens": 5, "completion_tokens": 4}
	}`
	completion, _ := extractCompletionFromResponse([]byte(body), false)

	if !strings.Contains(completion, "Once upon a time") {
		t.Errorf("completion should contain text: %s", completion)
	}
}

func TestExtractCompletionFromResponse_InvalidJSON(t *testing.T) {
	completion, usage := extractCompletionFromResponse([]byte("bad"), false)
	if completion != "" {
		t.Errorf("expected empty completion, got %q", completion)
	}
	if usage.InputTokens != 0 || usage.OutputTokens != 0 {
		t.Errorf("expected zero usage, got %+v", usage)
	}
}

func TestExtractStreamingCompletion_TextOnly(t *testing.T) {
	sse := "data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\" world\"}}]}\n" +
		"data: {\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2}}\n" +
		"data: [DONE]\n"
	completion, usage := extractStreamingCompletion([]byte(sse))

	if !strings.Contains(completion, "Hello world") {
		t.Errorf("completion should contain 'Hello world': %s", completion)
	}
	if usage.InputTokens != 5 {
		t.Errorf("InputTokens = %d, want 5", usage.InputTokens)
	}
	if usage.OutputTokens != 2 {
		t.Errorf("OutputTokens = %d, want 2", usage.OutputTokens)
	}
}

func TestExtractStreamingCompletion_WithToolCalls(t *testing.T) {
	sse := "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"get_weather\",\"arguments\":\"\"}}]}}]}\n" +
		"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"{\\\"city\\\"\"}}]}}]}\n" +
		"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\": \\\"SF\\\"}\"}}]}}]}\n" +
		"data: [DONE]\n"
	completion, _ := extractStreamingCompletion([]byte(sse))

	if !strings.Contains(completion, "get_weather") {
		t.Errorf("completion should contain function name: %s", completion)
	}
	if !strings.Contains(completion, "call_1") {
		t.Errorf("completion should contain call id: %s", completion)
	}
}

func TestExtractStreamingCompletion_Empty(t *testing.T) {
	completion, usage := extractStreamingCompletion([]byte(""))
	if completion != "" {
		t.Errorf("expected empty completion, got %q", completion)
	}
	if usage.InputTokens != 0 || usage.OutputTokens != 0 {
		t.Errorf("expected zero usage, got %+v", usage)
	}
}

func TestExtractResponsesCompletion(t *testing.T) {
	body := `{
		"output": [{"type": "message", "content": [{"type": "output_text", "text": "Hi there"}]}],
		"usage": {"input_tokens": 3, "output_tokens": 2}
	}`
	completion, usage, _ := extractResponsesCompletion([]byte(body), false)

	if !strings.Contains(completion, "Hi there") {
		t.Errorf("completion should contain 'Hi there': %s", completion)
	}
	if usage.InputTokens != 3 {
		t.Errorf("InputTokens = %d, want 3", usage.InputTokens)
	}
	if usage.OutputTokens != 2 {
		t.Errorf("OutputTokens = %d, want 2", usage.OutputTokens)
	}
}

func TestExtractResponsesCompletion_FunctionCall(t *testing.T) {
	body := `{
		"output": [{"type": "function_call", "name": "search", "arguments": "{\"q\":\"Go\"}", "call_id": "fc_1"}],
		"usage": {"input_tokens": 1, "output_tokens": 1}
	}`
	completion, _, _ := extractResponsesCompletion([]byte(body), false)

	if !strings.Contains(completion, "search") {
		t.Errorf("completion should contain function name: %s", completion)
	}
}

func TestExtractResponsesCompletion_Compaction(t *testing.T) {
	body := `{
		"object": "response.compaction",
		"output": [
			{
				"type": "message",
				"role": "user",
				"content": [{"type": "input_text", "text": "Create a simple landing page for a dog petting cafe."}]
			},
			{"type": "compaction", "encrypted_content": "gAAAAABencrypted"}
		],
		"usage": {
			"input_tokens": 139,
			"output_tokens": 438,
			"output_tokens_details": {"reasoning_tokens": 64},
			"total_tokens": 577
		}
	}`
	completion, usage, _ := extractResponsesCompletion([]byte(body), false)

	wantCompletion := `{"messages":[{"content":"Create a simple landing page for a dog petting cafe.","role":"user"}]}`
	if completion != wantCompletion {
		t.Errorf("completion mismatch:\n got: %s\nwant: %s", completion, wantCompletion)
	}
	want := usageInfo{
		InputTokens: 139, OutputTokens: 438, TotalTokens: 577, HasUsage: true,
		UsageMetadata: map[string]any{
			"input_tokens":         139,
			"output_tokens":        438,
			"total_tokens":         577,
			"output_token_details": map[string]any{"reasoning": 64},
		},
	}
	if !reflect.DeepEqual(usage, want) {
		t.Errorf("usage mismatch:\n got: %#v\nwant: %#v", usage, want)
	}
}

func TestExtractStreamingResponsesCompletion(t *testing.T) {
	// Responses API streams do not send [DONE]; the stream ends after the
	// response.completed event and the connection closes.
	sse := "data: {\"type\":\"response.created\"}\n" +
		"data: {\"type\":\"response.completed\",\"response\":{\"output\":[{\"type\":\"message\",\"content\":[{\"type\":\"output_text\",\"text\":\"done\"}]}],\"usage\":{\"input_tokens\":7,\"output_tokens\":3}}}\n"
	completion, usage, _ := extractStreamingResponsesCompletion([]byte(sse))

	if !strings.Contains(completion, "done") {
		t.Errorf("completion should contain 'done': %s", completion)
	}
	if usage.InputTokens != 7 {
		t.Errorf("InputTokens = %d, want 7", usage.InputTokens)
	}
}

func TestExtractStreamingResponsesCompletion_LargeCompletedEvent(t *testing.T) {
	sse := `data: {"type":"response.completed","response":{"output":[{"type":"message","content":[{"type":"output_text","text":"done"}],"payload":"` +
		strings.Repeat("x", 70*1024) +
		`"}],"usage":{"input_tokens":7,"output_tokens":3}}}
`
	completion, usage, _ := extractStreamingResponsesCompletion([]byte(sse))

	if !strings.Contains(completion, "done") {
		t.Errorf("completion should contain 'done': %s", completion)
	}
	if usage.InputTokens != 7 || usage.OutputTokens != 3 || !usage.HasUsage {
		t.Errorf("usage = %+v, want input 7 output 3", usage)
	}
}

func TestExtractStreamingResponsesCompletion_NoCompletedEvent(t *testing.T) {
	sse := "data: {\"type\":\"response.created\"}\n"
	completion, usage, _ := extractStreamingResponsesCompletion([]byte(sse))
	if completion != "" {
		t.Errorf("expected empty completion, got %q", completion)
	}
	if usage.InputTokens != 0 || usage.OutputTokens != 0 {
		t.Errorf("expected zero usage, got %+v", usage)
	}
}

func TestExtractStreamingResponsesCompletion_IncompleteEvent(t *testing.T) {
	sse := "data: {\"type\":\"response.incomplete\",\"response\":{\"output\":[{\"type\":\"message\",\"content\":[{\"type\":\"output_text\",\"text\":\"Hi\"}]}],\"usage\":{\"input_tokens\":10,\"output_tokens\":3},\"incomplete_details\":{\"reason\":\"max_output_tokens\"}}}\n"
	completion, usage, _ := extractStreamingResponsesCompletion([]byte(sse))
	if !strings.Contains(completion, "Hi") {
		t.Errorf("completion should contain 'Hi': %s", completion)
	}
	if usage.InputTokens != 10 || usage.OutputTokens != 3 {
		t.Errorf("got %+v, want {10, 3}", usage)
	}
	if !usage.HasUsage {
		t.Error("HasUsage should be true")
	}
}

func TestExtractStreamingResponsesCompletion_FailedEvent(t *testing.T) {
	sse := "data: {\"type\":\"response.failed\",\"response\":{\"output\":[],\"usage\":{\"input_tokens\":5,\"output_tokens\":0}}}\n"
	_, usage, failure := extractStreamingResponsesCompletion([]byte(sse))
	// The response object omits status, so the event type has to supply it.
	if !errors.Is(failure, errResponsesFailed) {
		t.Errorf("failure = %v, want errResponsesFailed", failure)
	}
	if usage.InputTokens != 5 || usage.OutputTokens != 0 {
		t.Errorf("got %+v, want {5, 0}", usage)
	}
	if !usage.HasUsage {
		t.Error("HasUsage should be true")
	}
}

func TestExtractResponsesUsage(t *testing.T) {
	resp := map[string]any{
		"usage": map[string]any{
			"input_tokens":  float64(10),
			"output_tokens": float64(20),
		},
	}
	usage := extractResponsesUsage(resp)
	if usage.InputTokens != 10 {
		t.Errorf("InputTokens = %d, want 10", usage.InputTokens)
	}
	if usage.OutputTokens != 20 {
		t.Errorf("OutputTokens = %d, want 20", usage.OutputTokens)
	}
}

func TestExtractResponsesUsage_NoUsage(t *testing.T) {
	usage := extractResponsesUsage(map[string]any{})
	if usage.InputTokens != 0 || usage.OutputTokens != 0 {
		t.Errorf("expected zero usage, got %+v", usage)
	}
}

func TestExtractResponsesUsage_HasUsageFlag(t *testing.T) {
	t.Run("present-with-zero-tokens", func(t *testing.T) {
		usage := extractResponsesUsage(map[string]any{
			"usage": map[string]any{"input_tokens": float64(0), "output_tokens": float64(0)},
		})
		if !usage.HasUsage {
			t.Error("HasUsage should be true when usage field exists with zero tokens")
		}
	})
	t.Run("absent", func(t *testing.T) {
		usage := extractResponsesUsage(map[string]any{})
		if usage.HasUsage {
			t.Error("HasUsage should be false when usage field is absent")
		}
	})
}

func TestExtractResponsesOutput_TextAndFunctionCalls(t *testing.T) {
	resp := map[string]any{
		"output": []any{
			map[string]any{
				"type": "message",
				"content": []any{
					map[string]any{"type": "output_text", "text": "Here's the result"},
				},
			},
			map[string]any{
				"type":      "function_call",
				"name":      "search",
				"arguments": `{"q":"test"}`,
				"call_id":   "fc_2",
			},
		},
	}
	output := extractResponsesOutput(resp)
	if !strings.Contains(output, "Here's the result") {
		t.Errorf("output should contain text: %s", output)
	}
	if !strings.Contains(output, "search") {
		t.Errorf("output should contain function call: %s", output)
	}
}

func TestExtractResponsesOutput_UserMessageIgnored(t *testing.T) {
	resp := map[string]any{
		"output": []any{
			map[string]any{
				"type": "message", "role": "user",
				"content": []any{map[string]any{"type": "input_text", "text": "Follow-up question"}},
			},
		},
	}

	output := extractResponsesOutput(resp)
	if output != "" {
		t.Errorf("normal Responses output should ignore user messages, got %q", output)
	}
}

func TestExtractResponsesOutput_Empty(t *testing.T) {
	output := extractResponsesOutput(map[string]any{})
	if output != "" {
		t.Errorf("expected empty output, got %q", output)
	}
}

func TestExtractResponsesOutput_Refusal(t *testing.T) {
	resp := map[string]any{
		"output": []any{
			map[string]any{
				"type": "message",
				"content": []any{
					map[string]any{"type": "refusal", "refusal": "I cannot help with that"},
				},
			},
		},
	}
	output := extractResponsesOutput(resp)
	if !strings.Contains(output, "I cannot help with that") {
		t.Errorf("output should contain refusal text: %s", output)
	}
}

func TestExtractResponsesOutput_Reasoning(t *testing.T) {
	resp := map[string]any{
		"output": []any{
			map[string]any{
				"type": "reasoning",
				"summary": []any{
					map[string]any{"type": "summary_text", "text": "Let me think about this"},
				},
			},
			map[string]any{
				"type": "message",
				"content": []any{
					map[string]any{"type": "output_text", "text": "The answer is 42"},
				},
			},
		},
	}
	output := extractResponsesOutput(resp)
	if !strings.Contains(output, "Let me think about this") {
		t.Errorf("output should contain reasoning summary: %s", output)
	}
	if !strings.Contains(output, "The answer is 42") {
		t.Errorf("output should contain message text: %s", output)
	}
}

func TestExtractResponsesOutput_WebSearchCall(t *testing.T) {
	resp := map[string]any{
		"output": []any{
			map[string]any{
				"type":   "web_search_call",
				"id":     "ws_1",
				"status": "completed",
			},
		},
	}
	output := extractResponsesOutput(resp)
	if !strings.Contains(output, "web_search") {
		t.Errorf("output should contain web_search tool call: %s", output)
	}
	if !strings.Contains(output, `"type":"function"`) {
		t.Errorf("output should use chat-completions tool_calls format: %s", output)
	}
}

func TestExtractResponsesOutput_FileSearchCall(t *testing.T) {
	resp := map[string]any{
		"output": []any{
			map[string]any{
				"type":    "file_search_call",
				"id":      "fs_1",
				"queries": []any{"search query"},
				"results": []any{map[string]any{"file_id": "f1", "text": "result"}},
			},
		},
	}
	output := extractResponsesOutput(resp)
	if !strings.Contains(output, "file_search") {
		t.Errorf("output should contain file_search tool call: %s", output)
	}
	if !strings.Contains(output, "search query") {
		t.Errorf("output should contain query: %s", output)
	}
}

func TestExtractResponsesOutput_CodeInterpreterCall(t *testing.T) {
	resp := map[string]any{
		"output": []any{
			map[string]any{
				"type":    "code_interpreter_call",
				"id":      "ci_1",
				"code":    "print('hello')",
				"results": []any{map[string]any{"type": "logs", "logs": "hello"}},
			},
		},
	}
	output := extractResponsesOutput(resp)
	if !strings.Contains(output, "code_interpreter") {
		t.Errorf("output should contain code_interpreter tool call: %s", output)
	}
	if !strings.Contains(output, "print") {
		t.Errorf("output should contain code: %s", output)
	}
}

func TestExtractResponsesOutput_ComputerCall(t *testing.T) {
	resp := map[string]any{
		"output": []any{
			map[string]any{
				"type":    "computer_call",
				"call_id": "comp_1",
				"action":  map[string]any{"type": "click", "x": float64(100), "y": float64(200)},
			},
		},
	}
	output := extractResponsesOutput(resp)
	if !strings.Contains(output, "computer") {
		t.Errorf("output should contain computer tool call: %s", output)
	}
	if !strings.Contains(output, "click") {
		t.Errorf("output should contain action: %s", output)
	}
}

func TestExtractResponsesOutput_McpCall(t *testing.T) {
	resp := map[string]any{
		"output": []any{
			map[string]any{
				"type":         "mcp_call",
				"id":           "mcp_1",
				"server_label": "my_server",
				"name":         "my_tool",
				"arguments":    `{"key":"value"}`,
			},
		},
	}
	output := extractResponsesOutput(resp)
	if !strings.Contains(output, "my_server:my_tool") {
		t.Errorf("output should contain server_label:name: %s", output)
	}
}

func TestExtractResponsesOutput_McpListTools(t *testing.T) {
	resp := map[string]any{
		"output": []any{
			map[string]any{
				"type":         "mcp_list_tools",
				"id":           "mlt_1",
				"server_label": "my_server",
			},
		},
	}
	output := extractResponsesOutput(resp)
	if !strings.Contains(output, "mcp_list_tools") {
		t.Errorf("output should contain mcp_list_tools: %s", output)
	}
}

func TestExtractResponsesOutput_ImageGenerationCall(t *testing.T) {
	resp := map[string]any{
		"output": []any{
			map[string]any{
				"type":   "image_generation_call",
				"id":     "ig_1",
				"status": "completed",
			},
		},
	}
	output := extractResponsesOutput(resp)
	if !strings.Contains(output, "image_generation") {
		t.Errorf("output should contain image_generation tool call: %s", output)
	}
}

func TestExtractResponsesOutput_AgentToolCalls(t *testing.T) {
	tests := []struct {
		name     string
		item     map[string]any
		contains []string
	}{
		{
			name: "local_shell_call",
			item: map[string]any{
				"type": "local_shell_call", "id": "ls_1", "call_id": "lsc_1",
				"action": map[string]any{"type": "exec", "command": []any{"ls", "-la"}},
			},
			contains: []string{"local_shell", "lsc_1", `"type":"function"`},
		},
		{
			name: "shell_call",
			item: map[string]any{
				"type": "shell_call", "call_id": "sc_1",
				"action": map[string]any{"commands": []any{"echo hello"}},
			},
			contains: []string{`"shell"`, "sc_1", `"type":"function"`},
		},
		{
			name: "apply_patch_call",
			item: map[string]any{
				"type": "apply_patch_call", "call_id": "ap_1",
				"operation": map[string]any{"type": "create", "path": "foo.txt", "diff": "+hello"},
			},
			contains: []string{"apply_patch", `"type":"function"`},
		},
		{
			name: "tool_search_call",
			item: map[string]any{
				"type": "tool_search_call", "call_id": "ts_1",
				"arguments": map[string]any{"query": "find files"},
			},
			contains: []string{"tool_search", `"type":"function"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := map[string]any{"output": []any{tt.item}}
			result := extractResponsesOutput(resp)
			for _, s := range tt.contains {
				if !strings.Contains(result, s) {
					t.Errorf("expected %q in output: %s", s, result)
				}
			}
		})
	}
}

func TestExtractResponsesOutput_CodeInterpreterUsesOutputs(t *testing.T) {
	resp := map[string]any{
		"output": []any{
			map[string]any{
				"type": "code_interpreter_call", "id": "ci_1",
				"code": "print('hi')", "container_id": "ctr_1",
				"outputs": []any{map[string]any{"type": "logs", "logs": "hi"}},
				"status":  "completed",
			},
		},
	}
	result := extractResponsesOutput(resp)
	if !strings.Contains(result, "outputs") {
		t.Errorf("expected 'outputs' key (not 'results'), got %s", result)
	}
}

func TestExtractResponsesOutput_FunctionCallFormat(t *testing.T) {
	resp := map[string]any{
		"output": []any{
			map[string]any{
				"type":      "function_call",
				"name":      "get_weather",
				"arguments": `{"city":"SF"}`,
				"call_id":   "fc_1",
			},
		},
	}
	output := extractResponsesOutput(resp)
	if !strings.Contains(output, `"type":"function"`) {
		t.Errorf("function_call should use chat-completions format: %s", output)
	}
	if !strings.Contains(output, `"name":"get_weather"`) {
		t.Errorf("should contain function name: %s", output)
	}
	if !strings.Contains(output, `"id":"fc_1"`) {
		t.Errorf("should contain call id: %s", output)
	}
}

func TestParseRequestBody_ResponsesAPI_ArrayInput(t *testing.T) {
	body := []byte(`{
		"model": "gpt-4o",
		"instructions": "You are a helpful assistant.",
		"input": [
			{"role": "user", "content": [{"type": "input_text", "text": "Hello"}]},
			{"role": "assistant", "content": [{"type": "output_text", "text": "Hi there"}]},
			{"role": "user", "content": "What is 2+2?"}
		]
	}`)
	fields := parseRequestBody(body, false)
	if fields.model != "gpt-4o" {
		t.Errorf("model = %q, want gpt-4o", fields.model)
	}
	if !strings.Contains(fields.inputMessages, "You are a helpful assistant.") {
		t.Errorf("should contain instructions as system message: %s", fields.inputMessages)
	}
	if !strings.Contains(fields.inputMessages, "Hello") {
		t.Errorf("should contain flattened input_text: %s", fields.inputMessages)
	}
	if !strings.Contains(fields.inputMessages, "Hi there") {
		t.Errorf("should contain flattened output_text: %s", fields.inputMessages)
	}
	if !strings.Contains(fields.inputMessages, "What is 2+2?") {
		t.Errorf("should contain plain string content: %s", fields.inputMessages)
	}
}

func TestParseRequestBody_ResponsesAPI_MultiTurnWithToolCalls(t *testing.T) {
	body := []byte(`{
		"model": "gpt-4o",
		"input": [
			{"role": "user", "content": "What is the weather in SF?"},
			{"type": "function_call", "name": "get_weather", "arguments": "{\"city\":\"SF\"}", "call_id": "fc_1"},
			{"type": "function_call_output", "call_id": "fc_1", "output": "72°F and sunny"},
			{"role": "assistant", "content": "The weather in SF is 72°F and sunny."},
			{"role": "user", "content": "Thanks!"}
		]
	}`)
	fields := parseRequestBody(body, false)

	if !strings.Contains(fields.inputMessages, "What is the weather in SF?") {
		t.Errorf("should contain user message: %s", fields.inputMessages)
	}
	if !strings.Contains(fields.inputMessages, "get_weather") {
		t.Errorf("should contain function_call as tool_calls: %s", fields.inputMessages)
	}
	if !strings.Contains(fields.inputMessages, `"role":"tool"`) {
		t.Errorf("function_call_output should become role:tool message: %s", fields.inputMessages)
	}
	if !strings.Contains(fields.inputMessages, "72°F and sunny") {
		t.Errorf("should contain tool output: %s", fields.inputMessages)
	}
	if !strings.Contains(fields.inputMessages, "Thanks!") {
		t.Errorf("should contain final user message: %s", fields.inputMessages)
	}
}

func TestNormalizeResponsesInput_WebSearchInInput(t *testing.T) {
	items := []any{
		map[string]any{
			"type":   "web_search_call",
			"id":     "ws_1",
			"status": "completed",
		},
	}
	result := normalizeResponsesInput(items)
	if len(result) != 1 {
		t.Fatalf("expected 1 item, got %d", len(result))
	}
	msg, ok := result[0].(map[string]any)
	if !ok {
		t.Fatal("expected map")
	}
	if msg["role"] != "assistant" {
		t.Errorf("role = %v, want assistant", msg["role"])
	}
	tcs, ok := msg["tool_calls"].([]any)
	if !ok || len(tcs) == 0 {
		t.Errorf("expected tool_calls: %+v", msg)
	}
}

func TestNormalizeResponsesInput_ItemReferenceSkipped(t *testing.T) {
	items := []any{
		map[string]any{
			"type": "item_reference",
			"id":   "ref_123",
		},
		map[string]any{
			"role":    "user",
			"content": "Hello",
		},
	}
	result := normalizeResponsesInput(items)
	if len(result) != 1 {
		t.Fatalf("expected 1 item (item_reference skipped), got %d", len(result))
	}
	msg := result[0].(map[string]any)
	if msg["content"] != "Hello" {
		t.Errorf("content = %v, want Hello", msg["content"])
	}
}

func TestNormalizeResponsesInput_ComputerCallOutput(t *testing.T) {
	items := []any{
		map[string]any{
			"type":    "computer_call",
			"call_id": "comp_1",
			"action":  map[string]any{"type": "click", "x": float64(50), "y": float64(100)},
		},
		map[string]any{
			"type":    "computer_call_output",
			"call_id": "comp_1",
			"output":  "screenshot captured",
		},
	}
	result := normalizeResponsesInput(items)
	if len(result) != 2 {
		t.Fatalf("expected 2 items, got %d", len(result))
	}
	call := result[0].(map[string]any)
	if call["role"] != "assistant" {
		t.Errorf("computer_call role = %v, want assistant", call["role"])
	}
	output := result[1].(map[string]any)
	if output["role"] != "tool" {
		t.Errorf("computer_call_output role = %v, want tool", output["role"])
	}
	if output["content"] != "screenshot captured" {
		t.Errorf("content = %v, want 'screenshot captured'", output["content"])
	}
}

func TestNormalizeResponsesInput_ReasoningItem(t *testing.T) {
	items := []any{
		map[string]any{
			"type": "reasoning",
			"id":   "rs_1",
			"summary": []any{
				map[string]any{"type": "summary_text", "text": "Let me think about this"},
			},
		},
	}
	result := normalizeResponsesInput(items)
	if len(result) != 1 {
		t.Fatalf("expected 1 item, got %d", len(result))
	}
	msg := result[0].(map[string]any)
	if msg["role"] != "assistant" {
		t.Errorf("role = %v, want assistant", msg["role"])
	}
	content, _ := msg["content"].(string)
	if !strings.Contains(content, "Let me think about this") {
		t.Errorf("content should contain reasoning summary: %s", content)
	}
}

func TestNormalizeResponsesInput_ReasoningEmptySummarySkipped(t *testing.T) {
	items := []any{
		map[string]any{
			"type":    "reasoning",
			"id":      "rs_1",
			"summary": []any{},
		},
		map[string]any{
			"role":    "user",
			"content": "Hello",
		},
	}
	result := normalizeResponsesInput(items)
	if len(result) != 1 {
		t.Fatalf("expected 1 item (empty reasoning skipped), got %d", len(result))
	}
}

func TestNormalizeResponsesInput_UnknownTypeGetsRole(t *testing.T) {
	items := []any{
		map[string]any{
			"type": "some_future_type",
			"id":   "x_1",
		},
	}
	result := normalizeResponsesInput(items)
	if len(result) != 1 {
		t.Fatalf("expected 1 item, got %d", len(result))
	}
	msg := result[0].(map[string]any)
	if msg["role"] != "assistant" {
		t.Errorf("unknown type should get role=assistant, got %v", msg["role"])
	}
	content, _ := msg["content"].(string)
	if !strings.Contains(content, "some_future_type") {
		t.Errorf("content should contain the type name: %s", content)
	}
}

func TestNormalizeResponsesInput_AgentToolCallsBecomeAssistant(t *testing.T) {
	toolCallItems := []map[string]any{
		{"type": "local_shell_call", "call_id": "ls_1", "action": map[string]any{"type": "exec"}},
		{"type": "shell_call", "call_id": "sc_1", "action": map[string]any{"commands": []any{"ls"}}},
		{"type": "apply_patch_call", "call_id": "ap_1", "operation": map[string]any{"type": "create"}},
		{"type": "tool_search_call", "call_id": "ts_1"},
	}
	for _, item := range toolCallItems {
		t.Run(item["type"].(string), func(t *testing.T) {
			result := normalizeResponsesInput([]any{item})
			if len(result) != 1 {
				t.Fatalf("expected 1 item, got %d", len(result))
			}
			msg := result[0].(map[string]any)
			if msg["role"] != "assistant" {
				t.Errorf("role = %v, want assistant", msg["role"])
			}
			if _, ok := msg["tool_calls"].([]any); !ok {
				t.Errorf("expected tool_calls: %+v", msg)
			}
		})
	}
}

func TestNormalizeResponsesInput_AgentToolOutputs(t *testing.T) {
	tests := []struct {
		name       string
		item       map[string]any
		wantCallID string
		wantIn     string
	}{
		{
			name:       "local_shell_call_output",
			item:       map[string]any{"type": "local_shell_call_output", "id": "lso_1", "output": "command output here"},
			wantCallID: "lso_1",
			wantIn:     "command output here",
		},
		{
			name:       "apply_patch_call_output",
			item:       map[string]any{"type": "apply_patch_call_output", "call_id": "ap_1", "output": "patch applied"},
			wantCallID: "ap_1",
			wantIn:     "patch applied",
		},
		{
			name:       "custom_tool_call_output",
			item:       map[string]any{"type": "custom_tool_call_output", "call_id": "ct_1", "output": "custom result"},
			wantCallID: "ct_1",
			wantIn:     "custom result",
		},
		{
			name:       "mcp_approval_response",
			item:       map[string]any{"type": "mcp_approval_response", "approval_request_id": "ar_1", "approve": true},
			wantCallID: "ar_1",
			wantIn:     "approved: true",
		},
		{
			name: "tool_search_output",
			item: map[string]any{
				"type":  "tool_search_output",
				"tools": []any{map[string]any{"name": "grep", "description": "search files"}},
			},
			wantIn: "grep",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := normalizeResponsesInput([]any{tt.item})
			if len(result) != 1 {
				t.Fatalf("expected 1 item, got %d", len(result))
			}
			msg := result[0].(map[string]any)
			if msg["role"] != "tool" {
				t.Errorf("role = %v, want tool", msg["role"])
			}
			if tt.wantCallID != "" && msg["tool_call_id"] != tt.wantCallID {
				t.Errorf("tool_call_id = %v, want %s", msg["tool_call_id"], tt.wantCallID)
			}
			content, _ := msg["content"].(string)
			if !strings.Contains(content, tt.wantIn) {
				t.Errorf("content %q should contain %q", content, tt.wantIn)
			}
		})
	}
}

func TestNormalizeResponsesInput_ShellCallOutputExtractsStdout(t *testing.T) {
	items := []any{
		map[string]any{
			"type":    "shell_call_output",
			"call_id": "sc_1",
			"output": []any{
				map[string]any{
					"stdout":  "hello world",
					"stderr":  "",
					"outcome": map[string]any{"type": "exit", "exit_code": float64(0)},
				},
			},
		},
	}
	result := normalizeResponsesInput(items)
	msg := result[0].(map[string]any)
	if msg["role"] != "tool" {
		t.Errorf("role = %v, want tool", msg["role"])
	}
	if msg["tool_call_id"] != "sc_1" {
		t.Errorf("tool_call_id = %v, want sc_1", msg["tool_call_id"])
	}
	if !strings.Contains(msg["content"].(string), "hello world") {
		t.Errorf("content should contain stdout: %v", msg["content"])
	}
}

func TestNormalizeResponsesInput_ShellCallOutputConcatsStderr(t *testing.T) {
	items := []any{
		map[string]any{
			"type":    "shell_call_output",
			"call_id": "sc_2",
			"output": []any{
				map[string]any{
					"stdout":  "some output",
					"stderr":  "warning: something",
					"outcome": map[string]any{"type": "exit", "exit_code": float64(1)},
				},
			},
		},
	}
	result := normalizeResponsesInput(items)
	msg := result[0].(map[string]any)
	content := msg["content"].(string)
	if !strings.Contains(content, "some output") {
		t.Errorf("content should contain stdout: %s", content)
	}
	if !strings.Contains(content, "warning: something") {
		t.Errorf("content should contain stderr: %s", content)
	}
}

// TestResponsesAPI_RoundTrip exercises parseRequestBody and extractResponsesOutput
// with a multi-turn conversation modeled after a Codex coding agent session.
// Field shapes match captured OpenAI wire format (content arrays with input_text,
// reasoning with encrypted_content, web_search_call with action.queries, etc.).
func TestResponsesAPI_RoundTrip(t *testing.T) {
	reqBody := []byte(`{
		"model": "gpt-5.5",
		"instructions": "You are a coding agent.",
		"input": [
			{"type": "message", "role": "developer", "content": [
				{"type": "input_text", "text": "Sandbox mode is workspace-write."}
			]},
			{"type": "message", "role": "user", "content": [
				{"type": "input_text", "text": "List the files in my home directory"}
			]},

			{"type": "reasoning", "summary": [
				{"type": "summary_text", "text": "I'll run ls to list the directory contents."}
			], "content": null, "encrypted_content": "enc_abc"},
			{"type": "function_call", "name": "exec_command", "call_id": "call_ls1",
			 "arguments": "{\"cmd\":\"ls\",\"workdir\":\"/Users/dev\"}"},
			{"type": "function_call_output", "call_id": "call_ls1",
			 "output": "Desktop\nDocuments\nDownloads\nsrc\n"},
			{"type": "message", "role": "assistant", "content": [
				{"type": "output_text", "text": "Here are the files in your home directory."}
			]},

			{"type": "message", "role": "user", "content": [
				{"type": "input_text", "text": "Now search for recent Go news"}
			]},

			{"type": "reasoning", "summary": [], "content": null, "encrypted_content": "enc_def"},
			{"type": "web_search_call", "status": "completed", "action": {
				"type": "search",
				"query": "Go programming language news 2026",
				"queries": ["Go programming language news 2026", "Go 1.25 release"]
			}},
			{"type": "message", "role": "assistant", "content": [
				{"type": "output_text", "text": "Go 1.25 was released with improved generics."}
			]},

			{"type": "message", "role": "user", "content": [
				{"type": "input_text", "text": "Create a hello.go file and run it"}
			]},

			{"type": "shell_call", "call_id": "sc_1", "action": {
				"type": "exec", "commands": ["echo 'package main' > hello.go"]
			}},
			{"type": "shell_call_output", "call_id": "sc_1", "output": [
				{"stdout": "", "stderr": "", "outcome": {"type": "exit", "exit_code": 0}}
			]},
			{"type": "apply_patch_call", "call_id": "ap_1", "operation": {
				"type": "create", "path": "hello.go",
				"diff": "+package main\n+\n+func main() {\n+\tprintln(\"hello\")\n+}"
			}},
			{"type": "apply_patch_call_output", "call_id": "ap_1", "output": "patch applied"},

			{"type": "message", "role": "user", "content": [
				{"type": "input_text", "text": "Run it"}
			]}
		]
	}`)

	fields := parseRequestBody(reqBody, false)
	if fields.model != "gpt-5.5" {
		t.Errorf("model = %q, want gpt-5.5", fields.model)
	}

	in := fields.inputMessages
	checks := []struct {
		desc string
		want string
	}{
		{"instructions as system message", "coding agent"},
		{"developer message", "Sandbox mode"},
		{"first user message", "List the files"},
		{"reasoning summary", "run ls"},
		{"function_call tool_calls", "exec_command"},
		{"function_call_output as tool role", `"role":"tool"`},
		{"function output content", "Desktop"},
		{"assistant reply", "files in your home"},
		{"second user turn", "search for recent Go"},
		{"web_search_call", "web_search"},
		{"third user turn", "Create a hello.go"},
		{"shell_call", `"shell"`},
		{"shell_call_output as tool", "sc_1"},
		{"apply_patch_call", "apply_patch"},
		{"apply_patch_call_output as tool", "patch applied"},
		{"final user turn", "Run it"},
	}
	for _, c := range checks {
		if !strings.Contains(in, c.want) {
			t.Errorf("%s: %q not found in input", c.desc, c.want)
		}
	}

	respBody := map[string]any{
		"id": "resp_abc", "object": "response", "model": "gpt-5.5-2026-04-23",
		"output": []any{
			map[string]any{
				"id": "rs_1", "type": "reasoning",
				"encrypted_content": "enc_xyz",
				"summary":           []any{},
			},
			map[string]any{
				"id": "ws_1", "type": "web_search_call",
				"status": "completed",
				"action": map[string]any{
					"type":    "search",
					"query":   "how to run Go programs",
					"queries": []any{"how to run Go programs", "go run command"},
				},
			},
			map[string]any{
				"id": "sc_2", "type": "shell_call", "call_id": "sc_2",
				"action": map[string]any{"commands": []any{"go run hello.go"}},
			},
			map[string]any{
				"id": "fc_1", "type": "function_call", "call_id": "call_run1",
				"name": "exec_command", "arguments": `{"cmd":"go run hello.go"}`,
				"status": "completed",
			},
			map[string]any{
				"id": "msg_1", "type": "message", "role": "assistant",
				"status": "completed",
				"content": []any{
					map[string]any{
						"type":        "output_text",
						"text":        "The program printed hello.",
						"logprobs":    []any{},
						"annotations": []any{},
					},
				},
			},
		},
		"usage": map[string]any{
			"input_tokens":  float64(500),
			"output_tokens": float64(50),
			"total_tokens":  float64(550),
			"output_tokens_details": map[string]any{
				"reasoning_tokens": float64(22),
			},
		},
	}

	out := extractResponsesOutput(respBody)
	if out == "" {
		t.Fatal("extractResponsesOutput returned empty")
	}

	outChecks := []struct {
		desc string
		want string
	}{
		{"web_search as tool call", "web_search"},
		{"web_search uses function format", `"type":"function"`},
		{"shell_call name", `"shell"`},
		{"function_call name", "exec_command"},
		{"function_call args", "go run hello.go"},
		{"message text", "printed hello"},
	}
	for _, c := range outChecks {
		if !strings.Contains(out, c.want) {
			t.Errorf("%s: %q not found in output", c.desc, c.want)
		}
	}
}

// TestBuildOpenAIUsage exercises the pure usage -> usageInfo/usage_metadata
// mapping for both API shapes. Comparing the whole usageInfo with DeepEqual
// also guards against stray keys or fields leaking in. buildOpenAIUsage stores
// the metadata values as int, so the expected maps use plain int literals.
func TestBuildOpenAIUsage(t *testing.T) {
	tieredUsage := map[string]any{
		"prompt_tokens":     float64(1000),
		"completion_tokens": float64(200),
		"total_tokens":      float64(1200),
		"prompt_tokens_details": map[string]any{
			"cached_tokens": float64(768),
		},
		"completion_tokens_details": map[string]any{
			"reasoning_tokens": float64(64),
		},
	}
	longContextUsage := map[string]any{
		"prompt_tokens":     float64(300_000),
		"completion_tokens": float64(1_000),
		"total_tokens":      float64(301_000),
		"prompt_tokens_details": map[string]any{
			"cached_tokens": float64(50_000),
		},
		"completion_tokens_details": map[string]any{
			"reasoning_tokens": float64(200),
		},
	}

	tests := []struct {
		name        string
		usage       map[string]any
		serviceTier string
		want        usageInfo
	}{
		{
			name: "chat completions with cache/reasoning/audio",
			usage: map[string]any{
				"prompt_tokens":     float64(1000),
				"completion_tokens": float64(200),
				"total_tokens":      float64(1200),
				"prompt_tokens_details": map[string]any{
					"cached_tokens": float64(768),
					"audio_tokens":  float64(10),
				},
				"completion_tokens_details": map[string]any{
					"reasoning_tokens": float64(64),
					"audio_tokens":     float64(5),
					// Intentionally ignored (priced via the output remainder).
					"accepted_prediction_tokens": float64(7),
					"rejected_prediction_tokens": float64(3),
				},
			},
			want: usageInfo{
				InputTokens: 1000, OutputTokens: 200, TotalTokens: 1200, HasUsage: true,
				UsageMetadata: map[string]any{
					"input_tokens":         1000,
					"output_tokens":        200,
					"total_tokens":         1200,
					"input_token_details":  map[string]any{"cache_read": 768, "audio": 10},
					"output_token_details": map[string]any{"reasoning": 64, "audio": 5},
				},
			},
		},
		{
			name: "responses API shape, total derived",
			usage: map[string]any{
				"input_tokens":          float64(500),
				"output_tokens":         float64(50),
				"input_tokens_details":  map[string]any{"cached_tokens": float64(128)},
				"output_tokens_details": map[string]any{"reasoning_tokens": float64(22)},
			},
			want: usageInfo{
				InputTokens: 500, OutputTokens: 50, TotalTokens: 550, HasUsage: true,
				UsageMetadata: map[string]any{
					"input_tokens":         500,
					"output_tokens":        50,
					"total_tokens":         550,
					"input_token_details":  map[string]any{"cache_read": 128},
					"output_token_details": map[string]any{"reasoning": 22},
				},
			},
		},
		{
			name: "responses API shape with cache writes",
			usage: map[string]any{
				"input_tokens":  float64(3592),
				"output_tokens": float64(10),
				"input_tokens_details": map[string]any{
					"cached_tokens":      float64(0),
					"cache_write_tokens": float64(3590),
				},
			},
			want: usageInfo{
				InputTokens: 3592, OutputTokens: 10, TotalTokens: 3602, HasUsage: true,
				UsageMetadata: map[string]any{
					"input_tokens":        3592,
					"output_tokens":       10,
					"total_tokens":        3602,
					"input_token_details": map[string]any{"cache_write": 3590},
				},
			},
		},
		{
			name: "plain usage, no details",
			usage: map[string]any{
				"prompt_tokens":     float64(10),
				"completion_tokens": float64(5),
			},
			want: usageInfo{
				InputTokens: 10, OutputTokens: 5, TotalTokens: 15, HasUsage: true,
				UsageMetadata: map[string]any{
					"input_tokens":  10,
					"output_tokens": 5,
					"total_tokens":  15,
				},
			},
		},
		{
			name:  "zero tokens still flags usage",
			usage: map[string]any{"prompt_tokens": float64(0), "completion_tokens": float64(0)},
			want: usageInfo{
				HasUsage:      true,
				UsageMetadata: map[string]any{},
			},
		},
		{
			name:  "long context",
			usage: longContextUsage,
			want: usageInfo{
				InputTokens: 300_000, OutputTokens: 1_000, TotalTokens: 301_000, HasUsage: true,
				UsageMetadata: map[string]any{
					"input_tokens":         300_000,
					"output_tokens":        1_000,
					"total_tokens":         301_000,
					"input_token_details":  map[string]any{"long_context_cache_read": 50_000, "long_context": 250_000},
					"output_token_details": map[string]any{"long_context_reasoning": 200, "long_context": 800},
				},
			},
		},
		{
			name:        "flex long context",
			usage:       longContextUsage,
			serviceTier: "flex",
			want: usageInfo{
				InputTokens: 300_000, OutputTokens: 1_000, TotalTokens: 301_000, HasUsage: true, ServiceTier: "flex",
				UsageMetadata: map[string]any{
					"input_tokens":         300_000,
					"output_tokens":        1_000,
					"total_tokens":         301_000,
					"input_token_details":  map[string]any{"flex_long_context_cache_read": 50_000, "flex_long_context": 250_000},
					"output_token_details": map[string]any{"flex_long_context_reasoning": 200, "flex_long_context": 800},
				},
			},
		},
		{
			name: "priority cache writes stay in tier remainder",
			usage: map[string]any{
				"prompt_tokens":     float64(1000),
				"completion_tokens": float64(10),
				"prompt_tokens_details": map[string]any{
					"cached_tokens":      float64(600),
					"cache_write_tokens": float64(300),
				},
			},
			serviceTier: "priority",
			want: usageInfo{
				InputTokens: 1000, OutputTokens: 10, TotalTokens: 1010, HasUsage: true, ServiceTier: "priority",
				UsageMetadata: map[string]any{
					"input_tokens":         1000,
					"output_tokens":        10,
					"total_tokens":         1010,
					"input_token_details":  map[string]any{"priority_cache_read": 600, "priority": 400},
					"output_token_details": map[string]any{"priority": 10},
				},
			},
		},
		{
			name:        "fast is priced as priority",
			usage:       tieredUsage,
			serviceTier: "fast",
			want: usageInfo{
				InputTokens: 1000, OutputTokens: 200, TotalTokens: 1200, HasUsage: true, ServiceTier: "fast",
				UsageMetadata: map[string]any{
					"input_tokens":         1000,
					"output_tokens":        200,
					"total_tokens":         1200,
					"input_token_details":  map[string]any{"priority_cache_read": 768, "priority": 232},
					"output_token_details": map[string]any{"priority_reasoning": 64, "priority": 136},
				},
			},
		},
		{
			name:        "arbitrary service tier",
			usage:       tieredUsage,
			serviceTier: "batch",
			want: usageInfo{
				InputTokens: 1000, OutputTokens: 200, TotalTokens: 1200, HasUsage: true, ServiceTier: "batch",
				UsageMetadata: map[string]any{
					"input_tokens":         1000,
					"output_tokens":        200,
					"total_tokens":         1200,
					"input_token_details":  map[string]any{"batch_cache_read": 768, "batch": 232},
					"output_token_details": map[string]any{"batch_reasoning": 64, "batch": 136},
				},
			},
		},
		{
			name:        "default service tier ignored",
			usage:       tieredUsage,
			serviceTier: "default",
			want: usageInfo{
				InputTokens: 1000, OutputTokens: 200, TotalTokens: 1200, HasUsage: true, ServiceTier: "default",
				UsageMetadata: map[string]any{
					"input_tokens":         1000,
					"output_tokens":        200,
					"total_tokens":         1200,
					"input_token_details":  map[string]any{"cache_read": 768},
					"output_token_details": map[string]any{"reasoning": 64},
				},
			},
		},
		{
			name: "long context threshold not exceeded",
			usage: map[string]any{
				"prompt_tokens":     float64(272_000),
				"completion_tokens": float64(100),
				"prompt_tokens_details": map[string]any{
					"cached_tokens": float64(1_000),
				},
				"completion_tokens_details": map[string]any{
					"reasoning_tokens": float64(50),
				},
			},
			want: usageInfo{
				InputTokens: 272_000, OutputTokens: 100, TotalTokens: 272_100, HasUsage: true,
				UsageMetadata: map[string]any{
					"input_tokens":         272_000,
					"output_tokens":        100,
					"total_tokens":         272_100,
					"input_token_details":  map[string]any{"cache_read": 1_000},
					"output_token_details": map[string]any{"reasoning": 50},
				},
			},
		},
		{
			name: "long context threshold exceeded",
			usage: map[string]any{
				"prompt_tokens":     float64(272_001),
				"completion_tokens": float64(100),
				"prompt_tokens_details": map[string]any{
					"cached_tokens": float64(1_000),
				},
				"completion_tokens_details": map[string]any{
					"reasoning_tokens": float64(50),
				},
			},
			want: usageInfo{
				InputTokens: 272_001, OutputTokens: 100, TotalTokens: 272_101, HasUsage: true,
				UsageMetadata: map[string]any{
					"input_tokens":         272_001,
					"output_tokens":        100,
					"total_tokens":         272_101,
					"input_token_details":  map[string]any{"long_context_cache_read": 1_000, "long_context": 271_001},
					"output_token_details": map[string]any{"long_context_reasoning": 50, "long_context": 50},
				},
			},
		},
		{
			name:        "priority long context",
			usage:       longContextUsage,
			serviceTier: "priority",
			want: usageInfo{
				InputTokens: 300_000, OutputTokens: 1_000, TotalTokens: 301_000, HasUsage: true, ServiceTier: "priority",
				UsageMetadata: map[string]any{
					"input_tokens":         300_000,
					"output_tokens":        1_000,
					"total_tokens":         301_000,
					"input_token_details":  map[string]any{"priority_long_context_cache_read": 50_000, "priority_long_context": 250_000},
					"output_token_details": map[string]any{"priority_long_context_reasoning": 200, "priority_long_context": 800},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildOpenAIUsage(tt.usage, tt.serviceTier)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("usage mismatch:\n got: %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

// TestServiceTier_Propagated checks the response-level service_tier is captured
// for both Chat Completions and Responses shapes, and stays empty when absent.
func TestServiceTier_Propagated(t *testing.T) {
	t.Run("chat completions flex usage metadata", func(t *testing.T) {
		body := `{
			"service_tier": "flex",
			"choices": [{"message": {"role": "assistant", "content": "ok"}}],
			"usage": {
				"prompt_tokens": 1000,
				"completion_tokens": 200,
				"total_tokens": 1200,
				"prompt_tokens_details": {"cached_tokens": 768},
				"completion_tokens_details": {"reasoning_tokens": 64}
			}
		}`
		_, got := extractCompletionFromResponse([]byte(body), false)

		want := usageInfo{
			InputTokens:  1000,
			OutputTokens: 200,
			TotalTokens:  1200,
			HasUsage:     true,
			ServiceTier:  "flex",
			UsageMetadata: map[string]any{
				"input_tokens":         1000,
				"output_tokens":        200,
				"total_tokens":         1200,
				"input_token_details":  map[string]any{"flex_cache_read": 768, "flex": 232},
				"output_token_details": map[string]any{"flex_reasoning": 64, "flex": 136},
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("usage mismatch:\n got: %#v\nwant: %#v", got, want)
		}
	})
	t.Run("responses", func(t *testing.T) {
		usage := extractResponsesUsage(map[string]any{
			"service_tier": "priority",
			"usage":        map[string]any{"input_tokens": float64(10), "output_tokens": float64(5)},
		})
		if usage.ServiceTier != "priority" {
			t.Errorf("ServiceTier = %q, want priority", usage.ServiceTier)
		}
	})
	t.Run("absent stays empty", func(t *testing.T) {
		body := `{
			"choices": [{"message": {"role": "assistant", "content": "ok"}}],
			"usage": {"prompt_tokens": 10, "completion_tokens": 5}
		}`
		_, usage := extractCompletionFromResponse([]byte(body), false)
		if usage.ServiceTier != "" {
			t.Errorf("ServiceTier = %q, want empty", usage.ServiceTier)
		}
	})
}

// The response's model is recorded for every response shape so pricing still
// has a model when the request one is missing.
func TestRoundTrip_ResponseModel(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		request  string
		response string
		want     string
	}{
		{
			name:     "chat completions",
			path:     "/v1/chat/completions",
			request:  `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`,
			response: `{"model":"gpt-4o-2024-08-06","choices":[{"message":{"role":"assistant","content":"ok"}}]}`,
			want:     "gpt-4o-2024-08-06",
		},
		{
			name:    "streaming chat completions",
			path:    "/v1/chat/completions",
			request: `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}],"stream":true}`,
			response: "data: {\"model\":\"gpt-4o-2024-08-06\",\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n" +
				"data: [DONE]\n\n",
			want: "gpt-4o-2024-08-06",
		},
		{
			name:     "responses",
			path:     "/v1/responses",
			request:  `{"model":"gpt-4o","input":"hi"}`,
			response: `{"object":"response","model":"gpt-4o-2024-08-06","output":[]}`,
			want:     "gpt-4o-2024-08-06",
		},
		{
			name:    "streaming responses",
			path:    "/v1/responses",
			request: `{"model":"gpt-4o","input":"hi","stream":true}`,
			response: "data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n" +
				"data: {\"type\":\"response.completed\",\"response\":{\"model\":\"gpt-4o-2024-08-06\",\"output\":[]}}\n\n",
			want: "gpt-4o-2024-08-06",
		},
		{
			name:     "embeddings",
			path:     "/v1/embeddings",
			request:  `{"model":"text-embedding-3-small","input":"hi"}`,
			response: `{"object":"list","model":"text-embedding-3-small","data":[]}`,
			want:     "text-embedding-3-small",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, exporter := newTracedClient(t, []byte(tt.response))
			req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
				"https://api.openai.com"+tt.path, strings.NewReader(tt.request))
			if err != nil {
				t.Fatal(err)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.ReadAll(resp.Body); err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()

			spans := exporter.GetSpans()
			if len(spans) == 0 {
				t.Fatal("expected at least one span")
			}
			var got string
			for _, attr := range spans[0].Attributes {
				if attr.Key == "gen_ai.response.model" {
					got = attr.Value.AsString()
				}
			}
			if got != tt.want {
				t.Errorf("gen_ai.response.model = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestExtractStreamingCompletion_UsageMetadataAndServiceTier verifies the
// streaming path threads service_tier from an earlier chunk into buildOpenAIUsage
// when usage arrives on a later chunk.
func TestExtractStreamingCompletion_UsageMetadataAndServiceTier(t *testing.T) {
	sse := "data: {\"service_tier\":\"flex\",\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n" +
		"data: {\"usage\":{\"prompt_tokens\":1000,\"completion_tokens\":200,\"total_tokens\":1200,\"prompt_tokens_details\":{\"cached_tokens\":768},\"completion_tokens_details\":{\"reasoning_tokens\":64}}}\n" +
		"data: [DONE]\n"
	_, got := extractStreamingCompletion([]byte(sse))

	want := usageInfo{
		InputTokens:  1000,
		OutputTokens: 200,
		TotalTokens:  1200,
		HasUsage:     true,
		ServiceTier:  "flex",
		UsageMetadata: map[string]any{
			"input_tokens":         1000,
			"output_tokens":        200,
			"total_tokens":         1200,
			"input_token_details":  map[string]any{"flex_cache_read": 768, "flex": 232},
			"output_token_details": map[string]any{"flex_reasoning": 64, "flex": 136},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("usage mismatch:\n got: %#v\nwant: %#v", got, want)
	}
}

func TestResponsesFailure(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantMsg string
	}{
		{
			name: "completed",
			body: `{"status":"completed","usage":{"input_tokens":3,"output_tokens":2}}`,
		},
		{
			name:    "failed carries null usage and an error message",
			body:    `{"status":"failed","error":{"code":"server_error","message":"upstream exploded"},"usage":null}`,
			wantMsg: "response failed: upstream exploded",
		},
		{
			name:    "failed with no error message",
			body:    `{"status":"failed","error":{"code":"server_error"},"usage":null}`,
			wantMsg: "response failed",
		},
		{
			name: "incomplete is not a failure",
			body: `{"status":"incomplete","incomplete_details":{"reason":"max_tokens"},"usage":null}`,
		},
		{
			name: "queued background create is not a failure",
			body: `{"status":"queued","usage":null}`,
		},
		{
			name: "status absent",
			body: `{"usage":{"input_tokens":1,"output_tokens":1}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, failure := extractResponsesCompletion([]byte(tt.body), false)
			if tt.wantMsg == "" {
				if failure != nil {
					t.Fatalf("failure = %v, want nil", failure)
				}
				return
			}
			if !errors.Is(failure, errResponsesFailed) {
				t.Fatalf("failure = %v, want errResponsesFailed", failure)
			}
			if failure.Error() != tt.wantMsg {
				t.Errorf("message = %q, want %q", failure.Error(), tt.wantMsg)
			}
		})
	}
}

// A single unparseable SSE line used to discard the whole stream, losing the
// usage and status of a terminal event that had already been read.
func TestExtractStreamingResponsesCompletion_MalformedLine(t *testing.T) {
	const (
		failed    = "data: {\"type\":\"response.failed\",\"response\":{\"status\":\"failed\",\"error\":{\"message\":\"boom\"},\"usage\":null}}\n"
		completed = "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"usage\":{\"input_tokens\":7,\"output_tokens\":3}}}\n"
		malformed = "data: {oops not json}\n"
	)
	tests := []struct {
		name            string
		sse             string
		wantErr         error
		wantInputTokens int
	}{
		{
			name:    "failed then malformed still reports the failure",
			sse:     failed + malformed,
			wantErr: errResponsesFailed,
		},
		{
			name:            "completed then malformed still reports usage",
			sse:             completed + malformed,
			wantInputTokens: 7,
		},
		{
			name:    "malformed before the terminal event is unreadable",
			sse:     malformed + failed,
			wantErr: errResponsesUnreadableStream,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, usage, err := extractStreamingResponsesCompletion([]byte(tt.sse))
			if tt.wantErr == nil && err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if usage.InputTokens != tt.wantInputTokens {
				t.Errorf("InputTokens = %d, want %d", usage.InputTokens, tt.wantInputTokens)
			}
		})
	}
}

// doResponses sends a Responses API request through client and drains the body
// so the wrapper sees the full response.
func doResponses(t *testing.T, client *http.Client, stream bool) {
	t.Helper()
	body := fmt.Sprintf(`{"model":"gpt-5.1","input":"hi","stream":%t}`, stream)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		"https://api.openai.com/v1/responses", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

// The span status has to reflect the response, not just the HTTP code: a call
// can return 200 and still report a failure with usage: null, which otherwise
// reads downstream as a success that priced to nothing.
func TestRoundTrip_ResponsesSpanStatus(t *testing.T) {
	tests := []struct {
		name      string
		stream    bool
		body      string
		wantError bool
		// wantMsg, when set, is the expected span status description.
		wantMsg string
	}{
		{
			name: "non-streaming completed",
			body: `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"hi"}]}],"usage":{"input_tokens":3,"output_tokens":2}}`,
		},
		{
			name:      "non-streaming failed",
			body:      `{"status":"failed","error":{"code":"server_error","message":"upstream exploded"},"output":[],"usage":null}`,
			wantError: true,
			wantMsg:   "response failed: upstream exploded",
		},
		{
			name: "non-streaming incomplete is not a fault",
			body: `{"status":"incomplete","incomplete_details":{"reason":"max_tokens"},"output":[],"usage":null}`,
		},
		{
			name: "non-streaming queued background create is not a fault",
			body: `{"status":"queued","output":[],"usage":null}`,
		},
		{
			name:   "streaming completed",
			stream: true,
			body:   "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":3,\"output_tokens\":2}}}\n",
		},
		{
			name:      "streaming failed",
			stream:    true,
			body:      "data: {\"type\":\"response.failed\",\"response\":{\"status\":\"failed\",\"error\":{\"code\":\"server_error\",\"message\":\"upstream exploded\"},\"output\":[],\"usage\":null}}\n",
			wantError: true,
			wantMsg:   "response failed: upstream exploded",
		},
		{
			// The raw bytes still contain a terminal marker, so the truncation
			// check alone leaves this codes.Ok.
			name:   "streaming unreadable SSE",
			stream: true,
			body: "data: {oops not json}\n" +
				"data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"usage\":{\"input_tokens\":7,\"output_tokens\":3}}}\n",
			wantError: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, exporter := newTracedClient(t, []byte(tt.body))
			doResponses(t, client, tt.stream)

			spans := exporter.GetSpans()
			if len(spans) != 1 {
				t.Fatalf("expected 1 span, got %d", len(spans))
			}
			span := spans[0]
			if gotError := span.Status.Code == codes.Error; gotError != tt.wantError {
				t.Errorf("status = %v, want error=%v", span.Status, tt.wantError)
			}
			if tt.wantError && !hasEvent(spans, "exception") {
				t.Error("expected a recorded exception event")
			}
			if tt.wantMsg != "" && span.Status.Description != tt.wantMsg {
				t.Errorf("description = %q, want %q", span.Status.Description, tt.wantMsg)
			}
		})
	}
}

func TestRoundTrip_WithoutContent(t *testing.T) {
	endpoints := []struct {
		name, path, reqBody, respBody string
		stream                        bool
	}{
		{
			"chat",
			"/v1/chat/completions",
			`{"model":"gpt-4o-mini","messages":[{"role":"user","content":"secret question"}]}`,
			`{"model":"gpt-4o-mini","choices":[{"index":0,"message":{"role":"assistant","content":"secret answer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`,
			false,
		},
		{
			"chat stream",
			"/v1/chat/completions",
			`{"model":"gpt-4o-mini","stream":true,"messages":[{"role":"user","content":"secret question"}]}`,
			`data: {"choices":[{"index":0,"delta":{"content":"secret answer"}}]}` + "\n\n" +
				`data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"lookup","arguments":"{\"q\":\"secret\"}"}}]}}]}` + "\n\n" +
				`data: {"choices":[],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}` + "\n\n" +
				"data: [DONE]\n\n",
			true,
		},
		{
			"responses stream",
			"/v1/responses",
			`{"model":"gpt-4o-mini","stream":true,"instructions":"secret system","input":"secret question"}`,
			`data: {"type":"response.output_text.delta","delta":"secret answer"}` + "\n\n" +
				`data: {"type":"response.completed","response":{"id":"resp_1","object":"response","status":"completed","model":"gpt-4o-mini","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"secret answer"}]}],"usage":{"input_tokens":3,"output_tokens":2,"total_tokens":5}}}` + "\n\n",
			true,
		},
		{
			"responses",
			"/v1/responses",
			`{"model":"gpt-4o-mini","instructions":"secret system","input":"secret question"}`,
			`{"id":"resp_1","object":"response","status":"completed","model":"gpt-4o-mini","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"secret answer"}]}],"usage":{"input_tokens":3,"output_tokens":2,"total_tokens":5}}`,
			false,
		},
	}
	tests := []struct {
		name        string
		opts        []Option
		ctx         context.Context
		wantContent bool
	}{
		{"default", nil, context.Background(), true},
		{"client option", []Option{WithoutContent()}, context.Background(), false},
		{"context", nil, instrumentation.WithoutContent(context.Background()), false},
	}
	for _, tt := range tests {
		for _, ep := range endpoints {
			t.Run(tt.name+"/"+ep.name, func(t *testing.T) {
				exporter := tracetest.NewInMemoryExporter()
				tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
				client := WrapClient(&http.Client{Transport: &fakeTransport{body: []byte(ep.respBody)}}, append([]Option{WithTracerProvider(tp)}, tt.opts...)...)
				req, err := http.NewRequestWithContext(tt.ctx, http.MethodPost, "https://api.openai.com"+ep.path, strings.NewReader(ep.reqBody))
				if err != nil {
					t.Fatal(err)
				}
				resp, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := io.ReadAll(resp.Body); err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()

				spans := exporter.GetSpans()
				if len(spans) != 1 {
					t.Fatalf("got %d spans, want 1", len(spans))
				}
				if spans[0].Status.Code != codes.Ok {
					t.Errorf("status = %v, want Ok", spans[0].Status)
				}
				if got := hasEvent(spans, "new_token"); got != ep.stream {
					t.Errorf("new_token event = %v, want %v", got, ep.stream)
				}
				attrs := map[string]bool{}
				for _, attr := range spans[0].Attributes {
					attrs[string(attr.Key)] = true
				}
				want := map[string]bool{
					"gen_ai.prompt":              tt.wantContent,
					"gen_ai.completion":          tt.wantContent,
					"gen_ai.request.model":       true,
					"langsmith.usage_metadata":   true,
					"gen_ai.usage.output_tokens": true,
				}
				for key, w := range want {
					if attrs[key] != w {
						t.Errorf("%s present = %v, want %v", key, attrs[key], w)
					}
				}
			})
		}
	}
}
