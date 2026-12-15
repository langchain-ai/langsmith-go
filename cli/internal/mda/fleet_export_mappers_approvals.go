package mda

// Port of crates/mda/src/fleet_export/mappers/tools/approvals.rs: Fleet
// approval rules become `interrupt_on` entries, the way Fleet resolves them: a
// rule in the list's `interrupt_config` wins, and a tool without one asks
// first when its Managed Tools server marks it `default_interrupt`. Other
// servers' defaults would need the caller's credentials to read, and Fleet's
// own servers are the ones that set them.

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// fleetAllDecisions is every decision, in the order `interrupt_on: true`
// allows them.
var fleetAllDecisions = []string{"approve", "edit", "reject", "respond"}

// fleetApprovalServer is an exported MCP server and the Fleet tools it
// carries.
type fleetApprovalServer struct {
	key string
	// url has no trailing slash, as ManagedToolsAskFirst keys it.
	url string
	// tools are sorted.
	tools []string
}

// fleetApprovalRules is the `interrupt_on` entries for the exported tools,
// and the Fleet tools with rules that match no exported tool, sorted. askFirst
// is each Managed Tools server's default approvals by URL.
func fleetApprovalRules(config *fleetToolsConfig, servers []fleetApprovalServer, askFirst map[string]fleetAskFirst) (map[string]InterruptRule, []string) {
	var rules map[string]*InterruptRule
	if config != nil {
		rules = fleetNormalizeApprovals(config.InterruptConfig)
	}
	matched := map[string]bool{}
	interruptOn := map[string]InterruptRule{}
	for _, server := range servers {
		for _, tool := range server.tools {
			rule, ok := rules[tool]
			switch {
			case ok:
				matched[tool] = true
			case askFirst[server.url].contains(tool):
				rule = &InterruptRule{}
			}
			if rule != nil {
				interruptOn[server.key+"_"+tool] = *rule
			}
		}
	}
	unmatched := []string{}
	for _, tool := range sortedKeys(rules) {
		if !matched[tool] {
			unmatched = append(unmatched, tool)
		}
	}
	return interruptOn, unmatched
}

// fleetWarnUnreadDefaults warns that a Managed Tools server's default
// approvals couldn't be read.
func fleetWarnUnreadDefaults(key string, out *fleetExport) {
	option := out.blueprint.Language.ident("interruptOn", "interrupt_on")
	out.report.warn(fmt.Sprintf("Approvals: couldn't read which `%s` tools Fleet asks about before running. Check them in Fleet and add them to `%s` in the agent file.", key, option))
}

// fleetNormalizeApprovals is Fleet's `interrupt_config` keyed by tool name,
// nil where Fleet turned approval off. A `url::name` key applies to the tool
// name; when one tool has rules that disagree, it asks first.
func fleetNormalizeApprovals(raw map[string]any) map[string]*InterruptRule {
	byName := map[string][]any{}
	for _, key := range sortedKeys(raw) {
		name := key
		if parts := strings.Split(key, "::"); len(parts) > 1 {
			name = parts[1]
		}
		byName[name] = append(byName[name], raw[key])
	}
	rules := map[string]*InterruptRule{}
	for name, values := range byName {
		agree := !slices.ContainsFunc(values, func(value any) bool { return !serdeJSONEqual(value, values[0]) })
		if !agree {
			rules[name] = &InterruptRule{}
			continue
		}
		if rule, ok := fleetParseApproval(values[0]); ok {
			rules[name] = rule
		}
	}
	return rules
}

// fleetParseApproval reads one rule: nil for `false`, and not ok for a value
// that is neither a boolean nor a config object.
func fleetParseApproval(value any) (*InterruptRule, bool) {
	switch typed := value.(type) {
	case bool:
		if !typed {
			return nil, true
		}
		return &InterruptRule{}, true
	case *OrderedObject:
		var rule InterruptRule
		if decisions, ok := typed.values["allowed_decisions"].([]any); ok {
			for _, decision := range decisions {
				if text, ok := decision.(string); ok {
					rule.AllowedDecisions = append(rule.AllowedDecisions, text)
				}
			}
		}
		slices.Sort(rule.AllowedDecisions)
		rule.AllowedDecisions = slices.Compact(rule.AllowedDecisions)
		if description, ok := typed.values["description"].(string); ok && description != "" {
			rule.Description = &description
		}
		// A config without decisions is invalid to the HITL middleware; give
		// it what `true` resolves to so the tool still asks first.
		if len(rule.AllowedDecisions) == 0 && rule.Description != nil {
			rule.AllowedDecisions = slices.Clone(fleetAllDecisions)
		}
		return &rule, true
	}
	return nil, false
}

// serdeJSONEqual reports whether two values read by parseSerdeJSON are equal
// as serde_json compares them: objects by their entries whatever the order,
// and a number only with a number of the same kind and value.
func serdeJSONEqual(a, b any) bool {
	switch left := a.(type) {
	case nil:
		return b == nil
	case bool:
		right, ok := b.(bool)
		return ok && left == right
	case string:
		right, ok := b.(string)
		return ok && left == right
	case json.Number:
		right, ok := b.(json.Number)
		return ok && serdeJSONNumber(left) == serdeJSONNumber(right)
	case []any:
		right, ok := b.([]any)
		return ok && slices.EqualFunc(left, right, serdeJSONEqual)
	case *OrderedObject:
		right, ok := b.(*OrderedObject)
		if !ok || left.Len() != right.Len() {
			return false
		}
		for _, key := range left.keys {
			value, present := right.values[key]
			if !present || !serdeJSONEqual(left.values[key], value) {
				return false
			}
		}
		return true
	}
	return false
}
