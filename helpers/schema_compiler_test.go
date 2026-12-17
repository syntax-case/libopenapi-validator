// Copyright 2023-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: MIT

package helpers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"testing"
	"unicode"

	"github.com/pb33f/go-yaml"
	"github.com/pb33f/jsonschema/v6"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"

	"github.com/pb33f/libopenapi-validator/config"
	"github.com/pb33f/libopenapi-validator/internal/decodememo"
)

// A few simple JSON Schemas
const stringSchema = `{
  "type": "string",
  "format": "date",
  "minLength": 10
}`

const objectSchema = `{
  "type": "object",
  "title" : "Fish",
  "properties" : {
     "name" : {
	    "type": "string",
        "description": "The given name of the fish"
     },
	"name" : {
	    "type": "string",
		"format": "capital",
        "description": "The given name of the fish"
     },
     "species" : {
		"type" : "string",
		"enum" : [ "OTHER", "GUPPY", "PIKE", "BASS" ]
     }
  }
}`

func Test_SchemaWithNilOptions(t *testing.T) {
	jsch, err := NewCompiledSchema("test", []byte(stringSchema), nil)

	require.NoError(t, err, "Failed to compile Schema")
	require.NotNil(t, jsch, "Did not return a compiled schema")
}

func TestNewCompiledSchemaResourcesWithVersion(t *testing.T) {
	resources := map[string][]byte{
		"https://example.com/root.json": []byte(`{
		  "type": "object",
		  "properties": {
		    "name": { "$ref": "defs.json#/components/schemas/Name" }
		  }
		}`),
		"https://example.com/defs.json": []byte(`{
		  "components": {
		    "schemas": {
		      "Name": { "type": "string" }
		    }
		  }
		}`),
	}

	jsch, err := NewCompiledSchemaResourcesWithVersion(
		"https://example.com/root.json",
		resources,
		config.NewValidationOptions(),
		3.1,
	)

	require.NoError(t, err)
	require.NotNil(t, jsch)
	assert.NoError(t, jsch.Validate(map[string]any{"name": "ok"}))
	assert.Error(t, jsch.Validate(map[string]any{"name": 42}))
}

func TestNewCompiledSchemaResourcesWithVersion_InvalidResourceJSON(t *testing.T) {
	jsch, err := NewCompiledSchemaResourcesWithVersion(
		"https://example.com/root.json",
		map[string][]byte{"https://example.com/root.json": []byte(`{`)},
		config.NewValidationOptions(),
		3.1,
	)

	assert.Nil(t, jsch)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to unmarshal JSON schema resource")
}

func TestNewCompiledSchemaResourcesWithVersion_InvalidResourceName(t *testing.T) {
	jsch, err := NewCompiledSchemaResourcesWithVersion(
		"https://example.com/root.json",
		map[string][]byte{"%zz": []byte(`{}`)},
		config.NewValidationOptions(),
		3.1,
	)

	assert.Nil(t, jsch)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to add resource")
}

func TestNewCompiledSchemaWithVersion_InvalidResourceName(t *testing.T) {
	jsch, err := NewCompiledSchemaWithVersion(
		"%zz",
		[]byte(`{}`),
		config.NewValidationOptions(),
		3.1,
	)

	assert.Nil(t, jsch)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to add resource")
}

func TestNewCompiledSchemaResourcesWithVersion_CompileFailure(t *testing.T) {
	jsch, err := NewCompiledSchemaResourcesWithVersion(
		"https://example.com/root.json#/missing",
		map[string][]byte{"https://example.com/root.json": []byte(`{}`)},
		config.NewValidationOptions(),
		3.1,
	)

	assert.Nil(t, jsch)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "JSON schema compile failed")
}

func Test_SchemaWithDefaultOptions(t *testing.T) {
	valOptions := config.NewValidationOptions()
	jsch, err := NewCompiledSchema("test", []byte(stringSchema), valOptions)

	require.NoError(t, err, "Failed to compile Schema")
	require.NotNil(t, jsch, "Did not return a compiled schema")
}

func Test_SchemaWithOptions(t *testing.T) {
	valOptions := config.NewValidationOptions(
		config.WithFormatAssertions(),
		config.WithContentAssertions(),
		config.WithCustomFormat("capital", func(v any) error {
			s, ok := v.(string)
			if !ok {
				return fmt.Errorf("expected string")
			}

			if s == "" {
				return nil
			}

			r := []rune(s)[0]

			if !unicode.IsUpper(r) {
				return fmt.Errorf("expected first latter to be uppercase")
			}

			return nil
		}),
	)

	jsch, err := NewCompiledSchema("test", []byte(stringSchema), valOptions)

	require.NoError(t, err, "Failed to compile Schema")
	require.NotNil(t, jsch, "Did not return a compiled schema")
}

func Test_ObjectSchema(t *testing.T) {
	valOptions := config.NewValidationOptions()
	jsch, err := NewCompiledSchema("test", []byte(objectSchema), valOptions)

	require.NoError(t, err, "Failed to compile Schema")
	require.NotNil(t, jsch, "Did not return a compiled schema")
}

func Test_ValidJSONSchemaWithInvalidContent(t *testing.T) {
	// An example of a dubious JSON Schema
	const badSchema = `{
  "type": "you-dont-know-me",
  "format": "date",
  "minLength": 10
}`

	jsch, err := NewCompiledSchema("test", []byte(badSchema), nil)

	assert.Error(t, err, "Expected an error to be thrown")
	assert.Nil(t, jsch, "invalid schema compiled!")
}

func Test_MalformedSONSchema(t *testing.T) {
	// An example of a JSON schema with malformed JSON
	const badSchema = `{
  "type": "you-dont-know-me",
  "format": "date"
  "minLength": 10
}`

	jsch, err := NewCompiledSchema("test", []byte(badSchema), nil)

	assert.Error(t, err, "Expected an error to be thrown")
	assert.Nil(t, jsch, "invalid schema compiled!")
}

func Test_ValidJSONSchemaWithIncompleteContent(t *testing.T) {
	// An example of a dJSON schema with references to non-existent stuff
	const incompleteSchema = `{
  "type": "object",
  "title" : "unresolvable",
  "properties" : {
     "name" : {
	    "type": "string",
     },
     "species" : {
      "$ref": "#/$defs/speciesEnum"
     }
  }
}`

	jsch, err := NewCompiledSchema("test", []byte(incompleteSchema), nil)

	assert.Error(t, err, "Expected an error to be thrown")
	assert.Nil(t, jsch, "invalid schema compiled!")
}

