package mda

// Port of crates/mda/src/langsmith/agent_server/sse.rs: a blocking
// Server-Sent Events reader.
//
// The Agent Server streams runs as SSE (`event:` / `data:` fields, one blank
// line per event, `:` lines as heartbeats). The stream is consumed line by
// line as it arrives.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// sseEvent is one parsed event. data joins multi-line payloads with "\n", as
// the spec requires.
type sseEvent struct {
	event string
	data  string
}

// sseReader iterates events from a line-oriented SSE body until it closes.
type sseReader struct {
	reader *bufio.Reader
	skipLF bool
	line   []byte
}

func newSSEReader(reader io.Reader) *sseReader {
	buffered, ok := reader.(*bufio.Reader)
	if !ok {
		buffered = bufio.NewReader(reader)
	}
	return &sseReader{reader: buffered}
}

// readLine reads one line into r.line and reports whether there was one. A CR
// ends the line immediately; an LF that follows it is consumed by the next
// call, so a CR-only event can dispatch while the connection stays open.
func (r *sseReader) readLine() (bool, error) {
	r.line = r.line[:0]
	for {
		char, err := r.reader.ReadByte()
		if errors.Is(err, io.EOF) {
			return len(r.line) > 0, nil
		}
		if err != nil {
			return false, err
		}
		if r.skipLF {
			r.skipLF = false
			if char == '\n' {
				continue
			}
		}
		if char == '\r' || char == '\n' {
			r.skipLF = char == '\r'
			return true, nil
		}
		r.line = append(r.line, char)
	}
}

// next returns the next event; ok is false once the stream has closed.
func (r *sseReader) next() (event sseEvent, ok bool, err error) {
	var name string
	var data []string
	for {
		read, err := r.readLine()
		if err != nil {
			return sseEvent{}, false, fmt.Errorf("failed to read the event stream: %w", err)
		}
		if !read {
			// Stream closed. Flush a trailing event that lacked its blank line.
			if name == "" && len(data) == 0 {
				return sseEvent{}, false, nil
			}
			return sseEvent{event: name, data: strings.Join(data, "\n")}, true, nil
		}
		if !utf8.Valid(r.line) {
			return sseEvent{}, false, fmt.Errorf("the event stream contains invalid UTF-8: %w", rustUTF8Error(r.line))
		}
		line := string(r.line)
		if line == "" {
			if name == "" && len(data) == 0 {
				continue
			}
			return sseEvent{event: name, data: strings.Join(data, "\n")}, true, nil
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, value, found := strings.Cut(line, ":")
		if found {
			value = strings.TrimPrefix(value, " ")
		}
		switch field {
		case "event":
			name = value
		case "data":
			data = append(data, value)
			// `id` and `retry` carry nothing the chat loop acts on.
		}
	}
}

// rustUTF8Error describes the first invalid sequence in data the way Rust's
// Utf8Error does, which is the cause the Rust CLI prints.
func rustUTF8Error(data []byte) error {
	index := 0
	for index < len(data) {
		char, size := utf8.DecodeRune(data[index:])
		if char == utf8.RuneError && size == 1 {
			break
		}
		index += size
	}
	rest := data[index:]
	if len(rest) == 0 {
		return errors.New("invalid utf-8")
	}
	// The length of the invalid sequence is its maximal well-formed prefix; a
	// prefix cut off by the end of the input is incomplete instead.
	lead := rest[0]
	var need int
	low, high := byte(0x80), byte(0xBF)
	switch {
	case lead >= 0xC2 && lead <= 0xDF:
		need = 2
	case lead >= 0xE0 && lead <= 0xEF:
		need = 3
		switch lead {
		case 0xE0:
			low = 0xA0
		case 0xED:
			high = 0x9F
		}
	case lead >= 0xF0 && lead <= 0xF4:
		need = 4
		switch lead {
		case 0xF0:
			low = 0x90
		case 0xF4:
			high = 0x8F
		}
	default:
		return fmt.Errorf("invalid utf-8 sequence of 1 bytes from index %d", index)
	}
	for position := 1; position < need; position++ {
		if position >= len(rest) {
			return fmt.Errorf("incomplete utf-8 byte sequence from index %d", index)
		}
		if rest[position] < low || rest[position] > high {
			return fmt.Errorf("invalid utf-8 sequence of %d bytes from index %d", position, index)
		}
		low, high = 0x80, 0xBF
	}
	return fmt.Errorf("invalid utf-8 sequence of %d bytes from index %d", need, index)
}
