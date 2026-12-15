package mda

import (
	"reflect"
	"strings"
	"testing"
)

func TestEmptyLinkSectionKeepsExistingOutput(t *testing.T) {
	links := []labeledLink{{"Agent Server", "https://agent.example"}}
	if got, want := sectionedLinkLines(links, "HTTP channels", nil), linkLines(links); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

func TestChannelLinksAreGroupedInsideDeploymentWithoutSplittingLongURLs(t *testing.T) {
	url := "https://agent.example/channels/orders/events"
	lines := sectionedLinkLines(
		[]labeledLink{{"Agent Server", "https://agent.example"}},
		"HTTP channels",
		[]labeledLink{{"orders", url}},
	)
	want := []string{
		"Agent Server  https://agent.example",
		"",
		"HTTP channels",
		"  orders  https://agent.example/channels/orders/events",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
	if linksFit(lines, 40) {
		t.Error("lines fit a 40-column terminal")
	}
	if !linksFit(lines, 120) {
		t.Error("lines do not fit a 120-column terminal")
	}
	if !strings.Contains(renderLinkLines("Deployment", lines, false), url) {
		t.Error("the unboxed form split the URL")
	}
}

func TestLinkLinesAlignURLsUnderPaddedLabels(t *testing.T) {
	got := linkLines([]labeledLink{
		{"Agent Server", "https://agent.us.langgraph.app"},
		{"Dashboard", "https://smith.langchain.com/o/t-1"},
	})
	want := []string{
		"Agent Server  https://agent.us.langgraph.app",
		"Dashboard     https://smith.langchain.com/o/t-1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

func TestLinkLinesDropTheLabelColumnWhenNoLinkIsLabeled(t *testing.T) {
	got := linkLines([]labeledLink{{"", "https://smith.langchain.com/o/t-1"}})
	if want := []string{"https://smith.langchain.com/o/t-1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

func TestLinksFitOnlyWhileTheNoteBoxLeavesRoom(t *testing.T) {
	lines := []string{"Dashboard  https://smith.langchain.com"}
	if !linksFit(lines, 44) {
		t.Error("lines do not fit 44 columns")
	}
	if linksFit(lines, 43) {
		t.Error("lines fit 43 columns")
	}
}

func TestUnboxedLinksStartAtColumnZeroUnderAStepHeading(t *testing.T) {
	lines := []string{"Agent Server  https://agent.us.langgraph.app"}
	want := "◇  Deployment\n" +
		"Agent Server  https://agent.us.langgraph.app\n" +
		"│\n"
	if got := renderLinkLines("Deployment", lines, false); got != want {
		t.Errorf("rendered = %q, want %q", got, want)
	}
}

func TestNoteLinksBoxesShortLinksAndUnboxesLongOnes(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	var short strings.Builder
	if err := noteLinks(&short, "Agent Server dashboard", []labeledLink{{URL: "https://smith.example/d"}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(short.String(), "│  https://smith.example/d") {
		t.Errorf("short link was not boxed: %q", short.String())
	}
	long := "https://smith.example/" + strings.Repeat("a", defaultTerminalWidth)
	var unboxed strings.Builder
	if err := noteLinks(&unboxed, "Agent Server dashboard", []labeledLink{{URL: long}}); err != nil {
		t.Fatal(err)
	}
	if want := "◇  Agent Server dashboard\n" + long + "\n│\n"; unboxed.String() != want {
		t.Errorf("long link = %q, want %q", unboxed.String(), want)
	}
	if err := noteLinks(&unboxed, "Empty", nil); err == nil || err.Error() != "link notes require at least one link" {
		t.Errorf("err = %v", err)
	}
}