// Additional comprehensive tests for version-aware schema compilation

func TestNewCompiledSchemaWithVersion_OpenAPIMode_Version30(t *testing.T) {
	schemaJSON := `{
		"type": "string",
		"nullable": true
	}`

	options := config.NewValidationOptions(
		config.WithOpenAPIMode(),
	)

	// Test version 3.0 (< 3.05)
	jsch, err := NewCompiledSchemaWithVersion("test", []byte(schemaJSON), options, 3.0)
	require.NoError(t, err, "Should compile OpenAPI 3.0 schema with nullable")
	require.NotNil(t, jsch, "Should return compiled schema")
}

func TestNewCompiledSchemaWithVersion_OpenAPIMode_Version31(t *testing.T) {
	schemaJSON := `{
		"type": "string"
	}`

	options := config.NewValidationOptions(
		config.WithOpenAPIMode(),
	)

	// Test version 3.1 (>= 3.05)
	jsch, err := NewCompiledSchemaWithVersion("test", []byte(schemaJSON), options, 3.1)
	require.NoError(t, err, "Should compile OpenAPI 3.1 schema")
	require.NotNil(t, jsch, "Should return compiled schema")
}

func TestNewCompiledSchemaWithVersion_OpenAPIMode_Version32(t *testing.T) {
	schemaJSON := `{
		"type": "string"
	}`

	options := config.NewValidationOptions(
		config.WithOpenAPIMode(),
	)

	// Test version 3.2 (>= 3.15)
	jsch, err := NewCompiledSchemaWithVersion("test", []byte(schemaJSON), options, 3.2)
	require.NoError(t, err, "Should compile OpenAPI 3.2 schema")
	require.NotNil(t, jsch, "Should return compiled schema")
}

func TestNewCompiledSchemaWithVersion_OpenAPIMode_Version32_NullableRejected(t *testing.T) {
	schemaJSON := `{
		"type": "string",
		"nullable": true
	}`

	options := config.NewValidationOptions(
		config.WithOpenAPIMode(),
	)

	// Test version 3.2 (>= 3.15) with nullable should fail (same as 3.1+)
	jsch, err := NewCompiledSchemaWithVersion("test", []byte(schemaJSON), options, 3.2)
	assert.Error(t, err, "Should fail for nullable in OpenAPI 3.2")
	assert.Nil(t, jsch, "Should not return compiled schema")
	assert.Contains(t, err.Error(), "The `nullable` keyword is not supported in OpenAPI 3.1+")
}

func TestNewCompiledSchemaWithVersion_OpenAPIMode_Version31_NullableRejected(t *testing.T) {
	schemaJSON := `{
		"type": "string",
		"nullable": true
	}`

	options := config.NewValidationOptions(
		config.WithOpenAPIMode(),
	)

	// Test version 3.1 (>= 3.05) with nullable should fail
	jsch, err := NewCompiledSchemaWithVersion("test", []byte(schemaJSON), options, 3.1)
	assert.Error(t, err, "Should fail for nullable in OpenAPI 3.1")
	assert.Nil(t, jsch, "Should not return compiled schema")
	assert.Contains(t, err.Error(), "The `nullable` keyword is not supported in OpenAPI 3.1+")
}

func TestNewCompiledSchemaWithVersion_OpenAPIMode_ScalarCoercion(t *testing.T) {
	schemaJSON := `{
		"type": "boolean"
	}`

	options := config.NewValidationOptions(
		config.WithOpenAPIMode(),
		config.WithScalarCoercion(),
	)

	// Test with scalar coercion enabled
	jsch, err := NewCompiledSchemaWithVersion("test", []byte(schemaJSON), options, 3.0)
	require.NoError(t, err, "Should compile with scalar coercion")
	require.NotNil(t, jsch, "Should return compiled schema")

	// Test that coercion works
	err = jsch.Validate("true")
	assert.NoError(t, err, "Should allow string 'true' for boolean with coercion")

	err = jsch.Validate("invalid")
	assert.Error(t, err, "Should reject invalid boolean string")
}

func TestNewCompiledSchemaWithVersion_OpenAPIMode_NoScalarCoercion(t *testing.T) {
	schemaJSON := `{
		"type": "boolean"
	}`

	options := config.NewValidationOptions(
		config.WithOpenAPIMode(),
	)

	// Test with scalar coercion disabled (default)
	jsch, err := NewCompiledSchemaWithVersion("test", []byte(schemaJSON), options, 3.0)
	require.NoError(t, err, "Should compile without scalar coercion")
	require.NotNil(t, jsch, "Should return compiled schema")

	// Test that coercion doesn't work
	err = jsch.Validate("true")
	assert.Error(t, err, "Should reject string 'true' for boolean without coercion")

	err = jsch.Validate(true)
	assert.NoError(t, err, "Should accept actual boolean value")
}

func TestNewCompiledSchemaWithVersion_NonOpenAPIMode(t *testing.T) {
	schemaJSON := `{
		"type": "string",
		"nullable": true
	}`

	options := config.NewValidationOptions()
	// OpenAPIMode is false by default

	// Test that OpenAPI keywords are ignored when not in OpenAPI mode
	jsch, err := NewCompiledSchemaWithVersion("test", []byte(schemaJSON), options, 3.0)
	require.NoError(t, err, "Should compile in non-OpenAPI mode")
	require.NotNil(t, jsch, "Should return compiled schema")

	// String values should pass when OpenAPI mode is disabled
	err = jsch.Validate("test")
	assert.NoError(t, err, "Should accept string values")

	// When OpenAPI mode is disabled, nullable is ignored by JSON Schema
	// The behavior with null depends on the JSON Schema version and mode
}

func TestTransformOpenAPI30Schema_ValidJSON(t *testing.T) {
	input := []byte(`{
		"type": "string",
		"nullable": true
	}`)

	result := transformOpenAPI30Schema(input)

	var schema map[string]interface{}
	err := json.Unmarshal(result, &schema)
	require.NoError(t, err, "Result should be valid JSON")

	// Check that nullable was transformed
	schemaType, ok := schema["type"]
	assert.True(t, ok, "Should have type field")

	typeArray, ok := schemaType.([]interface{})
	assert.True(t, ok, "Type should be an array")
	assert.Contains(t, typeArray, "string")
	assert.Contains(t, typeArray, "null")

	_, hasNullable := schema["nullable"]
	assert.False(t, hasNullable, "Should not have nullable field after transformation")
}

