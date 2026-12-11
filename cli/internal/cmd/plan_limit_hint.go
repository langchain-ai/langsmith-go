package cmd

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	lsconfig "github.com/langchain-ai/langsmith-go/cli/internal/config"
)

// planLimitHint explains an API 402. Most come from a limit the organization's
// LangSmith plan sets, such as monthly traces, seats or workspaces; some come
// from a usage limit the organization set itself. Retrying can't help until an
// organization admin raises the limit, so the hint names where to do that.
// apiURL picks the UI origin on LangSmith Cloud; it is only called for a 402
// and may return "".
func planLimitHint(err error, apiURL func() string) string {
	if client.HTTPStatus(err) != http.StatusPaymentRequired {
		return ""
	}
	// fmt.Sprint, not err.Error(): a bare SDK error without its request panics in
	// Error(), and fmt recovers from that. Commands that print the response
	// themselves keep its body on the error instead of in the message.
	text := strings.ToLower(fmt.Sprint(err) + " " + client.HTTPResponseBody(err))
	if strings.Contains(text, "user-defined usage limit") {
		return "your organization reached a usage limit it set itself; an organization admin can raise or remove it " +
			"in LangSmith's usage configuration settings. Retrying the same request fails until then."
	}
	// Payment failures, such as a declined card or a credit purchase over the
	// approved limit, aren't plan limits; the server's own message says what
	// to do.
	for _, payment := range []string{"use another card", "payment was declined", "approved credit limit", "no billing account"} {
		if strings.Contains(text, payment) {
			return ""
		}
	}
	where := "in LangSmith under Settings > Billing > Plans and Pricing"
	if base := apiURL(); base != "" {
		if u, parseErr := url.Parse(base); parseErr == nil && isCloudAPIHost(u.Hostname()) {
			where = "at " + langsmithWebOrigin(base) + " under Settings > Billing > Plans and Pricing"
		}
	}
	return "your organization reached a limit of its LangSmith plan; an organization admin can upgrade " +
		where + ". Retrying the same request fails until then."
}

// apiURLForHint returns the API URL the current command targets, from the
// --api-url flag, LANGSMITH_ENDPOINT or the selected profile, in the same order
// resolveClientOptionsFor uses. It never resolves credentials, so an
// api_key_cmd profile isn't run just to word a hint.
func apiURLForHint() string {
	flags := currentGlobalFlags()
	if flags.APIURL != "" {
		return client.NormalizeURL(flags.APIURL)
	}
	profileURL := ""
	if cfg, err := lsconfig.Load(); err == nil {
		if _, profile, ok := cfg.ResolveProfile(flags.Profile, strings.TrimSpace(os.Getenv("LANGSMITH_PROFILE"))); ok {
			profileURL = profile.APIURL
		}
	}
	if v := os.Getenv("LANGSMITH_ENDPOINT"); v != "" && (flags.Profile == "" || profileURL == "") {
		return client.NormalizeURL(v)
	}
	if profileURL != "" {
		return profileURL
	}
	return lsconfig.DefaultAPIURL
}

// PrintPlanLimitHint prints planLimitHint for an error a command returned,
// after the error itself.
func PrintPlanLimitHint(w io.Writer, err error) {
	if hint := planLimitHint(err, apiURLForHint); hint != "" {
		fmt.Fprintln(w, "hint: "+hint)
	}
}
