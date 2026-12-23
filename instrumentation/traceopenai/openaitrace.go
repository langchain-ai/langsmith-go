// Package openaitrace provides OpenTelemetry middleware for OpenAI API requests.
package traceopenai

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/baggage"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/langchain-ai/langsmith-go/internal/traceutil"
)

// LangSmith/OTel span attribute keys emitted for OpenAI usage. Defined locally
// for now (rather than in internal/genaiattr) until they are shared across
// instrumentations. These are the keys the LangSmith OTLP converter reads.
const (
	usageInputTokensKey  = attribute.Key("gen_ai.usage.input_tokens")
	usageOutputTokensKey = attribute.Key("gen_ai.usage.output_tokens")
	usageTotalTokensKey  = attribute.Key("gen_ai.usage.total_tokens")
	// usageMetadataKey is the converter's preferred, cost-driving path: a
	// JSON-serialized LangSmith usage_metadata object.
	usageMetadataKey = attribute.Key("langsmith.usage_metadata")
	// serviceTierKey is a price modifier recorded as run metadata, not a token count.
	serviceTierKey = attribute.Key("langsmith.metadata.service_tier")
	// responseModelKey is the model the response reports, often a dated
	// snapshot of the requested alias. Pricing falls back to it when the span
	// has no request model, such as when the request body was too large to capture.
	responseModelKey = attribute.Key("gen_ai.response.model")

	// openAILongContextInputThreshold is the input-token cliff above which OpenAI
	// bills the long-context rate for the full session.
	// https://developers.openai.com/api/docs/pricing
	openAILongContextInputThreshold = 272_000
)

// MiddlewareNext is a function which is called by the middleware to pass an HTTP request
// to the next stage in the middleware chain (the actual HTTP transport).
type MiddlewareNext func(*http.Request) (*http.Response, error)

// Middleware adds OpenTelemetry tracing to OpenAI API requests.
// It intercepts the request, creates spans, extracts/records attributes,
// and then calls next to make the actual HTTP request.
// Uses the global tracer provider.
func Middleware(req *http.Request, next MiddlewareNext) (*http.Response, error) {
	return MiddlewareWithTracerProvider(req, next, nil)
}