func TestTransformOpenAPI30Schema_InvalidJSON(t *testing.T) {
	input := []byte(`{invalid json}`)

	result := transformOpenAPI30Schema(input)

	// Should return original when invalid
	assert.Equal(t, input, result)
}

func TestTransformNullableInSchema_MapWithNullableTrue(t *testing.T) {
	schema := map[string]interface{}{
		"type":     "string",
		"nullable": true,
	}

	result := transformOAS30Keywords(schema)

	resultMap, ok := result.(map[string]interface{})
	require.True(t, ok)

	schemaType, ok := resultMap["type"]
	require.True(t, ok)

	typeArray, ok := schemaType.([]interface{})
	require.True(t, ok)
	assert.Contains(t, typeArray, "string")
	assert.Contains(t, typeArray, "null")

	_, hasNullable := resultMap["nullable"]
	assert.False(t, hasNullable)
}

func TestTransformNullableInSchema_MapWithNullableFalse(t *testing.T) {
	schema := map[string]interface{}{
		"type":     "string",
		"nullable": false,
	}

	result := transformOAS30Keywords(schema)

	resultMap, ok := result.(map[string]interface{})
	require.True(t, ok)

	// nullable: false should just remove nullable, keep type as is
	schemaType, ok := resultMap["type"]
	require.True(t, ok)
	assert.Equal(t, "string", schemaType)

	_, hasNullable := resultMap["nullable"]
	assert.False(t, hasNullable)
}

func TestTransformNullableInSchema_Array(t *testing.T) {
	schema := []interface{}{
		map[string]interface{}{
			"type":     "string",
			"nullable": true,
		},
		"other-item",
	}

	result := transformOAS30Keywords(schema)

	resultArray, ok := result.([]interface{})
	require.True(t, ok)
	assert.Len(t, resultArray, 2)

	firstItem, ok := resultArray[0].(map[string]interface{})
	require.True(t, ok)

	schemaType := firstItem["type"].([]interface{})
	assert.Contains(t, schemaType, "string")
	assert.Contains(t, schemaType, "null")

	_, hasNullable := firstItem["nullable"]
	assert.False(t, hasNullable)
}

func TestTransformNullableInSchema_OtherTypes(t *testing.T) {
	stringSchema := "string-value"
	result := transformOAS30Keywords(stringSchema)
	assert.Equal(t, stringSchema, result)

	numberSchema := 123
	result = transformOAS30Keywords(numberSchema)
	assert.Equal(t, numberSchema, result)

	var nilSchema interface{} = nil
	result = transformOAS30Keywords(nilSchema)
	assert.Equal(t, nilSchema, result)
}

func TestTransformExclusiveBound_TrueWithBound(t *testing.T) {
	schema := map[string]interface{}{
		"type":             "number",
		"minimum":          float64(10),
		"exclusiveMinimum": true,
	}
	transformExclusiveBound(schema, "exclusiveMinimum", "minimum")

	assert.Equal(t, float64(10), schema["exclusiveMinimum"])
	_, hasMin := schema["minimum"]
	assert.False(t, hasMin)
}

func TestTransformExclusiveBound_TrueWithoutBound(t *testing.T) {
	schema := map[string]interface{}{
		"type":             "number",
		"exclusiveMinimum": true,
	}
	transformExclusiveBound(schema, "exclusiveMinimum", "minimum")

	_, hasExMin := schema["exclusiveMinimum"]
	assert.False(t, hasExMin)
}

func TestTransformExclusiveBound_False(t *testing.T) {
	schema := map[string]interface{}{
		"type":             "number",
		"minimum":          float64(10),
		"exclusiveMinimum": false,
	}
	transformExclusiveBound(schema, "exclusiveMinimum", "minimum")

	_, hasExMin := schema["exclusiveMinimum"]
	assert.False(t, hasExMin)
	assert.Equal(t, float64(10), schema["minimum"])
}

func TestTransformExclusiveBound_NotPresent(t *testing.T) {
	schema := map[string]interface{}{
		"type":    "number",
		"minimum": float64(10),
	}
	transformExclusiveBound(schema, "exclusiveMinimum", "minimum")

	assert.Equal(t, float64(10), schema["minimum"])
}

func TestTransformExclusiveBound_AlreadyNumeric(t *testing.T) {
	schema := map[string]interface{}{
		"type":             "number",
		"exclusiveMinimum": float64(10),
	}
	transformExclusiveBound(schema, "exclusiveMinimum", "minimum")

	assert.Equal(t, float64(10), schema["exclusiveMinimum"])
}

func TestTransformExclusiveBound_Maximum(t *testing.T) {
	schema := map[string]interface{}{
		"type":             "number",
		"maximum":          float64(100),
		"exclusiveMaximum": true,
	}
	transformExclusiveBound(schema, "exclusiveMaximum", "maximum")

	assert.Equal(t, float64(100), schema["exclusiveMaximum"])
	_, hasMax := schema["maximum"]
	assert.False(t, hasMax)
}

func TestTransformOAS30Keywords_ExclusiveMinMaxRecursive(t *testing.T) {
	schema := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"price": map[string]interface{}{
				"type":             "number",
				"minimum":          float64(0),
				"exclusiveMinimum": true,
				"maximum":          float64(1000),
				"exclusiveMaximum": true,
			},
		},
	}

	result := transformOAS30Keywords(schema)
	resultMap := result.(map[string]interface{})
	props := resultMap["properties"].(map[string]interface{})
	price := props["price"].(map[string]interface{})

	assert.Equal(t, float64(0), price["exclusiveMinimum"])
	assert.Equal(t, float64(1000), price["exclusiveMaximum"])
	_, hasMin := price["minimum"]
	assert.False(t, hasMin)
	_, hasMax := price["maximum"]
	assert.False(t, hasMax)
}

func TestTransformNullableSchema_ArrayType(t *testing.T) {
	schema := map[string]interface{}{
		"type":     []interface{}{"string", "number"},
		"nullable": true,
	}

	result := transformNullableSchema(schema)

	schemaType, ok := result["type"]
	require.True(t, ok)

	typeArray, ok := schemaType.([]interface{})
	require.True(t, ok)
	assert.Contains(t, typeArray, "string")
	assert.Contains(t, typeArray, "number")
	assert.Contains(t, typeArray, "null")

	_, hasNullable := result["nullable"]
	assert.False(t, hasNullable)
}

