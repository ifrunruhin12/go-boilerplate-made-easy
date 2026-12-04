package verifier

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"

	"go-boiletplate-made-easy/internal/generator"
)

const serverPath = "internal/server/server.go"

var (
	featureComposition = checkSpec{"features.composition", "features", "Feature composition"}
	moduleCheck        = checkSpec{"architecture.module", "architecture", "Go module identity"}
	registryCheck      = checkSpec{"resources.registration", "resources", "Generated resource registry"}
	routeHookCheck     = checkSpec{"architecture.route_hook", "architecture", "Resource wiring in the server"}
	migrationCheck     = checkSpec{"resources.migrations", "resources", "Resource migration versions"}
	openAPICheck       = checkSpec{"features.openapi", "features", "OpenAPI document and resource operations"}
)

func checkFeatures(m generator.Manifest) Check {
	expected := generator.ExpectedFeatures(m.Project, m.Resources)
	failure := func(message string, paths []string) Check {
		return featureComposition.result(Failed, message, paths,
			"Restore feature metadata that matches the selected project options and resources.")
	}
	if len(m.Features) != len(expected) {
		return failure("Manifest feature entries disagree with project selections or declared resources.", nil)
	}
	for name, want := range expected {
		got, ok := m.Features[name]
		if !ok || !sameEntries(got.Requires, want.Requires) || !sameEntries(got.Dependencies, want.Dependencies) {
			return failure("Manifest feature selections, dependencies, or requirements disagree with the generator registry.", nil)
		}
	}
	var invalid bool
	var paths []string
	for name, got := range m.Features {
		if m.Schema != 1 && !sameEntries(got.SharedFiles, expected[name].SharedFiles) {
			invalid = true
		}
		for _, path := range got.SharedFiles {
			if !generator.ValidProjectPath(path) || path == generator.ManifestName {
				invalid = true
				continue
			}
			if _, tracked := m.Files[path]; !tracked && !(m.Schema == 1 && (path == "go.mod" || path == "go.sum")) {
				invalid = true
				paths = append(paths, path)
			}
		}
	}
	if invalid {
		return failure("Manifest feature composition paths are invalid or inconsistent.", paths)
	}
	return featureComposition.result(Passed, "Feature selections, dependencies, and composition references are consistent.", nil, "")
}

func sameEntries(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

func checkArchitecture(root *os.Root, m generator.Manifest, result *Result) {
	mod, err := readProjectFile(root, "go.mod")
	switch {
	case err != nil:
		result.add(moduleCheck.result(Skipped, "Requires a readable go.mod.", nil, ""))
	case generator.ModulePath(mod) != m.Project.Module:
		result.add(moduleCheck.result(Failed, "The go.mod module directive disagrees with the manifest.", []string{"go.mod"},
			"Reconcile the module path and generated imports with the manifest."))
	default:
		result.add(moduleCheck.result(Passed, "The go.mod module directive matches the manifest.", nil, ""))
	}
	result.add(checkRegistry(root, m))
	result.add(checkRouteHook(root, len(m.Resources) > 0))
	result.add(checkMigrations(m))
	result.add(checkOpenAPI(root, m))
}

func parseProjectGo(root *os.Root, path string) (*ast.File, error) {
	body, err := readProjectFile(root, path)
	if err != nil {
		return nil, err
	}
	return parser.ParseFile(token.NewFileSet(), path, body, parser.SkipObjectResolution)
}

func checkRegistry(root *os.Root, m generator.Manifest) Check {
	path := generator.ResourceRegistryPath
	files := []string{path}
	f, err := parseProjectGo(root, path)
	if err != nil {
		if _, fileErr := fileInfo(root, path); fileErr != nil {
			return registryCheck.result(Skipped, "Requires the generated resource registry file.", nil, "")
		}
		return registryCheck.result(Failed, "The generated resource registry could not be parsed as Go.", files,
			"Restore the generated resource registry.")
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "registerResources" || fn.Recv != nil || fn.Body == nil {
			continue
		}
		if f.Name.Name != "server" {
			break
		}
		complete, generated := registersResources(f, fn, m)
		if complete {
			return registryCheck.result(Passed, "The generated registry wires all declared resources.", nil, "")
		}
		if !generated {
			return registryCheck.result(Warning, "Customized registry wiring could not be confirmed for all declared resources.", files,
				"Review the customized wiring and run the Go checks.")
		}
		break
	}
	return registryCheck.result(Failed, "The generated registry lacks a registration function or generated wiring for a declared resource.", files,
		"Review resource declarations and restore the corresponding generated registry wiring.")
}

// registersResources recognizes the generator's direct Handler.Register calls.
// Other statements may delegate wiring, which prevents a definitive absence check.
func registersResources(f *ast.File, fn *ast.FuncDecl, m generator.Manifest) (complete, generated bool) {
	imports := map[string]string{}
	for _, spec := range f.Imports {
		path, _ := strconv.Unquote(spec.Path.Value)
		name := ""
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[path] = name
	}
	generated = true
	registered := map[string]bool{}
	for _, stmt := range fn.Body.List {
		if pkg := registrationPackage(stmt); pkg != "" {
			registered[pkg] = true
		} else if _, returns := stmt.(*ast.ReturnStmt); !returns {
			generated = false
		}
	}
	for _, resource := range m.Resources {
		name, ok := imports[m.Project.Module+"/internal/"+resource.Name]
		if name == "" {
			name = resource.Name
		}
		if !ok || !registered[name] {
			return false, generated
		}
	}
	return true, generated
}

func registrationPackage(stmt ast.Stmt) string {
	expr, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return ""
	}
	register, ok := callSelector(expr.X, "Register")
	if !ok {
		return ""
	}
	constructor, ok := callSelector(register.X, "NewHandler")
	if !ok {
		return ""
	}
	if pkg, ok := constructor.X.(*ast.Ident); ok {
		return pkg.Name
	}
	return ""
}

func callSelector(expr ast.Expr, name string) (*ast.SelectorExpr, bool) {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return nil, false
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	return selector, ok && selector.Sel.Name == name
}

func checkRouteHook(root *os.Root, hasResources bool) Check {
	if !hasResources {
		return routeHookCheck.result(Skipped, "No resources are declared.", nil, "")
	}
	f, err := parseProjectGo(root, serverPath)
	if err != nil {
		return routeHookCheck.result(Skipped, "Requires readable, parseable server integration code.", nil, "")
	}
	found := false
	ast.Inspect(f, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			if ident, ok := call.Fun.(*ast.Ident); ok && ident.Name == "registerResources" {
				found = true
			}
		}
		return !found
	})
	if found {
		return routeHookCheck.result(Passed, "The shared server calls the generated resource registry.", nil, "")
	}
	return routeHookCheck.result(Warning, "The shared server has no direct call to the generated resource registry.",
		[]string{serverPath}, "Review the project's resource wiring if registration has moved.")
}

func checkMigrations(m generator.Manifest) Check {
	versions := map[int]bool{1: true} // Migration 1 is the PostgreSQL notes example.
	if m.Project.Database == "none" {
		return migrationCheck.result(Skipped, "No generated database migrations are applicable.", nil, "")
	}
	for index, resource := range m.Resources {
		if !resource.Persistent {
			continue
		}
		version := generator.ResourceMigrationVersion(resource, index)
		if versions[version] {
			return migrationCheck.result(Failed, "A resource migration reuses a generated migration version.", []string{generator.ManifestName},
				"Reconcile resource migration versions with the reserved initial migration and other generated resources.")
		}
		versions[version] = true
	}
	return migrationCheck.result(Passed, "Generated resource migration versions are unique.", nil, "")
}
