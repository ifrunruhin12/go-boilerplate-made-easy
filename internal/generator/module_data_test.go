package generator

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go-boiletplate-made-easy/internal/config"
)

func TestRefreshModuleData(t *testing.T) {
	if os.Getenv("GBME_REFRESH_MODULE_DATA") != "1" {
		t.Skip("enable only when refreshing the checked-in module metadata")
	}
	goTool := os.Getenv("GBME_MODULE_GO")
	if goTool == "" {
		t.Fatal("set GBME_MODULE_GO to a Go 1.24 executable")
	}
	targets := []struct{ os, arch, cgo string }{
		{"linux", "amd64", "1"},
		{"linux", "amd64", "0"},
		{"darwin", "arm64", "0"},
		{"windows", "amd64", "0"},
	}
	for _, p := range moduleDataProjects() {
		name := moduleDataName(p)
		if name == "" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			p.OpenAPI, p.Docker = true, true
			p.Module = moduleDataSeed
			files, err := (Engine{}).composeSource(p, []config.Resource{testResource(p.Database == "postgres")})
			if err != nil {
				t.Fatal(err)
			}
			if err := writeFiles(root, files, Manifest{}); err != nil {
				t.Fatal(err)
			}
			before := readModuleRequirements(t, goTool, root)
			for _, target := range targets {
				cmd := exec.CommandContext(t.Context(), goTool, "list", "-mod=mod", "-buildvcs=false", "-deps", "-test", "./...")
				cmd.Dir = root
				cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local",
					"GOOS="+target.os, "GOARCH="+target.arch, "CGO_ENABLED="+target.cgo)
				var stderr bytes.Buffer
				cmd.Stdout, cmd.Stderr = io.Discard, &stderr
				if err := cmd.Run(); err != nil {
					t.Fatalf("resolve %s/%s (CGO_ENABLED=%s): %v\n%s", target.os, target.arch, target.cgo, err, &stderr)
				}
			}
			assertModulePins(t, before, readModuleRequirements(t, goTool, root))
			for _, ext := range []string{"mod", "sum"} {
				data, err := os.ReadFile(filepath.Join(root, "go."+ext))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join("moduledata", name+"."+ext), data, 0644); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func moduleDataProjects() []config.Project {
	var projects []config.Project
	for _, http := range config.HTTPChoices() {
		for _, db := range config.DatabaseChoices() {
			for _, redis := range []bool{false, true} {
				project := config.Project{Name: "module-api", Module: "example.com/module-api", HTTP: http.Value, Database: db.Value, Redis: redis}
				project.Defaults()
				projects = append(projects, project)
			}
		}
	}
	return projects
}

type moduleRequirements struct {
	Go      string
	Require []struct {
		Path, Version string
	}
}

func readModuleRequirements(t *testing.T, goTool, dir string) moduleRequirements {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), goTool, "mod", "edit", "-json")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local")
	body, err := cmd.Output()
	if err != nil {
		t.Fatalf("go mod edit: %v", err)
	}
	var req moduleRequirements
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatal(err)
	}
	return req
}

func assertModulePins(t *testing.T, seed, resolved moduleRequirements) {
	t.Helper()
	if seed.Go != resolved.Go {
		t.Errorf("Go directive changed from %s to %s", seed.Go, resolved.Go)
	}
	versions := map[string]string{}
	for _, req := range resolved.Require {
		versions[req.Path] = req.Version
	}
	for _, req := range seed.Require {
		if versions[req.Path] != req.Version {
			t.Errorf("module %s changed from %s to %s", req.Path, req.Version, versions[req.Path])
		}
	}
	if t.Failed() {
		t.FailNow()
	}
}

func TestGenerateModuleMetadataWithoutGo(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOMODCACHE", t.TempDir())
	for _, project := range moduleDataProjects() {
		t.Run(project.HTTP+"/"+project.Database+"/redis="+strconv.FormatBool(project.Redis), func(t *testing.T) {
			root, err := (Engine{}).New(t.Context(), t.TempDir(), project, false)
			if err != nil {
				t.Fatal(err)
			}
			m, err := Load(root)
			if err != nil {
				t.Fatal(err)
			}
			mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
			if err != nil {
				t.Fatal(err)
			}
			if ModulePath(mod) != project.Module || m.Files["go.mod"].SHA256 != digest(mod) || m.Ownership["go.mod"] != Shared {
				t.Fatal("unexpected go.mod metadata")
			}
			sum, err := os.ReadFile(filepath.Join(root, "go.sum"))
			if moduleDataName(project) == "" {
				_, tracked := m.Files["go.sum"]
				if !os.IsNotExist(err) || tracked {
					t.Fatal("dependency-free project should have no checksum file")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			tracked := m.Files["go.sum"]
			if len(sum) == 0 || tracked.SHA256 != digest(sum) || tracked.Feature != "core" || m.Ownership["go.sum"] != Shared {
				t.Fatal("unexpected go.sum metadata")
			}
		})
	}
}

func TestResolvedModuleDataMatrix(t *testing.T) {
	if os.Getenv("GBME_MATRIX") != "1" {
		t.Skip("set GBME_MATRIX=1 to load the bundled dependency graphs")
	}
	goTool := os.Getenv("GBME_MODULE_GO")
	if goTool == "" {
		goTool = "go"
	}
	for _, project := range moduleDataProjects() {
		if project.HTTP == "gin" && os.Getenv("GBME_GIN_MATRIX") != "1" {
			continue
		}
		t.Run(project.HTTP+"/"+project.Database+"/redis="+strconv.FormatBool(project.Redis), func(t *testing.T) {
			root, err := (Engine{}).New(t.Context(), t.TempDir(), project, false)
			if err != nil {
				t.Fatal(err)
			}
			seed, err := render("base/go.mod", Data{Project: project})
			if err != nil {
				t.Fatal(err)
			}
			seedDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(seedDir, "go.mod"), seed, 0644); err != nil {
				t.Fatal(err)
			}
			assertModulePins(t, readModuleRequirements(t, goTool, seedDir), readModuleRequirements(t, goTool, root))
			cmd := exec.CommandContext(t.Context(), goTool, "list", "-mod=readonly", "-buildvcs=false", "-deps", "-test", "./...")
			cmd.Dir = root
			cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local")
			var stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = io.Discard, &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("bundled module data cannot load generated packages: %v\n%s", err, &stderr)
			}
		})
	}
}

func TestVerifiedGenerationWithoutCachedModules(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a local Go toolchain")
	}
	t.Setenv("GOMODCACHE", t.TempDir())
	t.Setenv("GOPROXY", "off")
	t.Setenv("GONOPROXY", "none")
	t.Setenv("GOTOOLCHAIN", "local")
	t.Setenv("GOFLAGS", "")
	parent := t.TempDir()
	p := config.Project{Name: "no-cache", HTTP: "fiber"}
	if _, err := (Engine{}).New(t.Context(), parent, p, true); err == nil || !strings.Contains(err.Error(), "module lookup disabled by GOPROXY=off") {
		t.Fatalf("expected an offline dependency error, got %v", err)
	}
	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) != 0 {
		t.Fatalf("failed verification left staged or published files: %v, %v", entries, err)
	}
}