func TestTransformNullableSchema_ArrayTypeWithNull(t *testing.T) {
	schema := map[string]interface{}{
		"type":     []interface{}{"string", "null"},
		"nullable": true,
	}

	result := transformNullableSchema(schema)

	schemaType, ok := result["type"]
	require.True(t, ok)

	typeArray, ok := schemaType.([]interface{})
	require.True(t, ok)
	assert.Contains(t, typeArray, "string")
	assert.Contains(t, typeArray, "null")
	// Should not have duplicate "null"
	nullCount := 0
	for _, item := range typeArray {
		if item == "null" {
			nullCount++
		}
	}
	assert.Equal(t, 1, nullCount)

	_, hasNullable := result["nullable"]
	assert.False(t, hasNullable)
}

func TestTransformNullableSchema_NullableAllOf(t *testing.T) {
	schema := map[string]interface{}{
		"type": []interface{}{"object"},
		"allOf": []interface{}{
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"id": map[string]interface{}{
						"type": "string",
					},
				},
			},
		},
		"nullable": true,
	}

	result := transformNullableSchema(schema)

	schemaType, ok := result["type"]
	require.True(t, ok)

	typeArray, ok := schemaType.([]interface{})
	require.True(t, ok)
	assert.Contains(t, typeArray, "object")
	assert.Contains(t, typeArray, "null")

	oneOf, ok := result["oneOf"]
	require.True(t, ok)

	oneOfSlice, ok := oneOf.([]interface{})
	require.True(t, ok)

	assert.Len(t, oneOfSlice, 2)
	assert.Contains(t, oneOfSlice, map[string]interface{}{
		"allOf": []interface{}{
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"id": map[string]interface{}{
						"type": "string",
					},
				},
			},
		},
	})
	assert.Contains(t, oneOfSlice, map[string]interface{}{
		"type": "null",
	})

	_, hasNullable := result["nullable"]
	assert.False(t, hasNullable)
}

func TestTransformNullableSchema_NullableAllOfWithExistingOneOf(t *testing.T) {
	schema := map[string]interface{}{
		"type": []interface{}{"object"},
		"allOf": []interface{}{
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"id": map[string]interface{}{
						"type": "string",
					},
				},
			},
		},
		"oneOf": []interface{}{
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"id": map[string]interface{}{
						"type":  "string",
						"const": []any{"val"},
					},
				},
			},
		},
		"nullable": true,
	}

	result := transformNullableSchema(schema)

	schemaType, ok := result["type"]
	require.True(t, ok)

	typeArray, ok := schemaType.([]interface{})
	require.True(t, ok)
	assert.Contains(t, typeArray, "object")
	assert.Contains(t, typeArray, "null")

	oneOf, ok := result["oneOf"]
	require.True(t, ok)

	oneOfSlice, ok := oneOf.([]interface{})
	require.True(t, ok)

	assert.Len(t, oneOfSlice, 3)
	assert.Contains(t, oneOfSlice, map[string]interface{}{
		"allOf": []interface{}{
			map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"id": map[string]interface{}{
						"type": "string",
					},
				},
			},
		},
	})
	assert.Contains(t, oneOfSlice, map[string]interface{}{
		"type": "null",
	})
	assert.Contains(t, oneOfSlice, map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"id": map[string]interface{}{
				"type":  "string",
				"const": []any{"val"},
			},
		},
	})

	_, hasNullable := result["nullable"]
	assert.False(t, hasNullable)
}

func TestTransformSchemaForCoercion_ValidJSON(t *testing.T) {
	input := []byte(`{
		"type": "boolean"
	}`)

	result := transformSchemaForCoercion(input)

	var schema map[string]interface{}
	err := json.Unmarshal(result, &schema)
	require.NoError(t, err, "Result should be valid JSON")

	// Check that type was transformed to include string
	schemaType, ok := schema["type"]
	assert.True(t, ok, "Should have type field")

	typeArray, ok := schemaType.([]interface{})
	assert.True(t, ok, "Type should be an array")
	assert.Contains(t, typeArray, "boolean")
	assert.Contains(t, typeArray, "string")
}

func TestTransformSchemaForCoercion_InvalidJSON(t *testing.T) {
	input := []byte(`{invalid json}`)

	result := transformSchemaForCoercion(input)

	// Should return original when invalid
	assert.Equal(t, input, result)
}

func TestTransformOpenAPI30Schema_MarshalError(t *testing.T) {
	// Create a transformation that could potentially cause marshal issues
	// This is hard to test because Go's json.Marshal rarely fails
	// The error path exists for defensive programming
	input := []byte(`{
		"type": "string",
		"nullable": true
	}`)

	result := transformOpenAPI30Schema(input)

	// Should return valid transformed JSON even if marshal could theoretically fail
	var schema map[string]interface{}
	err := json.Unmarshal(result, &schema)
	assert.NoError(t, err)
}

func TestTransformSchemaForCoercion_MarshalError(t *testing.T) {
	// Create a transformation that could potentially cause marshal issues
	// This is hard to test because Go's json.Marshal rarely fails
	// The error path exists for defensive programming
	input := []byte(`{
		"type": "boolean"
	}`)

	result := transformSchemaForCoercion(input)

	// Should return valid transformed JSON even if marshal could theoretically fail
	var schema map[string]interface{}
	err := json.Unmarshal(result, &schema)
	assert.NoError(t, err)
}

func TestTransformCoercionInSchema_Array(t *testing.T) {
	schema := []interface{}{
		map[string]interface{}{
			"type": "number",
		},
		"other-item",
	}

	result := transformCoercionInSchema(schema)

	resultArray, ok := result.([]interface{})
	require.True(t, ok)
	assert.Len(t, resultArray, 2)

	firstItem, ok := resultArray[0].(map[string]interface{})
	require.True(t, ok)

	schemaType := firstItem["type"].([]interface{})
	assert.Contains(t, schemaType, "number")
	assert.Contains(t, schemaType, "string")
}

func TestTransformCoercionInSchema_OtherTypes(t *testing.T) {
	stringSchema := "string-value"
	result := transformCoercionInSchema(stringSchema)
	assert.Equal(t, stringSchema, result)
}

func TestTransformTypeForCoercion_ArrayWithNonStringItems(t *testing.T) {
	input := []interface{}{"boolean", 123, "null"}

	result := transformTypeForCoercion(input)

	typeArray, ok := result.([]interface{})
	require.True(t, ok)
	assert.Contains(t, typeArray, "boolean")
	assert.Contains(t, typeArray, 123)
	assert.Contains(t, typeArray, "null")
	assert.Contains(t, typeArray, "string")
}

