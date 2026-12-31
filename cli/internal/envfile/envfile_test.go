package envfile

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseEnv(t *testing.T) {
	noProcessEnv := func(string) (string, bool) { return "", false }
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
			name: "embedded bindings and comments remain part of a complete fragment",
			data: "CONFIG=prefix\"first\nMODE=prod\n# a comment\nlast\"suffix\n",
			want: map[string]string{"CONFIG": "prefixfirst\nMODE=prod\n# a comment\nlastsuffix"},
		},
		{
			name: "single quoted multiline fragment with embedded assignment",
			data: "AGENT_CONFIG=prefix'first\nMODE=prod\nlast'\n",
			want: map[string]string{"AGENT_CONFIG": "prefixfirst\nMODE=prod\nlast"},
		},
		{
			name: "independent apostrophes cannot enclose credentials",
			data: "LABEL=O'Brien\nLANGSMITH_API_KEY=literal\nSERVICE_TOKEN=abc\nexport\tAUTHOR=Bob's\n",
			want: map[string]string{"LANGSMITH_API_KEY": "literal", "SERVICE_TOKEN": "abc"},
		},
		{
			name: "apostrophe before a quoted assignment",
			data: "LABEL=O'Reilly\nLANGSMITH_API_KEY='literal'\n",
			want: map[string]string{"LANGSMITH_API_KEY": "literal"},
		},
		{
			name: "apostrophe before a later comment",
			data: "LABEL=O'Brien\nSERVICE_TOKEN=abc\n# don't remove\nAFTER=ok\n",
			want: map[string]string{"SERVICE_TOKEN": "abc", "AFTER": "ok"},
		},
		{
			name: "quoted bare references and prefixed multiline fragments",
			data: "BASE_URL=https://file.example\nENDPOINT=\"$BASE_URL\"\nCONFIG=prefix\"first\nsecond\"\n",
			want: map[string]string{"BASE_URL": "https://file.example", "ENDPOINT": "https://file.example", "CONFIG": "prefixfirst\nsecond"},
		},
		{
			name: "line endings inside quoted secrets are data",
			data: "CONFIG=\"first\r\nsecond\rthird\"\rAFTER=ok\r\n",
			want: map[string]string{"CONFIG": "first\r\nsecond\rthird", "AFTER": "ok"},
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
	if got := ParseFileWithoutProcessEnv(filepath.Join(t.TempDir(), ".env")); len(got) != 0 {
		t.Errorf("missing file without process env = %#v", got)
	}
}

func TestParseFileWithoutProcessEnvIgnoresShell(t *testing.T) {
	t.Setenv("SHELL_SECRET", "sk-secret")
	path := filepath.Join(t.TempDir(), ".env")
	content := "LOCAL=ok\nFROM_LOCAL=${LOCAL}\nFROM_SHELL=${SHELL_SECRET}\nCOMBINED=${LOCAL}-${SHELL_SECRET}\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	got := ParseFileWithoutProcessEnv(path)
	want := map[string]string{
		"LOCAL":      "ok",
		"FROM_LOCAL": "ok",
		"FROM_SHELL": "",
		"COMBINED":   "ok-",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseFileWithoutProcessEnv = %#v, want %#v", got, want)
	}
}
