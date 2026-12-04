package generator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go-boiletplate-made-easy/internal/config"
)

func saveManifest(t *testing.T, root string, m Manifest) {
	t.Helper()
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ManifestName), append(b, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestAgentContextMatrix(t *testing.T) {
	for _, framework := range []string{"stdlib", "fiber", "gin"} {
		for _, database := range []string{"none", "postgres"} {
			for mask := 0; mask < 8; mask++ {
				p := config.Project{Name: "agent-api", Module: "example.com/agent-api", HTTP: framework, Database: database, Redis: mask&1 != 0, Docker: mask&2 != 0, OpenAPI: mask&4 != 0}
				t.Run(fmt.Sprintf("%s/%s/%d", framework, database, mask), func(t *testing.T) {
					e := Engine{Version: "test"}
					root, err := e.New(context.Background(), t.TempDir(), p, false)
					if err != nil {
						t.Fatal(err)
					}
					assertAgentSelection(t, root, p)
					c, err := Context(root)
					if err != nil {
						t.Fatal(err)
					}
					if len(c.Resources) != 0 {
						t.Fatal("invented resources")
					}
					if c.Project.Module != p.Module || c.Project.HTTP != p.HTTP {
						t.Fatal(c.Project)
					}
					if (c.HTTPStatus == "preview") != (framework == "gin") {
						t.Fatal(c.HTTPStatus)
					}
					assertContextSchema(t, c)
					assertRouteInstructions(t, c, readText(t, root, "AGENTS.md"))
					r := testResource(database == "postgres")
					if !r.Persistent {
						r.Methods = []string{"GET", "POST"}
					}
					if err := e.Add(context.Background(), root, r, false); err != nil {
						t.Fatal(err)
					}
					assertAgentSelection(t, root, p)
					c, err = Context(root)
					if err != nil {
						t.Fatal(err)
					}
					if len(c.Resources) != 1 || c.Resources[0].Path != "internal/products/" || c.Resources[0].Route != "/api/v1/products" {
						t.Fatal(c.Resources)
					}
					if r.Persistent && !strings.Contains(c.Resources[0].Storage, "Repository") {
						t.Fatal(c.Resources)
					}
					if !strings.Contains(readText(t, root, "AGENTS.md"), "internal/products/") {
						t.Fatal("stale resource documentation")
					}
					assertContextSchema(t, c)
					m, err := Load(root)
					if err != nil {
						t.Fatal(err)
					}
					if m.Schema != 2 || m.OwnershipDefault != Application || len(m.Ownership) != len(m.Files)+1 {
						t.Fatal("incomplete ownership")
					}
					want := map[string]Ownership{"cmd/server/main.go": Managed, "internal/config/config.go": Managed, "internal/api/api.go": Managed, "internal/server/server.go": Shared, "internal/server/server_test.go": Managed, "internal/server/resources_gen.go": Shared, "internal/products/model.go": Application, "internal/products/service.go": Application, "internal/products/handler.go": Application, "AGENTS.md": Shared, "README.md": Shared, "go.mod": Shared, "Makefile": Shared, ManifestName: Managed}
					if r.Persistent {
						want["internal/products/repository.go"] = Application
						want["migrations/000002_products.up.sql"] = Application
						want["migrations/000001_notes.up.sql"] = Managed
						want["internal/database/database.go"] = Managed
					}
					if p.OpenAPI {
						want["openapi.json"] = Shared
						want["internal/server/openapi.go"] = Managed
					}
					if p.Redis {
						want["internal/cache/cache.go"] = Managed
					}
					if p.Docker {
						want["Dockerfile"] = Managed
						want["compose.yaml"] = Managed
					}
					for path, owner := range want {
						if m.Ownership[path] != owner || c.Ownership.Files[path].Classification != owner {
							t.Fatalf("%s ownership: %s", path, m.Ownership[path])
						}
					}
					for path, file := range m.Files {
						if digest([]byte(readText(t, root, path))) != file.SHA256 {
							t.Fatalf("hash mismatch %s", path)
						}
					}
					for _, format := range []string{"json", "text", "markdown"} {
						var a, b bytes.Buffer
						if err := WriteContext(&a, c, format); err != nil {
							t.Fatal(err)
						}
						next, err := Context(root)
						if err != nil {
							t.Fatal(err)
						}
						if err := WriteContext(&b, next, format); err != nil {
							t.Fatal(err)
						}
						if !bytes.Equal(a.Bytes(), b.Bytes()) {
							t.Fatalf("nondeterministic %s", format)
						}
						if !strings.Contains(a.String(), "go fmt ./...") || strings.Contains(a.String(), "gofmt -w .") {
							t.Fatalf("incorrect project formatting instruction in %s", format)
						}
					}
				})
			}
		}
	}
}

func readText(t *testing.T, root, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func assertAgentSelection(t *testing.T, root string, p config.Project) {
	t.Helper()
	b := readText(t, root, "AGENTS.md")
	for _, text := range []string{"GBME-generated", "context-schema: 1", "manifest-schema: 2", "HTTP: **" + p.HTTP + "**", "internal/config/config.go", "internal/server/resources_gen.go", "gbme context --format json", "go fmt ./...", "## 8. AI agent instructions", "Never silently remove"} {
		if !strings.Contains(b, text) {
			t.Fatalf("missing %q", text)
		}
	}
	if strings.Contains(b, "gofmt -w .") {
		t.Fatal("incorrect project formatting instruction in AGENTS.md")
	}
	for text, enabled := range map[string]bool{"internal/database/database.go": p.Database == "postgres", "DATABASE_URL": p.Database == "postgres", "internal/cache/cache.go": p.Redis, "REDIS_URL": p.Redis, "docker compose up": p.Docker, "compose.yaml": p.Docker, "internal/server/openapi.go": p.OpenAPI, "openapi.json": p.OpenAPI, "NewRepository(d.DB)": p.Database == "postgres"} {
		if strings.Contains(b, text) != enabled {
			t.Fatalf("incorrect selection documentation for %s (%t)", text, enabled)
		}
	}
	lines := strings.Count(b, "\n")
	if lines < 100 || lines > 175 {
		t.Fatalf("agent guide length: %d", lines)
	}
}

func TestManifestDeterministic(t *testing.T) {
	p := config.Project{Name: "deterministic", HTTP: "fiber", Database: "postgres", Redis: true, Docker: true, OpenAPI: true}
	p.Defaults()
	e := Engine{Version: "test"}
	a, err := e.compose(p, []config.Resource{testResource(true)})
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.compose(p, []config.Resource{testResource(true)})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a["AGENTS.md"].body, b["AGENTS.md"].body) {
		t.Fatal("nondeterministic AGENTS.md")
	}
	x, _ := json.Marshal(manifest(p, []config.Resource{testResource(true)}, "test", a))
	y, _ := json.Marshal(manifest(p, []config.Resource{testResource(true)}, "test", b))
	if !bytes.Equal(x, y) {
		t.Fatal("nondeterministic manifest")
	}
}

func TestLegacyContextAndUpgrade(t *testing.T) {
	// Dedicated schema 1 fixtures keep legacy compatibility covered even though
	// the checked-in examples are schema 2.
	for _, name := range []string{"minimal", "postgres-api", "toolbox"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			c, err := Context(legacyFixture(t, name))
			if err != nil {
				t.Fatal(err)
			}
			if c.ManifestSchema != 1 || len(c.Warnings) == 0 {
				t.Fatal("missing legacy status")
			}
			assertContextSchema(t, c)
			_ = root
		})
	}
	e := Engine{Version: "test"}
	root, err := e.New(context.Background(), t.TempDir(), config.Project{Name: "legacy"}, false)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	m.Schema = 1
	m.Ownership = nil
	m.OwnershipDefault = ""
	delete(m.Files, "AGENTS.md")
	if err := os.Remove(filepath.Join(root, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	saveManifest(t, root, m)
	before := readText(t, root, ManifestName)
	c, err := Context(root)
	if err != nil {
		t.Fatal(err)
	}
	if c.ManifestSchema != 1 || c.Ownership.Files["cmd/server/main.go"].Classification != Managed {
		t.Fatal(c)
	}
	if readText(t, root, ManifestName) != before {
		t.Fatal("read rewrote legacy manifest")
	}
	if err := e.Add(context.Background(), root, endpointResource(), false); err != nil {
		t.Fatal(err)
	}
	m, err = Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if m.Schema != 2 || m.Ownership["AGENTS.md"] != Shared {
		t.Fatal("legacy upgrade failed")
	}
	if _, err = Context(root); err != nil {
		t.Fatal(err)
	}
}

func TestContextUntrackedAndApplicationEdits(t *testing.T) {
	e := Engine{}
	root, err := e.New(context.Background(), t.TempDir(), config.Project{Name: "app"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Add(context.Background(), root, endpointResource(), false); err != nil {
		t.Fatal(err)
	}
	mod := readText(t, root, "go.mod")
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("// Application module\n"+mod), 0644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"personal.txt", "internal/custom/logic.go", "internal/products/service.go"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, path), []byte("application edit"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	c, err := Context(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"personal.txt", "internal/custom/logic.go", "internal/products/service.go"} {
		if c.Ownership.Files[path].Classification != Application {
			t.Fatal(path)
		}
	}
	serviceStatus := c.Ownership.Files["internal/products/service.go"].Modified
	if c.Ownership.Files["personal.txt"].Generated || c.Ownership.Files["personal.txt"].Modified != nil || serviceStatus == nil || !*serviceStatus {
		t.Fatal("incorrect file origin/status")
	}
	r := endpointResource()
	r.Name = "orders"
	if err = e.Add(context.Background(), root, r, false); err != nil {
		t.Fatal(err)
	}
	if readText(t, root, "internal/products/service.go") != "application edit" {
		t.Fatal("overwrote application file")
	}
}

func TestContextModificationStatus(t *testing.T) {
	root, err := (Engine{}).New(context.Background(), t.TempDir(), config.Project{Name: "status"}, false)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Files[ManifestName]; ok {
		t.Fatal("manifest has a self-hash")
	}
	original := readText(t, root, "internal/config/config.go")
	for _, changed := range []bool{false, true} {
		if changed {
			if err := os.WriteFile(filepath.Join(root, "internal/config/config.go"), []byte(original+"\n// application edit\n"), 0644); err != nil {
				t.Fatal(err)
			}
			// Change valid manifest bytes without adding any self-hash baseline.
			m.Generator = "updated"
			saveManifest(t, root, m)
		}
		c, err := Context(root)
		if err != nil {
			t.Fatal(err)
		}
		manifestFile := c.Ownership.Files[ManifestName]
		if manifestFile.Classification != Managed || !manifestFile.Generated || manifestFile.Modified != nil {
			t.Fatal("unverified manifest modification status")
		}
		status := c.Ownership.Files["internal/config/config.go"].Modified
		if status == nil || *status != changed {
			t.Fatalf("generated file status: got %v, expected %t", status, changed)
		}
		var out bytes.Buffer
		if err := WriteContext(&out, c, "json"); err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Ownership struct{ Files map[string]map[string]any }
		}
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if _, ok := doc.Ownership.Files[ManifestName]["modified"]; ok {
			t.Fatal("JSON reports a manifest status without a baseline")
		}
		if got := doc.Ownership.Files["internal/config/config.go"]["modified"]; got != changed {
			t.Fatalf("JSON status: got %v, expected %t", got, changed)
		}
		assertContextSchema(t, c)
		for _, format := range []string{"text", "markdown"} {
			out.Reset()
			if err := WriteContext(&out, c, format); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), ".gbme.json: managed (modification status unknown)") {
				t.Fatalf("missing unknown manifest status in %s", format)
			}
		}
	}
}