func TestTransformTypeForCoercion_OtherTypes(t *testing.T) {
	result := transformTypeForCoercion(123)
	assert.Equal(t, 123, result)

	result = transformTypeForCoercion(nil)
	assert.Equal(t, nil, result)

	result = transformTypeForCoercion(map[string]interface{}{})
	assert.Equal(t, map[string]interface{}{}, result)
}

func TestTransformTypeForCoercion_EdgeCases(t *testing.T) {
	result := transformTypeForCoercion("fudge")
	assert.Equal(t, "fudge", result)

	result = transformTypeForCoercion([]interface{}{"string"})
	assert.Equal(t, []interface{}{"string"}, result)
}

func TestTransformNullableSchema_EnumWithoutNull(t *testing.T) {
	// Test case: nullable: true with enum that doesn't contain null
	// Expected: null should be automatically added to the enum
	schema := map[string]interface{}{
		"type": "string",
		"enum": []interface{}{
			"active",
			"inactive",
			"pending",
			"archived",
		},
		"nullable": true,
	}

	result := transformNullableSchema(schema)

	// nullable keyword should be removed
	_, hasNullable := result["nullable"]
	assert.False(t, hasNullable)

	// type should be converted to array including null
	schemaType, ok := result["type"]
	require.True(t, ok)

	typeArray, ok := schemaType.([]interface{})
	require.True(t, ok)
	assert.Contains(t, typeArray, "string")
	assert.Contains(t, typeArray, "null")

	// enum should contain null
	enum, ok := result["enum"]
	require.True(t, ok)

	enumSlice, ok := enum.([]interface{})
	require.True(t, ok)
	assert.Len(t, enumSlice, 5) // original 4 values + null
	assert.Contains(t, enumSlice, "active")
	assert.Contains(t, enumSlice, "inactive")
	assert.Contains(t, enumSlice, "pending")
	assert.Contains(t, enumSlice, "archived")
	assert.Contains(t, enumSlice, nil)
}

func TestTransformNullableSchema_EnumWithNull(t *testing.T) {
	// Test case: nullable: true with enum that already contains null
	// Expected: null should NOT be added twice
	schema := map[string]interface{}{
		"type": "string",
		"enum": []interface{}{
			"active",
			"inactive",
			"pending",
			"archived",
			nil,
		},
		"nullable": true,
	}

	result := transformNullableSchema(schema)

	// nullable keyword should be removed
	_, hasNullable := result["nullable"]
	assert.False(t, hasNullable)

	// type should be converted to array including null
	schemaType, ok := result["type"]
	require.True(t, ok)

	typeArray, ok := schemaType.([]interface{})
	require.True(t, ok)
	assert.Contains(t, typeArray, "string")
	assert.Contains(t, typeArray, "null")

	// enum should still contain only one null (not duplicated)
	enum, ok := result["enum"]
	require.True(t, ok)

	enumSlice, ok := enum.([]interface{})
	require.True(t, ok)
	assert.Len(t, enumSlice, 5) // original 5 values (no duplication)
	assert.Contains(t, enumSlice, "active")
	assert.Contains(t, enumSlice, "inactive")
	assert.Contains(t, enumSlice, "pending")
	assert.Contains(t, enumSlice, "archived")

	// Count how many nulls are in the enum
	nullCount := 0
	for _, v := range enumSlice {
		if v == nil {
			nullCount++
		}
	}
	assert.Equal(t, 1, nullCount, "enum should contain exactly one null value")
}

func TestNewCompiledSchema_OpenAPIIntegerFormats(t *testing.T) {
	schema := []byte(`{"type": "object", "properties": {"small": {"format": "int32"}, "large": {"format": "int64"}}}`)

	asserting, err := NewCompiledSchema("formats", schema, config.NewValidationOptions(config.WithFormatAssertions()))
	require.NoError(t, err)
	annotating, err := NewCompiledSchema("formats", schema, config.NewValidationOptions())
	require.NoError(t, err)

	for _, test := range []struct {
		property string
		value    any
		valid    bool
	}{
		{"small", int64(math.MaxInt32), true},
		{"small", int64(math.MaxInt32) + 1, false},
		{"small", float64(math.MinInt32), true},
		{"small", float64(math.MinInt32) - 1, false},
		{"small", 1.5, false},
		{"small", json.Number("7.0"), true},
		{"small", json.Number("2147483648"), false},
		{"small", "not a number", true},
		{"large", int64(math.MaxInt64), true},
		{"large", json.Number("9223372036854775807"), true},
		{"large", json.Number("9223372036854775808"), false},
		{"large", json.Number("9223372036854775808.0"), false},
		{"large", float64(1 << 63), false},
		{"large", float64(math.MinInt64), true},
		{"large", json.Number("1e19"), false},
		{"large", json.Number("not-a-number"), false},
	} {
		t.Run(fmt.Sprintf("%s=%v", test.property, test.value), func(t *testing.T) {
			instance := map[string]any{test.property: test.value}
			assert.Equal(t, test.valid, asserting.Validate(instance) == nil)
			assert.NoError(t, annotating.Validate(instance), "formats are annotations unless asserted")
		})
	}
}

func TestNewCompiledSchema_CustomFormatReplacesOpenAPIFormat(t *testing.T) {
	schema := []byte(`{"format": "int32"}`)
	options := config.NewValidationOptions(config.WithFormatAssertions(),
		config.WithCustomFormat("int32", func(any) error { return nil }))

	compiled, err := NewCompiledSchema("custom", schema, options)
	require.NoError(t, err)
	assert.NoError(t, compiled.Validate(int64(math.MaxInt64)))
}

// decodeMemoTestResources returns a root document with two entry points that both reference a
// second document, mirroring how many operation schemas compile against one rendered spec.
func decodeMemoTestResources() map[string][]byte {
	return map[string][]byte{
		"https://example.com/root.json": []byte(`{
		  "components": {
		    "schemas": {
		      "Pet": {
		        "type": "object",
		        "required": ["name"],
		        "properties": {
		          "name": { "$ref": "defs.json#/components/schemas/Name" },
		          "friend": { "$ref": "#/components/schemas/Pet" }
		        }
		      },
		      "Count": { "type": "integer", "minimum": 1 }
		    }
		  }
		}`),
		"https://example.com/defs.json": []byte(`{
		  "components": {
		    "schemas": {
		      "Name": { "type": "string", "minLength": 2 }
		    }
		  }
		}`),
	}
}

