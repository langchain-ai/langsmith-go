package toolgateway

import (
	"slices"
	"testing"
)

// Every selector has to name the server it is shown for.
func TestSelectorsNameTheirOwnServer(t *testing.T) {
	servers := []Server{
		{ID: "linear", Key: "linear", Name: "Linear", Owner: OwnerLangSmith},
		{ID: "id-1", Key: "id-1", Name: "Issue Tracker"},
		{ID: "id-2", Key: "id-2", Name: "issue-tracker"},
		{ID: "id-3", Key: "id-3", Name: "Linear"},
		{ID: "id-4", Key: "id-4", Name: "LangChain-Docs"},
		{ID: "id-5", Key: "id-5", Name: "LangChain Docs"},
		{ID: "id-6", Key: "id-6", Name: "Cal.com"},
	}
	want := []string{"linear", "id-1", "issue-tracker", "id-3", "LangChain-Docs", "id-5", "cal-com"}
	if got := Selectors(servers); !slices.Equal(got, want) {
		t.Fatalf("selectors = %v, want %v", got, want)
	}
}