func TestFeatureCompositionDoesNotAssignOwnership(t *testing.T) {
	p := config.Project{Name: "composition", HTTP: "fiber", Database: "postgres", Redis: true, Docker: true, OpenAPI: true}
	root, err := (Engine{}).New(context.Background(), t.TempDir(), p, false)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"database", "redis", "openapi"} {
		found := false
		for _, path := range m.Features[name].SharedFiles {
			if path == "Dockerfile" {
				found = true
			}
		}
		if !found || m.Ownership["Dockerfile"] != Managed {
			t.Fatalf("%s composition lost managed Dockerfile", name)
		}
	}
	before := m.Ownership
	feature := m.Features["http"]
	feature.SharedFiles = append(feature.SharedFiles, "internal/api/api.go")
	m.Features["http"] = feature
	saveManifest(t, root, m)
	loaded, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, loaded.Ownership) {
		t.Fatal("composition metadata changed ownership")
	}
	c, err := Context(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"Dockerfile", "internal/api/api.go"} {
		if c.Ownership.Files[path].Classification != Managed {
			t.Fatalf("composition assigned shared ownership to %s", path)
		}
		for _, file := range c.SharedFiles {
			if file.Path == path {
				t.Fatalf("managed composition file in ownership-level shared workflows: %s", path)
			}
		}
	}
}