// decodeMemoTestSources gives every resource a source document of its own. The compiler only
// uses a source as an identity, so an empty node is enough.
func decodeMemoTestSources(resources map[string][]byte) map[string]decodememo.Key {
	sources := make(map[string]decodememo.Key, len(resources))
	for name := range resources {
		sources[name] = decodememo.Key{Source: &yaml.Node{Kind: yaml.DocumentNode}}
	}
	return sources
}

func TestNewCompiledSchemaResourcesWithSources_MemoDecodesEachResourceOnce(t *testing.T) {
	resources := decodeMemoTestResources()
	sources := decodeMemoTestSources(resources)
	options := config.NewValidationOptions()
	options.ResourceDecodeMemo = decodememo.New()

	pet, err := NewCompiledSchemaResourcesWithSources(
		"https://example.com/root.json#/components/schemas/Pet", resources, sources, options, 3.1)
	require.NoError(t, err)

	// The first compile decoded and memoized every resource.
	firstDecode := make(map[string]any, len(resources))
	for name, source := range sources {
		decoded, found := options.ResourceDecodeMemo.Load(source, 0)
		require.True(t, found, "resource %q should be memoized", name)
		firstDecode[name] = decoded
	}

	count, err := NewCompiledSchemaResourcesWithSources(
		"https://example.com/root.json#/components/schemas/Count", resources, sources, options, 3.1)
	require.NoError(t, err)

	// The second compile reused the very same decoded documents.
	for name, source := range sources {
		decoded, found := options.ResourceDecodeMemo.Load(source, 0)
		require.True(t, found)
		assert.Equal(t,
			reflect.ValueOf(firstDecode[name]).Pointer(),
			reflect.ValueOf(decoded).Pointer(),
			"resource %q should not have been decoded again", name)
	}
	assert.Equal(t, len(resources), options.ResourceDecodeMemo.Len())

	// Both entry points validate as they would without a memo.
	assert.NoError(t, pet.Validate(map[string]any{"name": "Rex", "friend": map[string]any{"name": "Bo"}}))
	assert.Error(t, pet.Validate(map[string]any{"name": "R"}))
	assert.Error(t, pet.Validate(map[string]any{"name": "Rex", "friend": map[string]any{}}))
	assert.NoError(t, count.Validate(json.Number("3")))
	assert.Error(t, count.Validate(json.Number("0")))
}

func TestNewCompiledSchemaResourcesWithSources_MemoIsBoundedBySourcesNotRenderedCopies(t *testing.T) {
	// A resource cache that misses hands every compile a freshly rendered copy of each document.
	// The memo must still hold one decoded document per source, not one per copy.
	sources := decodeMemoTestSources(decodeMemoTestResources())
	options := config.NewValidationOptions()
	options.ResourceDecodeMemo = decodememo.New()

	firstDecode := make(map[string]any, len(sources))
	for i, entry := range []string{"Pet", "Count", "Pet", "Count", "Pet"} {
		freshCopies := decodeMemoTestResources()
		_, err := NewCompiledSchemaResourcesWithSources(
			"https://example.com/root.json#/components/schemas/"+entry, freshCopies, sources, options, 3.1)
		require.NoError(t, err)

		require.Equal(t, len(sources), options.ResourceDecodeMemo.Len(), "after compile %d", i)
		for name, source := range sources {
			decoded, found := options.ResourceDecodeMemo.Load(source, 0)
			require.True(t, found)
			if i == 0 {
				firstDecode[name] = decoded
				continue
			}
			assert.Equal(t,
				reflect.ValueOf(firstDecode[name]).Pointer(),
				reflect.ValueOf(decoded).Pointer(),
				"resource %q should not have been decoded again", name)
		}
	}
}

func TestNewCompiledSchemaResourcesWithSources_PurposesAreSeparate(t *testing.T) {
	// One document renders differently per purpose, so each purpose gets its own decoded document.
	const name = "https://example.com/root.json"
	document := &yaml.Node{Kind: yaml.DocumentNode}
	options := config.NewValidationOptions()
	options.ResourceDecodeMemo = decodememo.New()

	for purpose, schema := range map[uint64]string{1: `{"type": "string"}`, 2: `{"type": "integer"}`} {
		for i := 0; i < 2; i++ {
			jsch, err := NewCompiledSchemaResourcesWithSources(
				name,
				map[string][]byte{name: []byte(schema)},
				map[string]decodememo.Key{name: {Source: document, Purpose: purpose}},
				options, 3.1)
			require.NoError(t, err)
			assert.Equal(t, purpose == 1, jsch.Validate("text") == nil, "purpose %d", purpose)
			assert.Equal(t, purpose == 2, jsch.Validate(json.Number("1")) == nil, "purpose %d", purpose)
		}
	}
	assert.Equal(t, 2, options.ResourceDecodeMemo.Len())
}

func TestNewCompiledSchemaResourcesWithSources_MemoHitSkipsDecoding(t *testing.T) {
	// The memoized document deliberately disagrees with the raw bytes: if the compiler
	// follows the memo, the raw bytes were not decoded again.
	const name = "https://example.com/root.json"
	resources := map[string][]byte{name: []byte(`{"type": "string"}`)}
	sources := decodeMemoTestSources(resources)
	options := config.NewValidationOptions()
	options.ResourceDecodeMemo = decodememo.New()
	options.ResourceDecodeMemo.Store(sources[name], 0, map[string]any{"type": "integer"})

	jsch, err := NewCompiledSchemaResourcesWithSources(name, resources, sources, options, 3.1)

	require.NoError(t, err)
	assert.NoError(t, jsch.Validate(json.Number("1")))
	assert.Error(t, jsch.Validate("text"))
}

func TestNewCompiledSchemaResourcesWithSources_ResourceWithoutSourceIsNotMemoized(t *testing.T) {
	// Only the root document has a source; the other one has no identity to share by.
	const root = "https://example.com/root.json"
	resources := decodeMemoTestResources()
	sources := map[string]decodememo.Key{root: {Source: &yaml.Node{Kind: yaml.DocumentNode}}}
	options := config.NewValidationOptions()
	options.ResourceDecodeMemo = decodememo.New()

	for i := 0; i < 2; i++ {
		pet, err := NewCompiledSchemaResourcesWithSources(root+"#/components/schemas/Pet", resources, sources, options, 3.1)
		require.NoError(t, err)
		assert.NoError(t, pet.Validate(map[string]any{"name": "Rex"}))
		assert.Error(t, pet.Validate(map[string]any{"name": "R"}))
	}

	_, found := options.ResourceDecodeMemo.Load(sources[root], 0)
	assert.True(t, found)
	assert.Equal(t, 1, options.ResourceDecodeMemo.Len())
}

