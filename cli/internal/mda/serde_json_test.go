package mda

// Tests for serde_json.go: JSON read and written the way the Rust CLI does
// with serde_json and its `preserve_order` feature. The expected strings are
// serde_json's documented output (ryu for floats), not the Go
// implementation's.

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"
)

func serdeTestParseObject(t *testing.T, text string) *OrderedObject {
	t.Helper()
	value, err := parseSerdeJSON(text)
	if err != nil {
		t.Fatalf("parseSerdeJSON(%q): %v", text, err)
	}
	object, ok := value.(*OrderedObject)
	if !ok {
		t.Fatalf("parseSerdeJSON(%q) = %T, want an object", text, value)
	}
	return object
}

func serdeTestPretty(t *testing.T, value any) string {
	t.Helper()
	out, err := serdeJSONPretty(value)
	if err != nil {
		t.Fatalf("serdeJSONPretty: %v", err)
	}
	return out
}

// Map::remove under preserve_order is IndexMap::swap_remove: the last entry
// takes the removed entry's position.
func TestSerdeJSONSwapRemoveMovesTheLastEntryIntoTheRemovedSlot(t *testing.T) {
	object := serdeTestParseObject(t, `{"a":1,"b":2,"c":3,"d":4}`)

	value, removed := object.SwapRemove("b")
	if !removed || value != json.Number("2") {
		t.Fatalf("SwapRemove(b) = %v, %v", value, removed)
	}
	if got, want := object.Keys(), []string{"a", "d", "c"}; !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	if _, ok := object.Get("b"); ok {
		t.Fatal("b is still bound")
	}
	if got, want := serdeTestPretty(t, object), "{\n  \"a\": 1,\n  \"d\": 4,\n  \"c\": 3\n}"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSerdeJSONSwapRemoveOfTheLastEntryKeepsTheOrder(t *testing.T) {
	object := serdeTestParseObject(t, `{"a":1,"b":2,"c":3}`)
	if _, removed := object.SwapRemove("c"); !removed {
		t.Fatal("c was not removed")
	}
	if got, want := object.Keys(), []string{"a", "b"}; !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
}

func TestSerdeJSONSwapRemoveOfTheFirstEntry(t *testing.T) {
	object := serdeTestParseObject(t, `{"a":1,"b":2,"c":3}`)
	if _, removed := object.SwapRemove("a"); !removed {
		t.Fatal("a was not removed")
	}
	if got, want := object.Keys(), []string{"c", "b"}; !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
}

func TestSerdeJSONSwapRemoveOfTheOnlyEntryLeavesAnEmptyObject(t *testing.T) {
	object := serdeTestParseObject(t, `{"a":1}`)
	if _, removed := object.SwapRemove("a"); !removed {
		t.Fatal("a was not removed")
	}
	if object.Len() != 0 {
		t.Fatalf("len = %d", object.Len())
	}
	if got := serdeTestPretty(t, object); got != "{}" {
		t.Fatalf("got %q", got)
	}
}

func TestSerdeJSONSwapRemoveOfAMissingKeyChangesNothing(t *testing.T) {
	object := serdeTestParseObject(t, `{"a":1,"b":2,"c":3}`)
	if value, removed := object.SwapRemove("zzz"); removed || value != nil {
		t.Fatalf("SwapRemove(zzz) = %v, %v", value, removed)
	}
	if got, want := object.Keys(), []string{"a", "b", "c"}; !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
}

// A key removed and set again is appended, as IndexMap does.
func TestSerdeJSONSwapRemoveThenSetAppends(t *testing.T) {
	object := serdeTestParseObject(t, `{"a":1,"b":2,"c":3}`)
	object.SwapRemove("a")
	object.Set("a", "again")
	if got, want := object.Keys(), []string{"c", "b", "a"}; !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
}

// Map::sort_keys orders by the keys' bytes.
func TestSerdeJSONSortKeys(t *testing.T) {
	object := serdeTestParseObject(t, `{"zod":"z","@langchain/core":"c","langchain":"l","Zeta":"Z","a-b":1,"a":2,"é":3}`)
	object.SortKeys()
	want := []string{"@langchain/core", "Zeta", "a", "a-b", "langchain", "zod", "é"}
	if got := object.Keys(); !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	if value, _ := object.Get("langchain"); value != "l" {
		t.Fatalf("langchain = %v", value)
	}
}

func TestParseSerdeJSONPreservesKeyOrder(t *testing.T) {
	object := serdeTestParseObject(t, `{"zeta":1,"alpha":{"y":true,"x":null},"mid":[{"b":1,"a":2}]}`)
	if got, want := object.Keys(), []string{"zeta", "alpha", "mid"}; !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	alpha, ok := object.object("alpha")
	if !ok {
		t.Fatal("alpha is not an object")
	}
	if got, want := alpha.Keys(), []string{"y", "x"}; !slices.Equal(got, want) {
		t.Fatalf("alpha keys = %v, want %v", got, want)
	}
	want := "{\n  \"zeta\": 1,\n  \"alpha\": {\n    \"y\": true,\n    \"x\": null\n  },\n  \"mid\": [\n    {\n      \"b\": 1,\n      \"a\": 2\n    }\n  ]\n}"
	if got := serdeTestPretty(t, object); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A repeated key keeps its first position and takes the last value
// (IndexMap::insert).
func TestParseSerdeJSONDuplicateKeyKeepsItsFirstPosition(t *testing.T) {
	object := serdeTestParseObject(t, `{"a":1,"b":2,"a":3}`)
	if got, want := object.Keys(), []string{"a", "b"}; !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	if value, _ := object.Get("a"); value != json.Number("3") {
		t.Fatalf("a = %v", value)
	}
}

// serde_json keeps an integer that fits u64 or i64 as that integer; every
// other number is an f64 and prints as one.
func TestParseSerdeJSONNumberText(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"0", "0"},
		{"1", "1"},
		{"-1", "-1"},
		{"42", "42"},
		{"18446744073709551615", "18446744073709551615"},
		{"-9223372036854775808", "-9223372036854775808"},
		{"9223372036854775808", "9223372036854775808"},
		// Out of the integer range: parsed as f64.
		{"18446744073709551616", "1.8446744073709552e19"},
		{"-9223372036854775809", "-9.223372036854776e18"},
		// "-0" is the float negative zero.
		{"-0", "-0.0"},
		{"1.0", "1.0"},
		{"1.50", "1.5"},
		{"0.1", "0.1"},
		{"1e2", "100.0"},
		{"1E2", "100.0"},
		{"1e21", "1e21"},
		{"2.5e-7", "2.5e-7"},
		{"-3.25", "-3.25"},
	} {
		value, err := parseSerdeJSON(tc.input)
		if err != nil {
			t.Errorf("parseSerdeJSON(%q): %v", tc.input, err)
			continue
		}
		if got := serdeTestPretty(t, value); got != tc.want {
			t.Errorf("%s printed as %s, want %s", tc.input, got, tc.want)
		}
	}
}

