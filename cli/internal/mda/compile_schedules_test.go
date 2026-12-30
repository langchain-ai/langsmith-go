package mda

// Ports the unit tests of the Rust CLI's compile/schedules.rs.

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func schedulesTestCron(t *testing.T, config *OrderedObject) *OrderedObject {
	t.Helper()
	entry, err := scheduleCron("daily", config, "agent", []string{"slack"})
	if err != nil {
		t.Fatalf("schedule should compile: %v", err)
	}
	return entry
}

func schedulesTestCronError(t *testing.T, config *OrderedObject) string {
	t.Helper()
	_, err := scheduleCron("daily", config, "agent", nil)
	if err == nil {
		t.Fatal("schedule should be rejected")
	}
	return err.Error()
}

// schedulesTestBase is `{ "cron": "0 9 * * *", "prompt": "Summarize" }` with
// more pairs after it.
func schedulesTestBase(pairs ...any) *OrderedObject {
	return orderedObjectOf(append([]any{"cron", "0 9 * * *", "prompt", "Summarize"}, pairs...)...)
}

// schedulesTestLookup is the value at path, and whether every key was there.
func schedulesTestLookup(value any, path ...string) (any, bool) {
	for _, key := range path {
		object, ok := value.(*OrderedObject)
		if !ok || object == nil {
			return nil, false
		}
		if value, ok = object.Get(key); !ok {
			return nil, false
		}
	}
	return value, true
}

