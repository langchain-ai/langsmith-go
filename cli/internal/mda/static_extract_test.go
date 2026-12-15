package mda

// Port of the tests in crates/mda/src/compile/static_extract.rs.

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func extractScheduleList(list string) (string, error) {
	source := fmt.Sprintf("const X = 'x';\nexport const schedule = defineSchedule({ list: %s });\n", list)
	config, err := ExtractTypeScriptObjectConfig(source, "schedule.ts", "schedule", "defineSchedule")
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(config)
	return string(encoded), err
}

func TestArrayElementsExtractLikeExpressions(t *testing.T) {
	got, err := extractScheduleList("['s', `t`, true, null, 1, X, { k: 1 }, [2]]")
	if want := `{"list":["s","t",true,null,1,"x",{"k":1},[2]]}`; err != nil || got != want {
		t.Fatalf("got %s, %v", got, err)
	}
}

func TestUnicodeStringsAndKeysPreserveTheirValues(t *testing.T) {
	got, err := extractScheduleList(`['\uD83D\uDE00', ` + "`\\uD83D\\uDE00`" + `, { '\uD83D\uDE00': 1, 2: 'two', [1e-7]: 3, 1e21: 4 }]`)
	want := `{"list":["😀","😀",{"😀":1,"2":"two","0.0000001":3,"1000000000000000000000":4}]}`
	if err != nil || got != want {
		t.Fatalf("got %s, %v", got, err)
	}
}

func TestSelectedConfigIgnoresUnselectedMethodsButRejectsDynamicSelectedValues(t *testing.T) {
	extract := func(options string) (string, error) {
		config, err := ExtractTypeScriptSelectedObjectConfig(
			fmt.Sprintf("export const schedule = defineSchedule({ %s });", options),
			"schedule.ts", "schedule", "defineSchedule", []string{"cron"})
		if err != nil {
			return "", err
		}
		encoded, err := json.Marshal(config)
		return string(encoded), err
	}
	got, err := extract("'cron': '* * * * *', handler() {}, get other() { return 1; }")
	if err != nil || got != `{"cron":"* * * * *"}` {
		t.Fatalf("got %s, %v", got, err)
	}
	for options, diagnostic := range map[string]string{
		"'cron'() {}":                            "property `cron` is not static",
		"get ['cron']() { return '* * * * *'; }": "property `cron` is not static",
		"[name]() {}":                            "computed property keys",
	} {
		if _, err := extract(options); err == nil || !strings.Contains(err.Error(), diagnostic) {
			t.Errorf("%s: %v", options, err)
		}
	}
}

func TestLoneSurrogatesCannotBeSerializedAsStringsOrKeys(t *testing.T) {
	for _, list := range []string{`['\uD800']`, "[`\\uDC00`]", `[{ '\uD800': 1 }]`} {
		if _, err := extractScheduleList(list); err == nil || !strings.Contains(err.Error(), "lone surrogates") {
			t.Errorf("%s: %v", list, err)
		}
	}
}

func TestUnsupportedArrayElementsFail(t *testing.T) {
	for list, message := range map[string]string{
		"[...xs]":  "spread elements are not supported",
		"[1, , 2]": "array holes are not supported",
		"[f()]":    "dynamic expressions are not supported",
		"[Y]":      "unresolved identifier Y",
	} {
		if _, err := extractScheduleList(list); err == nil || !strings.Contains(err.Error(), message) {
			t.Errorf("%s: %v", list, err)
		}
	}
}

func TestOrderedObjectKeepsSourceOrder(t *testing.T) {
	config, err := ExtractTypeScriptObjectConfig(
		"export const schedule = defineSchedule({ z: 1, a: 'two', m: { y: true, b: null } });",
		"schedule.ts", "schedule", "defineSchedule")
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(config)
	if want := `{"z":1,"a":"two","m":{"y":true,"b":null}}`; err != nil || string(encoded) != want {
		t.Fatalf("got %s, %v", encoded, err)
	}
}

func TestPythonKeywordConfig(t *testing.T) {
	needPython(t)
	source := "schedule = define_schedule(cron='* * * * *', list=['s', True, None, 1, {'k': 1}])\n"
	config, err := ExtractPythonKeywordConfig(source, "schedule.py", "schedule", "define_schedule")
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `{"cron":"* * * * *","list":["s",true,null,1,{"k":1}]}` {
		t.Fatalf("got %s", encoded)
	}
	selected, err := ExtractPythonSelectedKeywordConfig(
		"schedule = define_schedule(cron='* * * * *', handler=run)\n", "schedule.py", "schedule", "define_schedule", []string{"cron"})
	if err != nil {
		t.Fatal(err)
	}
	if encoded, _ := json.Marshal(selected); string(encoded) != `{"cron":"* * * * *"}` {
		t.Fatalf("got %s", encoded)
	}
}
