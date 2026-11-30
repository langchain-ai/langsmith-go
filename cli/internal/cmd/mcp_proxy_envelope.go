package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math/big"
)

// mcpEnvelope is what the proxy needs from a JSON-RPC message without
// keeping its body: the routing fields, and the few small result fields that
// tracing and protocol negotiation read.
type mcpEnvelope struct {
	ID              json.RawMessage
	Method          string
	HasResult       bool
	Error           *mcpRPCError
	ToolName        string          // params.name
	RequestID       json.RawMessage // params.requestId
	IsError         bool            // result.isError
	ProtocolVersion string          // result.protocolVersion
	ServerName      string          // result.serverInfo.name
}

type mcpRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// isResponse reports whether the message answers a request.
func (e mcpEnvelope) isResponse() bool {
	_, ok := mcpIDKey(e.ID)
	return ok && e.Method == "" && (e.HasResult || e.Error != nil)
}

// mcpIDKey returns a canonical key for a JSON-RPC id, so the same id matches
// however it is spelled: a string by its decoded value ("s:" prefix), a number
// by its exact rational value ("n:" prefix), so 1, 1.0 and 1e0 agree. A
// missing or null id, or one of another type, has no key.
func mcpIDKey(raw json.RawMessage) (string, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return "", false
	}
	switch raw[0] {
	case '"':
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return "", false
		}
		return "s:" + s, true
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		// Expanding an exponent like 1e999999999 would be costly; such an id
		// keeps its spelling as its key.
		if i := bytes.IndexAny(raw, "eE"); len(raw) > 64 || (i >= 0 && len(bytes.TrimLeft(raw[i+1:], "+-0")) > 3) {
			return "r:" + string(raw), true
		}
		n, ok := new(big.Rat).SetString(string(raw))
		if !ok {
			return "", false
		}
		return "n:" + n.RatString(), true
	}
	return "", false
}

// sameMCPID reports whether two ids are the same id.
func sameMCPID(a, b json.RawMessage) bool {
	ka, okA := mcpIDKey(a)
	kb, okB := mcpIDKey(b)
	return okA && okB && ka == kb
}

// scanMCPEnvelope reads a message's envelope token by token, descending only
// into params, result and result.serverInfo, so a large argument or result is
// stepped over instead of decoded into memory. Numbers are kept as text, so
// any valid JSON scans. It reports false for input that isn't exactly one JSON
// object.
func scanMCPEnvelope(raw []byte) (mcpEnvelope, bool) {
	var env mcpEnvelope
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	err := scanJSONObject(dec, func(key string) error {
		switch key {
		case "id":
			return decodeJSONField(dec, &env.ID)
		case "method":
			return decodeJSONField(dec, &env.Method)
		case "error":
			return decodeJSONField(dec, &env.Error)
		case "params":
			return scanJSONObject(dec, func(key string) error {
				switch key {
				case "name":
					return decodeJSONField(dec, &env.ToolName)
				case "requestId":
					return decodeJSONField(dec, &env.RequestID)
				}
				return skipJSONValue(dec)
			})
		case "result":
			env.HasResult = true
			return scanJSONObject(dec, func(key string) error {
				switch key {
				case "isError":
					return decodeJSONField(dec, &env.IsError)
				case "protocolVersion":
					return decodeJSONField(dec, &env.ProtocolVersion)
				case "serverInfo":
					return scanJSONObject(dec, func(key string) error {
						if key == "name" {
							return decodeJSONField(dec, &env.ServerName)
						}
						return skipJSONValue(dec)
					})
				}
				return skipJSONValue(dec)
			})
		}
		return skipJSONValue(dec)
	})
	if err != nil {
		return env, false
	}
	// Trailing data makes the whole message invalid JSON.
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return env, false
	}
	return env, true
}

// scanJSONObject calls field for each key of the next value when it is an
// object, with the decoder positioned at that key's value. Any other value is
// skipped.
func scanJSONObject(dec *json.Decoder, field func(key string) error) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	if delim != '{' {
		return skipJSONContainer(dec)
	}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		key, _ := keyTok.(string)
		if err := field(key); err != nil {
			return err
		}
	}
	_, err = dec.Token()
	return err
}

// decodeJSONField decodes the next value into v. A value of another type is
// consumed and ignored, so one unexpected field doesn't stop the scan.
func decodeJSONField(dec *json.Decoder, v any) error {
	err := dec.Decode(v)
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		return nil
	}
	return err
}

// skipJSONValue consumes the next value without keeping it.
func skipJSONValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if _, ok := tok.(json.Delim); ok {
		return skipJSONContainer(dec)
	}
	return nil
}

// skipJSONContainer consumes the rest of an object or array whose opening
// delimiter was just read.
func skipJSONContainer(dec *json.Decoder) error {
	for depth := 1; depth > 0; {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		switch tok {
		case json.Delim('{'), json.Delim('['):
			depth++
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
	}
	return nil
}
