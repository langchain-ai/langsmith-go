package mda

import (
	"reflect"
	"testing"
)

// chatJSON decodes text as the Agent Server client does.
func chatJSON(t *testing.T, text string) any {
	t.Helper()
	value, err := parseSerdeJSON(text)
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return value
}

func decodeTestEvent(event, data string) (runEvent, error) {
	return decodeRunEvent(sseEvent{event: event, data: data}, nil)
}

func TestMessageAliasesNormalizeToTheSameTypes(t *testing.T) {
	for _, kind := range []string{"ai", "AIMessage", "AIMessageChunk"} {
		data := `[{"type":"` + kind + `","content":["a",{"type":"text","text":"b"}],"tool_calls":[{"name":"read","id":"call"}]},{}]`
		got, err := decodeTestEvent("messages", data)
		want := runEvent{kind: runEventMessage, message: chatMessage{text: "ab", toolCalls: []toolCall{{key: "call", name: "read"}}}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: got %+v, %v", kind, got, err)
		}
	}
	for _, kind := range []string{"tool", "ToolMessage", "ToolMessageChunk"} {
		got, err := decodeTestEvent("messages", `[{"type":"`+kind+`","content":"result"},{}]`)
		want := runEvent{kind: runEventMessage, message: chatMessage{tool: true, name: "tool", text: "result"}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: got %+v, %v", kind, got, err)
		}
	}
}

func TestMalformedEventJSONKeepsItsContext(t *testing.T) {
	for _, kind := range []string{"messages", "values"} {
		_, err := decodeTestEvent(kind, "{")
		if err == nil {
			t.Fatalf("%s: malformed JSON was accepted", kind)
		}
		if want := "the Agent Server sent a malformed " + kind + " event: "; err.Error()[:min(len(err.Error()), len(want))] != want {
			t.Fatalf("got %q", err)
		}
	}
}

func TestUnhandledEventsAndMessageTypesAreIgnored(t *testing.T) {
	for _, tc := range [][2]string{
		{"metadata", "not JSON"},
		{"future-event", "{}"},
		{"messages", "[]"},
		{"messages", `[{"type":"human","content":"hello"},{}]`},
	} {
		got, err := decodeTestEvent(tc[0], tc[1])
		if err != nil || got.kind != runEventIgnored {
			t.Fatalf("%v: got %+v, %v", tc, got, err)
		}
	}
}

func TestRemoteErrorPayloadIsPreservedForTheCaller(t *testing.T) {
	data := `{"error":"Failure","message":"details"}`
	got, err := decodeTestEvent("error", data)
	if err != nil || got.kind != runEventError || got.err != data {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestTextContentReadsStringsAndTextBlocks(t *testing.T) {
	if got := textContent(chatJSON(t, `"hi"`)); got != "hi" {
		t.Fatalf("got %q", got)
	}
	blocks := chatJSON(t, `[{"type":"text","text":"a"},{"type":"tool_use","id":"x"},{"type":"text","text":"b"}]`)
	if got := textContent(blocks); got != "ab" {
		t.Fatalf("got %q", got)
	}
	if got := textContent(nil); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestToolCallNamesDedupeByIDOrIndex(t *testing.T) {
	chunk := chatJSON(t, `{"type":"AIMessageChunk","tool_call_chunks":[
		{"name":"query_db","id":"call_1","index":0},
		{"name":"","id":null,"index":0},
		{"name":"search","id":null,"index":1}]}`)
	want := []toolCall{{key: "call_1", name: "query_db"}, {key: "index:1", name: "search"}}
	if got := toolCallNames(chunk); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func assertLastAssistantText(t *testing.T, values, previous any, want string, wantOK bool) {
	t.Helper()
	got, ok := lastAssistantText(values, previous)
	if ok != wantOK || (ok && got != want) {
		t.Fatalf("got %q, %v; want %q, %v", got, ok, want, wantOK)
	}
}

func TestLastAssistantTextSkipsToolAndHumanMessages(t *testing.T) {
	values := chatJSON(t, `{"messages":[
		{"type":"human","content":"hi"},
		{"type":"ai","content":"hello"},
		{"type":"tool","content":"result"}]}`)
	assertLastAssistantText(t, values, nil, "hello", true)
	assertLastAssistantText(t, chatJSON(t, `{"messages":[]}`), nil, "", false)
}

func TestFallbackDoesNotReplayAPreviousAnswerOnAnEarlyInterrupt(t *testing.T) {
	values := chatJSON(t, `{"messages":[
		{"id":"human-1","type":"human","content":"hi"},
		{"id":"ai-1","type":"ai","content":"old answer"},
		{"id":"human-2","type":"human","content":"new question"}
	],"__interrupt__":[{"id":"review","value":"Continue?"}]}`)
	previous := chatJSON(t, `{"messages":[
		{"id":"human-1","type":"human","content":"hi"},
		{"id":"ai-1","type":"ai","content":"old answer"}]}`)
	assertLastAssistantText(t, values, previous, "", false)
}

func TestFallbackDoesNotReplayHistoryOnResume(t *testing.T) {
	before := chatJSON(t, `{"messages":[{"id":"ai-1","type":"ai","content":"before approval"}]}`)
	paused := chatJSON(t, `{"messages":[{"id":"ai-1","type":"ai","content":"before approval"}],"__interrupt__":[{"id":"again","value":"more review"}]}`)
	assertLastAssistantText(t, paused, before, "", false)
}

func TestFallbackKeepsNewUnstreamedAnswersWithRepeatedText(t *testing.T) {
	for _, withIDs := range []bool{true, false} {
		older, newer := `{"type":"ai","content":"same answer"}`, `{"type":"ai","content":"same answer"}`
		if withIDs {
			older, newer = `{"type":"ai","content":"same answer","id":"old"}`, `{"type":"ai","content":"same answer","id":"new"}`
		}
		before := chatJSON(t, `{"messages":[`+older+`]}`)
		after := chatJSON(t, `{"messages":[`+older+`,`+newer+`]}`)
		assertLastAssistantText(t, after, before, "same answer", true)
	}
}

func TestFallbackIgnoresMetadataChangesButKeepsChangedMessageContent(t *testing.T) {
	before := chatJSON(t, `{"messages":[{"id":"ai-1","type":"ai","content":"old"}]}`)
	metadata := chatJSON(t, `{"messages":[{"id":"ai-1","type":"ai","content":"old","response_metadata":{"extra":true}}]}`)
	assertLastAssistantText(t, metadata, before, "", false)
	changed := chatJSON(t, `{"messages":[{"id":"ai-1","type":"ai","content":"new"}]}`)
	assertLastAssistantText(t, changed, before, "new", true)
}

func TestFallbackDoesNotReplayIDlessHistoryAfterReordering(t *testing.T) {
	previous := chatJSON(t, `{"messages":[{"type":"ai","content":"old answer"}]}`)
	reordered := chatJSON(t, `{"messages":[{"type":"human","content":"new question"},{"type":"ai","content":"old answer"}]}`)
	assertLastAssistantText(t, reordered, previous, "", false)
}

func TestJSONValuesEqualIgnoresKeyOrderAndNumberSpelling(t *testing.T) {
	a := chatJSON(t, `{"a":1,"b":[1.50,{"c":null}]}`)
	b := chatJSON(t, `{"b":[1.5,{"c":null}],"a":1}`)
	if !jsonValuesEqual(a, b) {
		t.Fatal("equal values compared unequal")
	}
	if jsonValuesEqual(a, chatJSON(t, `{"a":1.0,"b":[1.5,{"c":null}]}`)) {
		t.Fatal("an integer compared equal to a float")
	}
}
