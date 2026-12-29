package mda

// `[tool.mda.sandbox.proxy]`: the proxy callbacks and outbound handler a
// sandbox deployment's thread boxes get, declared in `pyproject.toml`.
//
// The build checks them and writes them into the thread program's image as the
// `langsmith.deployment.sandbox-proxy` label, which the deploy reads into the
// revision's sandbox metadata; the controller applies them when it creates a
// thread's box. A label can be read by anyone who can pull the image, so a
// callback carries no `request_headers`: the receiver identifies the box by the
// request the sandbox signs. Mirrors the Rust crate's `compile/sandbox_proxy.rs`.

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// sandboxProxyLabel is the image label the callbacks travel in, as compact
// JSON `{"callbacks": [...]}`.
const sandboxProxyLabel = "langsmith.deployment.sandbox-proxy"

const sandboxProxySection = "[tool.mda.sandbox.proxy]"

// sandboxProxyDockerfileLine is the Dockerfile line labelling the image with
// the project's proxy callbacks, or "" when it declares none.
func sandboxProxyDockerfileLine(projectRoot string, runtime AgentRuntime) (string, error) {
	config, err := threadBoxProxyConfig(projectRoot, runtime)
	if err != nil || config == nil {
		return "", err
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		return "", fmt.Errorf("failed to serialize the proxy callbacks: %w", err)
	}
	// Single-quoted for the Dockerfile; a quote inside would end it.
	if strings.Contains(string(encoded), "'") {
		return "", fmt.Errorf("%s may not contain a single quote (')", sandboxProxySection)
	}
	return "LABEL " + sandboxProxyLabel + "='" + string(encoded) + "'", nil
}

// threadBoxProxyConfig is `{"callbacks": [...]}` from the project's
// `pyproject.toml`, checked; nil when there's no section.
func threadBoxProxyConfig(projectRoot string, runtime AgentRuntime) (*OrderedObject, error) {
	path := filepath.Join(projectRoot, "pyproject.toml")
	if !isRegularFile(path) {
		return nil, nil
	}
	contents, err := readUTF8File(path)
	if err != nil {
		return nil, err
	}
	doc, err := parseTomlDocument(contents)
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	proxyItem := doc.root.get("tool").get("mda").get("sandbox").get("proxy")
	if proxyItem == nil {
		return nil, nil
	}
	if runtime != AgentRuntimeSandbox {
		return nil, fmt.Errorf(
			"%s in %s gives a sandbox deployment's thread boxes their proxy callbacks, "+
				"but this build is for an Agent Server. Set [tool.mda] runtime = \"sandbox\", or "+
				"remove the section (an Agent Server's agent sets its sandbox's proxy with "+
				"`define_sandbox(proxy_config=...)`)",
			sandboxProxySection, path,
		)
	}
	proxy := proxyItem.asTableLike()
	if proxy == nil {
		return nil, fmt.Errorf("%s must be a table", sandboxProxySection)
	}
	for _, key := range proxy.names() {
		if key != "callbacks" && key != "outbound" {
			return nil, fmt.Errorf("%s takes only `callbacks` and `outbound`, not `%s`", sandboxProxySection, key)
		}
	}
	var tables []*tomlTable
	if item := proxy.get("callbacks"); item != nil {
		var ok bool
		if tables, ok = tomlTables(item); !ok {
			return nil, fmt.Errorf("%s callbacks must be an array of tables", sandboxProxySection)
		}
	}
	callbacks := make([]any, 0, len(tables))
	for index, table := range tables {
		callback, err := sandboxProxyCallback(table, index)
		if err != nil {
			return nil, err
		}
		callbacks = append(callbacks, callback)
	}
	var outbound *OrderedObject
	if item := proxy.get("outbound"); item != nil {
		table := item.asTableLike()
		if table == nil {
			return nil, fmt.Errorf("%s.outbound must be a table", sandboxProxySection)
		}
		var err error
		if outbound, err = sandboxProxyOutbound(table); err != nil {
			return nil, err
		}
	}
	out := NewOrderedObject()
	if len(callbacks) > 0 || outbound == nil {
		out.Set("callbacks", callbacks)
	}
	if outbound != nil {
		out.Set("outbound", outbound)
	}
	return out, nil
}

// sandboxProxyOutboundSection is the outbound handler's own table.
const sandboxProxyOutboundSection = "[tool.mda.sandbox.proxy.outbound]"

