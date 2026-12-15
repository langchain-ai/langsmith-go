package mda

// Port of crates/mda/src/langsmith/agent_server/events.rs: Agent Server wire
// events, normalized before they reach command or output code.
//
// JSON values are the forms serde_json.go documents (objects keep their key
// order), so an interrupt map is walked in the order the server wrote it.

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

type runEventKind int

const (
	// runEventIgnored keeps the caller responsive to cancellation between
	// unhandled events.
	runEventIgnored runEventKind = iota
	runEventMessage
	runEventValues
	runEventError
)

// runEvent is one event of a run stream: a message, the run's state, or the
// raw payload of an error.
type runEvent struct {
	kind    runEventKind
	message chatMessage
	values  runState
	err     string
}

// chatMessage is an assistant chunk (text and the tool calls it names) or,
// with tool set, a tool's result.
type chatMessage struct {
	tool      bool
	name      string
	text      string
	toolCalls []toolCall
}

type toolCall struct {
	// key is the stable ID, stream index, or name used to avoid repeated
	// announcements.
	key  string
	name string
}

type runState struct {
	// reply is the last assistant text added or changed since the pre-run
	// snapshot; hasReply is false when there is none.
	reply      string
	hasReply   bool
	interrupts []pendingInterrupt
}

func decodeRunEvent(event sseEvent, previous any) (runEvent, error) {
	switch event.event {
	case "messages":
		data, err := parseSerdeJSON(event.data)
		if err != nil {
			return runEvent{}, fmt.Errorf("the Agent Server sent a malformed messages event: %w", err)
		}
		if pair, ok := data.([]any); ok && len(pair) > 0 {
			if message, ok := decodeChatMessage(pair[0]); ok {
				return runEvent{kind: runEventMessage, message: message}, nil
			}
		}
		return runEvent{kind: runEventIgnored}, nil
	case "values":
		values, err := parseSerdeJSON(event.data)
		if err != nil {
			return runEvent{}, fmt.Errorf("the Agent Server sent a malformed values event: %w", err)
		}
		state := runState{interrupts: pendingInterrupts(values)}
		state.reply, state.hasReply = lastAssistantText(values, previous)
		return runEvent{kind: runEventValues, values: state}, nil
	case "error":
		return runEvent{kind: runEventError, err: event.data}, nil
	}
	return runEvent{kind: runEventIgnored}, nil
}

// jsonField is value[key] when value is an object that has key.
func jsonField(value any, key string) (any, bool) {
	object, ok := value.(*OrderedObject)
	if !ok {
		return nil, false
	}
	return object.Get(key)
}

// jsonStringField is value[key] when it is a string.
func jsonStringField(value any, key string) (string, bool) {
	field, _ := jsonField(value, key)
	text, ok := field.(string)
	return text, ok
}

// jsonArrayField is value[key] when it is an array.
func jsonArrayField(value any, key string) ([]any, bool) {
	field, _ := jsonField(value, key)
	list, ok := field.([]any)
	return list, ok
}

var (
	assistantMessageTypes = []string{"ai", "AIMessageChunk", "AIMessage"}
	toolMessageTypes      = []string{"tool", "ToolMessage", "ToolMessageChunk"}
)

func decodeChatMessage(chunk any) (chatMessage, bool) {
	kind, _ := jsonStringField(chunk, "type")
	content, _ := jsonField(chunk, "content")
	switch {
	case slices.Contains(assistantMessageTypes, kind):
		return chatMessage{text: textContent(content), toolCalls: toolCallNames(chunk)}, true
	case slices.Contains(toolMessageTypes, kind):
		name, ok := jsonStringField(chunk, "name")
		if !ok {
			name = "tool"
		}
		return chatMessage{tool: true, name: name, text: textContent(content)}, true
	}
	return chatMessage{}, false
}

// textContent is the plain text of a message `content`, which is a string or
// a list of blocks.
func textContent(content any) string {
	switch content := content.(type) {
	case string:
		return content
	case []any:
		var text strings.Builder
		for _, block := range content {
			switch block := block.(type) {
			case string:
				text.WriteString(block)
			case *OrderedObject:
				if kind, _ := block.str("type"); kind == "text" {
					part, _ := block.str("text")
					text.WriteString(part)
				}
			}
		}
		return text.String()
	}
	return ""
}

// toolCallNames is every named tool call on an assistant chunk, with its
// announcement key.
//
// Streamed chunks carry `tool_call_chunks` (name on the first piece only,
// keyed by `id` or `index`); complete messages carry `tool_calls`.
func toolCallNames(chunk any) []toolCall {
	var calls []toolCall
	for _, field := range []string{"tool_call_chunks", "tool_calls"} {
		list, _ := jsonArrayField(chunk, field)
		for _, call := range list {
			name, ok := jsonStringField(call, "name")
			name = strings.TrimSpace(name)
			if !ok || name == "" {
				continue
			}
			var key string
			id, _ := jsonStringField(call, "id")
			index, hasIndex := jsonField(call, "index")
			switch {
			case id != "":
				key = id
			case hasIndex:
				rendered, _ := serdeJSONCompact(index)
				key = "index:" + rendered
			default:
				key = "name:" + name
			}
			calls = append(calls, toolCall{key: key, name: name})
		}
	}
	return calls
}

// lastAssistantText is the text of the last assistant message added or
// changed since the pre-run snapshot.
func lastAssistantText(values, previous any) (string, bool) {
	old, _ := jsonArrayField(previous, "messages")
	messages, ok := jsonArrayField(values, "messages")
	if !ok {
		return "", false
	}
	historyIsPrefix := len(messages) >= len(old) && slices.EqualFunc(messages[:len(old)], old, jsonValuesEqual)
	for index := len(messages) - 1; index >= 0; index-- {
		message := messages[index]
		if kind, _ := jsonStringField(message, "type"); !slices.Contains(assistantMessageTypes, kind) {
			continue
		}
		content, _ := jsonField(message, "content")
		if id, _ := jsonStringField(message, "id"); id != "" {
			if !assistantMessageChanged(old, id, content) {
				continue
			}
		} else if !historyIsPrefix || index < len(old) {
			// Without IDs, accept only a suffix after unchanged history.
			continue
		}
		text := textContent(content)
		return text, strings.TrimSpace(text) != ""
	}
	return "", false
}

// assistantMessageChanged reports whether the message with id is new, or
// reads differently than it did in old.
func assistantMessageChanged(old []any, id string, content any) bool {
	for _, before := range old {
		if beforeID, ok := jsonStringField(before, "id"); ok && beforeID == id {
			beforeContent, _ := jsonField(before, "content")
			return textContent(beforeContent) != textContent(content)
		}
	}
	return true
}

// jsonValuesEqual compares two decoded JSON values as serde_json does: objects
// regardless of key order, numbers by the value they parse to.
func jsonValuesEqual(a, b any) bool {
	switch a := a.(type) {
	case nil:
		return b == nil
	case bool:
		other, ok := b.(bool)
		return ok && a == other
	case string:
		other, ok := b.(string)
		return ok && a == other
	case json.Number:
		other, ok := b.(json.Number)
		return ok && serdeJSONNumber(a) == serdeJSONNumber(other)
	case []any:
		other, ok := b.([]any)
		return ok && slices.EqualFunc(a, other, jsonValuesEqual)
	case *OrderedObject:
		other, ok := b.(*OrderedObject)
		if !ok || a.Len() != other.Len() {
			return false
		}
		for _, key := range a.keys {
			theirs, found := other.Get(key)
			if !found || !jsonValuesEqual(a.values[key], theirs) {
				return false
			}
		}
		return true
	}
	return false
}
