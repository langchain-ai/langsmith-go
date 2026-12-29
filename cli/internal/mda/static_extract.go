package mda

// Port of crates/mda/src/compile/static_extract.rs: shared static extraction
// of object-literal configs from authored modules.
//
// Schedules need deploy-time JSON from TypeScript/Python source. Only literals,
// arrays, objects, and references to top-level literal constants are accepted
// so compile stays predictable and side-effect free. Connector requirements
// come from live plugins (`requirementsFromConnectors` /
// `requirements_from_connectors`), not this extractor.
//
// Extracted values are JSON values: nil, bool, float64, string, []any, and
// *OrderedObject, which keeps authored key order as the Rust CLI's JSON does.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// OrderedObject is a JSON object that remembers the order keys were inserted.
type OrderedObject struct {
	keys   []string
	values map[string]any
}

// NewOrderedObject is an empty object.
func NewOrderedObject() *OrderedObject {
	return &OrderedObject{values: map[string]any{}}
}

// Set binds key to value. A key set twice keeps its first position.
func (o *OrderedObject) Set(key string, value any) {
	if _, exists := o.values[key]; !exists {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

// Get is the value bound to key.
func (o *OrderedObject) Get(key string) (any, bool) {
	value, ok := o.values[key]
	return value, ok
}

// Keys is the keys in insertion order.
func (o *OrderedObject) Keys() []string { return slices.Clone(o.keys) }

// Len is the number of keys.
func (o *OrderedObject) Len() int { return len(o.keys) }

// MarshalJSON writes the object with its keys in insertion order.
func (o *OrderedObject) MarshalJSON() ([]byte, error) {
	var out bytes.Buffer
	out.WriteByte('{')
	for index, key := range o.keys {
		if index > 0 {
			out.WriteByte(',')
		}
		encodedKey, err := json.Marshal(key)
		if err != nil {
			return nil, err
		}
		out.Write(encodedKey)
		out.WriteByte(':')
		encodedValue, err := json.Marshal(o.values[key])
		if err != nil {
			return nil, err
		}
		out.Write(encodedValue)
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

// decodeOrderedJSON decodes JSON text into the value forms this file
// documents, keeping object key order.
func decodeOrderedJSON(text string) (any, error) {
	decoder := json.NewDecoder(strings.NewReader(text))
	value, err := decodeOrderedValue(decoder)
	if err != nil {
		return nil, err
	}
	if decoder.More() {
		return nil, errors.New("trailing characters")
	}
	return value, nil
}

func decodeOrderedValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delim, isDelim := token.(json.Delim)
	if !isDelim {
		return token, nil
	}
	switch delim {
	case '{':
		object := NewOrderedObject()
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyToken.(string)
			if !ok {
				return nil, errors.New("object key is not a string")
			}
			value, err := decodeOrderedValue(decoder)
			if err != nil {
				return nil, err
			}
			object.Set(key, value)
		}
		_, err := decoder.Token()
		return object, err
	case '[':
		values := []any{}
		for decoder.More() {
			value, err := decodeOrderedValue(decoder)
			if err != nil {
				return nil, err
			}
			values = append(values, value)
		}
		_, err := decoder.Token()
		return values, err
	}
	return nil, fmt.Errorf("unexpected delimiter %q", delim)
}

// ExtractTypeScriptObjectConfig extracts the object-literal argument of
// `exportName = helper(... { ... })`. rel is the module's path for messages.
func ExtractTypeScriptObjectConfig(source, rel, exportName, helperName string) (*OrderedObject, error) {
	return extractTypeScriptConfig(source, rel, exportName, helperName, nil, false)
}

// ExtractTypeScriptSelectedObjectConfig extracts only selected keys from an
// authored object literal. Unselected values may be dynamic because callers do
// not need them at compile time. A call without arguments yields an empty
// object.
func ExtractTypeScriptSelectedObjectConfig(source, rel, exportName, helperName string, selectedKeys []string) (*OrderedObject, error) {
	return extractTypeScriptConfig(source, rel, exportName, helperName, selectedKeys, true)
}

func extractTypeScriptConfig(source, rel, exportName, helperName string, selectedKeys []string, selected bool) (*OrderedObject, error) {
	file, err := parseTypeScript(source, rel)
	if err != nil {
		return nil, err
	}
	body := file.statements()
	bindings := collectJSONBindings(body, exportName)
	for _, statement := range body {
		for _, declarator := range statementDeclarators(statement) {
			if declarator.name != exportName {
				continue
			}
			if !declarator.init.is("call_expression") {
				return nil, fmt.Errorf("%s must export `%s = %s(...)`", rel, exportName, helperName)
			}
			arguments := callArguments(declarator.init)
			for _, argument := range arguments {
				if !argument.is("object") {
					continue
				}
				var extracted *OrderedObject
				if selected {
					extracted, err = jsonSelectedObjectExpression(argument, bindings, selectedKeys)
				} else {
					extracted, err = jsonObjectExpression(argument, bindings)
				}
				if err != nil {
					return nil, fmt.Errorf("%s %s must be statically serializable: %w", exportName, rel, err)
				}
				return extracted, nil
			}
			if selected && len(arguments) == 0 {
				return NewOrderedObject(), nil
			}
			return nil, fmt.Errorf("%s %s(...) must receive an object literal", rel, helperName)
		}
	}
	return nil, fmt.Errorf("%s must export a named `%s` declaration", rel, exportName)
}

// ExtractPythonKeywordConfig extracts keyword args of
// `exportName = helperName(...)` via a Python AST helper.
func ExtractPythonKeywordConfig(source, rel, exportName, helperName string) (any, error) {
	return extractPythonConfig(source, rel, exportName, helperName, nil, false, "")
}

// ExtractPythonSelectedKeywordConfig extracts only selected keyword arguments
// from an authored Python call. Dynamic values on unrelated runtime options
// are deliberately ignored.
func ExtractPythonSelectedKeywordConfig(source, rel, exportName, helperName string, selectedKeys []string) (any, error) {
	return extractPythonConfig(source, rel, exportName, helperName, selectedKeys, true, "")
}

// ExtractPythonSandboxConfig extracts the project's `sandbox =
// define_sandbox(...)`, all of its keyword arguments, or only selectedKeys
// when selected, for a build whose target is target (deployment_runtime()'s
// value, "sandbox" or "agent-server"): a module-level `if
// deployment_runtime() == "...":` contributes the branch that target takes.
func ExtractPythonSandboxConfig(source, rel, target string, selectedKeys []string, selected bool) (any, error) {
	return extractPythonConfig(source, rel, "sandbox", "define_sandbox", selectedKeys, selected, target)
}

func extractPythonConfig(source, rel, exportName, helperName string, selectedKeys []string, selected bool, target string) (any, error) {
	selectedJSON := ""
	if selected {
		if selectedKeys == nil {
			selectedKeys = []string{}
		}
		encoded, err := json.Marshal(selectedKeys)
		if err != nil {
			return nil, fmt.Errorf("failed to serialize selected static config keys: %w", err)
		}
		selectedJSON = string(encoded)
	}
	stdout, stderr, exitCode, err := runPython(source, "-c", pythonKeywordExtractor, exportName, selectedJSON, target)
	if err != nil {
		return nil, fmt.Errorf("failed to run %s for static config extraction: %w", python3Program(), err)
	}
	if exitCode != 0 {
		return nil, childFailed(stderr, fmt.Sprintf("failed to parse %s", rel))
	}
	decoded, err := decodeOrderedJSON(strings.TrimSpace(string(stdout)))
	if err != nil {
		return nil, fmt.Errorf("%s must declare a statically serializable `%s = %s(...)`: %w", rel, exportName, helperName, err)
	}
	value, _ := decoded.(*OrderedObject)
	if value == nil {
		value = NewOrderedObject()
	}
	if raw, ok := value.Get("syntax_error"); ok {
		line, column, message := uint64(1), uint64(1), "invalid syntax"
		if report, ok := raw.(*OrderedObject); ok {
			if v, ok := jsonUint(report, "line"); ok {
				line = v
			}
			if v, ok := jsonUint(report, "column"); ok {
				column = v
			}
			if v, ok := report.Get("message"); ok {
				if text, ok := v.(string); ok {
					message = text
				}
			}
		}
		return nil, fmt.Errorf("failed to parse %s:%d:%d: %s", rel, line, column, message)
	}
	if raw, ok := value.Get("error"); ok {
		if message, ok := raw.(string); ok {
			return nil, fmt.Errorf("%s %s is not static: %s", rel, exportName, message)
		}
	}
	config, ok := value.Get("config")
	if !ok {
		return nil, fmt.Errorf("%s must declare a module-level `%s` value", rel, exportName)
	}
	return config, nil
}

func jsonUint(object *OrderedObject, key string) (uint64, bool) {
	value, ok := object.Get(key)
	if !ok {
		return 0, false
	}
	number, ok := value.(float64)
	if !ok || number < 0 || number != float64(uint64(number)) {
		return 0, false
	}
	return uint64(number), true
}

func collectJSONBindings(body []tsNode, skipExport string) map[string]any {
	bindings := map[string]any{}
	for _, statement := range body {
		for _, declarator := range statementDeclarators(statement) {
			if declarator.name == "" || declarator.name == skipExport || !declarator.init.ok() {
				continue
			}
			if value, err := jsonExpression(declarator.init, bindings); err == nil {
				bindings[declarator.name] = value
			}
		}
	}
	return bindings
}

func jsonExpression(expression tsNode, bindings map[string]any) (any, error) {
	switch {
	case expression.is("string"):
		if value, ok := cookedString(expression); ok {
			return value, nil
		}
		return nil, errors.New("string literals with lone surrogates are not supported")
	case expression.is("template_string"):
		if value, ok := singleQuasi(expression); ok {
			return value, nil
		}
		return nil, errors.New("template literals with substitutions or lone surrogates are not static")
	case expression.is("true"):
		return true, nil
	case expression.is("false"):
		return false, nil
	case expression.is("null"):
		return nil, nil
	case expression.is("number"):
		if value, ok := jsNumber(expression); ok {
			return value, nil
		}
		if strings.HasSuffix(expression.text(), "n") {
			return nil, errors.New("dynamic expressions are not supported")
		}
		return nil, errors.New("invalid numeric literal")
	case expression.is("identifier", "shorthand_property_identifier"):
		name := expression.text()
		if value, ok := bindings[name]; ok {
			return value, nil
		}
		return nil, fmt.Errorf("unresolved identifier %s", name)
	case expression.is("object"):
		return jsonObjectExpression(expression, bindings)
	case expression.is("array"):
		return jsonArrayExpression(expression, bindings)
	}
	return nil, errors.New("dynamic expressions are not supported")
}

// jsonProperty reads one member of an object literal that is being
// serialized. spreadMessage and keyMessage are the errors for a spread and for
// a key that is not static.
func jsonProperty(property tsProperty, bindings map[string]any, spreadMessage, keyMessage string, wanted func(string) bool) (string, any, bool, error) {
	if property.kind == tsPropertySpread {
		return "", nil, false, errors.New(spreadMessage)
	}
	if !property.hasKey {
		return "", nil, false, errors.New(keyMessage)
	}
	if !wanted(property.key) {
		return "", nil, false, nil
	}
	var value any
	err := errors.New("dynamic expressions are not supported")
	if property.kind == tsPropertyValue {
		value, err = jsonExpression(property.value, bindings)
	}
	if err != nil {
		return "", nil, false, fmt.Errorf("property `%s` is not static: %w", property.key, err)
	}
	return property.key, value, true, nil
}

func jsonObjectExpression(object tsNode, bindings map[string]any) (*OrderedObject, error) {
	out := NewOrderedObject()
	for _, property := range objectProperties(object) {
		key, value, keep, err := jsonProperty(property, bindings,
			"spread properties are not supported",
			"computed property keys or keys with lone surrogates are not supported",
			func(string) bool { return true })
		if err != nil {
			return nil, err
		}
		if keep {
			out.Set(key, value)
		}
	}
	return out, nil
}

func jsonSelectedObjectExpression(object tsNode, bindings map[string]any, selectedKeys []string) (*OrderedObject, error) {
	out := NewOrderedObject()
	for _, property := range objectProperties(object) {
		key, value, keep, err := jsonProperty(property, bindings,
			"spread properties may contain deploy-time options",
			"computed property keys or keys with lone surrogates may contain deploy-time options",
			func(key string) bool { return slices.Contains(selectedKeys, key) })
		if err != nil {
			return nil, err
		}
		if keep {
			out.Set(key, value)
		}
	}
	return out, nil
}

func jsonArrayExpression(array tsNode, bindings map[string]any) ([]any, error) {
	values := []any{}
	// The grammar has no node for a hole, so one shows as a comma that no
	// element precedes.
	expectElement := true
	for i := 0; i < array.n.ChildCount(); i++ {
		child := array.f.node(array.n.Child(i))
		switch {
		case child.is("comment"), child.is("["), child.is("]"):
			continue
		case child.is(","):
			if expectElement {
				return nil, errors.New("array holes are not supported")
			}
			expectElement = true
			continue
		}
		expectElement = false
		if child.is("spread_element") {
			return nil, errors.New("spread elements are not supported")
		}
		value, err := jsonExpression(child, bindings)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, nil
}

// pythonKeywordExtractor is the Python program the keyword extraction runs,
// unchanged from the Rust crate.
const pythonKeywordExtractor = `
import ast, json, sys

export_name = sys.argv[1]
selected = set(json.loads(sys.argv[2])) if len(sys.argv) > 2 and sys.argv[2] else None
# The build's target, as deployment_runtime() names it at run time: "sandbox" or "agent-server".
target = sys.argv[3] if len(sys.argv) > 3 and sys.argv[3] else None

try:
    tree = ast.parse(sys.stdin.read())
except SyntaxError as exc:
    # Kept separate from "error": a file that does not parse says nothing about
    # whether the config it declares is static.
    print(json.dumps({"syntax_error": {
        "line": exc.lineno or 1,
        "column": exc.offset or 1,
        "message": exc.msg,
    }}))
    sys.exit(0)

bindings = {}


def is_runtime_call(node):
    return (
        isinstance(node, ast.Call)
        and not node.args
        and not node.keywords
        and (
            (isinstance(node.func, ast.Name) and node.func.id == "deployment_runtime")
            or (isinstance(node.func, ast.Attribute) and node.func.attr == "deployment_runtime")
        )
    )


def runtime_branch(test):
    """Whether the build's target takes an if on deployment_runtime() == "..."; None for any
    other test."""
    if not (isinstance(test, ast.Compare) and len(test.ops) == 1):
        return None
    left, op, right = test.left, test.ops[0], test.comparators[0]
    if is_runtime_call(right):
        left, right = right, left
    if not is_runtime_call(left):
        return None
    if not (isinstance(right, ast.Constant) and isinstance(right.value, str)):
        return None
    if isinstance(op, ast.Eq):
        return target == right.value
    if isinstance(op, ast.NotEq):
        return target != right.value
    return None


def module_nodes(body):
    """The module's statements, with each module-level if on deployment_runtime() replaced by
    the branch the build's target takes."""
    for node in body:
        taken = runtime_branch(node.test) if target and isinstance(node, ast.If) else None
        if taken is None:
            yield node
        else:
            yield from module_nodes(node.body if taken else node.orelse)


def static_value(node):
    if isinstance(node, ast.Name) and node.id in bindings:
        return bindings[node.id]
    return ast.literal_eval(node)


def target_names(node):
    if isinstance(node, ast.Assign):
        return [target.id for target in node.targets if isinstance(target, ast.Name)]
    if isinstance(node, ast.AnnAssign) and isinstance(node.target, ast.Name):
        return [node.target.id]
    return []


for node in module_nodes(tree.body):
    names = target_names(node)
    if not names or export_name in names:
        continue
    value = getattr(node, "value", None)
    if value is None:
        continue
    try:
        literal = static_value(value)
    except Exception:
        continue
    for name in names:
        bindings[name] = literal


for node in module_nodes(tree.body):
    if export_name not in target_names(node):
        continue
    call = getattr(node, "value", None)
    if not isinstance(call, ast.Call):
        print(json.dumps({"error": f"{export_name} must be assigned from a call"}))
        sys.exit(0)
    config = {}
    try:
        for keyword in call.keywords:
            if keyword.arg is None:
                raise ValueError("**kwargs are not supported")
            if selected is not None and keyword.arg not in selected:
                continue
            config[keyword.arg] = static_value(keyword.value)
    except Exception as exc:
        print(json.dumps({"error": str(exc)}))
        sys.exit(0)
    print(json.dumps({"config": config}))
    sys.exit(0)

print(json.dumps({}))
`
