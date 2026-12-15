package mda

// Ports the unit tests of crates/mda/src/channel/setup.rs, and covers the
// prompt that stands in for its multiselect.

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestChannelSetupTargetIsTheAgentEnvironmentFromTheEnvFileUnlessTheFlagNamesOne(t *testing.T) {
	env := map[string]string{"LANGSMITH_AGENT_ENVIRONMENT": "staging"}

	_, agent, err := channelSetupTarget(ChannelSetupOptions{Path: "."}, "support", env)
	if err != nil {
		t.Fatal(err)
	}
	if agent == nil {
		t.Fatal("no agent deployment")
	}
	if agent.AgentID != "support" || agent.Environment != AgentEnvironmentStaging {
		t.Errorf("agent = %+v", agent)
	}

	flag := ChannelSetupOptions{Path: ".", AgentEnvironment: AgentEnvironmentProduction}
	_, agent, err = channelSetupTarget(flag, "support", env)
	if err != nil {
		t.Fatal(err)
	}
	if agent == nil || agent.Environment != AgentEnvironmentProduction {
		t.Errorf("agent = %+v", agent)
	}

	name, agent, err := channelSetupTarget(ChannelSetupOptions{Path: "."}, "support", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if name != "support" || agent != nil {
		t.Errorf("name = %q, agent = %+v", name, agent)
	}
}

func TestChannelSetupRejectsAnUnknownAgentEnvironmentInTheEnvFile(t *testing.T) {
	env := map[string]string{"LANGSMITH_AGENT_ENVIRONMENT": "local"}

	if _, _, err := channelSetupTarget(ChannelSetupOptions{Path: "."}, "support", env); err == nil {
		t.Error("an unknown agent environment was accepted")
	}
}

func TestChannelPromptStartsWithTheUnsettledChannels(t *testing.T) {
	statuses := []channelStatusResult{
		{kind: ChannelSlack, status: channelReady},
		{kind: ChannelGitHub, status: channelNeedsSetup("not installed")},
		{kind: ChannelLinear, err: errors.New("Agent Auth is down")},
	}

	if got, want := initialChannelSelection(statuses), []ChannelKind{ChannelGitHub, ChannelLinear}; !reflect.DeepEqual(got, want) {
		t.Errorf("selection = %v, want %v", got, want)
	}
}

func TestChannelPromptStartsWithEveryChannelOnceAllAreSetUp(t *testing.T) {
	statuses := []channelStatusResult{
		{kind: ChannelSlack, status: channelReady},
		{kind: ChannelGitHub, status: channelNoApp},
	}

	if got, want := initialChannelSelection(statuses), []ChannelKind{ChannelSlack, ChannelGitHub}; !reflect.DeepEqual(got, want) {
		t.Errorf("selection = %v, want %v", got, want)
	}
}

func TestChannelSetupFailsUnlessEveryChannelIsSetUp(t *testing.T) {
	settled := []channelStatusResult{
		{kind: ChannelSlack, status: channelReady},
		{kind: ChannelGitHub, status: channelNoApp},
	}
	unsettled := []channelStatusResult{
		{kind: ChannelSlack, status: channelReady},
		{kind: ChannelLinear, err: errors.New("Agent Auth is down")},
	}

	if err := channelSetupCompletion(settled); err != nil {
		t.Errorf("settled: err = %v", err)
	}
	err := channelSetupCompletion(unsettled)
	if !errors.Is(err, errChannelsNotSetUp) {
		t.Errorf("unsettled: err = %v", err)
	}
	// The report already said which channel is left, so the failure is not
	// printed again.
	if !IsReported(err) {
		t.Errorf("unsettled: err = %v is not a reported failure", err)
	}
}

func TestChannelRecheckReplacesOnlyTheChannelsSetUp(t *testing.T) {
	before := []channelStatusResult{
		{kind: ChannelSlack, status: channelNeedsSetup("no app")},
		{kind: ChannelGitHub, status: channelNeedsSetup("not installed")},
	}
	after := []channelStatusResult{{kind: ChannelGitHub, status: channelReady}}

	merged := mergeChannelStatuses(before, after)

	type settled struct {
		kind    ChannelKind
		settled bool
	}
	var got []settled
	for _, status := range merged {
		got = append(got, settled{status.kind, status.isSettled()})
	}
	if want := []settled{{ChannelSlack, false}, {ChannelGitHub, true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("merged = %v, want %v", got, want)
	}
}

func TestChannelJSONReportNamesEachChannelAndWhatIsLeft(t *testing.T) {
	statuses := []channelStatusResult{
		{kind: ChannelSlack, status: channelReady},
		{kind: ChannelGitHub, status: channelNeedsSetup("The GitHub App is not installed yet.")},
		{kind: ChannelLinear, status: channelNoApp},
	}
	blocker := "set MDA_GITHUB_APP_OWNER"

	var out bytes.Buffer
	if err := printChannelStatusReport(&out, newChannelStatusReport("triage", "dep-1", statuses, &blocker)); err != nil {
		t.Fatal(err)
	}

	want := `{
  "deployment": {
    "name": "triage",
    "id": "dep-1"
  },
  "ready": false,
  "channels": [
    {
      "channel": "slack",
      "status": "ready",
      "experimental": false
    },
    {
      "channel": "github",
      "status": "needs_setup",
      "experimental": true,
      "message": "The GitHub App is not installed yet."
    },
    {
      "channel": "linear",
      "status": "no_app",
      "experimental": true
    }
  ],
  "deploy_blocker": "set MDA_GITHUB_APP_OWNER"
}
`
	if got := out.String(); got != want {
		t.Errorf("report:\n%s\nwant:\n%s", got, want)
	}
}

func TestChannelJSONReportOfAProjectWithoutChannelsIsReady(t *testing.T) {
	var out bytes.Buffer
	if err := printChannelStatusReport(&out, newChannelStatusReport("triage", "", nil, nil)); err != nil {
		t.Fatal(err)
	}

	want := `{
  "deployment": {
    "name": "triage"
  },
  "ready": true,
  "channels": [],
  "deploy_blocker": null
}
`
	if got := out.String(); got != want {
		t.Errorf("report:\n%s\nwant:\n%s", got, want)
	}
}

func TestChannelJSONReportSaysWhyACheckFailed(t *testing.T) {
	statuses := []channelStatusResult{{kind: ChannelLinear, err: errors.New("Agent Auth is down")}}

	report := newChannelStatusReport("triage", "dep-1", statuses, nil)

	if report.Ready || len(report.Channels) != 1 {
		t.Fatalf("report = %+v", report)
	}
	channel := report.Channels[0]
	if channel.Status != "error" || channel.Message == nil || *channel.Message != "Agent Auth is down" {
		t.Errorf("channel = %+v", channel)
	}
}

func TestSelectManyReadsTheChannelsToSetUp(t *testing.T) {
	options := []selectOption{
		{label: "Slack", hint: "set up"},
		{label: "GitHub", hint: "not set up"},
		{label: "Linear"},
	}
	initial := []int{1, 2}
	cases := []struct {
		name, answer string
		want         []int
	}{
		{"enter picks the initial selection", "\n", []int{1, 2}},
		{"none picks nothing", "none\n", nil},
		{"none in any case", "  NONE \n", nil},
		{"numbers separated by commas", "1,3\n", []int{0, 2}},
		{"numbers separated by spaces, in option order", "3 1\n", []int{0, 2}},
		{"a repeated number counts once", "2, 2\n", []int{1}},
		{"an invalid answer is asked again", "4\nslack\n1,x\n2\n", []int{1}},
		{"a last line without a newline", "3", []int{2}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var shown strings.Builder
			term := &Terminal{Stdin: strings.NewReader(tc.answer), Stderr: &shown}
			got, err := term.selectMany("Which channels do you want to set up?", options, initial)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("chosen = %v, want %v", got, tc.want)
			}
			wantShown := "Which channels do you want to set up?\n" +
				"  1. Slack (set up)\n" +
				"  2. GitHub (not set up)\n" +
				"  3. Linear\n" +
				"Choose any of 1-3, comma-separated, or none [2,3]: "
			if !strings.HasPrefix(shown.String(), wantShown) {
				t.Errorf("shown = %q, want it to start with %q", shown.String(), wantShown)
			}
		})
	}
}

