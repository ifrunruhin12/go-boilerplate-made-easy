package verifier

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go-boiletplate-made-easy/internal/config"
	"go-boiletplate-made-easy/internal/generator"
)

func TestVerificationMatrix(t *testing.T) {
	for _, http := range config.HTTPChoices() {
		for _, db := range config.DatabaseChoices() {
			for mask := 0; mask < 8; mask++ {
				project := config.Project{Name: "matrix", HTTP: http.Value, Database: db.Value, Redis: mask&1 != 0, Docker: mask&2 != 0, OpenAPI: mask&4 != 0}
				t.Run(fmt.Sprintf("%s/%s/%d", http.Value, db.Value, mask), func(t *testing.T) {
					root := generate(t, project)
					requireClean(t, Verify(t.Context(), root, Options{Strict: true}))
					addResource(t, root, "items", db.Value == "postgres")
					requireClean(t, Verify(t.Context(), root, Options{Strict: true}))
				})
			}
		}
	}
}

func TestManifestFailures(t *testing.T) {
	cases := []struct {
		name, id, reason string
		change           func(t *testing.T, root string)
	}{
		{"missing", "manifest.valid", "manifest_missing", func(t *testing.T, root string) { removeFile(t, root, generator.ManifestName) }},
		{"malformed", "manifest.valid", "invalid_manifest", func(t *testing.T, root string) { writeFile(t, root, generator.ManifestName, "{") }},
		{"unsupported", "manifest.valid", "unsupported_schema", func(t *testing.T, root string) {
			writeFile(t, root, generator.ManifestName, `{"schema":99,"future_field":true}`)
		}},
		{"missing schema", "manifest.valid", "invalid_manifest", func(t *testing.T, root string) { writeFile(t, root, generator.ManifestName, `{}`) }},
		{"zero schema", "manifest.valid", "unsupported_schema", func(t *testing.T, root string) { writeFile(t, root, generator.ManifestName, `{"schema":0}`) }},
		{"required project field", "manifest.valid", "invalid_manifest", manifestChange(func(m *generator.Manifest) { m.Project.Module = "" })},
		{"invalid feature choice", "manifest.valid", "invalid_manifest", manifestChange(func(m *generator.Manifest) { m.Project.HTTP = "unsupported" })},
		{"invalid resource", "manifest.valid", "invalid_manifest", manifestChange(func(m *generator.Manifest) { m.Resources = []config.Resource{{Name: "invalid"}} })},
		{"invalid hash", "manifest.valid", "invalid_manifest", manifestChange(func(m *generator.Manifest) {
			m.Files["go.mod"] = generator.OwnedFile{Feature: "core", SHA256: "bad"}
		})},
		{"invalid ownership", "ownership.valid", "", manifestChange(func(m *generator.Manifest) { m.Ownership["go.mod"] = generator.Managed })},
		{"missing ownership", "ownership.valid", "", manifestChange(func(m *generator.Manifest) { delete(m.Ownership, "go.mod") })},
		{"traversal", "manifest.valid", "invalid_manifest", manifestChange(func(m *generator.Manifest) { m.Files["../outside"] = m.Files["go.mod"] })},
		{"absolute", "manifest.valid", "invalid_manifest", manifestChange(func(m *generator.Manifest) { m.Files["/outside"] = m.Files["go.mod"] })},
		{"drive qualified", "manifest.valid", "invalid_manifest", manifestChange(func(m *generator.Manifest) { m.Files["C:/outside"] = m.Files["go.mod"] })},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := generate(t, config.Project{})
			tc.change(t, root)
			result := Verify(t.Context(), root, Options{Go: true})
			check := requireStatus(t, result, tc.id, Failed)
			if tc.reason != "" && (check.Metadata == nil || check.Metadata.Reason != tc.reason) {
				t.Fatalf("expected %q, got %+v", tc.reason, check)
			}
			requireStatus(t, result, "go.test", Skipped)
			requireStatus(t, result, "generated_files.required", Skipped)
			assertResultSchema(t, result)
		})
	}
}

