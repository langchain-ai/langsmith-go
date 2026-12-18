package mda

// Port of the tests in crates/mda/src/deploy/upsell.rs.

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
)

func forbiddenAPIError(detail string) error {
	return &APIError{Status: http.StatusForbidden, Detail: detail}
}

func TestClassifyPlanGate(t *testing.T) {
	const deployment = "LangSmith Deployment is not enabled for this organization"
	const managed = "Managed Deep Agents is not enabled for this organization"
	cases := []struct {
		name string
		err  error
		want planGate
		ok   bool
	}{
		{"the deployment entitlement gate", forbiddenAPIError(deployment), planGateDeployment, true},
		{"the managed deep agents entitlement gate", forbiddenAPIError(managed), planGateManagedDeepAgents, true},
		{"the gate under added context", fmt.Errorf("POST /v2/deployments request failed: %w", forbiddenAPIError(managed)), planGateManagedDeepAgents, true},
		{"the gate as the client returns it", hostbackend.NewAPIError(http.StatusForbidden, []byte(`{"detail":"`+deployment+`"}`)), planGateDeployment, true},
		{"another forbidden response", forbiddenAPIError("missing permission"), 0, false},
		{"an unknown entitlement", forbiddenAPIError("Dev zero deployments are not enabled for this organization"), 0, false},
		{"a non-forbidden status", &APIError{Status: http.StatusTooManyRequests, Detail: deployment}, 0, false},
		{"an error without an API response", errors.New("could not reach LangSmith"), 0, false},
	}
	for _, tc := range cases {
		if got, ok := classifyPlanGate(tc.err); got != tc.want || ok != tc.ok {
			t.Errorf("%s: gate = %v, %v", tc.name, got, ok)
		}
	}
}

func TestDeploymentGateCopyNamesAgentServerHosting(t *testing.T) {
	if !strings.Contains(planGateDeployment.explanation(), "Agent Server hosting") || !strings.Contains(planGateDeployment.footer(), "Agent Server hosting") {
		t.Error("the deployment gate does not name Agent Server hosting")
	}
}

func TestReportPlanGate(t *testing.T) {
	var out bytes.Buffer
	reportPlanGate(&out, planGateManagedDeepAgents, "")
	for _, want := range []string{
		"does not have Managed Deep",
		"Next step",
		"Upgrade this organization",
		"In LangSmith, open Settings > Billing > Plans and Pricing.",
		"Compare plans, or contact sales for Enterprise",
		"https://www.langchain.com/pricing",
		"└  Deploy cancelled — Managed Deep Agents is not enabled for this organization.",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	out.Reset()
	const link = "https://smith.langchain.com/o/7109fb64-c8b8-48d5-a107-4ab03748e980/settings/payments"
	reportPlanGate(&out, planGateDeployment, link)
	if !strings.Contains(out.String(), link) || strings.Contains(out.String(), "open Settings > Billing") {
		t.Errorf("output:\n%s", out.String())
	}
}