func TestNewCompiledSchemaResourcesWithVersion_DoesNotUseMemo(t *testing.T) {
	// Resources passed as bare bytes have no source, so an installed memo stays empty.
	resources := decodeMemoTestResources()
	options := config.NewValidationOptions()
	options.ResourceDecodeMemo = decodememo.New()

	for i := 0; i < 2; i++ {
		count, err := NewCompiledSchemaResourcesWithVersion(
			"https://example.com/root.json#/components/schemas/Count", resources, options, 3.1)
		require.NoError(t, err)
		assert.NoError(t, count.Validate(json.Number("2")))
		assert.Error(t, count.Validate(json.Number("0")))
	}

	assert.Zero(t, options.ResourceDecodeMemo.Len())
}

func TestNewCompiledSchemaResourcesWithSources_MemoLeavesDecodedResourcesUntouched(t *testing.T) {
	// Decoded documents are shared between compilers, so compiling and validating must only
	// read them. A compiled schema keeps references into the document for enum, const, default,
	// examples and example values, so those are the ones a write would go through.
	const root = "https://example.com/root.json"
	resources := decodeMemoTestResources()
	resources["https://example.com/kept.json"] = []byte(`{
	  "components": {
	    "schemas": {
	      "Kind": {
	        "type": "string",
	        "enum": ["cat", "dog"],
	        "default": "cat",
	        "examples": ["dog"]
	      },
	      "Origin": {
	        "const": { "planet": "earth", "moons": [1] },
	        "default": { "planet": "earth", "moons": [1] },
	        "example": { "planet": "earth", "moons": [1] }
	      },
	      "Tagged": {
	        "type": "object",
	        "properties": {
	          "kind": { "$ref": "#/components/schemas/Kind" },
	          "origin": { "$ref": "#/components/schemas/Origin" },
	          "tags": { "type": "array", "items": { "enum": [["a", "b"], { "nested": true }, 1.5, null] } }
	        }
	      }
	    }
	  }
	}`)
	sources := decodeMemoTestSources(resources)
	options := config.NewValidationOptions(config.WithScalarCoercion())
	options.ResourceDecodeMemo = decodememo.New()

	earth := map[string]any{"planet": "earth", "moons": []any{json.Number("1")}}
	instances := []any{
		"cat", "bird", json.Number("3"), json.Number("0"), nil, true,
		earth,
		map[string]any{"planet": "mars", "moons": []any{}},
		map[string]any{"name": "Rex", "friend": map[string]any{"name": "Bo"}},
		map[string]any{"kind": "dog", "origin": earth, "tags": []any{[]any{"a", "b"}, map[string]any{"nested": true}, nil}},
		map[string]any{"kind": "bird", "origin": map[string]any{}, "tags": []any{json.Number("2")}},
	}

	for round := 0; round < 2; round++ { // the second round compiles purely from memoized documents
		for _, entry := range []string{
			root + "#/components/schemas/Pet",
			root + "#/components/schemas/Count",
			"https://example.com/kept.json#/components/schemas/Kind",
			"https://example.com/kept.json#/components/schemas/Origin",
			"https://example.com/kept.json#/components/schemas/Tagged",
		} {
			jsch, err := NewCompiledSchemaResourcesWithSources(entry, resources, sources, options, 3.1)
			require.NoError(t, err, entry)
			for _, instance := range instances {
				_ = jsch.Validate(instance)
			}
		}
	}
	require.Equal(t, len(resources), options.ResourceDecodeMemo.Len())

	variant := uint8(schemaPreparationFor(options, 3.1))
	for name, raw := range resources {
		memoized, found := options.ResourceDecodeMemo.Load(sources[name], variant)
		require.True(t, found)
		fresh, err := jsonschema.UnmarshalJSON(bytes.NewReader(prepareSchemaForVersion(raw, options, 3.1)))
		require.NoError(t, err)
		assert.Equal(t, fresh, memoized, "compiling and validating must not modify shared resource %q", name)
	}
}

func TestNewCompiledSchemaResourcesWithSources_MemoMatchesUnmemoizedResult(t *testing.T) {
	instances := []any{
		map[string]any{"name": "Rex"},
		map[string]any{"name": "R"},
		map[string]any{"name": "Rex", "friend": map[string]any{"name": "Bo"}},
		map[string]any{"name": "Rex", "friend": map[string]any{"name": 7}},
		map[string]any{},
		"not an object",
	}

	plain, err := NewCompiledSchemaResourcesWithVersion(
		"https://example.com/root.json#/components/schemas/Pet",
		decodeMemoTestResources(), config.NewValidationOptions(), 3.1)
	require.NoError(t, err)

	memoOptions := config.NewValidationOptions()
	memoOptions.ResourceDecodeMemo = decodememo.New()
	resources := decodeMemoTestResources()
	sources := decodeMemoTestSources(resources)
	var memoized *jsonschema.Schema
	for i := 0; i < 2; i++ { // the second pass compiles purely from memoized documents
		memoized, err = NewCompiledSchemaResourcesWithSources(
			"https://example.com/root.json#/components/schemas/Pet", resources, sources, memoOptions, 3.1)
		require.NoError(t, err)
	}
	require.Equal(t, len(resources), memoOptions.ResourceDecodeMemo.Len())

	for _, instance := range instances {
		plainErr, memoErr := plain.Validate(instance), memoized.Validate(instance)
		if plainErr == nil {
			assert.NoError(t, memoErr, "instance %v", instance)
			continue
		}
		require.Error(t, memoErr, "instance %v", instance)
		assert.Equal(t, plainErr.Error(), memoErr.Error(), "instance %v", instance)
	}
}

func TestNewCompiledSchemaResourcesWithSources_MemoSeparatesOpenAPIVersions(t *testing.T) {
	// OpenAPI 3.0 resources are rewritten before decoding (nullable -> type array), 3.1 ones
	// are not. The same document compiled for both versions must not share a decoded document.
	const name = "https://example.com/root.json"
	for _, order := range [][]float32{{3.0, 3.1}, {3.1, 3.0}} {
		t.Run(fmt.Sprintf("%v", order), func(t *testing.T) {
			resources := map[string][]byte{name: []byte(`{"type": "string", "nullable": true}`)}
			sources := decodeMemoTestSources(resources)
			options := config.NewValidationOptions()
			options.ResourceDecodeMemo = decodememo.New()

			for _, version := range order {
				jsch, err := NewCompiledSchemaResourcesWithSources(name, resources, sources, options, version)
				if version < 3.05 {
					require.NoError(t, err, "3.0 allows nullable")
					assert.NoError(t, jsch.Validate(nil), "nullable must have been transformed")
					assert.NoError(t, jsch.Validate("text"))
				} else {
					require.Error(t, err, "3.1 rejects nullable")
					assert.Contains(t, err.Error(), "nullable")
				}
			}
		})
	}
}