// MiddlewareWithTracerProvider adds OpenTelemetry tracing to OpenAI API requests.
// It intercepts the request, creates spans, extracts/records attributes,
// and then calls next to make the actual HTTP request.
// If tp is nil, uses the global tracer provider.
func MiddlewareWithTracerProvider(req *http.Request, next MiddlewareNext, tp trace.TracerProvider) (*http.Response, error) {
	// Only trace known OpenAI-compatible API endpoints (path-based, works with
	// OpenRouter, Azure, local proxies, etc.)
	if !isOpenAIEndpoint(req.URL.Path) {
		return next(req)
	}

	ctx := req.Context()
	var tracer trace.Tracer
	if tp != nil {
		tracer = tp.Tracer("github.com/sashabaranov/go-openai")
	} else {
		tracer = otel.Tracer("github.com/sashabaranov/go-openai")
	}

	// Extract span context from request headers
	ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.HeaderCarrier(req.Header))

	// Capture parent span before creating child span (for token propagation)
	parentSpan := trace.SpanFromContext(ctx)

	spanName := getSpanName(req.URL.Path)
	if v := req.Context().Value(ctxKeyRunName); v != nil {
		if s, ok := v.(string); ok && s != "" {
			spanName = s
		}
	}

	// Build attributes for child span
	spanAttrs := []attribute.KeyValue{
		attribute.String("gen_ai.system", "openai"),
		attribute.String("gen_ai.operation.name", getOperationName(req.URL.Path)),
		attribute.String("http.method", req.Method),
		attribute.String("http.url", req.URL.String()),
	}

	// Propagate thread metadata from baggage
	// This ensures all child spans are part of the same thread
	// According to LangSmith docs: thread metadata must be on ALL spans including children
	// LangSmith looks for: session_id, thread_id, or conversation_id in span attributes/metadata
	// Set in multiple formats: standard (session_id), LangSmith metadata format (langsmith.metadata.session_id), and compatibility (session.id)
	bag := baggage.FromContext(ctx)
	// Check for thread metadata keys in baggage and propagate to span attributes
	if member := bag.Member("session_id"); member.Key() == "session_id" {
		value := member.Value()
		spanAttrs = append(spanAttrs,
			attribute.String("session_id", value),                    // Standard format per docs
			attribute.String("langsmith.metadata.session_id", value), // LangSmith metadata format
			attribute.String("session.id", value),                    // Compatibility format
		)
	}
	if member := bag.Member("thread_id"); member.Key() == "thread_id" {
		value := member.Value()
		spanAttrs = append(spanAttrs,
			attribute.String("thread_id", value),
			attribute.String("langsmith.metadata.thread_id", value),
			attribute.String("thread.id", value),
		)
	}
	if member := bag.Member("conversation_id"); member.Key() == "conversation_id" {
		value := member.Value()
		spanAttrs = append(spanAttrs,
			attribute.String("conversation_id", value),
			attribute.String("langsmith.metadata.conversation_id", value),
			attribute.String("conversation.id", value),
		)
	}

	// Start span (child span)
	ctx, span := tracer.Start(ctx, spanName, trace.WithAttributes(spanAttrs...))
	withoutContent := traceutil.IsWithoutContent(ctx)

	// Read request body if present
	var requestBody []byte
	if req.Body != nil {
		var err error
		requestBody, err = io.ReadAll(req.Body)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, fmt.Sprintf("failed to read request body: %v", err))
			span.End()
			return next(req)
		}
		req.Body = io.NopCloser(bytes.NewBuffer(requestBody))
	}

	// Extract request attributes
	var streaming bool
	if len(requestBody) > 0 {
		reqFields := parseRequestBody(requestBody, withoutContent)
		if reqFields.inputMessages != "" {
			span.SetAttributes(attribute.String("gen_ai.prompt", reqFields.inputMessages))
		}
		if reqFields.model != "" {
			span.SetAttributes(attribute.String("gen_ai.request.model", reqFields.model))
		}
		streaming = reqFields.streaming
	}

	responsesAPI := strings.HasSuffix(req.URL.Path, "/responses") || strings.HasSuffix(req.URL.Path, "/responses/compact")

	// Inject span context into request headers and update request context
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))
	req = req.WithContext(ctx)

	// Make the actual request via next middleware/transport
	resp, err := next(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		span.End()
		return resp, err
	}

	chatAcc := chatCompletionAccumulator{withoutContent: withoutContent}
	respTerminal := responsesTerminal{withoutContent: withoutContent}
	var chatSawDone bool
	var streamErr error

	br := traceutil.NewBufferedReader(resp.Body, func(buf *bytes.Buffer, readErr error) {
		data := buf.Bytes()
		if len(data) == 0 {
			if resp.StatusCode >= 400 {
				apiErr := fmt.Errorf("HTTP %d", resp.StatusCode)
				span.RecordError(apiErr)
				span.SetStatus(codes.Error, apiErr.Error())
			}
			// readErr is the error that ended the read (e.g. context.Canceled); record it so run has real error
			if readErr != nil && readErr != io.EOF {
				span.RecordError(readErr)
				span.SetStatus(codes.Error, readErr.Error())
			}
			span.End()
			return
		}

		if resp.StatusCode >= 400 {
			// Record an error so backends (e.g. LangSmith) show the trace as failed and populate run.error
			apiErr := fmt.Errorf("HTTP %d: %s", resp.StatusCode, traceutil.TruncateString(data, 500))
			span.RecordError(apiErr)
			span.SetStatus(codes.Error, apiErr.Error())
		}
		// Early stream termination: use real error from read (e.g. context.Canceled) or synthetic "Cancelled".
		// Chat Completions streams end with "data: [DONE]"; Responses API streams
		// end with one of three terminal events: response.completed,
		// response.incomplete (e.g. max_output_tokens), or response.failed.
		// See https://developers.openai.com/api/docs/guides/streaming-responses.
		var incompleteStream bool
		if resp.StatusCode < 400 && streaming {
			if responsesAPI {
				incompleteStream = respTerminal.response == nil
			} else {
				incompleteStream = !chatSawDone
			}
		}
		if incompleteStream {
			endErr := readErr
			if endErr == nil || endErr == io.EOF {
				endErr = fmt.Errorf("Cancelled")
			}
			span.RecordError(endErr)
			span.SetStatus(codes.Error, endErr.Error())
		}

		var completion string
		var usage usageInfo
		var responseFailure error
		streamingLive := streaming && resp.StatusCode < 400
		if responsesAPI {
			switch {
			case streamingLive:
				completion, usage, responseFailure = respTerminal.spanContent()
				if respTerminal.response == nil && streamErr != nil {
					responseFailure = fmt.Errorf("%w: %w", errResponsesUnreadableStream, streamErr)
				}
			case streaming:
				completion, usage, responseFailure = extractStreamingResponsesCompletion(data)
			default:
				completion, usage, responseFailure = extractResponsesCompletion(data, withoutContent)
			}
		} else if streamingLive {
			// A malformed line invalidates the whole body, as in the batch form.
			if streamErr == nil {
				completion, usage = chatAcc.spanContent()
			}
		} else if streaming {
			completion, usage = extractStreamingCompletion(data)
		} else {
			completion, usage = extractCompletionFromResponse(data, withoutContent)
		}

		// The streaming extractors above only parse HTTP error bodies and don't
		// take withoutContent, so this check keeps their output off the span.
		if completion != "" && !withoutContent {
			span.SetAttributes(attribute.String("gen_ai.completion", completion))
		}
		if usage.Model != "" {
			span.SetAttributes(responseModelKey.String(usage.Model))
		}
		if usage.HasUsage {
			// langsmith.usage_metadata is the converter's preferred,
			// cost-driving path (token-detail breakdown for cache/reasoning/audio).
			if len(usage.UsageMetadata) > 0 {
				if out, err := json.Marshal(usage.UsageMetadata); err == nil {
					span.SetAttributes(usageMetadataKey.String(string(out)))
				}
			}
			// Flat gen_ai.usage.* attributes drive Thread-list aggregation, which
			// reads token counts from root spans; input/output propagate to the parent.
			inputTokens := int64(usage.InputTokens)
			span.SetAttributes(usageInputTokensKey.Int64(inputTokens))
			outputTokens := int64(usage.OutputTokens)
			span.SetAttributes(usageOutputTokensKey.Int64(outputTokens))
			if usage.TotalTokens > 0 {
				span.SetAttributes(usageTotalTokensKey.Int64(int64(usage.TotalTokens)))
			}
			if parentSpan.SpanContext().IsValid() && parentSpan.IsRecording() {
				parentSpan.SetAttributes(
					usageInputTokensKey.Int64(inputTokens),
					usageOutputTokensKey.Int64(outputTokens),
				)
			}
			// service_tier is a price modifier, not a token count, so it goes in metadata.
			if usage.ServiceTier != "" {
				span.SetAttributes(serviceTierKey.String(usage.ServiceTier))
			}
		}
		if responseFailure != nil {
			// A truncated JSON event is a symptom of the read failure.
			if errors.Is(responseFailure, errResponsesUnreadableStream) && readErr != nil && readErr != io.EOF {
				responseFailure = readErr
			}
			span.RecordError(responseFailure)
			span.SetStatus(codes.Error, responseFailure.Error())
		}
		if resp.StatusCode < 400 && !incompleteStream && responseFailure == nil {
			span.SetStatus(codes.Ok, "")
		}
		span.End()
	})
	// LangSmith ingest reads new_token to derive first_token_time; skip on
	// HTTP errors so an error body doesn't inflate it.
	if streaming && resp.StatusCode < 400 {
		isMatch, feed := isFirstContentChat, chatAcc.feed
		if responsesAPI {
			isMatch, feed = isFirstContentResponses, respTerminal.feed
		}
		var sentNewToken bool
		scanner := traceutil.NewSSEScanner(func(chunk map[string]any) {
			feed(chunk)
			if !sentNewToken && isMatch(chunk) {
				sentNewToken = true
				span.AddEvent("new_token")
			}
		})
		// Only Chat sends [DONE]; Responses signals with a terminal event.
		scanner.OnDone = func() { chatSawDone = true }
		scanner.OnError = func(err error) { streamErr = err }
		traceutil.ScanSSE(br, scanner)
		br.LimitBuffer(500)
	}
	resp.Body = br

	return resp, nil
}