func TestContextDocumentationExamples(t *testing.T) {
	root := filepath.Join("..", "..", "docs")
	guide := readText(t, root, "agent-context-example.AGENTS.md")
	human := readText(t, root, "agent-context-example.txt")
	jsonOutput := readText(t, root, "agent-context-example.json")
	for name, output := range map[string]string{"AGENTS.md": guide, "text": human, "json": jsonOutput} {
		if !strings.Contains(output, "go fmt ./...") || strings.Contains(output, "gofmt -w .") {
			t.Fatalf("incorrect formatting instruction in documented %s example", name)
		}
	}
	var m Manifest
	if err := json.Unmarshal([]byte(readText(t, root, "agent-context-example.manifest.json")), &m); err != nil {
		t.Fatal(err)
	}
	var c ProjectContext
	if err := json.Unmarshal([]byte(jsonOutput), &c); err != nil {
		t.Fatal(err)
	}
	if m.Schema != 2 || c.Schema != 1 || c.ManifestSchema != 2 {
		t.Fatal("documented schema version drift")
	}
	assertContextSchema(t, c)
	assertRouteInstructions(t, c, guide)
	if !strings.Contains(human, routeWorkflow(m.Project)) {
		t.Fatal("documented human route guidance differs")
	}
	if c.Ownership.Files[ManifestName].Modified != nil {
		t.Fatal("documented manifest status lacks a baseline")
	}
	if digest([]byte(guide)) != m.Files["AGENTS.md"].SHA256 {
		t.Fatal("documented guide hash mismatch")
	}
	if _, ok := m.Files[ManifestName]; ok {
		t.Fatal("documented manifest has a self-hash")
	}
	files, err := (Engine{Version: m.Generator}).compose(m.Project, m.Resources)
	if err != nil {
		t.Fatal(err)
	}
	if guide != string(files["AGENTS.md"].body) {
		t.Fatal("documented guide is stale")
	}
	// Documented shared files only cover paths present on disk and classified
	// shared. Optional artifacts stay truthful per project selection.
	byPath := map[string]ContextFile{}
	for path, file := range c.Ownership.Files {
		byPath[path] = file
	}
	if _, ok := byPath["go.mod"]; !ok || byPath["go.mod"].Classification != Shared {
		t.Fatal("documented project lost shared go.mod")
	}
	if sum, ok := byPath["go.sum"]; m.Project.Redis || m.Project.Database == "postgres" {
		if !ok || sum.Classification != Shared {
			t.Fatal("dependency project lost shared go.sum")
		}
	} else if _, ok := byPath["go.sum"]; ok {
		t.Fatal("dependency-free project documented absent go.sum")
	}
	// Every shared file the guide's protected-files section lists must be a
	// file context classifies shared in this project selection.
	for _, file := range c.SharedFiles {
		if byPath[file.Path].Classification != Shared {
			t.Fatalf("documented shared workflow references non-shared %s", file.Path)
		}
		if !strings.Contains(guide, file.Path) {
			t.Fatalf("guide missing documented shared file %s", file.Path)
		}
	}
	for path, owner := range m.Ownership {
		if c.Ownership.Files[path].Classification != owner {
			t.Fatalf("documented ownership drift for %s", path)
		}
	}
}

