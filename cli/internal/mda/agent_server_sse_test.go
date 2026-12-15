package mda

import (
	"bufio"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func sseEvents(t *testing.T, reader *sseReader) []sseEvent {
	t.Helper()
	var events []sseEvent
	for {
		event, ok, err := reader.next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			return events
		}
		events = append(events, event)
	}
}

func parseSSE(t *testing.T, body string) []sseEvent {
	t.Helper()
	return sseEvents(t, newSSEReader(strings.NewReader(body)))
}

func TestSSEParsesEventAndDataFields(t *testing.T) {
	parsed := parseSSE(t, "event: metadata\ndata: {\"run_id\":\"r1\"}\n\nevent: end\ndata: null\n\n")
	want := []sseEvent{{event: "metadata", data: `{"run_id":"r1"}`}, {event: "end", data: "null"}}
	if !reflect.DeepEqual(parsed, want) {
		t.Fatalf("got %+v, want %+v", parsed, want)
	}
}

func TestSSEJoinsMultiLineDataAndIgnoresCommentsAndCRLF(t *testing.T) {
	parsed := parseSSE(t, ": heartbeat\r\nevent: values\r\ndata: {\r\ndata: }\r\n\r\n")
	want := []sseEvent{{event: "values", data: "{\n}"}}
	if !reflect.DeepEqual(parsed, want) {
		t.Fatalf("got %+v, want %+v", parsed, want)
	}
}

func TestSSEFlushesAFinalEventWithoutATrailingBlankLine(t *testing.T) {
	parsed := parseSSE(t, "event: error\ndata: {\"message\":\"boom\"}")
	if len(parsed) != 1 || parsed[0].event != "error" {
		t.Fatalf("got %+v", parsed)
	}
}

func TestSSEParsesAllLineEndingsAcrossBufferBoundaries(t *testing.T) {
	want := []sseEvent{{event: "messages", data: "hello"}, {event: "values", data: "{}"}}
	for _, body := range []string{
		"event: messages\rdata: hello\r\revent: values\rdata: {}\r\r",
		"event: messages\r\ndata: hello\n\nevent: values\rdata: {}\r\n\r\n",
	} {
		// bufio's smallest buffer is 16 bytes, so the one-byte reader is what
		// puts a boundary between every pair of bytes.
		for _, capacity := range []int{16, 17, 23, 64} {
			for _, source := range []*bufio.Reader{
				bufio.NewReaderSize(strings.NewReader(body), capacity),
				bufio.NewReaderSize(oneByteReader{strings.NewReader(body)}, capacity),
			} {
				if parsed := sseEvents(t, newSSEReader(source)); !reflect.DeepEqual(parsed, want) {
					t.Fatalf("%q with capacity %d: got %+v", body, capacity, parsed)
				}
			}
		}
	}
}

// oneByteReader hands out its source one byte at a time.
type oneByteReader struct{ source *strings.Reader }

func (r oneByteReader) Read(buffer []byte) (int, error) {
	if len(buffer) == 0 {
		return 0, nil
	}
	return r.source.Read(buffer[:1])
}

// openStream stays open after its data: reading past it would block, which
// the error stands in for.
type openStream struct{ data *strings.Reader }

func (s openStream) Read(buffer []byte) (int, error) {
	if s.data.Len() == 0 {
		return 0, errors.New("would block")
	}
	return s.data.Read(buffer)
}

func TestSSEDispatchesCRDelimitedEventWithoutWaitingForMoreData(t *testing.T) {
	reader := newSSEReader(openStream{strings.NewReader("event: messages\rdata: hello\r\r")})
	event, ok, err := reader.next()
	if err != nil || !ok || event != (sseEvent{event: "messages", data: "hello"}) {
		t.Fatalf("got %+v, %v, %v", event, ok, err)
	}
}

func TestSSEPreservesUTF8AcrossBuffersAndReportsInvalidBytes(t *testing.T) {
	reader := newSSEReader(oneByteReader{strings.NewReader("event: messages\rdata: héllo 🌍\r\r")})
	event, ok, err := reader.next()
	if err != nil || !ok || event.data != "héllo 🌍" {
		t.Fatalf("got %+v, %v, %v", event, ok, err)
	}
	reader = newSSEReader(strings.NewReader("event: messages\ndata: \xff\n\n"))
	_, _, err = reader.next()
	if err == nil {
		t.Fatal("invalid UTF-8 was accepted")
	}
	if want := "the event stream contains invalid UTF-8: invalid utf-8 sequence of 1 bytes from index 6"; err.Error() != want {
		t.Fatalf("got %q, want %q", err, want)
	}
}

func TestRustUTF8ErrorNamesTheInvalidSequence(t *testing.T) {
	for input, want := range map[string]string{
		"ab\xff":         "invalid utf-8 sequence of 1 bytes from index 2",
		"\xe2\x82":       "incomplete utf-8 byte sequence from index 0",
		"\xe2\x82x":      "invalid utf-8 sequence of 2 bytes from index 0",
		"a\xf0\x9f\x8cz": "invalid utf-8 sequence of 3 bytes from index 1",
		"\xed\xa0\x80":   "invalid utf-8 sequence of 1 bytes from index 0",
	} {
		if got := rustUTF8Error([]byte(input)).Error(); got != want {
			t.Errorf("%q: got %q, want %q", input, got, want)
		}
	}
}

func TestSSESkipsLeadingBlankLines(t *testing.T) {
	if parsed := parseSSE(t, "\n\n\n"); len(parsed) != 0 {
		t.Fatalf("got %+v", parsed)
	}
}
