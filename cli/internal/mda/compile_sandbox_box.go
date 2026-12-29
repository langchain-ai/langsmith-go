package mda

// `[tool.mda.sandbox.box]`: the size of the box each thread of a sandbox
// deployment runs in, declared in `pyproject.toml`.
//
// The build checks it and writes it into the thread program's image as the
// `langsmith.deployment.sandbox-box` label, in the sandbox API's names and
// units, which the deploy reads into the revision's sandbox metadata; the
// controller sizes each box from it. Mirrors the Rust crate's
// `compile/sandbox_box.rs`.

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
)

// sandboxBoxLabel is the image label the box size travels in, as compact
// JSON `{"vcpus":…,"mem_bytes":…,"fs_capacity_bytes":…}`, absent fields left
// out.
const sandboxBoxLabel = "langsmith.deployment.sandbox-box"

const sandboxBoxSection = "[tool.mda.sandbox.box]"

// sandboxBoxField is a field of the section: its range, and the API's name
// and unit for it.
type sandboxBoxField struct {
	key       string
	low, high int64
	apiName   string
	unitBytes int64
}

// sandboxBoxFields are the section's fields, in the label's order.
var sandboxBoxFields = []sandboxBoxField{
	{key: "vcpus", low: 1, high: 16, apiName: "vcpus", unitBytes: 1},
	{key: "memory_mib", low: 1024, high: 65536, apiName: "mem_bytes", unitBytes: 1 << 20},
	{key: "disk_gib", low: 1, high: 640, apiName: "fs_capacity_bytes", unitBytes: 1 << 30},
}

// sandboxBoxMinMiBPerVCPU and sandboxBoxMaxMiBPerVCPU bound a box's memory
// per vCPU, as the sandbox API does around its 4 GiB per vCPU.
const (
	sandboxBoxMinMiBPerVCPU = 2048
	sandboxBoxMaxMiBPerVCPU = 4096
)

// sandboxBoxDockerfileLine is the Dockerfile line labelling the image with
// the project's box size, or "" when it declares none.
func sandboxBoxDockerfileLine(projectRoot string, runtime AgentRuntime) (string, error) {
	config, err := sandboxBoxConfig(projectRoot, runtime)
	if err != nil || config == nil {
		return "", err
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		return "", fmt.Errorf("failed to serialize %s: %w", sandboxBoxSection, err)
	}
	return "LABEL " + sandboxBoxLabel + "='" + string(encoded) + "'", nil
}

// sandboxBoxConfig is the box size from the project's `pyproject.toml`,
// checked, in the API's names and bytes; nil when there's no section.
func sandboxBoxConfig(projectRoot string, runtime AgentRuntime) (*OrderedObject, error) {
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
	item := doc.root.get("tool").get("mda").get("sandbox").get("box")
	if item == nil {
		return nil, nil
	}
	if runtime != AgentRuntimeSandbox {
		return nil, fmt.Errorf(
			"%s in %s sizes a sandbox deployment's thread boxes, but this build is for an "+
				"Agent Server. Set [tool.mda] runtime = \"sandbox\", or remove the section (an "+
				"Agent Server's agent sizes its sandbox with `define_sandbox(vcpus=..., "+
				"mem_bytes=..., fs_capacity_bytes=...)`)",
			sandboxBoxSection, path,
		)
	}
	table := item.asTableLike()
	if table == nil {
		return nil, fmt.Errorf("%s must be a table", sandboxBoxSection)
	}
	given := map[string]int64{}
	for _, key := range table.names() {
		field, ok := sandboxBoxFieldNamed(key)
		if !ok {
			return nil, fmt.Errorf("%s takes vcpus, memory_mib and disk_gib, not `%s`", sandboxBoxSection, key)
		}
		value := table.get(key)
		var n int64
		integer := false
		if value.kind == tomlItemValue {
			n, integer = value.value.asInteger()
		}
		if !integer || n < field.low || n > field.high {
			return nil, fmt.Errorf("%s %s must be an integer from %d to %d", sandboxBoxSection, key, field.low, field.high)
		}
		given[key] = n
	}
	if memory, ok := given["memory_mib"]; ok {
		// Counted in halves of a vCPU: without vcpus a box has the sandbox's 0.5.
		halves, vcpus := int64(1), "the default 0.5"
		if n, ok := given["vcpus"]; ok {
			halves, vcpus = 2*n, strconv.FormatInt(n, 10)
		}
		low, high := halves*sandboxBoxMinMiBPerVCPU/2, halves*sandboxBoxMaxMiBPerVCPU/2
		if memory < low || memory > high {
			return nil, fmt.Errorf(
				"%s memory_mib = %d must be %d to %d MiB per vCPU: with vcpus = %s, from %d to %d",
				sandboxBoxSection, memory, sandboxBoxMinMiBPerVCPU, sandboxBoxMaxMiBPerVCPU, vcpus, low, high,
			)
		}
	}
	out := NewOrderedObject()
	for _, field := range sandboxBoxFields {
		if n, ok := given[field.key]; ok {
			out.Set(field.apiName, n*field.unitBytes)
		}
	}
	return out, nil
}

func sandboxBoxFieldNamed(key string) (sandboxBoxField, bool) {
	for _, field := range sandboxBoxFields {
		if field.key == key {
			return field, true
		}
	}
	return sandboxBoxField{}, false
}
