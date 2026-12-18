package envfile

import (
	"path/filepath"
	"reflect"
	"testing"
)

func noProcessEnv(string) (string, bool) { return "", false }

func TestParseEnv(t *testing.T) {
	cases := []struct {
		name string
		data string
		want map[string]string
	}{
		{
			name: "comments, quotes and export",
			data: "# comment\nexport FOO=bar\nBAZ=\"quoted value\"\nEMPTY=\n",
			want: map[string]string{"FOO": "bar", "BAZ": "quoted value", "EMPTY": ""},
		},
		{
			name: "inline comments on unquoted values",
			data: "TOKEN=abc123 # prod key\nHASHY=abc#123\nQUOTED=\"abc123 # keep\"\nQUOTED_TRAIL=\"abc123\" # drop\nSINGLE='x # y'\n",
			want: map[string]string{"TOKEN": "abc123", "HASHY": "abc#123", "QUOTED": "abc123 # keep", "QUOTED_TRAIL": "abc123", "SINGLE": "x # y"},
		},
		{
			name: "malformed lines are skipped",
			data: "1BAD=x\nGOOD=1\nNOEQUALS\nSPACED=a b\nOPEN=\"unterminated\n",
			want: map[string]string{"GOOD": "1"},
		},
		{
			name: "escapes and multi-line quotes",
			data: "ESC=\"a\\nb \\\"q\\\" \\$x\"\nMULTI=\"line one\nline two\"\nAFTER=ok\r\n",
			want: map[string]string{"ESC": "a\nb \"q\" $x", "MULTI": "line one\nline two", "AFTER": "ok"},
		},
		{
			name: "substitution from earlier keys and braces",
			data: "BASE=https://example.com\nURL=$BASE/api\nBRACED=${BASE}/v1\nLITERAL='$BASE'\nMISSING=x${NOPE}y\n",
			want: map[string]string{"BASE": "https://example.com", "URL": "https://example.com/api", "BRACED": "https://example.com/v1", "LITERAL": "$BASE", "MISSING": "xy"},
		},
		{
			name: "export as a key and spaces around equals",
			data: "export=1\nSPACED = value\n  INDENTED=yes\n",
			want: map[string]string{"export": "1", "SPACED": "value", "INDENTED": "yes"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Parse(tc.data, noProcessEnv); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Parse = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestParseEnvSubstitutesTheProcessEnvironmentFirst(t *testing.T) {
	process := func(key string) (string, bool) {
		if key == "BASE" {
			return "from-shell", true
		}
		return "", false
	}
	got := Parse("BASE=from-file\nURL=$BASE\n", process)
	if got["URL"] != "from-shell" {
		t.Errorf("URL = %q, want the process value", got["URL"])
	}
}

func TestParseEnvFileMissingIsEmpty(t *testing.T) {
	if got := ParseFile(filepath.Join(t.TempDir(), ".env")); len(got) != 0 {
		t.Errorf("missing file = %#v", got)
	}
}
