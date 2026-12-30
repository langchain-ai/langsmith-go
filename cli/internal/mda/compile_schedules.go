package mda

// Port of the Rust CLI's compile/schedules.rs: static extraction of
// `schedules/` declarations into LangGraph cron config.
//
// Schedule modules are authored as code, but deploy-time cron provisioning
// needs JSON. To keep the compiler predictable and side-effect free, only
// statically serializable declarations are accepted: literals, arrays,
// objects, and references to top-level literal constants.

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/uuid"
)

// ScheduleCrons are cron entries keyed by their file-derived schedule name.
// The Rust CLI keeps them in name order; use Names for that order.
type ScheduleCrons map[string]*OrderedObject

// Names is the schedule names, sorted.
func (c ScheduleCrons) Names() []string {
	names := make([]string, 0, len(c))
	for name := range c {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// scheduleReadContext is the inputs derived by the compiler before static
// schedule extraction.
type scheduleReadContext struct {
	sourceRoot  string
	assistantID string
	// channels are the file-derived names of the channels the project
	// declares.
	channels []string
}

// readScheduleCrons reads every direct child of `schedules/` for the project's
// language and turns its named `schedule` export into a LangGraph `crons`
// entry.
//
// assistantID is written into each cron as `graph` so deploy can map it to the
// LangGraph assistant id (matching `langgraph.json` `graphs` keys).
func readScheduleCrons(project *Project, context scheduleReadContext) (ScheduleCrons, error) {
	crons := ScheduleCrons{}
	for _, rel := range languageDirEntries(project, "schedules") {
		name, err := entryStemName(rel, "schedule")
		if err != nil {
			return nil, err
		}
		if _, seen := crons[name]; seen {
			return nil, fmt.Errorf("duplicate schedule name '%s' from schedules/", name)
		}
		path := filepath.Join(context.sourceRoot, rel)
		source, err := readUTF8File(path)
		if err != nil {
			return nil, fmt.Errorf("failed to read %s: %w", path, err)
		}
		var config any
		if project.Language == TypeScript {
			object, err := ExtractTypeScriptObjectConfig(source, rel, "schedule", "defineSchedule")
			if err != nil {
				return nil, err
			}
			config = object
		} else {
			config, err = ExtractPythonKeywordConfig(source, rel, "schedule", "define_schedule")
			if err != nil {
				return nil, err
			}
		}
		entry, err := scheduleCron(name, config, context.assistantID, context.channels)
		if err != nil {
			return nil, err
		}
		crons[name] = entry
	}
	return crons, nil
}

// orderedObjectOf builds an object from alternating keys and values.
func orderedObjectOf(pairs ...any) *OrderedObject {
	object := NewOrderedObject()
	for index := 0; index+1 < len(pairs); index += 2 {
		object.Set(pairs[index].(string), pairs[index+1])
	}
	return object
}

// nonBlankString is value as a string that is not only whitespace.
func nonBlankString(value any, present bool) (string, bool) {
	text, ok := value.(string)
	if !present || !ok || strings.TrimSpace(text) == "" {
		return "", false
	}
	return text, true
}

func scheduleCron(name string, config any, assistantID string, channels []string) (*OrderedObject, error) {
	object, ok := config.(*OrderedObject)
	if !ok || object == nil {
		return nil, fmt.Errorf("schedule '%s' must be a configuration object", name)
	}
	cronValue, present := object.Get("cron")
	cron, ok := nonBlankString(cronValue, present)
	if !ok {
		return nil, fmt.Errorf("schedule '%s' must declare a non-empty `cron`", name)
	}
	if len(strings.Fields(cron)) != 5 {
		return nil, fmt.Errorf("schedule '%s' cron must be a standard 5-field expression", name)
	}

	prompt, hasPrompt := object.Get("prompt")
	input, hasInput := object.Get("input")
	switch {
	case hasPrompt && !hasInput:
		text, ok := nonBlankString(prompt, true)
		if !ok {
			return nil, fmt.Errorf("schedule '%s' prompt must be a non-empty string", name)
		}
		input = orderedObjectOf("messages", []any{orderedObjectOf("role", "user", "content", text)})
	case !hasPrompt && hasInput:
	default:
		return nil, fmt.Errorf("schedule '%s' must define exactly one of `prompt` or `input`", name)
	}

	entry := NewOrderedObject()
	entry.Set("graph", assistantID)
	entry.Set("schedule", cron)
	entry.Set("input", input)
	entry.Set("metadata", orderedObjectOf("mda_managed", true, "mda_managed_by", "deploy", "mda_schedule", name))

	context := NewOrderedObject()
	if raw, present := object.Get("context"); present {
		declared, ok := raw.(*OrderedObject)
		if !ok || declared == nil {
			return nil, fmt.Errorf("schedule '%s' context must be an object", name)
		}
		for _, key := range declared.Keys() {
			value, _ := declared.Get(key)
			context.Set(key, value)
		}
	}
	for _, key := range context.Keys() {
		if key == "channel" || strings.HasPrefix(key, "mda_") {
			return nil, fmt.Errorf("schedule '%s' context keys `channel` and `mda_*` are reserved", name)
		}
	}
	threadValue, hasThread := object.Get("thread")
	persistentID, persistent, err := scheduleThreadMode(threadValue, hasThread, name, assistantID)
	if err != nil {
		return nil, err
	}
	schedule := orderedObjectOf("name", name)
	deliverTo, delivers, err := scheduleDeliverTo(object, name)
	if err != nil {
		return nil, err
	}
	if delivers {
		schedule.Set("deliver_to", deliverTo)
	}
	opensThread := !persistent && delivers && startsConversation(deliverTo, channels)
	if opensThread {
		schedule.Set("new_thread", true)
	}
	context.Set("mda_schedule", schedule)
	entry.Set("context", context)
	// As the npm and PyPI runtimes start channel runs, which is how
	// `@langchain/react` 2.0 starts its own: a tab watching a scheduled run
	// streams its messages token by token.
	entry.Set("stream_mode", []any{"values", "updates", "messages-tuple", "custom", "lifecycle"})
	entry.Set("stream_subgraphs", true)
	entry.Set("stream_resumable", true)

	if raw, present := object.Get("timezone"); present {
		timezone, ok := nonBlankString(raw, true)
		if !ok {
			return nil, fmt.Errorf("schedule '%s' timezone must be a non-empty string", name)
		}
		entry.Set("timezone", timezone)
	}

	if persistent {
		entry.Set("thread_id", persistentID)
	} else {
		completed := "delete"
		if opensThread {
			completed = "keep"
		}
		entry.Set("on_run_completed", completed)
	}
	return entry, nil
}

// checkSandboxScheduleCrons refuses compiled schedules that poorwill's
// POST /schedules endpoint cannot execute: ephemeral schedules (no persistent
// thread_id) and inputs carrying non-messages state keys.
func checkSandboxScheduleCrons(crons ScheduleCrons) error {
	for _, name := range crons.Names() {
		entry := crons[name]
		if entry == nil {
			continue
		}
		threadID, hasThread := entry.Get("thread_id")
		if text, ok := threadID.(string); !hasThread || !ok || strings.TrimSpace(text) == "" {
			return fmt.Errorf(
				"schedule '%s' uses an ephemeral thread, which a sandbox deployment doesn't support yet; "+
					"set thread={\"mode\": \"persistent\"} on define_schedule(...)",
				name,
			)
		}
		rawInput, _ := entry.Get("input")
		inputObj, ok := rawInput.(*OrderedObject)
		if !ok || inputObj == nil {
			return fmt.Errorf("schedule '%s' input on a sandbox deployment must be an object with `messages`", name)
		}
		for _, key := range inputObj.Keys() {
			if key != "messages" {
				return fmt.Errorf("schedule '%s' input on a sandbox deployment must hold only `messages`, not `%s`", name, key)
			}
		}
		messages, _ := inputObj.Get("messages")
		if list, ok := messages.([]any); !ok || len(list) == 0 {
			return fmt.Errorf("schedule '%s' input on a sandbox deployment requires a non-empty `messages` list", name)
		}
		if rawContext, hasCtx := entry.Get("context"); hasCtx {
			if ctxObj, ok := rawContext.(*OrderedObject); ok && ctxObj != nil {
				if rawSched, hasSched := ctxObj.Get("mda_schedule"); hasSched {
					if schedObj, ok := rawSched.(*OrderedObject); ok && schedObj != nil {
						if deliverTo, hasDeliver := schedObj.Get("deliver_to"); hasDeliver && deliverTo != nil {
							return fmt.Errorf(
								"schedule '%s' uses deliver_to/autoPost, which a sandbox deployment doesn't support yet; "+
									"remove deliverTo/autoPost or set autoPost=false on define_schedule(...)",
								name,
							)
						}
					}
				}
			}
		}
	}
	return nil
}

func firstPresent(object *OrderedObject, keys ...string) (any, bool) {
	for _, key := range keys {
		if value, ok := object.Get(key); ok {
			return value, true
		}
	}
	return nil, false
}

// scheduleDeliverTo is where the schedule posts its run's final answer, as the
// stored `deliver_to`: the deprecated `deliverTo` as written, or `autoPost`
// mapped to it. `false` posts nothing; a Slack target posts in its
// conversation, or in its thread.
func scheduleDeliverTo(object *OrderedObject, name string) (any, bool, error) {
	deliverTo, hasDeliverTo := firstPresent(object, "deliverTo", "deliver_to")
	autoPost, hasAutoPost := firstPresent(object, "autoPost", "auto_post")
	switch {
	case hasDeliverTo && hasAutoPost:
		return nil, false, fmt.Errorf("schedule '%s' takes `autoPost` or `deliverTo`, not both", name)
	case hasDeliverTo:
		return deliverTo, true, nil
	case !hasAutoPost:
		return nil, false, nil
	}
	if flag, isBool := autoPost.(bool); isBool && !flag {
		return nil, false, nil
	}
	target, ok := slackTargetDeliverTo(autoPost)
	if !ok {
		return nil, false, fmt.Errorf("schedule '%s' autoPost must be false or a Slack target for now", name)
	}
	return target, true, nil
}

// slackTargetDeliverTo is a Slack target as the stored `deliver_to`, in the
// spelling the target uses.
func slackTargetDeliverTo(value any) (*OrderedObject, bool) {
	target, ok := value.(*OrderedObject)
	if !ok || target == nil {
		return nil, false
	}
	if provider, _ := target.Get("provider"); provider != "slack" {
		return nil, false
	}
	text := func(key string) (string, bool) {
		raw, present := target.Get(key)
		return nonBlankString(raw, present)
	}
	conversationKey, threadKey, outConversation, outThread := "conversationId", "threadTs", "conversationId", "threadId"
	if _, snake := target.Get("conversation_id"); snake {
		conversationKey, threadKey, outConversation, outThread = "conversation_id", "thread_ts", "conversation_id", "thread_id"
	}
	conversation, ok := text(conversationKey)
	if !ok {
		return nil, false
	}
	channel := "slack"
	if raw, present := target.Get("channel"); present {
		channel, ok = nonBlankString(raw, true)
		if !ok {
			return nil, false
		}
	}
	var to *OrderedObject
	if _, threaded := target.Get(threadKey); threaded {
		thread, ok := text(threadKey)
		if !ok {
			return nil, false
		}
		to = orderedObjectOf("type", "provider_thread", outConversation, conversation, outThread, thread)
	} else {
		to = orderedObjectOf("type", "provider_conversation", outConversation, conversation)
	}
	return orderedObjectOf("channel", channel, "to", to), true
}

// startsConversation reports whether a run's `deliverTo` starts a conversation
// in a declared channel, whose replies continue the run's thread. Other
// deliveries keep no thread.
func startsConversation(deliverTo any, channels []string) bool {
	target, ok := deliverTo.(*OrderedObject)
	if !ok || target == nil {
		return false
	}
	channel, _ := target.Get("channel")
	channelName, isString := channel.(string)
	declared := isString && slices.Contains(channels, channelName)
	posts := true
	if raw, present := firstPresent(target, "autoPost", "auto_post"); present {
		if flag, isBool := raw.(bool); isBool && !flag {
			posts = false
		}
	}
	conversation := false
	if raw, present := target.Get("to"); present {
		if to, isObject := raw.(*OrderedObject); isObject && to != nil {
			kind, _ := to.Get("type")
			conversation = kind == "provider_conversation"
		}
	}
	return declared && posts && conversation
}

// scheduleThreadMode returns the persistent thread id, and whether the
// schedule's thread is persistent rather than ephemeral.
func scheduleThreadMode(thread any, present bool, name, assistantID string) (string, bool, error) {
	if !present {
		return "", false, nil
	}
	object, ok := thread.(*OrderedObject)
	if !ok || object == nil {
		return "", false, fmt.Errorf("schedule '%s' thread must be an object", name)
	}
	mode := "ephemeral"
	if raw, present := object.Get("mode"); present {
		if text, isString := raw.(string); isString {
			mode = text
		}
	}
	switch mode {
	case "ephemeral":
		return "", false, nil
	case "persistent":
		raw, present := object.Get("id")
		if !present {
			return persistentThreadID(assistantID, name), true, nil
		}
		if text, isString := raw.(string); isString {
			if id, err := uuid.Parse(strings.TrimSpace(text)); err == nil {
				return id.String(), true, nil
			}
		}
		return "", false, fmt.Errorf("schedule '%s' persistent thread id must be a UUID", name)
	}
	return "", false, fmt.Errorf("schedule '%s' has unsupported thread mode '%s'", name, mode)
}

// persistentThreadID is the thread a persistent schedule without an `id` runs
// on: the same ID on every deploy, so its runs share one history. Deploy
// creates the thread when it does not exist yet.
func persistentThreadID(assistantID, name string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("mda:schedule-thread:"+assistantID+":"+name)).String()
}