func TestNewCompiledSchemaResourcesWithSources_MemoSeparatesScalarCoercion(t *testing.T) {
	const name = "https://example.com/root.json"
	for _, coerceFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("coerceFirst=%v", coerceFirst), func(t *testing.T) {
			resources := map[string][]byte{name: []byte(`{"type": "boolean"}`)}
			sources := decodeMemoTestSources(resources)
			memo := decodememo.New()

			for _, coerce := range []bool{coerceFirst, !coerceFirst} {
				options := config.NewValidationOptions()
				if coerce {
					options = config.NewValidationOptions(config.WithScalarCoercion())
				}
				options.ResourceDecodeMemo = memo

				jsch, err := NewCompiledSchemaResourcesWithSources(name, resources, sources, options, 3.1)
				require.NoError(t, err)
				assert.NoError(t, jsch.Validate(true))
				if coerce {
					assert.NoError(t, jsch.Validate("true"), "coercion accepts a boolean string")
				} else {
					assert.Error(t, jsch.Validate("true"), "without coercion a string is not a boolean")
				}
			}
			assert.Equal(t, 2, memo.Len())
		})
	}
}

func TestNewCompiledSchemaResourcesWithSources_MemoIgnoresOpenAPIFlagsOutsideOpenAPIMode(t *testing.T) {
	// Outside OpenAPI mode nothing is rewritten, so every version shares one decoded document.
	const name = "https://example.com/root.json"
	resources := map[string][]byte{name: []byte(`{"type": "string", "nullable": true}`)}
	sources := decodeMemoTestSources(resources)
	options := config.NewValidationOptions(config.WithScalarCoercion())
	options.OpenAPIMode = false
	options.ResourceDecodeMemo = decodememo.New()

	for _, version := range []float32{3.0, 3.1} {
		jsch, err := NewCompiledSchemaResourcesWithSources(name, resources, sources, options, version)
		require.NoError(t, err)
		assert.Error(t, jsch.Validate(nil), "nullable is not transformed outside OpenAPI mode")
	}

	_, found := options.ResourceDecodeMemo.Load(sources[name], 0)
	assert.True(t, found)
	assert.Equal(t, 1, options.ResourceDecodeMemo.Len(), "no other variant should be used outside OpenAPI mode")
}

func TestNewCompiledSchemaResourcesWithSources_MemoDoesNotKeepFailedDecodes(t *testing.T) {
	const name = "https://example.com/root.json"
	resources := map[string][]byte{name: []byte(`{`)}
	sources := decodeMemoTestSources(resources)
	options := config.NewValidationOptions()
	options.ResourceDecodeMemo = decodememo.New()

	for i := 0; i < 2; i++ {
		jsch, err := NewCompiledSchemaResourcesWithSources(name, resources, sources, options, 3.1)
		assert.Nil(t, jsch)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to unmarshal JSON schema resource")
	}

	assert.Zero(t, options.ResourceDecodeMemo.Len())
}

func TestNewCompiledSchemaResourcesWithSources_WithoutMemoOrOptions(t *testing.T) {
	resources := decodeMemoTestResources()
	sources := decodeMemoTestSources(resources)

	for _, options := range []*config.ValidationOptions{nil, config.NewValidationOptions()} {
		jsch, err := NewCompiledSchemaResourcesWithSources(
			"https://example.com/root.json#/components/schemas/Count", resources, sources, options, 3.1)
		require.NoError(t, err)
		assert.NoError(t, jsch.Validate(json.Number("2")))
		assert.Error(t, jsch.Validate(json.Number("0")))
	}
}

func TestSchemaPreparationFor(t *testing.T) {
	coercion := config.NewValidationOptions(config.WithScalarCoercion())
	notOpenAPI := config.NewValidationOptions(config.WithScalarCoercion())
	notOpenAPI.OpenAPIMode = false

	for _, test := range []struct {
		name     string
		options  *config.ValidationOptions
		version  float32
		expected schemaPreparation
	}{
		{"no options", nil, 3.0, 0},
		{"outside OpenAPI mode", notOpenAPI, 3.0, 0},
		{"3.1", config.NewValidationOptions(), 3.1, 0},
		{"3.2", config.NewValidationOptions(), 3.2, 0},
		{"3.0", config.NewValidationOptions(), 3.0, prepareOpenAPI30Keywords},
		{"3.1 with coercion", coercion, 3.1, prepareScalarCoercion},
		{"3.0 with coercion", coercion, 3.0, prepareOpenAPI30Keywords | prepareScalarCoercion},
	} {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.expected, schemaPreparationFor(test.options, test.version))
		})
	}
}

func TestSchemaPreparation_Apply(t *testing.T) {
	schema := []byte(`{"type":"boolean","nullable":true}`)

	// No rewrite hands back the very same bytes.
	assert.Same(t, &schema[0], &schemaPreparation(0).apply(schema)[0])

	// Each bit applies exactly its own rewrite, and distinct preparations give distinct documents.
	assert.JSONEq(t, string(transformOpenAPI30Schema(schema)), string(prepareOpenAPI30Keywords.apply(schema)))
	assert.JSONEq(t, string(transformSchemaForCoercion(schema)), string(prepareScalarCoercion.apply(schema)))
	assert.JSONEq(t,
		string(transformSchemaForCoercion(transformOpenAPI30Schema(schema))),
		string((prepareOpenAPI30Keywords | prepareScalarCoercion).apply(schema)))

	seen := make(map[string]schemaPreparation)
	for preparation := schemaPreparation(0); preparation < 4; preparation++ {
		prepared := string(preparation.apply(schema))
		other, duplicate := seen[prepared]
		assert.False(t, duplicate, "preparations %d and %d give the same document", other, preparation)
		seen[prepared] = preparation
	}

	// prepareSchemaForVersion is the same thing, driven by options and version.
	options := config.NewValidationOptions(config.WithScalarCoercion())
	assert.JSONEq(t,
		string((prepareOpenAPI30Keywords | prepareScalarCoercion).apply(schema)),
		string(prepareSchemaForVersion(schema, options, 3.0)))
	assert.Same(t, &schema[0], &prepareSchemaForVersion(schema, nil, 3.0)[0])
}
