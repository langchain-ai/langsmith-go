package mda

// Port of the tests in crates/mda/src/compile/identity.rs.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Classification of fixtures that are expected to parse; a parse error is a
// bug in the fixture, so these helpers fail on it.
func tsIdentity(t *testing.T, source string) identityExtraction {
	t.Helper()
	extracted, err := extractIdentitySummaryTypeScript(source, "identity.ts")
	if err != nil {
		t.Fatalf("extract %q: %v", source, err)
	}
	return extracted
}

func pyIdentity(t *testing.T, source string) identityExtraction {
	t.Helper()
	extracted, err := extractIdentitySummaryPython(source, "identity.py")
	if err != nil {
		t.Fatalf("extract %q: %v", source, err)
	}
	return extracted
}

func TestTypeScriptIdentityAuthMode(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   IdentityAuthMode
	}{
		{"skips unrelated identity declarator before defineIdentity", `
import { defineIdentity } from "managed-deepagents";
var identity = helper();
var identity = defineIdentity({ auth: "backend" });
`, IdentityAuthBackend},
		{"explicit backend auth requires secret", `export const identity = defineIdentity({ auth: "backend" });`, IdentityAuthBackend},
		{"provider auth does not require secret", `
export const identity = defineIdentity({
  auth: auth.supabase({ projectRef: "abcdefgh" }),
});
`, IdentityAuthValidatedToken},
		{"langsmith api key auth is classified explicitly", `export const identity = defineIdentity({ auth: auth.langsmithApiKey() });`, IdentityAuthLangSmithAPIKey},
		{"provider list auth does not require secret", `
export const identity = defineIdentity({
  auth: [auth.supabase({ projectRef: "abcdefgh" })],
});
`, IdentityAuthValidatedToken},
		{"comment mentioning trusted backend is ignored", `
// Previously: auth: "backend"
export const identity = defineIdentity({
  auth: [auth.supabase({ projectRef: "abcdefgh" })],
});
`, IdentityAuthValidatedToken},
		{"unrelated source returns none", "// no identity export\nexport const x = 1;\n", IdentityAuthUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tsIdentity(t, tc.source).auth; got != tc.want {
				t.Fatalf("auth = %q, want %q", got.Label(), tc.want.Label())
			}
		})
	}
}