func TestParseSerdeJSONScalarsAndContainers(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"null", "null"},
		{"true", "true"},
		{"false", "false"},
		{`"text"`, `"text"`},
		{"{}", "{}"},
		{"[]", "[]"},
		{" [ 1 , 2 ] ", "[\n  1,\n  2\n]"},
	} {
		value, err := parseSerdeJSON(tc.input)
		if err != nil {
			t.Errorf("parseSerdeJSON(%q): %v", tc.input, err)
			continue
		}
		if got := serdeTestPretty(t, value); got != tc.want {
			t.Errorf("%s printed as %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestParseSerdeJSONRejectsMalformedInput(t *testing.T) {
	for _, input := range []string{"", "{", `{"a":}`, `{"a":1} {"b":2}`, `{"a":1} 2`, "[1,]", `{"a":1,}`} {
		if value, err := parseSerdeJSON(input); err == nil {
			t.Errorf("parseSerdeJSON(%q) = %v, want an error", input, value)
		}
	}
}

// serde_json::from_str fails with "trailing characters" when anything but
// whitespace follows the value, whether or not it is itself valid JSON.
func TestParseSerdeJSONRejectsTrailingCharacters(t *testing.T) {
	for _, input := range []string{`{"a":1} x`, `{"a":1}]`, `{"a":1}}`, `{"a":1},`, `[1] :`} {
		if value, err := parseSerdeJSON(input); err == nil {
			t.Errorf("parseSerdeJSON(%q) = %v, want an error", input, value)
		}
	}
}

// to_string_pretty: two-space indent, ": " after keys, one entry per line,
// and `{}` / `[]` for empty containers at any depth.
func TestSerdeJSONPrettyFormatting(t *testing.T) {
	inner := NewOrderedObject()
	inner.Set("empty_object", NewOrderedObject())
	inner.Set("empty_array", []any{})
	inner.Set("list", []any{"x", true, nil, []any{}, NewOrderedObject()})
	root := NewOrderedObject()
	root.Set("name", "demo")
	root.Set("private", true)
	root.Set("nothing", nil)
	root.Set("nested", inner)
	root.Set("workspaces", []string{"__runtime__", "packages/*"})

	want := `{
  "name": "demo",
  "private": true,
  "nothing": null,
  "nested": {
    "empty_object": {},
    "empty_array": [],
    "list": [
      "x",
      true,
      null,
      [],
      {}
    ]
  },
  "workspaces": [
    "__runtime__",
    "packages/*"
  ]
}`
	if got := serdeTestPretty(t, root); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSerdeJSONPrettyEmptyContainers(t *testing.T) {
	if got := serdeTestPretty(t, NewOrderedObject()); got != "{}" {
		t.Errorf("empty object = %q", got)
	}
	if got := serdeTestPretty(t, []any{}); got != "[]" {
		t.Errorf("empty array = %q", got)
	}
	if got := serdeTestPretty(t, []string{}); got != "[]" {
		t.Errorf("empty string array = %q", got)
	}
}

func TestSerdeJSONPrettyHasNoTrailingNewline(t *testing.T) {
	object := NewOrderedObject()
	object.Set("a", 1)
	if got, want := serdeTestPretty(t, object), "{\n  \"a\": 1\n}"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// serde_json escapes the quote, the backslash and the control characters
// below 0x20 (short forms where JSON has one, \u00xx in lowercase hex
// otherwise) and writes every other character as it is.
func TestSerdeJSONPrettyStringEscapes(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`plain`, `"plain"`},
		{`say "hi"`, `"say \"hi\""`},
		{`back\slash`, `"back\\slash"`},
		{"\b\f\n\r\t", `"\b\f\n\r\t"`},
		{"\x00\x01\x0b\x0e\x1a\x1b\x1f", `"\u0000\u0001\u000b\u000e\u001a\u001b\u001f"`},
		// A forward slash, DEL and HTML characters are not escaped.
		{"a/b", `"a/b"`},
		{"\x7f", "\"\x7f\""},
		{"<script>&'", `"<script>&'"`},
		// Non-ASCII is written as UTF-8, including the line separators that
		// encoding/json escapes.
		{"café 日本 \U0001F600", "\"café 日本 \U0001F600\""},
		{"  ", "\"  \""},
		{"", `""`},
	} {
		if got := serdeTestPretty(t, tc.input); got != tc.want {
			t.Errorf("%q printed as %s, want %s", tc.input, got, tc.want)
		}
	}
}

func TestSerdeJSONPrettyEscapesObjectKeys(t *testing.T) {
	object := NewOrderedObject()
	object.Set("a\"b\n/é", "v")
	want := "{\n  \"a\\\"b\\n/é\": \"v\"\n}"
	if got := serdeTestPretty(t, object); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSerdeJSONPrettyRoundTripsEscapedStrings(t *testing.T) {
	input := `{"k":"line\nbreak \"quoted\" back\\slash \u0001 é \/"}`
	object := serdeTestParseObject(t, input)
	want := "{\n  \"k\": \"line\\nbreak \\\"quoted\\\" back\\\\slash \\u0001 é /\"\n}"
	if got := serdeTestPretty(t, object); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSerdeJSONPrettyIntegers(t *testing.T) {
	for _, tc := range []struct {
		value any
		want  string
	}{
		{0, "0"},
		{3, "3"},
		{-7, "-7"},
		{uint64(18446744073709551615), "18446744073709551615"},
		{json.Number("12"), "12"},
	} {
		if got := serdeTestPretty(t, tc.value); got != tc.want {
			t.Errorf("%v printed as %s, want %s", tc.value, got, tc.want)
		}
	}
}

// serde_json prints an f64 with ryu: the shortest digits that round-trip, as
// a decimal (always with a fraction) while the decimal point sits within 16
// digits to the right or 5 to the left, and as `<digits>e<exponent>`
// otherwise. A float that is a whole number keeps its `.0`.
func TestSerdeJSONFloat(t *testing.T) {
	for _, tc := range []struct {
		value float64
		want  string
	}{
		{0, "0.0"},
		{math.Copysign(0, -1), "-0.0"},
		{1, "1.0"},
		{-1, "-1.0"},
		{100, "100.0"},
		{1.5, "1.5"},
		{-2.5, "-2.5"},
		{0.1, "0.1"},
		{0.3, "0.3"},
		{3.14159, "3.14159"},
		{123456789.123, "123456789.123"},
		{1e15, "1000000000000000.0"},
		{1.5e15, "1500000000000000.0"},
		{1e16, "1e16"},
		{1.2345e16, "1.2345e16"},
		{1e21, "1e21"},
		{1.5e300, "1.5e300"},
		{1.7976931348623157e308, "1.7976931348623157e308"},
		{0.001, "0.001"},
		{0.00001, "0.00001"},
		{0.000012, "0.000012"},
		{0.000001, "1e-6"},
		{1.234e-7, "1.234e-7"},
		{5e-324, "5e-324"},
		{-1e21, "-1e21"},
		{-2.5e-7, "-2.5e-7"},
	} {
		if got := serdeJSONFloat(tc.value); got != tc.want {
			t.Errorf("serdeJSONFloat(%v) = %s, want %s", tc.value, got, tc.want)
		}
		if got := serdeTestPretty(t, tc.value); got != tc.want {
			t.Errorf("serdeJSONPretty(%v) = %s, want %s", tc.value, got, tc.want)
		}
	}
}

// serde_json writes a non-finite f64 as null.
func TestSerdeJSONFloatNonFiniteIsNull(t *testing.T) {
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if got := serdeJSONFloat(value); got != "null" {
			t.Errorf("serdeJSONFloat(%v) = %s, want null", value, got)
		}
	}
}

func TestSerdeJSONPrettyRejectsUnsupportedValues(t *testing.T) {
	object := NewOrderedObject()
	object.Set("bad", struct{}{})
	_, err := serdeJSONPretty(object)
	if err == nil || !strings.Contains(err.Error(), "cannot serialize") {
		t.Fatalf("err = %v", err)
	}
}

func TestSerdeJSONObjectAndStrAccessors(t *testing.T) {
	object := serdeTestParseObject(t, `{"deps":{"zod":"^4.0.0"},"name":"x","count":1}`)
	deps, ok := object.object("deps")
	if !ok {
		t.Fatal("deps is not an object")
	}
	if version, ok := deps.str("zod"); !ok || version != "^4.0.0" {
		t.Fatalf("zod = %q, %v", version, ok)
	}
	if _, ok := object.object("name"); ok {
		t.Fatal("name read as an object")
	}
	if _, ok := object.object("missing"); ok {
		t.Fatal("missing read as an object")
	}
	if _, ok := object.str("count"); ok {
		t.Fatal("count read as a string")
	}
	if _, ok := object.str("missing"); ok {
		t.Fatal("missing read as a string")
	}
}