// Chat streams open with a delta.role-only preamble; with n>1, content can
// land first on any choice index.
func isFirstContentChat(chunk map[string]any) bool {
	choices, ok := chunk["choices"].([]any)
	if !ok {
		return false
	}
	for _, raw := range choices {
		choice, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		// Legacy /v1/completions: text on the choice itself.
		if text, ok := choice["text"].(string); ok && text != "" {
			return true
		}
		delta, ok := choice["delta"].(map[string]any)
		if !ok {
			continue
		}
		if text, ok := delta["content"].(string); ok && text != "" {
			return true
		}
		if tcs, ok := delta["tool_calls"].([]any); ok && len(tcs) > 0 {
			return true
		}
	}
	return false
}

// Responses API uses *.delta event types for tokens; lifecycle envelopes
// (response.created, .in_progress, .completed, …) don't.
func isFirstContentResponses(chunk map[string]any) bool {
	t, _ := chunk["type"].(string)
	return strings.HasSuffix(t, ".delta")
}

// isOpenAIEndpoint returns true if the path matches a known OpenAI API endpoint.
func isOpenAIEndpoint(path string) bool {
	return strings.HasSuffix(path, "/chat/completions") ||
		strings.HasSuffix(path, "/completions") ||
		strings.HasSuffix(path, "/embeddings") ||
		strings.HasSuffix(path, "/responses") ||
		strings.HasSuffix(path, "/responses/compact")
}

// getSpanName returns an appropriate span name based on the API endpoint.
func getSpanName(path string) string {
	if strings.HasSuffix(path, "/chat/completions") {
		return "openai.chat.completion"
	}
	if strings.HasSuffix(path, "/completions") {
		return "openai.completion"
	}
	if strings.HasSuffix(path, "/embeddings") {
		return "openai.embedding"
	}
	if strings.HasSuffix(path, "/responses/compact") {
		return "openai.responses.compact"
	}
	if strings.HasSuffix(path, "/responses") {
		return "openai.responses"
	}
	return "openai.request"
}

// getOperationName returns the operation name for Gen AI semantic conventions.
func getOperationName(path string) string {
	if strings.HasSuffix(path, "/chat/completions") {
		return "chat"
	}
	if strings.HasSuffix(path, "/completions") {
		return "completion"
	}
	if strings.HasSuffix(path, "/embeddings") {
		return "embedding"
	}
	if strings.HasSuffix(path, "/responses/compact") {
		return "responses.compact"
	}
	if strings.HasSuffix(path, "/responses") {
		return "responses"
	}
	return "request"
}

// requestFields holds fields extracted from the request body.
type requestFields struct {
	inputMessages string
	model         string
	streaming     bool
}

// parseRequestBody extracts input messages, model, and streaming flag from
// the request body.
// withoutContent skips the input messages.
func parseRequestBody(body []byte, withoutContent bool) requestFields {
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		return requestFields{}
	}

	var fields requestFields

	// Model
	fields.model, _ = req["model"].(string)

	// Streaming
	fields.streaming, _ = req["stream"].(bool)

	if withoutContent {
		return fields
	}

	// Input messages — chat completions
	if messages, ok := req["messages"].([]any); ok && len(messages) > 0 {
		fields.inputMessages = marshalMessages(messages)
		return fields
	}

	// Input — Responses API (string or array)
	if input, ok := req["input"]; ok {
		var msgs []any
		if instr, ok := req["instructions"].(string); ok && instr != "" {
			msgs = append(msgs, map[string]any{"role": "system", "content": instr})
		}
		switch v := input.(type) {
		case string:
			msgs = append(msgs, map[string]any{"role": "user", "content": v})
		case []any:
			msgs = append(msgs, normalizeResponsesInput(v)...)
		}
		if len(msgs) > 0 {
			fields.inputMessages = marshalMessages(msgs)
		}
		return fields
	}

	// Input — legacy completions
	if prompt, ok := req["prompt"].(string); ok {
		fields.inputMessages = marshalMessages([]any{map[string]any{"role": "user", "content": prompt}})
	}

	return fields
}

// marshalMessages wraps a messages slice in {"messages":[...]} and marshals to JSON.
func marshalMessages(messages []any) string {
	out, err := json.Marshal(map[string]any{"messages": messages})
	if err != nil {
		return ""
	}
	return string(out)
}

