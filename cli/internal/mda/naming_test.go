package mda

import (
	"strings"
	"testing"
)

func TestNormalizeName(t *testing.T) {
	for input, want := range map[string]string{
		"My_Super Bot.Agent": "my-super-bot-agent",
		"__My_Agent__":       "my-agent",
	} {
		got, err := NormalizeName(input)
		if err != nil || got != want {
			t.Errorf("NormalizeName(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	if _, err := NormalizeName("!!!"); err == nil {
		t.Error("NormalizeName(\"!!!\") succeeded")
	}
	_, err := NormalizeName("foo--bar")
	if err == nil || err.Error() != `name "foo--bar" is ambiguous after normalization; use "foo-bar" explicitly` {
		t.Errorf("NormalizeName(\"foo--bar\") error = %v", err)
	}
}

func TestValidateAgentID(t *testing.T) {
	for _, id := range []string{"a", "support-agent", "billing-v2", strings.Repeat("a", 63)} {
		if err := ValidateAgentID(id); err != nil {
			t.Errorf("ValidateAgentID(%q) = %v", id, err)
		}
	}
	for _, id := range []string{"", "2-support", "support-", "Support", "support_agent", strings.Repeat("a", 64)} {
		if err := ValidateAgentID(id); err == nil {
			t.Errorf("ValidateAgentID(%q) succeeded", id)
		}
	}
}
