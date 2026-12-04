package cli

import (
	"bytes"
	"encoding/json"
	"go-boiletplate-made-easy/internal/generator"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContextCommand(t *testing.T) {
	parent := t.TempDir()
	if _, err := execute(t, "new", "context-api", "--dir", parent, "--http", "fiber", "--database", "postgres", "--redis", "--docker", "--openapi"); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(parent, "context-api")
	if _, err := execute(t, "add", "resource", "products", "--project", root, "--fields", "name:string", "--crud"); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	for _, format := range []string{"text", "json", "markdown"} {
		args := []string{"context", "--format", format}
		out, err := execute(t, args...)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "go fmt ./...") || strings.Contains(out, "gofmt -w .") {
			t.Fatalf("incorrect formatting instruction in %s", format)
		}
		again, err := execute(t, args...)
		if err != nil || out != again {
			t.Fatal("nondeterministic output", err)
		}
		if format == "json" {
			var c generator.ProjectContext
			dec := json.NewDecoder(strings.NewReader(out))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&c); err != nil {
				t.Fatal(err)
			}
			if c.Schema != 1 || c.ManifestSchema != 2 || len(c.Resources) != 1 || c.Resources[0].Name != "products" || c.Ownership.Files["internal/products/model.go"].Classification != generator.Application {
				t.Fatal(c)
			}
			if c.Ownership.Files[generator.ManifestName].Modified != nil {
				t.Fatal("CLI invents manifest modification status")
			}
		} else {
			for _, want := range []string{"GBME context", "fiber", "PostgreSQL", "Redis", "internal/products/", "Extension points", "make migrate-up", "managed", "shared", "application"} {
				if !strings.Contains(out, want) {
					t.Fatalf("missing %s", want)
				}
			}
		}
	}
	for _, args := range [][]string{{"context", "--format", "yaml"}, {"context", "extra"}, {"context", "--project", parent}} {
		out, err := execute(t, args...)
		if err == nil || out != "" {
			t.Fatalf("%v: output %q error %v", args, out, err)
		}
	}
}

func execute(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	cmd := New("test-version", strings.NewReader(""), &out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}
func TestVersionAndHelp(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"--help"}, {"list"}, {"list", "frameworks"}, {"doctor"}} {
		out, err := execute(t, args...)
		if err != nil || out == "" {
			t.Fatalf("%v: %s %v", args, out, err)
		}
	}
}
func TestCLIProjectDefaults(t *testing.T) {
	root := t.TempDir()
	out, err := execute(t, "new", "test-api", "--dir", root, "--non-interactive")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Created") {
		t.Fatal(out)
	}
	m, err := generator.Load(filepath.Join(root, "test-api"))
	if err != nil {
		t.Fatal(err)
	}
	if m.Project.HTTP != "stdlib" || m.Project.Database != "none" {
		t.Fatal(m.Project)
	}
}
func TestFullPreset(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	t.Setenv("GOPROXY", "off")
	out, err := execute(t, "new", "full", "--dir", root, "--preset", "full", "--non-interactive")
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(root, "full")
	m, err := generator.Load(project)
	if err != nil {
		t.Fatal(err)
	}
	if m.Project.HTTP != "fiber" || m.Project.Database != "postgres" || !m.Project.Redis || !m.Project.Docker {
		t.Fatal(m.Project)
	}
	sum, err := os.ReadFile(filepath.Join(project, "go.sum"))
	if err != nil || len(sum) == 0 || m.Ownership["go.sum"] != generator.Shared {
		t.Fatalf("full preset did not publish shared module checksums: %v", err)
	}
	if strings.Contains(out, "go mod tidy") {
		t.Fatalf("unexpected project setup instructions: %s", out)
	}
}

func TestInvalidFlags(t *testing.T) {
	for _, args := range [][]string{{"new"}, {"new", "name", "--unknown"}, {"new", "name", "--http", "echo"}, {"new", "name", "--database", "postgres", "--orm", "gorm"}, {"new", "name", "--orm", "sql", "--data-access", "none"}, {"new", "name", "--interactive", "--non-interactive"}, {"new", "name", "--preset", "bad"}, {"add", "resource", "products", "--fields", "name:string"}, {"add", "endpoint", "users", "--fields", "name:string", "--method", "PATCH"}, {"list", "bad"}, {"doctor", "--verify"}} {
		if _, err := execute(t, args...); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}
func TestWizardRequiresTerminal(t *testing.T) {
	for _, args := range [][]string{nil, {"new", "wizard", "--interactive"}} {
		out, err := execute(t, args...)
		if err == nil || !strings.Contains(err.Error(), "interactive terminal") || out != "" {
			t.Fatalf("%v: %q %v", args, out, err)
		}
	}
}

func TestExplicitNewDoesNotPrompt(t *testing.T) {
	for _, flags := range [][]string{nil, {"--http", "gin", "--database", "postgres", "--docker"}} {
		dir := t.TempDir()
		args := append([]string{"new", "api", "--dir", dir}, flags...)
		out, err := execute(t, args...)
		if err != nil || !strings.Contains(out, "Created") {
			t.Fatalf("%v: %s %v", args, out, err)
		}
		if _, err := generator.Load(filepath.Join(dir, "api")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWizardNonTerminalLeavesNoFiles(t *testing.T) {
	dir := t.TempDir()
	_, err := execute(t, "new", "eof", "--dir", dir, "--interactive")
	if err == nil {
		t.Fatal("expected terminal error")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatal("partial output")
	}
}
func TestEndpointCommand(t *testing.T) {
	dir := t.TempDir()
	if _, err := execute(t, "new", "api", "--dir", dir, "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, "api")
	if _, err := execute(t, "add", "endpoint", "users", "--project", root, "--fields", "name:string,email:string"); err != nil {
		t.Fatal(err)
	}
	m, err := generator.Load(root)
	if err != nil || len(m.Resources) != 1 {
		t.Fatalf("%v %v", m, err)
	}
}

func TestOpenAPIFlag(t *testing.T) {
	// Enabled.
	dir := t.TempDir()
	if _, err := execute(t, "new", "oa-on", "--dir", dir, "--openapi", "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	m, err := generator.Load(filepath.Join(dir, "oa-on"))
	if err != nil {
		t.Fatal(err)
	}
	if !m.Project.OpenAPI {
		t.Fatal("OpenAPI not recorded in manifest")
	}
	if _, err := os.Stat(filepath.Join(dir, "oa-on", "openapi.json")); err != nil {
		t.Fatal("openapi.json missing", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "oa-on", "internal/server/openapi.go")); err != nil {
		t.Fatal("openapi.go missing", err)
	}
	spec, _ := os.ReadFile(filepath.Join(dir, "oa-on", "openapi.json"))
	if !strings.Contains(string(spec), "openapi") || !strings.Contains(string(spec), "3.0.3") {
		t.Fatalf("spec not valid: %s", spec)
	}
	// Disabled by default.
	dir2 := t.TempDir()
	if _, err := execute(t, "new", "oa-off", "--dir", dir2, "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	m2, err := generator.Load(filepath.Join(dir2, "oa-off"))
	if err != nil {
		t.Fatal(err)
	}
	if m2.Project.OpenAPI {
		t.Fatal("OpenAPI should be off by default")
	}
	if _, err := os.Stat(filepath.Join(dir2, "oa-off", "openapi.json")); !os.IsNotExist(err) {
		t.Fatal("openapi.json present though disabled")
	}
}