func TestOwnershipAndReadOnly(t *testing.T) {
	root := generate(t, config.Project{})
	addResource(t, root, "items", false)
	requireClean(t, Verify(t.Context(), root, Options{}))

	writeFile(t, root, "notes.go", "package application\n")
	addComment(t, root, "internal/api/api.go")
	addComment(t, root, "internal/server/server.go")
	addComment(t, root, "internal/items/handler.go")
	writeFile(t, root, "AGENTS.md", "Customized guide\n")
	removeFile(t, root, "internal/items/service_test.go")
	manifest := readFile(t, root, generator.ManifestName)
	before := snapshot(t, root)

	result := Verify(t.Context(), root, Options{})
	if !result.Successful() || result.Summary.Warnings != 2 {
		t.Fatalf("unexpected result %+v", result)
	}
	requireFiles(t, requireStatus(t, result, "generated_files.modified_managed", Warning), "internal/api/api.go")
	requireFiles(t, requireStatus(t, result, "generated_files.modified_shared", Warning), "AGENTS.md", "internal/server/server.go")
	assertResultSchema(t, result)

	strict := Verify(t.Context(), root, Options{Strict: true})
	if strict.Successful() || strict.Summary != result.Summary {
		t.Fatalf("strict changed findings or succeeded: %+v", strict)
	}

	next := Verify(t.Context(), root, Options{})
	for _, write := range []func(io.Writer, Result) error{WriteJSON, WriteText} {
		var a, b bytes.Buffer
		if err := write(&a, result); err != nil {
			t.Fatal(err)
		}
		if err := write(&b, next); err != nil {
			t.Fatal(err)
		}
		if a.String() != b.String() || strings.Contains(a.String(), root) {
			t.Fatalf("unstable or machine-specific output: %s", a.String())
		}
	}
	if readFile(t, root, generator.ManifestName) != manifest {
		t.Fatal("verification changed the original manifest bytes")
	}
	assertSnapshot(t, root, before)
}

func TestLegacyProjects(t *testing.T) {
	for _, fixture := range []string{"legacy-minimal", "legacy-postgres-api", "legacy-toolbox"} {
		t.Run(fixture, func(t *testing.T) {
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS(filepath.Join("..", "generator", "testdata", fixture))); err != nil {
				t.Fatal(err)
			}
			manifestChange(func(m *generator.Manifest) {
				if m.Resources[0].Persistent {
					m.Resources[0].MigrationVersion = 0
				}
				delete(m.Files, "go.mod")
				delete(m.Files, "go.sum")
			})(t, root)
			writeFile(t, root, "custom.txt", "application contents\n")
			writeFile(t, root, "AGENTS.md", "untracked historical guide\n")
			before := snapshot(t, root)
			result := Verify(t.Context(), root, Options{Strict: true})
			requireClean(t, result)
			manifest := requireStatus(t, result, "manifest.valid", Passed)
			if manifest.Metadata.ManifestSchema != 1 {
				t.Fatalf("expected a legacy manifest: %+v", manifest)
			}
			requireStatus(t, result, "ownership.valid", Skipped)
			paths := []string{"AGENTS.md", "custom.txt", "go.mod"}
			if _, err := os.Stat(filepath.Join(root, "go.sum")); err == nil {
				paths = append(paths, "go.sum")
			}
			requireFiles(t, requireStatus(t, result, "generated_files.untracked", Passed), paths...)
			assertSnapshot(t, root, before)
		})
	}
}

func TestRequiredArtifacts(t *testing.T) {
	for _, path := range []string{
		"cmd/server/main.go", "internal/config/config.go", "internal/server/resources_gen.go",
		"Dockerfile", "compose.yaml", "internal/database/database.go", "internal/cache/cache.go",
		"openapi.json", "internal/server/openapi.go", "internal/items/handler.go", "internal/items/repository.go",
		"migrations/000002_items.up.sql",
	} {
		t.Run(path, func(t *testing.T) {
			root := generate(t, config.Project{Database: "postgres", Redis: true, Docker: true, OpenAPI: true})
			addResource(t, root, "items", true)
			removeFile(t, root, path)
			result := Verify(t.Context(), root, Options{})
			requireFiles(t, requireStatus(t, result, "generated_files.required", Failed), path)
			if result.Successful() {
				t.Fatal("missing required artifact did not fail verification")
			}
		})
	}
}

