package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	langsmith "github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	lsconfig "github.com/langchain-ai/langsmith-go/cli/internal/config"
)

func paymentRequiredError() *langsmith.Error {
	return &langsmith.Error{
		StatusCode: http.StatusPaymentRequired,
		Request:    httptest.NewRequest(http.MethodPost, "/api/v1/workspaces", nil),
		Response:   &http.Response{StatusCode: http.StatusPaymentRequired},
	}
}

func TestPlanLimitHint(t *testing.T) {
	paymentRequired := fmt.Errorf("creating workspace: %w", paymentRequiredError())
	tests := []struct {
		name   string
		err    error
		apiURL string
		want   string
	}{
		{"cloud links its UI", paymentRequired, "https://api.smith.langchain.com", "at https://smith.langchain.com under Settings > Billing > Plans and Pricing"},
		{"cloud region links its UI", paymentRequired, "https://eu.api.smith.langchain.com", "at https://eu.smith.langchain.com under Settings"},
		{"other hosts name the page only", paymentRequired, "https://langsmith.example.com/api", "in LangSmith under Settings > Billing > Plans and Pricing"},
		{"unknown API URL names the page only", paymentRequired, "", "in LangSmith under Settings"},
		{"other statuses get no hint", &langsmith.Error{StatusCode: http.StatusConflict}, "https://api.smith.langchain.com", ""},
		{"non-API errors get no hint", fmt.Errorf("boom"), "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := planLimitHint(tt.err, func() string { return tt.apiURL })
			if tt.want == "" {
				if got != "" {
					t.Fatalf("hint = %q, want none", got)
				}
				return
			}
			if !strings.Contains(got, tt.want) || !strings.Contains(got, "plan") {
				t.Fatalf("hint = %q, want it to contain %q", got, tt.want)
			}
		})
	}
}

// A 402 from a usage limit the organization set itself points at the usage
// configuration, not at upgrading the plan.
func TestPlanLimitHint_UserDefinedUsageLimit(t *testing.T) {
	userLimit := fmt.Errorf("%w: user-defined usage limit monthly_traces of 1000 exceeded. Check LangSmith usage configuration settings", paymentRequiredError())
	got := planLimitHint(userLimit, func() string { return "https://api.smith.langchain.com" })
	if !strings.Contains(got, "usage configuration") || strings.Contains(got, "upgrade") {
		t.Fatalf("hint = %q, want the usage configuration and no upgrade advice", got)
	}
}

// A raw request prints the response itself, so the usage-limit explanation is
// only in the body the error keeps.
func TestPlanLimitHint_UserDefinedUsageLimitInResponseBody(t *testing.T) {
	body := []byte(`{"detail":"user-defined usage limit monthly_longlived_traces of 1000 exceeded. Check LangSmith usage configuration settings"}`)
	err := client.WithHTTPResponse(fmt.Errorf("HTTP 402"), http.StatusPaymentRequired, body)
	got := planLimitHint(err, func() string { return "" })
	if !strings.Contains(got, "usage configuration") || strings.Contains(got, "upgrade") {
		t.Fatalf("hint = %q, want the usage configuration and no upgrade advice", got)
	}
}

// A 402 for a payment failure isn't a plan limit; the server's message says
// what to do, so there's no hint.
func TestPlanLimitHint_PaymentFailuresGetNoHint(t *testing.T) {
	for _, detail := range []string{
		"payment was declined, use another card",
		"card requires additional authentication, use another card",
		"purchase would exceed your organization's approved credit limit",
		"organization has no billing account configured",
	} {
		err := client.WithHTTPResponse(fmt.Errorf("HTTP 402"), http.StatusPaymentRequired, []byte(`{"detail":"`+detail+`"}`))
		if got := planLimitHint(err, func() string { return "" }); got != "" {
			t.Errorf("%s: hint = %q, want none", detail, got)
		}
	}
}

// Only a 402 needs the API URL. Resolving it otherwise could run a profile's
// api_key_cmd after an unrelated error, such as a mistyped command.
func TestPlanLimitHint_ResolvesTheURLOnlyFor402(t *testing.T) {
	calls := 0
	apiURL := func() string { calls++; return "" }
	planLimitHint(fmt.Errorf("unknown command"), apiURL)
	planLimitHint(&langsmith.Error{StatusCode: http.StatusConflict}, apiURL)
	if calls != 0 {
		t.Fatalf("resolved the API URL %d times for non-402 errors", calls)
	}
	planLimitHint(paymentRequiredError(), apiURL)
	if calls != 1 {
		t.Fatalf("resolved the API URL %d times for a 402, want 1", calls)
	}
}

// apiURLForHint never resolves credentials: a profile whose key comes from a
// command must not run that command just to word a hint.
func TestAPIURLForHint_DoesNotResolveCredentials(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LANGSMITH_PROFILE", "")
	t.Setenv("LANGSMITH_ENDPOINT", "")
	marker := filepath.Join(home, "ran")
	configFile := filepath.Join(home, ".langsmith", "config.json")
	t.Setenv(lsconfig.ConfigFileEnv, configFile)
	// Marshal the config so a Windows temp path, which has backslashes, stays
	// valid JSON.
	config, err := json.Marshal(map[string]any{
		"current_profile": "p",
		"profiles": map[string]any{"p": map[string]any{
			"api_url":     "https://eu.api.smith.langchain.com",
			"api_key_cmd": "touch " + marker,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, configFile, string(config))
	if got := apiURLForHint(); got != "https://eu.api.smith.langchain.com" {
		t.Errorf("apiURLForHint = %q, want the profile's API URL", got)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("apiURLForHint ran the profile's api_key_cmd")
	}
}

func TestGeneratedCommandPrintsThePlanLimitHint(t *testing.T) {
	server := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = w.Write([]byte(`{"status":402,"title":"Payment Required","detail":"Workspace limit reached for your plan"}`))
	})
	exitCode := 0
	prev := exitGenerated
	exitGenerated = func(code int) { exitCode = code }
	t.Cleanup(func() { exitGenerated = prev })

	var out bytes.Buffer
	_ = executeCommandTo(t.Context(), &out, "--api-url", server.URL, "--api-key", "test-key", "prompt-webhooks", "list")
	if exitCode == 0 {
		t.Fatal("command did not fail")
	}
	if !strings.Contains(out.String(), "hint: your organization reached a limit of its LangSmith plan") {
		t.Errorf("stderr = %q, want the plan limit hint", out.String())
	}
}