// normalizeResponsesInput converts Responses API input items into
// chat-completions messages that LangSmith can render.
func normalizeResponsesInput(items []any) []any {
	out := make([]any, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			out = append(out, item)
			continue
		}

		itemType, _ := m["type"].(string)

		// Items with a role are messages.
		if role, ok := m["role"].(string); ok {
			msg := map[string]any{"role": role}
			switch content := m["content"].(type) {
			case string:
				msg["content"] = content
			case []any:
				if text := flattenContentParts(content); text != "" {
					msg["content"] = text
				} else {
					b, _ := json.Marshal(content)
					msg["content"] = string(b)
				}
			}
			out = append(out, msg)
			continue
		}

		// Non-message items: convert to chat-completions equivalents.
		switch itemType {
		case "function_call_output":
			out = append(out, toolOutputFromItem(m, "call_id"))
		case "computer_call_output":
			out = append(out, toolOutputFromItem(m, "call_id"))
		case "mcp_call_output":
			out = append(out, toolOutputFromItem(m, "id"))
		case "mcp_approval_response":
			msg := map[string]any{"role": "tool"}
			if reqID, ok := m["approval_request_id"].(string); ok {
				msg["tool_call_id"] = reqID
			}
			approved, _ := m["approve"].(bool)
			msg["content"] = fmt.Sprintf("approved: %v", approved)
			out = append(out, msg)
		case "local_shell_call_output":
			out = append(out, toolOutputFromItem(m, "id"))
		case "shell_call_output":
			out = append(out, toolOutputFromShellCall(m))
		case "apply_patch_call_output":
			out = append(out, toolOutputFromItem(m, "call_id"))
		case "custom_tool_call_output":
			out = append(out, toolOutputFromItem(m, "call_id"))
		case "tool_search_output":
			msg := map[string]any{"role": "tool"}
			if tools, ok := m["tools"].([]any); ok {
				b, _ := json.Marshal(tools)
				msg["content"] = string(b)
			}
			out = append(out, msg)
		case "reasoning":
			if text := extractSummaryText(m); text != "" {
				out = append(out, map[string]any{
					"role":    "assistant",
					"content": "[reasoning] " + text,
				})
			}
		case "item_reference", "compaction":
			continue
		default:
			if tc, ok := responsesItemToToolCall(itemType, m); ok {
				out = append(out, map[string]any{
					"role":       "assistant",
					"tool_calls": []any{tc},
				})
			} else if itemType != "" {
				out = append(out, map[string]any{
					"role":    "assistant",
					"content": "[" + itemType + "]",
				})
			}
		}
	}
	return out
}

// toolOutputFromItem builds a tool-output message from a Responses API output item.
func toolOutputFromItem(m map[string]any, idKey string) map[string]any {
	msg := map[string]any{"role": "tool"}
	if callID, ok := m[idKey].(string); ok {
		msg["tool_call_id"] = callID
	}
	switch v := m["output"].(type) {
	case string:
		msg["content"] = v
	case []any:
		if text := flattenContentParts(v); text != "" {
			msg["content"] = text
		} else {
			b, _ := json.Marshal(v)
			msg["content"] = string(b)
		}
	}
	return msg
}

// toolOutputFromShellCall builds a tool-output message from a shell_call_output.
// The output field is an array of {stdout, stderr, outcome} objects.
func toolOutputFromShellCall(m map[string]any) map[string]any {
	msg := map[string]any{"role": "tool"}
	if callID, ok := m["call_id"].(string); ok {
		msg["tool_call_id"] = callID
	}
	if outputs, ok := m["output"].([]any); ok {
		var sb strings.Builder
		for _, o := range outputs {
			om, ok := o.(map[string]any)
			if !ok {
				continue
			}
			if s, ok := om["stdout"].(string); ok && s != "" {
				sb.WriteString(s)
			}
			if s, ok := om["stderr"].(string); ok && s != "" {
				if sb.Len() > 0 {
					sb.WriteByte('\n')
				}
				sb.WriteString(s)
			}
		}
		msg["content"] = sb.String()
	}
	return msg
}

// responsesItemToToolCall converts a Responses API tool item into a
// chat-completions tool_call. Returns false for unknown types.
func responsesItemToToolCall(itemType string, m map[string]any) (map[string]any, bool) {
	switch itemType {
	case "function_call":
		name, _ := m["name"].(string)
		args, _ := m["arguments"].(string)
		return chatToolCall(m["call_id"], name, args), true
	case "web_search_call":
		args := make(map[string]any)
		if status, ok := m["status"].(string); ok {
			args["status"] = status
		}
		if action, ok := m["action"].(map[string]any); ok {
			if q, ok := action["query"].(string); ok {
				args["query"] = q
			}
		}
		b, _ := json.Marshal(args)
		return chatToolCall(m["id"], "web_search", string(b)), true
	case "file_search_call":
		args := make(map[string]any)
		if q, ok := m["queries"].([]any); ok {
			args["queries"] = q
		}
		if r, ok := m["results"].([]any); ok {
			args["results"] = r
		}
		b, _ := json.Marshal(args)
		return chatToolCall(m["id"], "file_search", string(b)), true
	case "code_interpreter_call":
		args := make(map[string]any)
		if code, ok := m["code"].(string); ok {
			args["code"] = code
		}
		if r, ok := m["outputs"].([]any); ok {
			args["outputs"] = r
		}
		b, _ := json.Marshal(args)
		return chatToolCall(m["id"], "code_interpreter", string(b)), true
	case "computer_call":
		args := make(map[string]any)
		if action, ok := m["action"].(map[string]any); ok {
			args["action"] = action
		}
		b, _ := json.Marshal(args)
		return chatToolCall(m["call_id"], "computer", string(b)), true
	case "mcp_call":
		name := "mcp"
		if sl, ok := m["server_label"].(string); ok {
			if tn, ok := m["name"].(string); ok {
				name = sl + ":" + tn
			}
		}
		args, _ := m["arguments"].(string)
		if args == "" {
			args = "{}"
		}
		return chatToolCall(m["id"], name, args), true
	case "mcp_list_tools":
		return chatToolCall(m["id"], "mcp_list_tools", marshalToolArgs(m, "server_label")), true
	case "mcp_approval_request":
		name := "mcp_approval_request"
		if n, ok := m["name"].(string); ok {
			name = n
		}
		args, _ := m["arguments"].(string)
		if args == "" {
			args = "{}"
		}
		return chatToolCall(m["id"], name, args), true
	case "image_generation_call":
		return chatToolCall(m["id"], "image_generation", marshalToolArgs(m, "status")), true
	case "local_shell_call":
		args := make(map[string]any)
		if action, ok := m["action"].(map[string]any); ok {
			args["action"] = action
		}
		b, _ := json.Marshal(args)
		return chatToolCall(m["call_id"], "local_shell", string(b)), true
	case "shell_call":
		args := make(map[string]any)
		if action, ok := m["action"].(map[string]any); ok {
			args["action"] = action
		}
		b, _ := json.Marshal(args)
		return chatToolCall(m["call_id"], "shell", string(b)), true
	case "apply_patch_call":
		args := make(map[string]any)
		if op, ok := m["operation"].(map[string]any); ok {
			args["operation"] = op
		}
		b, _ := json.Marshal(args)
		return chatToolCall(m["call_id"], "apply_patch", string(b)), true
	case "tool_search_call":
		args := make(map[string]any)
		if a, ok := m["arguments"]; ok {
			args["arguments"] = a
		}
		b, _ := json.Marshal(args)
		return chatToolCall(m["call_id"], "tool_search", string(b)), true
	default:
		return nil, false
	}
}