func TestFeatureAndArchitectureInconsistencies(t *testing.T) {
	t.Run("disabled artifacts", func(t *testing.T) {
		root := generate(t, config.Project{})
		writeFile(t, root, "Dockerfile", "application-supplied Dockerfile\n")
		requireClean(t, Verify(t.Context(), root, Options{Strict: true}))
		manifestChange(func(m *generator.Manifest) {
			m.Files["Dockerfile"] = m.Files["cmd/server/main.go"]
			m.Ownership["Dockerfile"] = generator.Managed
		})(t, root)
		requireFiles(t, requireStatus(t, Verify(t.Context(), root, Options{}), "generated_files.metadata", Failed), "Dockerfile")
	})
	t.Run("feature dependencies and composition", func(t *testing.T) {
		for _, change := range []func(*generator.Manifest){
			func(m *generator.Manifest) { m.Features["redis"] = generator.Feature{Requires: []string{"database"}} },
			func(m *generator.Manifest) {
				feature := m.Features["redis"]
				feature.SharedFiles = append(feature.SharedFiles, "../outside")
				m.Features["redis"] = feature
			},
			func(m *generator.Manifest) { delete(m.Features, "redis") },
		} {
			root := generate(t, config.Project{Redis: true})
			manifestChange(change)(t, root)
			result := Verify(t.Context(), root, Options{})
			if result.Successful() {
				t.Fatal("inconsistent feature metadata succeeded")
			}
		}
	})
	t.Run("required tracking lost", func(t *testing.T) {
		root := generate(t, config.Project{})
		manifestChange(func(m *generator.Manifest) {
			delete(m.Files, "cmd/server/main.go")
			delete(m.Ownership, "cmd/server/main.go")
		})(t, root)
		requireFiles(t, requireStatus(t, Verify(t.Context(), root, Options{}), "generated_files.metadata", Failed), "cmd/server/main.go")
	})
	t.Run("shared support missing", func(t *testing.T) {
		root := generate(t, config.Project{})
		removeFile(t, root, "README.md")
		result := Verify(t.Context(), root, Options{})
		requireFiles(t, requireStatus(t, result, "generated_files.missing_shared", Warning), "README.md")
		requireStatus(t, result, "generated_files.required", Passed)
	})
	t.Run("module changed", func(t *testing.T) {
		root := generate(t, config.Project{})
		writeFile(t, root, "go.mod", "module example.com/changed\n")
		requireStatus(t, Verify(t.Context(), root, Options{}), "architecture.module", Failed)
	})
	t.Run("registry removed", func(t *testing.T) {
		root := generate(t, config.Project{})
		empty := readFile(t, root, generator.ResourceRegistryPath)
		addResource(t, root, "items", false)
		writeFile(t, root, generator.ResourceRegistryPath, empty)
		requireStatus(t, Verify(t.Context(), root, Options{}), "resources.registration", Failed)
	})
	t.Run("custom wiring", func(t *testing.T) {
		root := generate(t, config.Project{})
		addResource(t, root, "items", false)
		body := readFile(t, root, generator.ResourceRegistryPath)
		body = strings.Replace(body, "res_items.NewHandler(", "handler := res_items.NewHandler(", 1)
		body = strings.Replace(body, ".Register(router)", "\n\thandler.Register(router)", 1)
		writeFile(t, root, generator.ResourceRegistryPath, body)
		requireStatus(t, Verify(t.Context(), root, Options{}), "resources.registration", Warning)
	})
	t.Run("shared hook absent", func(t *testing.T) {
		root := generate(t, config.Project{})
		addResource(t, root, "items", false)
		body := readFile(t, root, serverPath)
		writeFile(t, root, serverPath, strings.ReplaceAll(body, "registerResources(mux, d)", ""))
		requireStatus(t, Verify(t.Context(), root, Options{}), "architecture.route_hook", Warning)
	})
	t.Run("migration collision", func(t *testing.T) {
		root := generate(t, config.Project{Database: "postgres"})
		addResource(t, root, "items", true)
		manifestChange(func(m *generator.Manifest) { m.Resources[0].MigrationVersion = 1 })(t, root)
		requireStatus(t, Verify(t.Context(), root, Options{}), "resources.migrations", Failed)
	})
	t.Run("OpenAPI missing operation", func(t *testing.T) {
		root := generate(t, config.Project{OpenAPI: true})
		addResource(t, root, "items", false)
		body := readFile(t, root, apiDocument)
		writeFile(t, root, apiDocument, strings.ReplaceAll(body, "/api/v1/items", "/different"))
		requireStatus(t, Verify(t.Context(), root, Options{}), "features.openapi", Failed)
	})
	t.Run("OpenAPI pair mismatch", func(t *testing.T) {
		root := generate(t, config.Project{OpenAPI: true})
		body := readFile(t, root, apiDocument)
		writeFile(t, root, apiDocument, strings.ReplaceAll(body, "Generated API", "Custom API"))
		requireStatus(t, Verify(t.Context(), root, Options{}), "features.openapi", Failed)
	})
}

