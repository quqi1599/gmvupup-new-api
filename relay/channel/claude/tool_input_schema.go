package claude

import (
	"maps"
	"reflect"
	"slices"
)

// Messages rejects schema combinators at the root of a function input.
// Approximate the alternatives as one object, keeping nested schemas and
// unrelated root constraints intact (upstream New API #8476).
func claudeFunctionInputSchema(params map[string]any) map[string]any {
	root := make(map[string]any, len(params)+2)
	maps.Copy(root, params)
	var keys []string
	for _, key := range []string{"oneOf", "anyOf", "allOf"} {
		if _, exists := root[key]; exists {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		if root["type"] == nil {
			root["type"] = "object"
		}
		if root["properties"] == nil {
			root["properties"] = map[string]any{}
		}
		return root
	}

	variants := make(map[string][]any)
	addProperties := func(schema map[string]any) {
		props, _ := schema["properties"].(map[string]any)
		for name, property := range props {
			if !slices.ContainsFunc(variants[name], func(v any) bool { return reflect.DeepEqual(v, property) }) {
				variants[name] = append(variants[name], property)
			}
		}
	}
	addProperties(root)
	required := claudeSchemaRequired(root["required"])
	for _, key := range keys {
		branches, _ := root[key].([]any)
		var branchRequired []string
		for i, value := range branches {
			branch, _ := value.(map[string]any)
			addProperties(branch)
			names := claudeSchemaRequired(branch["required"])
			switch {
			case key == "allOf":
				branchRequired = appendNewSchemaNames(branchRequired, names)
			case i == 0:
				branchRequired = names
			default:
				branchRequired = slices.DeleteFunc(branchRequired, func(name string) bool { return !slices.Contains(names, name) })
			}
		}
		required = appendNewSchemaNames(required, branchRequired)
		delete(root, key)
	}
	properties := make(map[string]any, len(variants))
	for name, definitions := range variants {
		if len(definitions) == 1 {
			properties[name] = definitions[0]
		} else {
			properties[name] = map[string]any{"anyOf": definitions}
		}
	}
	root["type"], root["properties"] = "object", properties
	if len(required) == 0 {
		delete(root, "required")
	} else {
		root["required"] = required
	}
	return root
}

func claudeSchemaRequired(value any) []string {
	switch names := value.(type) {
	case []string:
		return appendNewSchemaNames(nil, names)
	case []any:
		var out []string
		for _, v := range names {
			if name, ok := v.(string); ok && !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
		return out
	}
	return nil
}

func appendNewSchemaNames(dst, names []string) []string {
	for _, name := range names {
		if !slices.Contains(dst, name) {
			dst = append(dst, name)
		}
	}
	return dst
}