// extractSummaryText extracts text from a reasoning item's summary.
func extractSummaryText(m map[string]any) string {
	summary, ok := m["summary"].([]any)
	if !ok {
		return ""
	}
	var b strings.Builder
	for _, s := range summary {
		sMap, ok := s.(map[string]any)
		if !ok {
			continue
		}
		if text, ok := sMap["text"].(string); ok {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(text)
		}
	}
	return b.String()
}

// flattenContentParts extracts text from Responses API content part arrays.
func flattenContentParts(parts []any) string {
	var b strings.Builder
	for _, part := range parts {
		pm, ok := part.(map[string]any)
		if !ok {
			continue
		}
		switch pm["type"] {
		case "input_text", "output_text", "text":
			if text, ok := pm["text"].(string); ok {
				if b.Len() > 0 {
					b.WriteByte('\n')
				}
				b.WriteString(text)
			}
		case "refusal":
			if text, ok := pm["refusal"].(string); ok {
				if b.Len() > 0 {
					b.WriteByte('\n')
				}
				b.WriteString(text)
			}
		}
	}
	return b.String()
}

// extractStreamingCompletion parses an SSE response body, aggregates
// delta.content and delta.tool_calls across chunks, and extracts usage from
// the chunk that contains it (last chunk when stream_options.include_usage is set).
func extractStreamingCompletion(data []byte) (string, usageInfo) {
	var acc chatCompletionAccumulator
	if err := traceutil.ParseSSEChunksFunc(bytes.NewReader(data), acc.feed); err != nil {
		return "", usageInfo{}
	}
	return acc.spanContent()
}

// newChatCompletionAccumulator returns a chunk feeder and a finalizer sharing
// one set of state, so deltas can be folded in as they arrive rather than
// retaining the body. Both the streaming and whole-body paths drive this pair.
// chatCompletionAccumulator folds Chat Completions SSE deltas into a single
// assistant message. Both the streaming path and the whole-body form feed it
// chunk by chunk, so neither has to retain the response.
type chatCompletionAccumulator struct {
	content   strings.Builder
	toolCalls []*chatToolCallAcc
	usage     usageInfo
	model     string
	// withoutContent skips choice deltas, so no text or tool calls are
	// accumulated and spanContent returns only usage.
	withoutContent bool
}

// chatToolCallAcc accumulates one tool call across deltas: id, type and
// function name arrive once, arguments in fragments.
type chatToolCallAcc struct {
	ID   string
	Type string
	Name string
	Args strings.Builder
}

// feed merges one decoded chunk into the running message.
func (a *chatCompletionAccumulator) feed(chunk map[string]any) {
	if choices, ok := chunk["choices"].([]any); ok && len(choices) > 0 && !a.withoutContent {
		if choice, ok := choices[0].(map[string]any); ok {
			if delta, ok := choice["delta"].(map[string]any); ok {
				// Aggregate text a.content
				if text, ok := delta["content"].(string); ok {
					a.content.WriteString(text)
				}
				// Aggregate tool call deltas
				if tcs, ok := delta["tool_calls"].([]any); ok {
					for _, tc := range tcs {
						tcMap, ok := tc.(map[string]any)
						if !ok {
							continue
						}
						idx := 0
						if idxF, ok := tcMap["index"].(float64); ok {
							idx = int(idxF)
						}
						for len(a.toolCalls) <= idx {
							a.toolCalls = append(a.toolCalls, &chatToolCallAcc{})
						}
						if id, ok := tcMap["id"].(string); ok {
							a.toolCalls[idx].ID = id
						}
						if typ, ok := tcMap["type"].(string); ok {
							a.toolCalls[idx].Type = typ
						}
						if fn, ok := tcMap["function"].(map[string]any); ok {
							if name, ok := fn["name"].(string); ok {
								a.toolCalls[idx].Name = name
							}
							if args, ok := fn["arguments"].(string); ok {
								a.toolCalls[idx].Args.WriteString(args)
							}
						}
					}
				}
			}
		}
	}

	// service_tier and model ride at the top level of each chunk.
	if st, ok := chunk["service_tier"].(string); ok && st != "" {
		a.usage.ServiceTier = st
	}
	if model, ok := chunk["model"].(string); ok && model != "" {
		a.model = model
	}
	// Extract a.usage (present in the last chunk when include_usage is set)
	if usageMap, ok := chunk["usage"].(map[string]any); ok {
		a.usage = buildOpenAIUsage(usageMap, a.usage.ServiceTier)
	}
}