func TestSymlinkAndNonRegularArtifacts(t *testing.T) {
	t.Run("outside project", func(t *testing.T) {
		root := generate(t, config.Project{})
		outside := t.TempDir()
		writeFile(t, outside, "api.go", "OUTSIDE_CONTENT_MUST_NOT_APPEAR")
		if err := os.Rename(filepath.Join(root, "internal", "api"), filepath.Join(root, "previous-api")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(root, "internal", "api")); err != nil {
			t.Skipf("symlink creation unavailable: %v", err)
		}
		result := Verify(t.Context(), root, Options{})
		requireFiles(t, requireStatus(t, result, "generated_files.unsafe", Failed), "internal/api/api.go", "internal/api/api_test.go")
		var out bytes.Buffer
		if err := WriteJSON(&out, result); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), outside) || strings.Contains(out.String(), "OUTSIDE_CONTENT_MUST_NOT_APPEAR") {
			t.Fatal(out.String())
		}
	})
	t.Run("directory substituted", func(t *testing.T) {
		root := generate(t, config.Project{})
		removeFile(t, root, generator.ManifestName)
		if err := os.Mkdir(filepath.Join(root, generator.ManifestName), 0755); err != nil {
			t.Fatal(err)
		}
		check := requireStatus(t, Verify(t.Context(), root, Options{}), "manifest.valid", Failed)
		if check.Metadata.Reason != "manifest_unreadable" {
			t.Fatal(check)
		}
	})
}

func generate(t *testing.T, p config.Project) string {
	t.Helper()
	if p.Name == "" {
		p.Name = "example"
	}
	root, err := (generator.Engine{Version: "test"}).New(t.Context(), t.TempDir(), p, false)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func addResource(t *testing.T, root, name string, persistent bool) {
	t.Helper()
	resource := config.Resource{Name: name, Fields: []config.Field{{Name: "title", Type: "string"}}, Methods: []string{"GET", "POST"}, Persistent: persistent}
	if persistent {
		resource.Methods = append(resource.Methods, "PUT", "PATCH", "DELETE")
	}
	if err := (generator.Engine{Version: "test"}).Add(t.Context(), root, resource, false); err != nil {
		t.Fatal(err)
	}
}

func manifestChange(change func(*generator.Manifest)) func(t *testing.T, root string) {
	return func(t *testing.T, root string) {
		t.Helper()
		m, err := generator.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		change(&m)
		if m.Schema == 1 {
			m.Ownership, m.OwnershipDefault = nil, ""
		}
		body, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, root, generator.ManifestName, string(body))
	}
}

func addComment(t *testing.T, root, path string) {
	t.Helper()
	writeFile(t, root, path, readFile(t, root, path)+"\n// A project-specific customization.\n")
}

func writeFile(t *testing.T, root, path, contents string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}

func removeFile(t *testing.T, root, path string) {
	t.Helper()
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(path))); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, root, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type fileSnapshot struct {
	mode fs.FileMode
	time time.Time
	hash [32]byte
}

func snapshot(t *testing.T, root string) map[string]fileSnapshot {
	t.Helper()
	files := map[string]fileSnapshot{}
	err := fs.WalkDir(os.DirFS(root), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		file := fileSnapshot{mode: info.Mode(), time: info.ModTime()}
		if info.Mode().IsRegular() {
			file.hash = sha256.Sum256([]byte(readFile(t, root, path)))
		}
		files[path] = file
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func assertSnapshot(t *testing.T, root string, before map[string]fileSnapshot) {
	t.Helper()
	after := snapshot(t, root)
	if len(before) != len(after) {
		t.Fatalf("project entry count changed from %d to %d", len(before), len(after))
	}
	for path, want := range before {
		if got := after[path]; got != want {
			t.Errorf("project entry changed: %s", path)
		}
	}
}

func requireClean(t *testing.T, result Result) {
	t.Helper()
	if !result.Successful() || result.Summary.Warnings != 0 {
		for _, check := range result.Checks {
			if check.Status == Failed || check.Status == Warning {
				t.Errorf("%s: %+v", check.ID, check)
			}
		}
	}
}

func requireStatus(t *testing.T, result Result, id string, want Status) Check {
	t.Helper()
	for _, check := range result.Checks {
		if check.ID == id {
			if check.Status != want {
				t.Fatalf("%s: got %+v, want %s", id, check, want)
			}
			return check
		}
	}
	t.Fatalf("missing check %s", id)
	return Check{}
}

func requireFiles(t *testing.T, check Check, paths ...string) {
	t.Helper()
	if !slices.Equal(check.Files, paths) {
		t.Fatalf("%s: got files %q, want %q", check.ID, check.Files, paths)
	}
}