func TestSelectManyTreatsAClosedPromptAsCancellation(t *testing.T) {
	for _, answer := range []string{"", "9\n"} {
		term := &Terminal{Stdin: strings.NewReader(answer), Stderr: &strings.Builder{}}
		chosen, err := term.selectMany("Which channels do you want to set up?", []selectOption{{label: "Slack"}, {label: "GitHub"}}, []int{0})
		if !IsCancellation(err) || chosen != nil {
			t.Errorf("%q: chosen = %v, err = %v", answer, chosen, err)
		}
	}
}

func TestChooseChannelsMapsTheAnswerToChannels(t *testing.T) {
	statuses := []channelStatusResult{
		{kind: ChannelSlack, status: channelReady},
		{kind: ChannelGitHub, status: channelNeedsSetup("not installed")},
		{kind: ChannelLinear, status: channelNeedsSetup("no app")},
	}
	for answer, want := range map[string][]ChannelKind{
		"\n":     {ChannelGitHub, ChannelLinear},
		"1,3\n":  {ChannelSlack, ChannelLinear},
		"none\n": {},
	} {
		var shown strings.Builder
		term := &Terminal{Stdin: strings.NewReader(answer), Stderr: &shown}
		got, err := chooseChannels(term, statuses)
		if err != nil {
			t.Fatalf("%q: %v", answer, err)
		}
		if len(got) != len(want) || (len(want) > 0 && !reflect.DeepEqual(got, want)) {
			t.Errorf("%q: chosen = %v, want %v", answer, got, want)
		}
		if !strings.Contains(shown.String(), "  1. Slack (set up)\n  2. GitHub (not set up)\n") ||
			!strings.Contains(shown.String(), "or none [2,3]: ") {
			t.Errorf("%q: shown = %q", answer, shown.String())
		}
	}

	// With one channel there is nothing to choose, so nothing is asked.
	one, err := chooseChannels(&Terminal{}, statuses[:1])
	if err != nil || !reflect.DeepEqual(one, []ChannelKind{ChannelSlack}) {
		t.Errorf("one channel: chosen = %v, err = %v", one, err)
	}

	if _, err := chooseChannels(&Terminal{Stdin: strings.NewReader(""), Stderr: &strings.Builder{}}, statuses); !IsCancellation(err) {
		t.Errorf("closed prompt: err = %v", err)
	}
}