// spanContent renders the accumulated deltas as the {"messages":[...]} span
// attribute value and its usage.
func (a *chatCompletionAccumulator) spanContent() (string, usageInfo) {
	usage := a.usage
	usage.Model = a.model
	text := a.content.String()

	// Build assistant message
	msg := map[string]any{"role": "assistant"}
	if text != "" {
		msg["content"] = text
	}
	if len(a.toolCalls) > 0 {
		tcOut := make([]map[string]any, len(a.toolCalls))
		for i, tc := range a.toolCalls {
			tcOut[i] = map[string]any{
				"id":   tc.ID,
				"type": tc.Type,
				"function": map[string]any{
					"name":      tc.Name,
					"arguments": tc.Args.String(),
				},
			}
		}
		msg["tool_calls"] = tcOut
	}

	if len(msg) == 1 {
		// Only "role" — no a.content or tool calls
		return "", usage
	}
	return marshalMessages([]any{msg}), usage
}

// usageInfo holds token usage information.
// HasUsage distinguishes "provider returned usage with 0 tokens" from
// "provider omitted the usage field entirely."
type usageInfo struct {
	InputTokens  int
	OutputTokens int
	TotalTokens  int
	HasUsage     bool
	// UsageMetadata is the LangSmith usage_metadata object (input/output token
	// totals plus the per-dimension token-detail breakdown that drives cost).
	UsageMetadata map[string]any
	// ServiceTier is the response service tier (e.g. default/flex/priority), a
	// price modifier recorded as run metadata rather than a token count.
	ServiceTier string
	// Model is the response's top-level model, recorded as gen_ai.response.model.
	Model string
}

// openAIUsagePricingBucket is the model_price_map bucket for tiered or long-context
// billing. Empty when default rates apply. Metadata-only tiers like "default" are excluded.
// OpenAI's newer models report Priority processing as "fast", and price maps
// store its rates under "priority".
func openAIUsagePricingBucket(serviceTier string, inputTokens int) string {
	tier := serviceTier
	switch tier {
	case "default":
		tier = ""
	case "fast":
		tier = "priority"
	}
	if inputTokens > openAILongContextInputThreshold {
		return openAIUsageDetailKey(tier, "long_context")
	}
	return tier
}

// openAIUsageDetailKey builds a usage_metadata token-detail key, prefixing suffix
// when a pricing bucket applies (e.g. "flex" + "cache_read" -> "flex_cache_read").
func openAIUsageDetailKey(bucket, suffix string) string {
	if bucket == "" {
		return suffix
	}
	return bucket + "_" + suffix
}

// setOpenAIUsageRemainder records tokens billed at the pricing-bucket rate after
// specialized buckets (cache_read, cache_write, reasoning) are accounted for.
func setOpenAIUsageRemainder(details map[string]any, bucket string, total, accounted int) {
	if bucket == "" {
		return
	}
	if remainder := total - accounted; remainder > 0 {
		details[bucket] = remainder
	}
}

// buildOpenAIUsage parses the two OpenAI usage shapes into usageInfo and the
// LangSmith usage_metadata breakdown.
//
// Chat Completions (https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create):
//
//	"usage": {
//	  "prompt_tokens": 2006,
//	  "completion_tokens": 300,
//	  "total_tokens": 2306,
//	  "prompt_tokens_details": {
//	    "cached_tokens": 1920,
//	    "audio_tokens": 0
//	  },
//	  "completion_tokens_details": {
//	    "reasoning_tokens": 64,
//	    "audio_tokens": 0,
//	    "accepted_prediction_tokens": 0,
//	    "rejected_prediction_tokens": 0
//	  }
//	}
//
// Responses (https://developers.openai.com/api/reference/resources/responses/methods/create):
//
//	"usage": {
//	  "input_tokens": 2006,
//	  "input_tokens_details": {"cached_tokens": 1920, "cache_write_tokens": 64},
//	  "output_tokens": 300,
//	  "output_tokens_details": {"reasoning_tokens": 64},
//	  "total_tokens": 2306
//	}
func buildOpenAIUsage(usageMap map[string]any, serviceTier string) usageInfo {
	getInt := func(m map[string]any, key string) int {
		if v, ok := m[key].(float64); ok {
			return int(v)
		}
		return 0
	}
	getNested := func(key string) map[string]any {
		if m, ok := usageMap[key].(map[string]any); ok {
			return m
		}
		return nil
	}

	// Detect the Responses-API shape; default to Chat Completions naming.
	inputKey, outputKey := "prompt_tokens", "completion_tokens"
	inDetailsKey, outDetailsKey := "prompt_tokens_details", "completion_tokens_details"
	if _, ok := usageMap["input_tokens"]; ok {
		inputKey, outputKey = "input_tokens", "output_tokens"
		inDetailsKey, outDetailsKey = "input_tokens_details", "output_tokens_details"
	}

	input := getInt(usageMap, inputKey)
	output := getInt(usageMap, outputKey)
	total := getInt(usageMap, "total_tokens")
	if total == 0 {
		total = input + output
	}

	bucket := openAIUsagePricingBucket(serviceTier, input)
	cacheReadKey := openAIUsageDetailKey(bucket, "cache_read")
	reasoningKey := openAIUsageDetailKey(bucket, "reasoning")

	// Detail keys mirror langchain-openai's _create_usage_metadata so cost is
	// identical across the Go and Python ingest stacks. accepted/rejected
	// prediction tokens are intentionally omitted: they are already counted in
	// completion_tokens and have no distinct price dimension, so the cost engine
	// charges them at the default output rate via the remainder.
	inputTokenDetails := map[string]any{}
	var cacheRead, cacheWrite, reasoning int
	if d := getNested(inDetailsKey); d != nil {
		if v := getInt(d, "cached_tokens"); v > 0 {
			cacheRead = v
			inputTokenDetails[cacheReadKey] = v
		}
		// ponytail: tiered writes stay in the tier remainder because price maps
		// often lack <tier>_cache_write and the cost engine would fall back to
		// the base rate. Emit them once the cost engine falls back to the tier.
		if v := getInt(d, "cache_write_tokens"); v > 0 && bucket == "" {
			cacheWrite = v
			inputTokenDetails["cache_write"] = v
		}
		if v := getInt(d, "audio_tokens"); v > 0 {
			inputTokenDetails["audio"] = v
		}
	}
	outputTokenDetails := map[string]any{}
	if d := getNested(outDetailsKey); d != nil {
		if v := getInt(d, "reasoning_tokens"); v > 0 {
			reasoning = v
			outputTokenDetails[reasoningKey] = v
		}
		if v := getInt(d, "audio_tokens"); v > 0 {
			outputTokenDetails["audio"] = v
		}
	}
	setOpenAIUsageRemainder(inputTokenDetails, bucket, input, cacheRead+cacheWrite)
	setOpenAIUsageRemainder(outputTokenDetails, bucket, output, reasoning)

	um := map[string]any{}
	if input > 0 {
		um["input_tokens"] = input
	}
	if output > 0 {
		um["output_tokens"] = output
	}
	if input > 0 || output > 0 {
		um["total_tokens"] = total
	}
	if len(inputTokenDetails) > 0 {
		um["input_token_details"] = inputTokenDetails
	}
	if len(outputTokenDetails) > 0 {
		um["output_token_details"] = outputTokenDetails
	}

	return usageInfo{
		InputTokens:   input,
		OutputTokens:  output,
		TotalTokens:   total,
		HasUsage:      true,
		UsageMetadata: um,
		ServiceTier:   serviceTier,
	}
}