func schedulesTestJSON(t *testing.T, value any) string {
	t.Helper()
	text, err := serdeJSONPretty(value)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// schedulesTestAssertJSON compares the value at path with want, as JSON.
func schedulesTestAssertJSON(t *testing.T, entry *OrderedObject, want any, path ...string) {
	t.Helper()
	got, ok := schedulesTestLookup(entry, path...)
	if !ok {
		t.Fatalf("%s is missing from %s", strings.Join(path, "."), schedulesTestJSON(t, entry))
	}
	if gotText, wantText := schedulesTestJSON(t, got), schedulesTestJSON(t, want); gotText != wantText {
		t.Fatalf("%s = %s, want %s", strings.Join(path, "."), gotText, wantText)
	}
}

func schedulesTestAssertAbsent(t *testing.T, entry *OrderedObject, path ...string) {
	t.Helper()
	if got, ok := schedulesTestLookup(entry, path...); ok {
		t.Fatalf("%s = %s, want it absent", strings.Join(path, "."), schedulesTestJSON(t, got))
	}
}

func TestRunsStreamAsChannelRunsStream(t *testing.T) {
	entry := schedulesTestCron(t, schedulesTestBase())

	schedulesTestAssertJSON(t, entry,
		[]any{"values", "updates", "messages-tuple", "custom", "lifecycle"}, "stream_mode")
	schedulesTestAssertJSON(t, entry, true, "stream_subgraphs")
	schedulesTestAssertJSON(t, entry, true, "stream_resumable")
}

func TestPromptBecomesUserMessageOnEphemeralThread(t *testing.T) {
	entry := schedulesTestCron(t, schedulesTestBase())

	schedulesTestAssertJSON(t, entry,
		orderedObjectOf("messages", []any{orderedObjectOf("role", "user", "content", "Summarize")}),
		"input")
	schedulesTestAssertJSON(t, entry, "delete", "on_run_completed")
	schedulesTestAssertAbsent(t, entry, "thread_id")
}

func TestInputPassesThroughAndPersistentThreadSetsThreadId(t *testing.T) {
	entry := schedulesTestCron(t, orderedObjectOf(
		"cron", "0 9 * * *",
		"input", orderedObjectOf("topic", "news"),
		"thread", orderedObjectOf("mode", "persistent", "id", " 5F2B8A3E-9C41-4D7A-8E0B-6A1D2C3F4E5A "),
	))

	schedulesTestAssertJSON(t, entry, orderedObjectOf("topic", "news"), "input")
	schedulesTestAssertJSON(t, entry, "5f2b8a3e-9c41-4d7a-8e0b-6a1d2c3f4e5a", "thread_id")
	schedulesTestAssertAbsent(t, entry, "on_run_completed")
	schedulesTestAssertAbsent(t, entry, "context", "mda_schedule", "new_thread")
}

func TestPersistentThreadWithoutIdGetsAStableUuid(t *testing.T) {
	config := func() *OrderedObject {
		return schedulesTestBase("thread", orderedObjectOf("mode", "persistent"))
	}
	entry := schedulesTestCron(t, config())
	raw, _ := entry.Get("thread_id")
	id, ok := raw.(string)
	if !ok {
		t.Fatalf("thread_id = %v, want a string", raw)
	}

	if _, err := uuid.Parse(id); err != nil {
		t.Fatalf("thread_id %q is not a UUID: %v", id, err)
	}
	if want := persistentThreadID("agent", "daily"); id != want {
		t.Fatalf("thread_id = %s, want %s", id, want)
	}
	schedulesTestAssertJSON(t, schedulesTestCron(t, config()), id, "thread_id")
	if id == persistentThreadID("agent", "weekly") {
		t.Fatal("thread id does not depend on the schedule name")
	}
	if id == persistentThreadID("other", "daily") {
		t.Fatal("thread id does not depend on the assistant")
	}
	schedulesTestAssertAbsent(t, entry, "on_run_completed")
}

func TestDeliverToLandsInScheduleContextForBothSpellings(t *testing.T) {
	for _, key := range []string{"deliverTo", "deliver_to"} {
		config := schedulesTestBase()
		config.Set(key, orderedObjectOf("channel", "slack"))

		schedulesTestAssertJSON(t, schedulesTestCron(t, config),
			orderedObjectOf("name", "daily", "deliver_to", orderedObjectOf("channel", "slack")),
			"context", "mda_schedule")
	}
}

func TestAutoPostMapsToTheStoredDeliverTo(t *testing.T) {
	entry := schedulesTestCron(t, schedulesTestBase(
		"autoPost", orderedObjectOf("provider", "slack", "conversationId", "C1"),
	))
	schedulesTestAssertJSON(t, entry,
		orderedObjectOf(
			"channel", "slack",
			"to", orderedObjectOf("type", "provider_conversation", "conversationId", "C1"),
		),
		"context", "mda_schedule", "deliver_to")

	entry = schedulesTestCron(t, schedulesTestBase(
		"auto_post", orderedObjectOf(
			"provider", "slack",
			"channel", "support",
			"conversation_id", "C1",
			"thread_ts", "1.2",
		),
	))
	schedulesTestAssertJSON(t, entry,
		orderedObjectOf(
			"channel", "support",
			"to", orderedObjectOf("type", "provider_thread", "conversation_id", "C1", "thread_id", "1.2"),
		),
		"context", "mda_schedule", "deliver_to")

	entry = schedulesTestCron(t, schedulesTestBase("autoPost", false))
	schedulesTestAssertAbsent(t, entry, "context", "mda_schedule", "deliver_to")
}

func TestAutoPostRefusesWhatAScheduleCantPostTo(t *testing.T) {
	for _, autoPost := range []any{
		true,
		orderedObjectOf("provider", "github", "repository", "o/r", "number", float64(1)),
		orderedObjectOf("provider", "slack"),
	} {
		config := schedulesTestBase("autoPost", autoPost)
		if message := schedulesTestCronError(t, config); !strings.Contains(message, "autoPost must be false or a Slack target") {
			t.Fatalf("unexpected error: %s", message)
		}
	}
	config := schedulesTestBase(
		"autoPost", false,
		"deliverTo", orderedObjectOf("channel", "slack"),
	)
	if message := schedulesTestCronError(t, config); !strings.Contains(message, "not both") {
		t.Fatalf("unexpected error: %s", message)
	}
}

func TestConversationDeliverToKeepsItsEphemeralThread(t *testing.T) {
	entry := schedulesTestCron(t, schedulesTestBase(
		"deliverTo", orderedObjectOf(
			"channel", "slack",
			"to", orderedObjectOf("type", "provider_conversation", "conversationId", "C1"),
		),
	))
	schedulesTestAssertJSON(t, entry, "keep", "on_run_completed")

	schedulesTestAssertJSON(t, entry, true, "context", "mda_schedule", "new_thread")

	for _, deliverTo := range []*OrderedObject{
		orderedObjectOf(
			"channel", "slack",
			"to", orderedObjectOf("type", "provider_thread", "conversationId", "C1", "threadId", "1.2"),
		),
		orderedObjectOf(
			"channel", "other",
			"to", orderedObjectOf("type", "provider_conversation", "conversationId", "C1"),
		),
		orderedObjectOf(
			"channel", "slack",
			"to", orderedObjectOf("type", "provider_conversation", "conversationId", "C1"),
			"autoPost", false,
		),
	} {
		entry := schedulesTestCron(t, schedulesTestBase("deliverTo", deliverTo))
		schedulesTestAssertJSON(t, entry, "delete", "on_run_completed")
		schedulesTestAssertAbsent(t, entry, "context", "mda_schedule", "new_thread")
	}
}

func TestRejectsBothOrNeitherPromptAndInput(t *testing.T) {
	for _, config := range []*OrderedObject{
		orderedObjectOf("cron", "0 9 * * *"),
		schedulesTestBase("input", NewOrderedObject()),
	} {
		want := "schedule 'daily' must define exactly one of `prompt` or `input`"
		if got := schedulesTestCronError(t, config); got != want {
			t.Fatalf("error = %q, want %q", got, want)
		}
	}
}

func TestRejectsInvalidFields(t *testing.T) {
	cases := []struct {
		config   *OrderedObject
		expected string
	}{
		{
			orderedObjectOf("cron", "0 9 * * *", "prompt", "  "),
			"schedule 'daily' prompt must be a non-empty string",
		},
		{
			orderedObjectOf("cron", "0 9 * *", "prompt", "Summarize"),
			"schedule 'daily' cron must be a standard 5-field expression",
		},
		{
			schedulesTestBase("context", orderedObjectOf("channel", "x")),
			"schedule 'daily' context keys `channel` and `mda_*` are reserved",
		},
		{
			schedulesTestBase("context", orderedObjectOf("mda_x", float64(1))),
			"schedule 'daily' context keys `channel` and `mda_*` are reserved",
		},
		{
			schedulesTestBase("thread", orderedObjectOf("mode", "persistent", "id", " ")),
			"schedule 'daily' persistent thread id must be a UUID",
		},
		{
			schedulesTestBase("thread", orderedObjectOf("mode", "persistent", "id", "daily-thread")),
			"schedule 'daily' persistent thread id must be a UUID",
		},
		{
			schedulesTestBase("thread", orderedObjectOf("mode", "forever")),
			"schedule 'daily' has unsupported thread mode 'forever'",
		},
	}

	for _, tc := range cases {
		if got := schedulesTestCronError(t, tc.config); got != tc.expected {
			t.Fatalf("error = %q, want %q", got, tc.expected)
		}
	}
}

func TestSandboxSchedulesRejectDeliverToAndAutoPost(t *testing.T) {
	persistent := orderedObjectOf("mode", "persistent")
	withDeliverTo := schedulesTestCron(t, schedulesTestBase(
		"thread", persistent,
		"deliverTo", orderedObjectOf("channel", "slack"),
	))
	err := checkSandboxScheduleCrons(ScheduleCrons{"daily": withDeliverTo})
	if err == nil || !strings.Contains(err.Error(), "deliver_to/autoPost") {
		t.Fatalf("expected deliver_to refusal, got %v", err)
	}

	withAutoPost := schedulesTestCron(t, schedulesTestBase(
		"thread", persistent,
		"autoPost", orderedObjectOf("provider", "slack", "conversationId", "C1"),
	))
	err = checkSandboxScheduleCrons(ScheduleCrons{"daily": withAutoPost})
	if err == nil || !strings.Contains(err.Error(), "deliver_to/autoPost") {
		t.Fatalf("expected autoPost refusal, got %v", err)
	}

	plain := schedulesTestCron(t, schedulesTestBase("thread", persistent, "autoPost", false))
	if err := checkSandboxScheduleCrons(ScheduleCrons{"daily": plain}); err != nil {
		t.Fatalf("expected persistent schedule without deliver_to to pass, got %v", err)
	}
}