func TestTypeScriptIdentityAuthOmitted(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   bool
	}{
		{"bare defineIdentity omits required auth", "export const identity = defineIdentity();", true},
		{"scope only options omit required auth", `
export const identity = defineIdentity({
  scope: { memory: "user" },
});
`, true},
		{"spread options do not prove auth is omitted", `
const options = { auth: "backend" as const };
export const identity = defineIdentity({ ...options });
`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tsIdentity(t, tc.source).authOmitted; got != tc.want {
				t.Fatalf("authOmitted = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIdentitySyntaxErrorIsReportedRatherThanReadAsNoSecret(t *testing.T) {
	_, err := extractIdentitySummaryTypeScript("export const identity = defineIdentity({ auth: \"backend\";\n", "identity.ts")
	if err == nil || !strings.HasPrefix(err.Error(), "failed to parse identity.ts:") {
		t.Fatalf("typescript error = %v", err)
	}
	needPython(t)
	_, err = extractIdentitySummaryPython("identity = define_identity(auth=\"backend\"\n", "identity.py")
	if err == nil || !strings.HasPrefix(err.Error(), "failed to parse identity.py:") {
		t.Fatalf("python error = %v", err)
	}
}

func TestPythonIdentityAuthMode(t *testing.T) {
	needPython(t)
	cases := []struct {
		name   string
		source string
		want   IdentityAuthMode
	}{
		{"provider list auth does not require secret", `
identity = define_identity(auth=[auth.supabase(project_ref="abcdefgh")])
`, IdentityAuthValidatedToken},
		{"skips unrelated identity assignment before define_identity", `
from managed_deepagents import define_identity
identity = helper()
identity = define_identity(auth="backend")
`, IdentityAuthBackend},
		{"explicit backend auth requires secret", "identity = define_identity(auth=\"backend\")\n", IdentityAuthBackend},
		{"provider auth does not require secret", `
identity = define_identity(auth=auth.supabase(project_ref="abcdefgh"))
`, IdentityAuthValidatedToken},
		{"langsmith api key auth is classified explicitly", "identity = define_identity(auth=auth.langsmith_api_key())\n", IdentityAuthLangSmithAPIKey},
		{"comment mentioning backend is ignored", `
# was auth="backend"
identity = define_identity(auth=[auth.supabase(project_ref="abcdefgh")])
`, IdentityAuthValidatedToken},
		{"aliased import requires secret", `
from managed_deepagents import define_identity as di
identity = di(auth="backend")
`, IdentityAuthBackend},
		{"module alias requires secret", `
import managed_deepagents as mda
identity = mda.define_identity(auth="backend")
`, IdentityAuthBackend},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pyIdentity(t, tc.source).auth; got != tc.want {
				t.Fatalf("auth = %q, want %q", got.Label(), tc.want.Label())
			}
		})
	}
}

func TestPythonIdentityAuthOmitted(t *testing.T) {
	needPython(t)
	cases := []struct {
		name   string
		source string
		want   bool
	}{
		{"bare define_identity omits required auth", "identity = define_identity()\n", true},
		{"scope only options omit required auth", "identity = define_identity(scope={\"memory\": \"user\"})\n", true},
		{"unpacked options do not prove auth is omitted", "options = {\"auth\": \"backend\"}\nidentity = define_identity(**options)\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pyIdentity(t, tc.source).authOmitted; got != tc.want {
				t.Fatalf("authOmitted = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestProjectWithoutIdentityDoesNotRequireSecret(t *testing.T) {
	project := &Project{Root: t.TempDir(), Language: Python, AgentFile: "agent.py", Files: []string{"agent.py"}}
	requires, err := IdentityRequiresIngressSecret(project)
	if err != nil || requires {
		t.Fatalf("requires = %v, err = %v", requires, err)
	}
}

func TestProjectWithOmittedAuthDoesNotRequireSecret(t *testing.T) {
	needPython(t)
	root := t.TempDir()
	source := "from managed_deepagents import define_identity\nidentity = define_identity()\n"
	if err := os.WriteFile(filepath.Join(root, "identity.py"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	project := &Project{Root: root, Language: Python, AgentFile: "agent.py", Files: []string{"agent.py", "identity.py"}}
	requires, err := IdentityRequiresIngressSecret(project)
	if err != nil || requires {
		t.Fatalf("requires = %v, err = %v", requires, err)
	}
	summary, err := ReadIdentitySummary(project)
	if err != nil || summary == nil || !summary.AuthOmitted {
		t.Fatalf("summary = %+v, err = %v", summary, err)
	}
}

func TestTypeScriptReportsTheRetiredMemoryAxisForAnyValue(t *testing.T) {
	// Presence is reported even when the axis value cannot be resolved, so the
	// migration error fires instead of the scope quietly reading as unknown.
	for _, source := range []string{
		`export const identity = defineIdentity({ scope: { memory: "agent" } });`,
		`export const identity = defineIdentity({ scope: { memory: ["agent", "user"] } });`,
		`export const identity = defineIdentity({ scope: { default: "user", memory } });`,
		`export const identity = defineIdentity({ scope: { get ['memory']() { return 'agent'; } } });`,
	} {
		if !tsIdentity(t, source).declaresMemory {
			t.Errorf("not reported: %s", source)
		}
	}
}

func TestTypeScriptDoesNotReportAMemoryAxisWhenAbsent(t *testing.T) {
	for _, source := range []string{
		"export const identity = defineIdentity();",
		`export const identity = defineIdentity({ scope: "user" });`,
		`export const identity = defineIdentity({ scope: { credentials: "user" } });`,
	} {
		if tsIdentity(t, source).declaresMemory {
			t.Errorf("reported: %s", source)
		}
	}
}

func TestPythonReportsTheRetiredMemoryAxisForAnyValue(t *testing.T) {
	needPython(t)
	for _, source := range []string{
		"identity = define_identity(scope={\"memory\": \"agent\"})\n",
		"identity = define_identity(scope={\"default\": \"user\", \"memory\": [\"agent\"]})\n",
	} {
		if !pyIdentity(t, source).declaresMemory {
			t.Errorf("not reported: %s", source)
		}
	}
	if pyIdentity(t, "identity = define_identity(scope=\"user\")\n").declaresMemory {
		t.Error("reported for a string scope")
	}
}

func TestIdentityUsesManagedUserScope(t *testing.T) {
	for _, source := range []string{
		"export const identity = defineIdentity();",
		`export const identity = defineIdentity({ auth: auth.supabase({ projectRef: "abc" }) });`,
	} {
		scope := tsIdentity(t, source).scope
		if scope == nil || scope.Credentials != "user" {
			t.Errorf("scope = %+v for %s", scope, source)
		}
	}
	needPython(t)
	scope := pyIdentity(t, "identity = define_identity()\n").scope
	if scope == nil || scope.Credentials != "user" {
		t.Errorf("python scope = %+v", scope)
	}
}

func TestReadIdentitySummaryReturnsNilWithoutModule(t *testing.T) {
	project := &Project{Root: t.TempDir(), Language: TypeScript, AgentFile: "agent.ts", Files: []string{"agent.ts"}}
	summary, err := ReadIdentitySummary(project)
	if err != nil || summary != nil {
		t.Fatalf("summary = %+v, err = %v", summary, err)
	}
}