// sandboxProxyOutbound is the thread boxes' outbound handler: the endpoint
// the sandbox's proxy asks about egress no callback covers.
func sandboxProxyOutbound(table *tomlTable) (*OrderedObject, error) {
	at := sandboxProxyOutboundSection
	out := NewOrderedObject()
	for _, key := range table.names() {
		item := table.get(key)
		if item.kind != tomlItemValue {
			return nil, fmt.Errorf("%s %s must be a value", at, key)
		}
		value := item.value
		switch key {
		case "url":
			url, ok := value.asString()
			if !ok {
				return nil, fmt.Errorf("%s url must be a string", at)
			}
			if !strings.HasPrefix(url, "https://") {
				return nil, fmt.Errorf("%s url must be an https:// URL (got %q)", at, url)
			}
			out.Set("url", url)
		case "intercept_https":
			if value.kind != tomlScalar || (value.repr != "true" && value.repr != "false") {
				return nil, fmt.Errorf("%s intercept_https must be true or false", at)
			}
			out.Set("intercept_https", value.repr == "true")
		case "ttl_seconds", "timeout_seconds":
			low, high := int64(0), int64(3600)
			if key == "timeout_seconds" {
				low, high = 1, 30
			}
			n, ok := value.asInteger()
			if !ok || n < low || n > high {
				return nil, fmt.Errorf("%s %s must be an integer from %d to %d", at, key, low, high)
			}
			out.Set(key, n)
		case "request_headers":
			return nil, fmt.Errorf(
				"%s sets request_headers, which the image would carry where anyone who can pull "+
					"it reads them. The handler identifies the box by the request the sandbox "+
					"signs, so remove them", at)
		default:
			return nil, fmt.Errorf(
				"%s sets `%s`: the outbound handler takes url, intercept_https, ttl_seconds "+
					"and timeout_seconds", at, key)
		}
	}
	if _, ok := out.Get("url"); !ok {
		return nil, fmt.Errorf("%s needs `url`", at)
	}
	return out, nil
}

func tomlTables(item *tomlItem) ([]*tomlTable, bool) {
	if item.kind == tomlItemArrayOfTables {
		return item.tables, true
	}
	array := item.asArray()
	if array == nil {
		return nil, false
	}
	tables := make([]*tomlTable, 0, len(array.elems))
	for _, elem := range array.elems {
		if elem.kind != tomlInlineTable {
			return nil, false
		}
		tables = append(tables, elem.inline)
	}
	return tables, true
}

func sandboxProxyCallback(table *tomlTable, index int) (*OrderedObject, error) {
	at := fmt.Sprintf("%s callbacks[%d]", sandboxProxySection, index)
	out := NewOrderedObject()
	for _, key := range table.names() {
		item := table.get(key)
		if item.kind != tomlItemValue {
			return nil, fmt.Errorf("%s.%s must be a value", at, key)
		}
		value := item.value
		switch key {
		case "match_hosts", "attribution_headers":
			strings, ok := tomlStrings(value)
			if !ok {
				return nil, fmt.Errorf("%s.%s must be an array of non-empty strings", at, key)
			}
			out.Set(key, strings)
		case "url":
			url, ok := value.asString()
			if !ok {
				return nil, fmt.Errorf("%s.url must be a string", at)
			}
			if !strings.HasPrefix(url, "https://") {
				return nil, fmt.Errorf("%s.url must be an https:// URL (got %q)", at, url)
			}
			out.Set("url", url)
		case "ttl_seconds":
			ttl, ok := value.asInteger()
			// The sandboxes API's range, which the deploy checks again.
			if !ok || ttl < 60 || ttl > 3600 {
				return nil, fmt.Errorf("%s.ttl_seconds must be an integer from 60 to 3600", at)
			}
			out.Set("ttl_seconds", ttl)
		case "full_request":
			if value.kind != tomlScalar || (value.repr != "true" && value.repr != "false") {
				return nil, fmt.Errorf("%s.full_request must be true or false", at)
			}
			out.Set("full_request", value.repr == "true")
		case "request_headers":
			return nil, fmt.Errorf(
				"%s sets request_headers, which the image would carry where anyone who can pull "+
					"it reads them. The callback's receiver identifies the box by the request the "+
					"sandbox signs, so remove them", at)
		default:
			return nil, fmt.Errorf(
				"%s sets `%s`: a callback takes match_hosts, url, ttl_seconds, "+
					"full_request and attribution_headers", at, key)
		}
	}
	for _, required := range []string{"match_hosts", "url", "ttl_seconds"} {
		if _, ok := out.Get(required); !ok {
			return nil, fmt.Errorf("%s needs `%s`", at, required)
		}
	}
	if hosts, _ := out.Get("match_hosts"); len(hosts.([]string)) == 0 {
		return nil, fmt.Errorf("%s.match_hosts must name at least one host", at)
	}
	return out, nil
}

func tomlStrings(value *tomlValue) ([]string, bool) {
	if value.kind != tomlArray {
		return nil, false
	}
	out := make([]string, 0, len(value.elems))
	for _, elem := range value.elems {
		s, ok := elem.asString()
		if !ok || s == "" {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}