// extractCompletionFromResponse extracts the assistant message and usage from
// an OpenAI response. Returns a {"messages":[message]} JSON string.
// withoutContent skips the message and returns only usage.
func extractCompletionFromResponse(body []byte, withoutContent bool) (string, usageInfo) {
	var resp map[string]any
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", usageInfo{}
	}

	usage := extractResponsesUsage(resp)
	if withoutContent {
		return "", usage
	}

	if choices, ok := resp["choices"].([]any); ok && len(choices) > 0 {
		if choice, ok := choices[0].(map[string]any); ok {
			// Chat completions — full message object (has role, content, tool_calls, etc.)
			if message, ok := choice["message"].(map[string]any); ok {
				return marshalMessages([]any{message}), usage
			}
			// Legacy completions — wrap text in an assistant message
			if text, ok := choice["text"].(string); ok {
				return marshalMessages([]any{map[string]any{"role": "assistant", "content": text}}), usage
			}
		}
	}

	return "", usage
}

// --- Responses API (/v1/responses) ---

// extractResponsesCompletion extracts completion, usage, and any response-level
// failure from a non-streaming Responses API response.
// withoutContent skips the completion.
func extractResponsesCompletion(body []byte, withoutContent bool) (string, usageInfo, error) {
	var resp map[string]any
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", usageInfo{}, nil
	}
	if withoutContent {
		return "", extractResponsesUsage(resp), responsesFailure(resp, "")
	}
	if object, _ := resp["object"].(string); object == "response.compaction" {
		return extractResponsesCompactOutput(resp), extractResponsesUsage(resp), responsesFailure(resp, "")
	}
	return extractResponsesOutput(resp), extractResponsesUsage(resp), responsesFailure(resp, "")
}

// extractStreamingResponsesCompletion extracts completion and usage from a
// streaming Responses API response. The OpenAI spec defines three terminal
// events that carry the full response object (including usage):
// response.completed, response.incomplete, and response.failed.
// See https://platform.openai.com/docs/api-reference/responses-streaming
func extractStreamingResponsesCompletion(data []byte) (string, usageInfo, error) {
	var terminal responsesTerminal
	parseErr := traceutil.ParseSSEChunksFunc(bytes.NewReader(data), terminal.feed)
	if terminal.response == nil && parseErr != nil {
		return "", usageInfo{}, fmt.Errorf("%w: %w", errResponsesUnreadableStream, parseErr)
	}
	return terminal.spanContent()
}

// responsesTerminal holds a Responses API terminal event: the response object
// it carries plus the status its event type implies. A nil response means no
// terminal event arrived, which is how a truncated stream is detected.
type responsesTerminal struct {
	response map[string]any
	status   string
	// withoutContent skips the completion; usage and failure status are still
	// reported.
	withoutContent bool
}

// feed keeps the first terminal event and ignores later ones.
func (t *responsesTerminal) feed(chunk map[string]any) {
	if t.response != nil {
		return
	}
	switch msgType, _ := chunk["type"].(string); msgType {
	case "response.completed", "response.incomplete", "response.failed":
		response, ok := chunk["response"].(map[string]any)
		if !ok {
			return
		}
		// Terminal events are named response.<status>, so the event type
		// supplies the status when the response object omits it.
		t.response = response
		t.status = strings.TrimPrefix(msgType, "response.")
	}
}

