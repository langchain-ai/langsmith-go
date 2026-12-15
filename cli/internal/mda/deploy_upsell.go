package mda

// Port of crates/mda/src/deploy/upsell.rs: the plan-entitlement upsell for
// deploy.
//
// Shipping a Managed Deep Agent requires LangSmith Deployment entitlement.
// Older servers may also return a separate Managed Deep Agents entitlement
// error. Both responses use 403 with a fixed detail:
//
//   - "LangSmith Deployment is not enabled for this organization": the plan
//     does not include LangSmith Deployment at all (can_use_langgraph_cloud).
//   - "Managed Deep Agents is not enabled for this organization": an older
//     server requires separate Managed Deep Agents access.
//
// Neither is a bug or a misconfiguration the developer can fix in their
// project, so a bare "... (HTTP 403)" line sends them looking in the wrong
// place. They are reported as what they are, a billing decision, with a link
// to the organization's plans-and-billing page.
//
// Classification reads the typed APIError rather than the flattened message,
// but the detail strings are still a server contract: a reworded gate degrades
// to the plain error, never to a wrong claim about someone's plan.

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
)

// pricingURL is the public pricing page. Self-serve upgrades happen on the
// billing page, but Enterprise is a sales conversation, so it is always
// offered alongside.
const pricingURL = "https://www.langchain.com/pricing"

// notEnabledDetail is the shared tail of the host backend's entitlement
// detail messages.
const notEnabledDetail = "is not enabled for this organization"

// planGate is a LangSmith entitlement the deploying organization's plan does
// not include.
type planGate int

const (
	// planGateDeployment means the organization cannot use LangSmith
	// Deployment at all.
	planGateDeployment planGate = iota
	// planGateManagedDeepAgents means the organization can deploy, but not
	// Managed Deep Agents.
	planGateManagedDeepAgents
)

// explanation is why the deploy stopped, in the developer's terms rather than
// the API's.
func (g planGate) explanation() string {
	if g == planGateManagedDeepAgents {
		return "Your LangSmith organization can deploy, but does not have Managed Deep " +
			"Agents enabled. It is available on the Plus and Enterprise plans, and is " +
			"still in private beta — if upgrading does not enable it, contact LangChain " +
			"to be added."
	}
	return "Your LangSmith organization's plan does not include Agent Server hosting, " +
		"which `mda deploy` needs to host a Managed Deep Agent. It is available on " +
		"the Plus and Enterprise plans."
}

// footer closes the cancelled session. It names the missing entitlement so a
// scrolled-back terminal still says which one it was.
func (g planGate) footer() string {
	if g == planGateManagedDeepAgents {
		// Not phrased as a plan limit: this entitlement is also gated by the
		// private beta, so an upgraded organization can still land here.
		return "Deploy cancelled — Managed Deep Agents is not enabled for this organization."
	}
	return "Deploy cancelled — this plan does not include Agent Server hosting."
}

// classifyPlanGate classifies an error as a plan-entitlement gate; ok is
// false for anything else.
//
// It looks through the whole chain because deploy steps add context above the
// transport error, and matches case-insensitively so the entitlement is
// identified by the feature it names rather than by exact server casing.
func classifyPlanGate(err error) (gate planGate, ok bool) {
	var api *APIError
	if !errors.As(err, &api) || api.Status != http.StatusForbidden {
		return 0, false
	}
	detail := strings.ToLower(api.Detail)
	if !strings.Contains(detail, notEnabledDetail) {
		return 0, false
	}
	// Most specific first: the Managed Deep Agents gate is the narrower one.
	switch {
	case strings.Contains(detail, "managed deep agents"):
		return planGateManagedDeepAgents, true
	case strings.Contains(detail, "langsmith deployment"):
		return planGateDeployment, true
	}
	return 0, false
}

// planGateUpgradeURL is the best-effort plans-and-billing link for the
// organization a deploy targets.
func planGateUpgradeURL(ctx context.Context, client *Client) (string, bool) {
	workspaceID, ok := client.WorkspaceIDForLinks(ctx)
	if !ok {
		return "", false
	}
	dashboardURL, err := client.DashboardURL(ctx)
	if err != nil {
		return "", false
	}
	return planUpgradeURL(dashboardURL, workspaceID)
}

// reportPlanGate renders the upsell and closes the session, in place of the
// plain error footer.
//
// upgradeURL is "" without a resolvable workspace: the deep link is then
// replaced by directions to the same page, which is still more actionable
// than the raw 403. Each URL sits on its own line, unprefixed, so nothing but
// the note's own border competes with it for terminal width.
func reportPlanGate(out io.Writer, gate planGate, upgradeURL string) {
	upgrade := upgradeURL
	if upgrade == "" {
		upgrade = "In LangSmith, open Settings > Billing > Plans and Pricing."
	}
	logWarning(out, gate.explanation())
	showNote(out, "Next step", "Upgrade this organization\n"+upgrade+"\n\n"+
		"Compare plans, or contact sales for Enterprise\n"+pricingURL)
	outroCancel(out, gate.footer())
}
