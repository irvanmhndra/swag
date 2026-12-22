package swag

import (
	"encoding/json"
	"go/ast"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/sv-tools/openapi/spec"
)

func TestFieldNumericLimitsV3(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		schemaType string
		tag        string
		want       string
	}{
		"fractional tags": {
			NUMBER, `minimum:"-0.5" maximum:"0.1" multipleOf:"0.05"`,
			`{"type":"number","minimum":-0.5,"maximum":0.1,"multipleOf":0.05}`,
		},
		"fractional and whole": {
			NUMBER, `minimum:"0" maximum:"0.1"`,
			`{"type":"number","minimum":0,"maximum":0.1}`,
		},
		"fractional validate": {
			NUMBER, `validate:"min=0.5,max=1.5"`,
			`{"type":"number","minimum":0.5,"maximum":1.5}`,
		},
		"fractional binding": {
			NUMBER, `binding:"gte=0.5,lte=1.5"`,
			`{"type":"number","minimum":0.5,"maximum":1.5}`,
		},
		"tag wins over validate": {
			NUMBER, `validate:"min=1,max=2.5" minimum:"0.5" maximum:"2"`,
			`{"type":"number","minimum":0.5,"maximum":2}`,
		},
		"keeps extensions": {
			NUMBER, `minimum:"0.5" extensions:"x-foo=bar"`,
			`{"type":"number","minimum":0.5,"x-foo":"bar"}`,
		},
		"large integer stays exact": {
			INTEGER, `maximum:"9223372036854775807"`,
			`{"type":"integer","maximum":9223372036854775807}`,
		},
		"fractional length is ignored": {
			STRING, `validate:"min=0.5"`,
			`{"type":"string"}`,
		},
	}

	for name, tt := range tests {
		tt := tt
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			schema := PrimitiveSchemaV3(tt.schemaType)
			require.NoError(t, complementTagV3(schema, tt.tag))

			got, err := json.Marshal(schema)
			require.NoError(t, err)
			assert.Equal(t, normalizeJSON(t, tt.want), normalizeJSON(t, string(got)))
		})
	}

	t.Run("array items", func(t *testing.T) {
		t.Parallel()

		schema := spec.NewSchemaSpec()
		schema.Spec.Type = &spec.SingleOrArray[string]{ARRAY}
		schema.Spec.Items = spec.NewBoolOrSchema(false, PrimitiveSchemaV3(NUMBER))
		require.NoError(t, complementTagV3(schema, `minimum:"0.5" maximum:"2"`))

		got, err := json.Marshal(schema.Spec.Items.Schema)
		require.NoError(t, err)
		assert.JSONEq(t, `{"type":"number","minimum":0.5,"maximum":2}`, string(got))
	})

	for _, value := range []string{"one", "NaN", "Inf"} {
		assert.Error(t, complementTagV3(PrimitiveSchemaV3(NUMBER), `maximum:"`+value+`"`), value)
	}
}

func TestParamNumericLimitsV3(t *testing.T) {
	t.Parallel()

	// Attributes are applied in random map order, so repeat to cover each order.
	for i := 0; i < 50; i++ {
		operation := NewOperationV3(New())
		err := operation.ParseComment(`@Param ratio query number true "Ratio" minimum(0.5) maximum(1.5) extensions(x-foo=bar)`, nil)
		require.NoError(t, err)

		got, err := json.Marshal(operation.Parameters[0].Spec.Spec.Schema)
		require.NoError(t, err)
		require.JSONEq(t, `{"type":"number","minimum":0.5,"maximum":1.5,"x-foo":"bar"}`, string(got))

		operation = NewOperationV3(New())
		err = operation.ParseComment(`@Param ratio body number true "Ratio" minimum(0.5) maximum(2) extensions(x-foo=bar)`, nil)
		require.NoError(t, err)

		got, err = json.Marshal(operation.RequestBody)
		require.NoError(t, err)
		require.Contains(t, string(got), `"minimum":0.5`)
		require.Contains(t, string(got), `"maximum":2`)
		require.Contains(t, string(got), `"x-foo":"bar"`)
	}
}

func complementTagV3(schema *spec.RefOrSpec[spec.Schema], tag string) error {
	return newTagBaseFieldParserV3(
		&Parser{},
		&ast.File{Name: &ast.Ident{Name: "test"}},
		&ast.Field{
			Names: []*ast.Ident{{Name: "Test"}},
			Tag:   &ast.BasicLit{Value: "`json:\"test\" " + tag + "`"},
		},
	).ComplementSchema(schema)
}

// normalizeJSON sorts keys while keeping number literals exact, unlike assert.JSONEq.
func normalizeJSON(t *testing.T, in string) string {
	t.Helper()

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(in), &raw))

	out, err := json.Marshal(raw)
	require.NoError(t, err)

	return string(out)
}
