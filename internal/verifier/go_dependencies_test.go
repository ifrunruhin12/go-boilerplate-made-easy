package verifier

import (
	"archive/zip"
	"bytes"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-boiletplate-made-easy/internal/config"
)

func TestGoDependencyMetadata(t *testing.T) {
	if testing.Short() {
		t.Skip("requires the local Go toolchain")
	}
	root := generate(t, config.Project{})
	const mod = "example.com/verification-fixture"
	writeFile(t, root, "go.mod", readFile(t, root, "go.mod")+"\nrequire "+mod+" v1.0.0\n")
	writeFile(t, root, "internal/api/dependency.go", "package api\n\nimport _ \""+mod+"\"\n")
	scratch := t.TempDir()
	for _, env := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(env, scratch)
	}
	t.Setenv("GOMODCACHE", t.TempDir())
	proxy := filepath.ToSlash(makeModuleProxy(t, mod))
	if !strings.HasPrefix(proxy, "/") {
		proxy = "/" + proxy
	}
	cmd := exec.CommandContext(t.Context(), "go", "mod", "download", "-modcacherw", mod)
	cmd.Dir = root
	cmd.Env = append(cmd.Environ(), "GOPROXY="+(&url.URL{Scheme: "file", Path: proxy}).String(),
		"GONOPROXY=none", "GOSUMDB=off", "GOWORK=off", "GOENV=off", "GOFLAGS=", "GOTOOLCHAIN=local")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("seed local module cache: %v\n%s", err, out)
	}
	complete := readFile(t, root, "go.sum")
	var modSum string
	for line := range strings.SplitSeq(complete, "\n") {
		if strings.Contains(line, " v1.0.0/go.mod ") {
			modSum = line + "\n"
		}
	}
	if modSum == "" || complete == modSum {
		t.Fatal("fixture should have both module and module-file checksums")
	}

	for _, tc := range []struct {
		name, sum, reason string
		cold              bool
	}{
		{name: "metadata complete", sum: complete},
		{name: "metadata missing", reason: "module_metadata"},
		{name: "module-file checksum only", sum: modSum, reason: "module_metadata"},
		{name: "module cache empty", sum: complete, reason: "dependency_unavailable", cold: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.sum == "" {
				removeFile(t, root, "go.sum")
			} else {
				writeFile(t, root, "go.sum", tc.sum)
			}
			if tc.cold {
				t.Setenv("GOMODCACHE", t.TempDir())
			}
			before := snapshot(t, root)
			defaultResult := Verify(t.Context(), root, Options{})
			requireStatus(t, defaultResult, "go.test", Skipped)

			result := Verify(t.Context(), root, Options{Go: true, Timeout: time.Minute})
			requireStatus(t, result, "go.format", Passed)
			for _, id := range []string{"go.test", "go.vet", "go.build"} {
				if tc.reason == "" {
					requireStatus(t, result, id, Passed)
					continue
				}
				check := requireStatus(t, result, id, Failed)
				if check.Metadata == nil || check.Metadata.Reason != tc.reason || check.Guidance == "" {
					t.Fatalf("missing actionable module diagnostic: %+v", check)
				}
			}
			assertResultSchema(t, result)
			assertSnapshot(t, root, before)
			var json bytes.Buffer
			if err := WriteJSON(&json, result); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(json.String(), scratch) || strings.Contains(json.String(), mod) {
				t.Fatal("tool diagnostic leaked into verification result")
			}
			entries, err := filepath.Glob(filepath.Join(scratch, "gbme-verify-*"))
			if err != nil || len(entries) != 0 {
				t.Fatalf("temporary module files remain: %v, %v", entries, err)
			}
		})
	}
}

func makeModuleProxy(t *testing.T, mod string) string {
	t.Helper()
	proxy := t.TempDir()
	dir := filepath.Join(proxy, filepath.FromSlash(mod), "@v")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	goMod := "module " + mod + "\n\ngo 1.24.0\n"
	writeFile(t, dir, "v1.0.0.mod", goMod)
	writeFile(t, dir, "v1.0.0.info", `{"Version":"v1.0.0","Time":"2025-01-01T00:00:00Z"}`)
	var content bytes.Buffer
	archive := zip.NewWriter(&content)
	for name, body := range map[string]string{"go.mod": goMod, "fixture.go": "package fixture\n"} {
		f, err := archive.Create(mod + "@v1.0.0/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "v1.0.0.zip", content.String())
	return proxy
}
