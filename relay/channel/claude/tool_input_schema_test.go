package claude

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestClaudeFunctionInputSchemaFlattensOnlyRoot(t *testing.T) {
	const original = `{
		"description":"lookup", "additionalProperties":false, "required":["region"],
		"properties":{"region":{"type":"string"},"nested":{"oneOf":[{"type":"boolean"},{"type":"number"}]}},
		"oneOf":[
			{"properties":{"id":{"type":"string"},"label":{"type":"string"}},"required":["id","label"]},
			{"properties":{"id":{"type":"integer"},"page":{"type":"integer"}},"required":["id","page"]}
		],
		"anyOf":[{"required":["region"]},{"required":["region","id"]}],
		"allOf":[{"properties":{"sort":{"type":"string"}},"required":["sort"]},{"properties":{"limit":{"type":"integer"}},"required":["limit"]}]
	}`
	var schema map[string]any
	require.NoError(t, common.UnmarshalJsonStr(original, &schema))
	out := claudeFunctionInputSchema(schema)
	require.Equal(t, "object", out["type"])
	require.Equal(t, false, out["additionalProperties"])
	require.Equal(t, "lookup", out["description"])
	require.Equal(t, []string{"region", "id", "sort", "limit"}, out["required"])
	for _, k := range []string{"oneOf", "anyOf", "allOf"} {
		require.NotContains(t, out, k)
		require.Contains(t, schema, k)
	}
	props := out["properties"].(map[string]any)
	require.Len(t, props, 7)
	require.Contains(t, props["nested"], "oneOf")
	require.Equal(t, map[string]any{"anyOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "integer"}}}, props["id"])
	require.Equal(t, []any{"region"}, schema["required"])
}

func TestClaudeFunctionInputSchemaPreservesPlainSchema(t *testing.T) {
	schema := map[string]any{"type": "object", "properties": map[string]any{"n": map[string]any{"default": 0}}}
	require.Equal(t, schema, claudeFunctionInputSchema(schema))
	require.Equal(t, map[string]any{"type": "object", "properties": map[string]any{}}, claudeFunctionInputSchema(nil))
}