func assertRouteInstructions(t *testing.T, c ProjectContext, guide string) {
	t.Helper()
	routeWorkflow := ""
	for _, point := range c.ExtensionPoints {
		if point.Name == "routes" {
			routeWorkflow = point.Workflow
		}
	}
	sharedWorkflow := ""
	for _, file := range c.SharedFiles {
		if file.Path == "internal/server/server.go" {
			sharedWorkflow = file.Workflow
		}
	}
	if routeWorkflow == "" || routeWorkflow != sharedWorkflow || !strings.Contains(guide, routeWorkflow) {
		t.Fatal("route instructions differ between AGENTS, extension points and shared files")
	}
	for _, text := range []string{"application-owned packages", "minimal integration edit", "inside New", "before the catch-all", "existing middleware", "health/readiness routes", "generated resource registration", "catch-all behavior", "not an independent plugin or hook system"} {
		if !strings.Contains(routeWorkflow, text) {
			t.Fatalf("missing route instruction %q", text)
		}
	}
	for _, format := range []string{"text", "markdown", "json"} {
		var out bytes.Buffer
		if err := WriteContext(&out, c, format); err != nil {
			t.Fatal(err)
		}
		if format == "json" {
			var decoded ProjectContext
			if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, point := range decoded.ExtensionPoints {
				if point.Name == "routes" && point.Workflow == routeWorkflow {
					found = true
				}
			}
			if !found {
				t.Fatal("JSON route workflow differs")
			}
		} else if !strings.Contains(out.String(), routeWorkflow) {
			t.Fatalf("route instructions differ in %s", format)
		}
	}
}

