package main

import (
	"strings"
	"testing"
)

func TestSecretConfigRedactionAndPreservation(t *testing.T) {
	schema := map[string]any{
		"properties": map[string]any{
			"token": map[string]any{"type": "string", "x-secret": true},
			"name":  map[string]any{"type": "string"},
		},
	}
	current := map[string]any{"token": "real-secret", "name": "before"}
	redacted := redactSecretConfig(schema, current)
	if redacted["token"] != secretConfigSentinel || redacted["name"] != "before" {
		t.Fatalf("redacted config = %+v", redacted)
	}
	merged := preserveSecretConfig(
		schema,
		current,
		map[string]any{"token": secretConfigSentinel, "name": "after"},
	)
	if merged["token"] != "real-secret" || merged["name"] != "after" {
		t.Fatalf("merged config = %+v", merged)
	}
}

func TestValidateConfigSchemaSupportsNestedObjectsAndArrays(t *testing.T) {
	schema := map[string]any{
		"type":     "object",
		"required": []any{"items"},
		"properties": map[string]any{
			"items": map[string]any{
				"type":     "array",
				"minItems": 1,
				"items": map[string]any{
					"type":     "object",
					"required": []any{"name"},
					"properties": map[string]any{
						"name":  map[string]any{"type": "string"},
						"price": map[string]any{"type": "number", "minimum": 0},
					},
					"additionalProperties": false,
				},
			},
		},
	}
	valid := map[string]any{
		"items": []any{
			map[string]any{"name": "礼物", "price": 1.0},
		},
	}
	if err := validateConfigSchemaFull(schema, valid); err != nil {
		t.Fatalf("valid nested config rejected: %v", err)
	}
	invalid := map[string]any{
		"items": []any{
			map[string]any{"price": 1.0},
		},
	}
	err := validateConfigSchemaFull(schema, invalid)
	if err == nil || !strings.Contains(err.Error(), "items[0].name") {
		t.Fatalf("missing nested required field error = %v", err)
	}
}

func TestParseJSONConfigValueRejectsTrailingValues(t *testing.T) {
	if _, err := parseJSONConfigValue(`{"a":1}{"b":2}`); err == nil {
		t.Fatal("trailing JSON value was accepted")
	}
}
