package verifier

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/token"
	"os"
	"reflect"
	"strconv"
	"strings"

	"go-boiletplate-made-easy/internal/generator"
)

const (
	apiDocument = "openapi.json"
	apiSource   = "internal/server/openapi.go"
)

func checkOpenAPI(root *os.Root, m generator.Manifest) Check {
	if !m.Project.OpenAPI {
		return openAPICheck.result(Skipped, "OpenAPI is disabled.", nil, "")
	}
	for _, path := range []string{apiDocument, apiSource} {
		if _, err := fileInfo(root, path); err != nil {
			return openAPICheck.result(Skipped, "Requires both generated OpenAPI artifacts.", nil, "")
		}
	}
	doc, docErr := readProjectFile(root, apiDocument)
	f, sourceErr := parseProjectGo(root, apiSource)
	if docErr != nil || sourceErr != nil {
		return openAPICheck.result(Failed, "The OpenAPI document or its generated Go source could not be read or parsed.",
			[]string{apiDocument, apiSource}, "Restore the generated OpenAPI files as a matching pair.")
	}
	expected, err := generator.OpenAPISpec(m.Project, m.Resources)
	if err != nil || !containsOperations(doc, expected) {
		return openAPICheck.result(Failed, "The OpenAPI document is invalid or omits expected generated operations.", []string{apiDocument},
			"Restore the OpenAPI operations for health endpoints and declared resources.")
	}
	if !sameJSON(doc, embeddedSpec(f)) {
		return openAPICheck.result(Failed, "The OpenAPI document and generated embedded document disagree.", []string{apiDocument, apiSource},
			"Keep the served OpenAPI document and its standalone counterpart in sync.")
	}
	return openAPICheck.result(Passed, "OpenAPI describes the generated operations and matches its embedded document.", nil, "")
}

type operations struct {
	Version string                                `json:"openapi"`
	Paths   map[string]map[string]json.RawMessage `json:"paths"`
}

func containsOperations(document, expected []byte) bool {
	var got, want operations
	if json.Unmarshal(document, &got) != nil || json.Unmarshal(expected, &want) != nil || !strings.HasPrefix(got.Version, "3.") {
		return false
	}
	for path, methods := range want.Paths {
		for verb := range methods {
			var operation map[string]json.RawMessage
			if json.Unmarshal(got.Paths[path][verb], &operation) != nil || len(operation) == 0 {
				return false
			}
		}
	}
	return true
}

func embeddedSpec(f *ast.File) []byte {
	for _, decl := range f.Decls {
		group, ok := decl.(*ast.GenDecl)
		if !ok || group.Tok != token.VAR {
			continue
		}
		for _, spec := range group.Specs {
			v := spec.(*ast.ValueSpec)
			if len(v.Names) != 1 || v.Names[0].Name != "openapiSpec" || len(v.Values) != 1 {
				continue
			}
			call, ok := v.Values[0].(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				continue
			}
			slice, ok := call.Fun.(*ast.ArrayType)
			if !ok || slice.Len != nil {
				continue
			}
			element, ok := slice.Elt.(*ast.Ident)
			if !ok || element.Name != "byte" {
				continue
			}
			if literal, ok := call.Args[0].(*ast.BasicLit); ok && literal.Kind == token.STRING {
				value, _ := strconv.Unquote(literal.Value)
				return []byte(value)
			}
		}
	}
	return nil
}

func sameJSON(a, b []byte) bool {
	if !json.Valid(a) || !json.Valid(b) {
		return false
	}
	decode := func(data []byte, dst *any) error {
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		return decoder.Decode(dst)
	}
	var left, right any
	return decode(a, &left) == nil && decode(b, &right) == nil && reflect.DeepEqual(left, right)
}
