package verifier

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"go-boiletplate-made-easy/internal/generator"
)

type schemaNode struct {
	Type        string                 `json:"type"`
	Ref         string                 `json:"$ref"`
	Definitions map[string]*schemaNode `json:"$defs"`
	Properties  map[string]*schemaNode `json:"properties"`
	Required    []string               `json:"required"`
	Items       *schemaNode            `json:"items"`
	Const       any                    `json:"const"`
	Enum        []any                  `json:"enum"`
	Additional  bool                   `json:"additionalProperties"`
	MinItems    int                    `json:"minItems"`
	MaxItems    int                    `json:"maxItems"`
	UniqueItems bool                   `json:"uniqueItems"`
	MinLength   int                    `json:"minLength"`
	Minimum     int                    `json:"minimum"`
}

func assertResultSchema(t *testing.T, result Result) {
	t.Helper()
	document, err := os.ReadFile("../../docs/verification.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema schemaNode
	if err := json.Unmarshal(document, &schema); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var value any
	if err := json.Unmarshal(body, &value); err != nil {
		t.Fatal(err)
	}
	validateSchema(t, &schema, &schema, value)

	var counts Summary
	ids := schema.Definitions["check"].Properties["id"].Enum
	for i, check := range result.Checks {
		if ids[i] != check.ID || strings.Split(check.ID, ".")[0] != check.Category {
			t.Errorf("check %d has unexpected ID/category %s/%s", i, check.ID, check.Category)
		}
		for _, path := range check.Files {
			if !generator.ValidProjectPath(path) {
				t.Errorf("invalid result path %q", path)
			}
		}
		if !slices.IsSorted(check.Files) {
			t.Errorf("unsorted paths %v", check.Files)
		}
		severity := Info
		switch check.Status {
		case Passed:
			counts.Passed++
		case Warning:
			counts.Warnings++
			severity = WarnSeverity
		case Failed:
			counts.Failed++
			severity = Error
		case Skipped:
			counts.Skipped++
		}
		if check.Severity != severity {
			t.Errorf("%s severity %s does not match status %s", check.ID, check.Severity, check.Status)
		}
	}
	if counts != result.Summary {
		t.Errorf("summary %+v, expected %+v", result.Summary, counts)
	}
}

// validateSchema handles the JSON Schema keywords used by the verification
// contract. Additional checks above cover ordering and cross-field consistency.
func validateSchema(t *testing.T, root, node *schemaNode, value any) {
	t.Helper()
	if node.Ref != "" {
		validateSchema(t, root, root.Definitions[strings.TrimPrefix(node.Ref, "#/$defs/")], value)
		return
	}
	if node.Const != nil && !reflect.DeepEqual(node.Const, value) {
		t.Fatalf("expected constant %v, got %v", node.Const, value)
	}
	if len(node.Enum) > 0 && !slices.ContainsFunc(node.Enum, func(choice any) bool { return reflect.DeepEqual(choice, value) }) {
		t.Fatalf("%v is outside the enum %v", value, node.Enum)
	}
	switch node.Type {
	case "object":
		fields, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("expected an object, got %v", value)
		}
		for _, key := range node.Required {
			if _, ok := fields[key]; !ok {
				t.Errorf("missing key %q", key)
			}
		}
		for key, val := range fields {
			if property := node.Properties[key]; property != nil {
				validateSchema(t, root, property, val)
			} else if !node.Additional {
				t.Errorf("unexpected key %q", key)
			}
		}
	case "array":
		items, ok := value.([]any)
		if !ok || len(items) < node.MinItems || (node.MaxItems > 0 && len(items) > node.MaxItems) {
			t.Fatalf("invalid array length for %v", value)
		}
		for i, item := range items {
			if node.UniqueItems && slices.ContainsFunc(items[:i], func(other any) bool { return reflect.DeepEqual(other, item) }) {
				t.Errorf("duplicate array item %v", item)
			}
			validateSchema(t, root, node.Items, item)
		}
	case "string":
		if s, ok := value.(string); !ok || utf8.RuneCountInString(s) < node.MinLength {
			t.Errorf("expected a suitable string, got %v", value)
		}
	case "integer":
		if n, ok := value.(float64); !ok || n != float64(int(n)) || n < float64(node.Minimum) {
			t.Errorf("expected a suitable integer, got %v", value)
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			t.Errorf("expected a boolean, got %v", value)
		}
	}
}