func TestLegacyUntrackedGuideIsProtected(t *testing.T) {
	e := Engine{}
	root, err := e.New(context.Background(), t.TempDir(), config.Project{Name: "legacy"}, false)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	m.Schema = 1
	m.Ownership = nil
	m.OwnershipDefault = ""
	delete(m.Files, "AGENTS.md")
	saveManifest(t, root, m)
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("application instructions"), 0644); err != nil {
		t.Fatal(err)
	}
	before := readText(t, root, ManifestName)
	if err := e.Add(context.Background(), root, endpointResource(), false); err == nil {
		t.Fatal("overwrote untracked guide")
	}
	if readText(t, root, "AGENTS.md") != "application instructions" || readText(t, root, ManifestName) != before {
		t.Fatal("changed legacy project")
	}
	assertNoResource(t, root)
}

// legacyFixture copies a checked-in schema 1 manifest and its on-disk file tree
// into a temporary directory without the guide (never generated in schema 1).
func legacyFixture(t *testing.T, name string) string {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join("testdata", "legacy-"+name)
	err := filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		dest := filepath.Join(root, rel)
		if entry.IsDir() {
			return os.MkdirAll(dest, 0755)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dest, body, 0644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// TestLegacyContextDiscoversUntrackedFiles covers schema 1 projects created
// without --verify, where go.mod/go.sum exist on disk but have no recorded
// hash baseline in the manifest files registry.
func TestLegacyContextDiscoversUntrackedFiles(t *testing.T) {
	for _, name := range []string{"minimal", "postgres-api", "toolbox"} {
		t.Run(name, func(t *testing.T) {
			root := legacyFixture(t, name)
			// Remove baselines for go.mod/go.sum, modelling legacy projects
			// created without --verify, and assert context recovers the
			// shared classification without inventing hashes or features.
			m, err := Load(root)
			if err != nil {
				t.Fatal(err)
			}
			// Model the no-verify legacy shape: go.mod/go.sum have no
			// recorded hash baseline. Their inferred shared classification
			// is not retained, so discovery reports them as untracked.
			for _, path := range []string{"go.mod", "go.sum"} {
				delete(m.Files, path)
				delete(m.Ownership, path)
			}
			saveManifest(t, root, m)
			c, err := Context(root)
			if err != nil {
				t.Fatal(err)
			}
			// Discovered untracked files use the application default...
			if c.Ownership.Files["go.mod"].Classification != Application || c.Ownership.Files["go.mod"].Generated || c.Ownership.Files["go.mod"].Modified != nil || c.Ownership.Files["go.mod"].Feature != "" {
				t.Fatalf("go.mod reported %+v; want application untracked without status", c.Ownership.Files["go.mod"])
			}
			if c.Ownership.Default != Application {
				t.Fatal("untracked files must default to application")
			}
			sum := c.Ownership.Files["go.sum"]
			switch {
			case name == "minimal" && !exists(root, "go.sum"):
				// stdlib minimal has no dependencies and no go.sum on disk;
				// discovery must not invent it.
				if _, ok := c.Ownership.Files["go.sum"]; ok {
					t.Fatal("invented absent go.sum record")
				}
			default:
				if sum.Classification != Application || sum.Generated || sum.Modified != nil || sum.Feature != "" {
					t.Fatalf("go.sum reported %+v; want application untracked without status", sum)
				}
			}
			// The manifest itself stays managed without a fabricated status.
			if c.Ownership.Files[ManifestName].Classification != Managed || c.Ownership.Files[ManifestName].Modified != nil {
				t.Fatal("legacy manifest status drifted")
			}
			// Reading must not have rewritten the legacy manifest.
			loaded, err := Load(root)
			if err != nil || loaded.Schema != 1 {
				t.Fatalf("legacy manifest mutated: %v", err)
			}
			// The in-memory inference still reports the complete taxonomy.
			if loaded.OwnershipDefault != Application || len(loaded.Ownership) != len(loaded.Files)+1 {
				t.Fatal("inferred legacy ownership incomplete")
			}
			assertContextSchema(t, c)
		})
	}
}

func exists(root, name string) bool {
	_, err := os.Stat(filepath.Join(root, name))
	return err == nil
}

func TestContextErrors(t *testing.T) {
	cases := []struct {
		name, want string
		edit       func(*testing.T, string, *Manifest)
	}{
		{"missing_manifest", "not a gbme project", func(t *testing.T, root string, m *Manifest) { os.Remove(filepath.Join(root, ManifestName)) }},
		{"invalid_json", "invalid .gbme.json", func(t *testing.T, root string, m *Manifest) {
			os.WriteFile(filepath.Join(root, ManifestName), []byte("{"), 0644)
		}},
		{"unsupported", "unsupported manifest schema", func(t *testing.T, root string, m *Manifest) { m.Schema = 99; saveManifest(t, root, *m) }},
		{"missing_file", "generated file", func(t *testing.T, root string, m *Manifest) { os.Remove(filepath.Join(root, "internal/api/api.go")) }},
		{"missing_metadata", "file metadata", func(t *testing.T, root string, m *Manifest) {
			delete(m.Files, "internal/api/api.go")
			delete(m.Ownership, "internal/api/api.go")
			saveManifest(t, root, *m)
		}},
		{"unclassified", "unclassified", func(t *testing.T, root string, m *Manifest) {
			delete(m.Ownership, "internal/api/api.go")
			saveManifest(t, root, *m)
		}},
		{"wrong_class", "inconsistent ownership", func(t *testing.T, root string, m *Manifest) {
			m.Ownership["internal/api/api.go"] = Application
			saveManifest(t, root, *m)
		}},
		{"unknown_class", "inconsistent ownership", func(t *testing.T, root string, m *Manifest) {
			m.Ownership["AGENTS.md"] = "unknown"
			saveManifest(t, root, *m)
		}},
		{"extra_class", "untracked file", func(t *testing.T, root string, m *Manifest) {
			m.Ownership["unknown.txt"] = Application
			m.Schema = ManifestSchema
			saveManifest(t, root, *m)
		}},
		{"unknown_feature", "unknown feature owner", func(t *testing.T, root string, m *Manifest) {
			f := m.Files["go.mod"]
			f.Feature = "unknown"
			m.Files["go.mod"] = f
			saveManifest(t, root, *m)
		}},
		{"missing_feature", "inconsistent manifest features", func(t *testing.T, root string, m *Manifest) {
			m.Features["redis"] = Feature{}
			saveManifest(t, root, *m)
		}},
		{"invalid_hash", "ownership hash", func(t *testing.T, root string, m *Manifest) {
			f := m.Files["go.mod"]
			f.SHA256 = "broken"
			m.Files["go.mod"] = f
			saveManifest(t, root, *m)
		}},
		{"module_mismatch", "module does not match", func(t *testing.T, root string, m *Manifest) {
			os.WriteFile(filepath.Join(root, "go.mod"), []byte("module changed\n"), 0644)
		}},
		{"symlink", "symlink", func(t *testing.T, root string, m *Manifest) {
			path := filepath.Join(root, "internal/api/api.go")
			os.Rename(path, path+".original")
			if err := os.Symlink(path+".original", path); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, err := (Engine{}).New(context.Background(), t.TempDir(), config.Project{Name: "broken"}, false)
			if err != nil {
				t.Fatal(err)
			}
			m, err := Load(root)
			if err != nil {
				t.Fatal(err)
			}
			tc.edit(t, root, &m)
			if _, err := Context(root); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("wanted %q got %v", tc.want, err)
			}
		})
	}
}

func TestAddProtectsAgentGuide(t *testing.T) {
	for _, during := range []bool{false, true} {
		t.Run(fmt.Sprint(during), func(t *testing.T) {
			e, root, originals := openAPIProject(t)
			originals["AGENTS.md"] = []byte(readText(t, root, "AGENTS.md"))
			if during {
				t.Setenv("GBME_MUTATE_PATH", filepath.Join(root, "AGENTS.md"))
				fakeGo(t, "printf '// agent edit\\n' >> \"$GBME_MUTATE_PATH\"")
			} else {
				if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("agent edit"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if err := e.Add(context.Background(), root, endpointResource(), during); err == nil {
				t.Fatal("overwrote guide")
			}
			for path, body := range originals {
				if path != "AGENTS.md" && readText(t, root, path) != string(body) {
					t.Fatalf("partial update %s", path)
				}
			}
			if !strings.Contains(readText(t, root, "AGENTS.md"), "agent edit") {
				t.Fatal("lost guide edit")
			}
			assertNoResource(t, root)
		})
	}
}

// TestManifestBaselinesOnlyForGeneratedFiles is the regression guard that
// modified: false is never reported without a verifiable baseline hash.
func TestManifestBaselinesOnlyForGeneratedFiles(t *testing.T) {
	parent := t.TempDir()
	e := Engine{Version: "test"}
	root, err := e.New(context.Background(), parent, config.Project{Name: "baseline"}, false)
	if err != nil {
		t.Fatal(err)
	}
	// No --verify, so no go.sum baseline exists. The file may or may not be
	// present on disk; neither shape may invent a modification status.
	for _, path := range []string{"notes.txt", "internal/custom/logic.go"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, path), []byte("application content"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	c, err := Context(root)
	if err != nil {
		t.Fatal(err)
	}
	for path, wantKnown := range map[string]bool{
		ManifestName:                       false,
		"notes.txt":                        false,
		"internal/custom/logic.go":         false,
		"internal/config/config.go":        true,
		"internal/server/resources_gen.go": true,
	} {
		file, ok := c.Ownership.Files[path]
		if !ok {
			t.Fatalf("missing ownership record for %s", path)
		}
		switch {
		case wantKnown && (file.Modified == nil || !file.Generated):
			t.Fatalf("%s must carry a verifiable generated baseline", path)
		case !wantKnown && file.Modified != nil:
			t.Fatalf("%s reports a modified status without a recorded hash baseline", path)
		}
	}
	if sum, ok := c.Ownership.Files["go.sum"]; ok && sum.Modified != nil {
		t.Fatal("go.sum reports a modified status without a recorded hash baseline")
	}
	var out bytes.Buffer
	if err := WriteContext(&out, c, "json"); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Ownership struct{ Files map[string]map[string]any }
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	for path, wantKnown := range map[string]bool{
		ManifestName:                       false,
		"notes.txt":                        false,
		"internal/config/config.go":        true,
		"internal/server/resources_gen.go": true,
	} {
		entry, ok := doc.Ownership.Files[path]
		if !ok {
			t.Fatalf("JSON missing %s", path)
		}
		if _, has := entry["modified"]; has != wantKnown {
			t.Fatalf("JSON %s modified presence %t, want %t", path, has, wantKnown)
		}
	}
	if entry, ok := doc.Ownership.Files["go.sum"]; ok {
		if _, has := entry["modified"]; has {
			t.Fatal("JSON go.sum modified presence without baseline")
		}
	}
	// The manifest stays managed; without a self-hash baseline it must not
	// claim a verified modification status.
	if c.Ownership.Files[ManifestName].Classification != Managed || c.Ownership.Files[ManifestName].Modified != nil {
		t.Fatalf("manifest record drifted: %+v", c.Ownership.Files[ManifestName])
	}
	assertContextSchema(t, c)
}

// Validate outputs against the checked-in JSON Schema contract using its small
// subset of draft 2020-12: refs, objects, arrays, scalar types, enum and const.
func assertContextSchema(t *testing.T, c ProjectContext) {
	t.Helper()
	var schema map[string]any
	if err := json.Unmarshal([]byte(readText(t, "../..", "docs/context.schema.json")), &schema); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var value any
	if err := json.Unmarshal(b, &value); err != nil {
		t.Fatal(err)
	}
	validateSchemaValue(t, schema, schema, value, "context")
}

func validateSchemaValue(t *testing.T, root, s map[string]any, v any, path string) {
	t.Helper()
	if ref, ok := s["$ref"].(string); ok {
		validateSchemaValue(t, root, root["$defs"].(map[string]any)[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any), v, path)
		return
	}
	if want, ok := s["const"]; ok && !reflect.DeepEqual(want, v) {
		t.Fatalf("%s: const %v got %v", path, want, v)
	}
	if values, ok := s["enum"].([]any); ok {
		found := false
		for _, x := range values {
			if reflect.DeepEqual(x, v) {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s: value outside enum: %v", path, v)
		}
	}
	switch s["type"] {
	case "object":
		o, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("%s: expected object", path)
		}
		if required, ok := s["required"].([]any); ok {
			for _, key := range required {
				if _, ok := o[key.(string)]; !ok {
					t.Fatalf("%s: missing %s", path, key)
				}
			}
		}
		props, _ := s["properties"].(map[string]any)
		for key, value := range o {
			prop, ok := props[key].(map[string]any)
			if !ok {
				if s["additionalProperties"] == false {
					t.Fatalf("%s: unexpected property %s", path, key)
				}
				prop, ok = s["additionalProperties"].(map[string]any)
			}
			if ok {
				validateSchemaValue(t, root, prop, value, path+"."+key)
			}
		}
	case "array":
		a, ok := v.([]any)
		if !ok {
			t.Fatalf("%s: expected array", path)
		}
		for i, item := range a {
			validateSchemaValue(t, root, s["items"].(map[string]any), item, fmt.Sprintf("%s[%d]", path, i))
		}
	case "string":
		if _, ok := v.(string); !ok {
			t.Fatalf("%s: expected string", path)
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			t.Fatalf("%s: expected boolean", path)
		}
	case "integer":
		n, ok := v.(float64)
		if !ok || n != float64(int64(n)) {
			t.Fatalf("%s: expected integer", path)
		}
		if minimum, ok := s["minimum"].(float64); ok && n < minimum {
			t.Fatalf("%s: below minimum", path)
		}
	}
}