// errResponsesFailed is a Responses API response the API accepted (HTTP 2xx)
// but did not fulfil: status "failed", which OpenAI reports with usage: null.
// See https://platform.openai.com/docs/api-reference/responses/object
var errResponsesFailed = errors.New("response failed")

// errResponsesUnreadableStream is a stream whose SSE would not parse, so no
// terminal event or usage was recovered. Its bytes may still contain a terminal
// marker, which is why the caller's truncation check cannot catch it.
var errResponsesUnreadableStream = errors.New("unreadable response stream")

// responsesFailure returns a non-nil error for a Responses API response object
// whose status is "failed", falling back to eventStatus when the object omits
// the field. Other statuses are not faults: "incomplete" is a truncated but
// successful generation, and "queued"/"in_progress" are pending.
func responsesFailure(resp map[string]any, eventStatus string) error {
	status, ok := resp["status"].(string)
	if !ok {
		status = eventStatus
	}
	if status != "failed" {
		return nil
	}
	respErr, _ := resp["error"].(map[string]any)
	if msg, _ := respErr["message"].(string); msg != "" {
		return fmt.Errorf("%w: %s", errResponsesFailed, msg)
	}
	return errResponsesFailed
}

// extractResponsesUsage extracts usage from a Responses API response object.
// The Responses API uses input_tokens/output_tokens (not prompt_tokens/completion_tokens).
func extractResponsesUsage(resp map[string]any) usageInfo {
	var serviceTier string
	if st, ok := resp["service_tier"].(string); ok && st != "" {
		serviceTier = st
	}
	var usage usageInfo
	if usageMap, ok := resp["usage"].(map[string]any); ok {
		usage = buildOpenAIUsage(usageMap, serviceTier)
	} else {
		usage.ServiceTier = serviceTier
	}
	usage.Model, _ = resp["model"].(string)
	return usage
}

// extractResponsesOutput builds a chat-completions output from a Responses API response.
func extractResponsesOutput(resp map[string]any) string {
	output, ok := resp["output"].([]any)
	if !ok || len(output) == 0 {
		return ""
	}

	var textParts []string
	var refusalParts []string
	var reasoningParts []string
	var toolCalls []map[string]any

	for _, item := range output {
		itemMap, ok := item.(map[string]any)
		if !ok {
			continue
		}
		itemType, _ := itemMap["type"].(string)
		switch itemType {
		case "message":
			if content, ok := itemMap["content"].([]any); ok {
				for _, block := range content {
					blockMap, ok := block.(map[string]any)
					if !ok {
						continue
					}
					switch blockType, _ := blockMap["type"].(string); blockType {
					case "output_text":
						if text, ok := blockMap["text"].(string); ok {
							textParts = append(textParts, text)
						}
					case "refusal":
						if text, ok := blockMap["refusal"].(string); ok {
							refusalParts = append(refusalParts, text)
						}
					}
				}
			}
		case "reasoning":
			if text := extractSummaryText(itemMap); text != "" {
				reasoningParts = append(reasoningParts, text)
			}
		default:
			if tc, ok := responsesItemToToolCall(itemType, itemMap); ok {
				toolCalls = append(toolCalls, tc)
			}
		}
	}

	msg := map[string]any{"role": "assistant"}
	if len(textParts) > 0 {
		msg["content"] = strings.Join(textParts, "\n")
	}
	if len(refusalParts) > 0 {
		msg["refusal"] = strings.Join(refusalParts, "\n")
	}
	if len(reasoningParts) > 0 {
		msg["reasoning"] = strings.Join(reasoningParts, "\n")
	}
	if len(toolCalls) > 0 {
		msg["tool_calls"] = toolCalls
	}
	if len(msg) == 1 {
		return ""
	}
	return marshalMessages([]any{msg})
}

func extractResponsesCompactOutput(resp map[string]any) string {
	output, ok := resp["output"].([]any)
	if !ok || len(output) == 0 {
		return ""
	}

	var messages []any
	for _, item := range output {
		itemMap, ok := item.(map[string]any)
		if !ok {
			continue
		}
		itemType, _ := itemMap["type"].(string)
		role, ok := itemMap["role"].(string)
		if itemType != "message" || !ok {
			continue
		}

		msg := map[string]any{"role": role}
		switch content := itemMap["content"].(type) {
		case string:
			msg["content"] = content
		case []any:
			if text := flattenContentParts(content); text != "" {
				msg["content"] = text
			} else {
				b, _ := json.Marshal(content)
				msg["content"] = string(b)
			}
		}
		if len(msg) > 1 {
			messages = append(messages, msg)
		}
	}
	if len(messages) == 0 {
		return ""
	}
	return marshalMessages(messages)
}

// spanContent renders the terminal response as span content. A stream that
// produced no terminal event yields empty content and no failure.
func (t *responsesTerminal) spanContent() (string, usageInfo, error) {
	if t.response == nil {
		return "", usageInfo{}, nil
	}
	if t.withoutContent {
		return "", extractResponsesUsage(t.response), responsesFailure(t.response, t.status)
	}
	return extractResponsesOutput(t.response), extractResponsesUsage(t.response), responsesFailure(t.response, t.status)
}

// chatToolCall builds a tool_call in the chat-completions format.
func chatToolCall(id any, name, arguments string) map[string]any {
	tc := map[string]any{
		"type": "function",
		"function": map[string]any{
			"name":      name,
			"arguments": arguments,
		},
	}
	if s, ok := id.(string); ok {
		tc["id"] = s
	}
	return tc
}

// marshalToolArgs extracts the given keys from src into a JSON object string.
func marshalToolArgs(src map[string]any, keys ...string) string {
	args := make(map[string]any, len(keys))
	for _, k := range keys {
		if v, ok := src[k].(string); ok {
			args[k] = v
		}
	}
	b, _ := json.Marshal(args)
	return string(b)
}
