package mda

// JSON the way the Rust CLI reads and writes it: serde_json with its
// `preserve_order` feature. Build manifests (package.json, langgraph.json,
// sandbox-recipe.json) are compared byte for byte with the Rust CLI's, so the
// details matter:
//
//   - Objects keep insertion order; a key set twice keeps its first position.
//   - Removing a key is a swap-remove: the last entry takes the removed
//     entry's position (serde_json's Map::remove under preserve_order).
//   - Pretty output indents by two spaces, writes `{}` and `[]` for empty
//     containers, and escapes only quotes, backslashes and control characters.
//   - Integers print as written; other numbers print as the shortest decimal
//     that round-trips, always with a fraction or an exponent.
//
// Values are nil, bool, json.Number or float64, string, []any and
// *OrderedObject.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// SwapRemove removes key as serde_json's Map::remove does under
// preserve_order: the last entry moves into the removed entry's position.
func (o *OrderedObject) SwapRemove(key string) (any, bool) {
	value, ok := o.values[key]
	if !ok {
		return nil, false
	}
	index := slices.Index(o.keys, key)
	last := len(o.keys) - 1
	o.keys[index] = o.keys[last]
	o.keys = o.keys[:last]
	delete(o.values, key)
	return value, true
}

// SortKeys orders the entries by key, as serde_json's Map::sort_keys does.
func (o *OrderedObject) SortKeys() { slices.Sort(o.keys) }

// object is the value bound to key when it is an object.
func (o *OrderedObject) object(key string) (*OrderedObject, bool) {
	value, ok := o.values[key]
	if !ok {
		return nil, false
	}
	object, ok := value.(*OrderedObject)
	return object, ok
}

// str is the value bound to key when it is a string.
func (o *OrderedObject) str(key string) (string, bool) {
	value, ok := o.values[key]
	if !ok {
		return "", false
	}
	text, ok := value.(string)
	return text, ok
}

// parseSerdeJSON decodes JSON text keeping object key order and the written
// form of numbers.
func parseSerdeJSON(text string) (any, error) {
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	value, err := decodeOrderedValue(decoder)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing characters")
	}
	return value, nil
}

// serdeJSONPretty renders value as serde_json::to_string_pretty does.
func serdeJSONPretty(value any) (string, error) {
	var out bytes.Buffer
	if err := writeSerdeJSON(&out, value, 0); err != nil {
		return "", err
	}
	return out.String(), nil
}

func writeSerdeJSON(out *bytes.Buffer, value any, depth int) error {
	indent := func(level int) {
		for range level {
			out.WriteString("  ")
		}
	}
	switch typed := value.(type) {
	case nil:
		out.WriteString("null")
	case bool:
		out.WriteString(strconv.FormatBool(typed))
	case string:
		writeSerdeJSONString(out, typed)
	case json.Number:
		out.WriteString(serdeJSONNumber(typed))
	case float64:
		out.WriteString(serdeJSONFloat(typed))
	case int:
		out.WriteString(strconv.Itoa(typed))
	case uint64:
		out.WriteString(strconv.FormatUint(typed, 10))
	case []string:
		values := make([]any, len(typed))
		for index, item := range typed {
			values[index] = item
		}
		return writeSerdeJSON(out, values, depth)
	case []any:
		if len(typed) == 0 {
			out.WriteString("[]")
			return nil
		}
		out.WriteString("[\n")
		for index, item := range typed {
			if index > 0 {
				out.WriteString(",\n")
			}
			indent(depth + 1)
			if err := writeSerdeJSON(out, item, depth+1); err != nil {
				return err
			}
		}
		out.WriteByte('\n')
		indent(depth)
		out.WriteByte(']')
	case *OrderedObject:
		if typed.Len() == 0 {
			out.WriteString("{}")
			return nil
		}
		out.WriteString("{\n")
		for index, key := range typed.keys {
			if index > 0 {
				out.WriteString(",\n")
			}
			indent(depth + 1)
			writeSerdeJSONString(out, key)
			out.WriteString(": ")
			if err := writeSerdeJSON(out, typed.values[key], depth+1); err != nil {
				return err
			}
		}
		out.WriteByte('\n')
		indent(depth)
		out.WriteByte('}')
	default:
		return fmt.Errorf("cannot serialize %T as JSON", value)
	}
	return nil
}

// writeSerdeJSONString writes a JSON string literal with serde_json's
// escapes: the short forms for quote, backslash, \b \f \n \r \t, and \u00XX
// for the other control characters. Everything else is written as it is.
func writeSerdeJSONString(out *bytes.Buffer, text string) {
	out.WriteByte('"')
	for index := 0; index < len(text); index++ {
		switch char := text[index]; char {
		case '"':
			out.WriteString(`\"`)
		case '\\':
			out.WriteString(`\\`)
		case '\b':
			out.WriteString(`\b`)
		case '\f':
			out.WriteString(`\f`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case '\t':
			out.WriteString(`\t`)
		default:
			if char < 0x20 {
				fmt.Fprintf(out, `\u%04x`, char)
			} else {
				out.WriteByte(char)
			}
		}
	}
	out.WriteByte('"')
}

// serdeJSONNumber prints a number as serde_json does after parsing it: an
// integer that fits u64 or i64 keeps its digits, anything else is an f64.
func serdeJSONNumber(number json.Number) string {
	text := number.String()
	if !strings.ContainsAny(text, ".eE") {
		if strings.HasPrefix(text, "-") {
			// serde_json reads "-0" as the float -0.0.
			if value, err := strconv.ParseInt(text, 10, 64); err == nil && value != 0 {
				return strconv.FormatInt(value, 10)
			}
		} else if value, err := strconv.ParseUint(text, 10, 64); err == nil {
			return strconv.FormatUint(value, 10)
		}
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return text
	}
	return serdeJSONFloat(value)
}

// serdeJSONFloat prints a finite f64 as serde_json does: the shortest digits
// that round-trip, as a decimal with a fraction when the exponent is small and
// in scientific notation otherwise. A non-finite value is null.
func serdeJSONFloat(value float64) string {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return "null"
	}
	sign := ""
	if math.Signbit(value) {
		sign = "-"
		value = -value
	}
	if value == 0 {
		return sign + "0.0"
	}
	// digits × 10^(exponent - len(digits) + 1), digits without a leading zero.
	mantissa, exponentText, _ := strings.Cut(strconv.FormatFloat(value, 'e', -1, 64), "e")
	digits := strings.Replace(mantissa, ".", "", 1)
	exponent, _ := strconv.Atoi(exponentText)
	point := exponent + 1 // digits before the decimal point
	switch {
	case point >= len(digits) && point <= 16:
		return sign + digits + strings.Repeat("0", point-len(digits)) + ".0"
	case point > 0 && point <= 16:
		return sign + digits[:point] + "." + digits[point:]
	case point > -5 && point <= 0:
		return sign + "0." + strings.Repeat("0", -point) + digits
	}
	out := sign + digits[:1]
	if len(digits) > 1 {
		out += "." + digits[1:]
	}
	return out + "e" + strconv.Itoa(exponent)
}
