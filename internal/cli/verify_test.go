package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go-boiletplate-made-easy/internal/verifier"
)

func TestVerifyCommand(t *testing.T) {
	root := newVerifyProject(t)
	t.Chdir(root)
	// Verify must succeed without access to any external executables.
	t.Setenv("PATH", t.TempDir())
	for _, args := range [][]string{{"verify"}, {"verify", "--project", root, "--format", "text"}} {
		out, err := execute(t, args...)
		if err != nil || !strings.Contains(out, "Verification passed.") || !strings.Contains(out, "[skipped] go.test") {
			t.Fatalf("args %v, report %q, error %v", args, out, err)
		}
	}
	result, err := runVerifyJSON(t)
	if err != nil || result.Project == nil || result.Project.Name != "verify-api" || result.Schema != verifier.Schema {
		t.Fatal(result, err)
	}
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("custom guide"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, strict := range []bool{false, true} {
		var flags []string
		if strict {
			flags = []string{"--strict"}
		}
		result, err := runVerifyJSON(t, flags...)
		if (err != nil) != strict || result.Strict != strict || result.Summary.Warnings != 1 || result.Summary.Failed != 0 {
			t.Fatalf("strict %t: summary %+v, error %v", strict, result.Summary, err)
		}
	}
	if err := os.Remove(filepath.Join(root, "cmd", "server", "main.go")); err != nil {
		t.Fatal(err)
	}
	result, err = runVerifyJSON(t)
	if err == nil || result.Summary.Failed != 1 || result.Successful() {
		t.Fatalf("should report failed verification as JSON and an error: %+v %v", result, err)
	}
	for _, flags := range [][]string{{"--format", "yaml"}, {"--timeout", "bad"}, {"--timeout", "0s"}, {"extra"}} {
		out, err := execute(t, append([]string{"verify"}, flags...)...)
		if err == nil || out != "" {
			t.Fatalf("args %v, report %q, error %v", flags, out, err)
		}
	}
	out, err := execute(t, "verify", "--help")
	if err != nil || !strings.Contains(out, "Timeout per Go command") || !strings.Contains(out, "--strict") {
		t.Fatalf("unexpected help %q, error %v", out, err)
	}
}

func TestVerifyGoToolsUnavailable(t *testing.T) {
	root := newVerifyProject(t)
	t.Setenv("PATH", t.TempDir())
	result, err := runVerifyJSON(t, "--project", root, "--go")
	if err == nil {
		t.Fatal("missing tooling should fail")
	}
	for _, check := range result.Checks {
		if check.Category == "go" && (check.Status != verifier.Failed || check.Metadata.Reason != "tool_missing") {
			t.Fatal(check)
		}
	}
	if err := os.Remove(filepath.Join(root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	result, err = runVerifyJSON(t, "--project", root, "--go")
	if err == nil {
		t.Fatal("missing go.mod should fail artifact verification")
	}
	for _, check := range result.Checks {
		if check.Category == "go" && check.Status != verifier.Skipped {
			t.Fatal(check)
		}
	}
}

func TestVerifyGoCommandsAndTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell-based test doubles for the external Go executables")
	}
	root := newVerifyProject(t)
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("GBME_TEST_PROJECT", root)
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("TEST_DATABASE_URL", "must not reach generated tests")
	t.Setenv("TEST_REDIS_URL", "must not reach generated tests")
	script := `
[ "$PWD" = "$GBME_TEST_PROJECT" ] &&
[ "$GOFLAGS" = "-buildvcs=false" ] &&
[ "$GOTOOLCHAIN" = "local" ] &&
[ "$GOPROXY" = "off" ] &&
[ -z "$TEST_DATABASE_URL" ] &&
[ -z "$TEST_REDIS_URL" ] || exit 2
`
	writeTool(t, dir, "gofmt", script+`[ "$1 $2" = "-l ." ]`)
	writeTool(t, dir, "go", script+`
case "$1" in
	test|vet|build) ;;
	*) exit 2 ;;
esac
[ "$2" = "-mod=readonly" ] || exit 2
[ -f "${3#-modfile=}" ] || exit 2
case "$*" in
	*" ./...") ;;
	*) exit 2 ;;
esac
`)
	result, err := runVerifyJSON(t, "--project", root, "--go", "--timeout", "5s")
	if err != nil {
		t.Fatal(result, err)
	}
	for _, check := range result.Checks {
		if check.Category == "go" && check.Status != verifier.Passed {
			t.Fatal(check)
		}
	}
	writeTool(t, dir, "go", `
if [ "$1" = "test" ]; then
	/bin/sleep 30 &
	wait
fi
`)
	result, err = runVerifyJSON(t, "--project", root, "--go", "--timeout", "100ms")
	if err == nil {
		t.Fatal("timeout should fail verification")
	}
	for _, check := range result.Checks {
		if check.ID == "go.test" && (check.Status != verifier.Failed || check.Metadata.Reason != "timeout") {
			t.Fatal(check)
		}
		if check.ID == "go.build" && check.Status != verifier.Passed {
			t.Fatal("build should still run after the test command times out", check)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "go.sum"), 0755); err != nil {
		t.Fatal(err)
	}
	result, err = runVerifyJSON(t, "--project", root, "--go")
	if err == nil {
		t.Fatal("unreadable module metadata should fail Go verification")
	}
	for _, check := range result.Checks {
		if check.ID == "go.test" && (check.Status != verifier.Failed || check.Metadata.Reason != "module_setup") {
			t.Fatal("expected a Go module preparation failure", check)
		}
	}

}

func newVerifyProject(t *testing.T) string {
	t.Helper()
	parent := t.TempDir()
	if _, err := execute(t, "new", "verify-api", "--dir", parent, "--non-interactive"); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(parent, "verify-api")
}

func runVerifyJSON(t *testing.T, flags ...string) (verifier.Result, error) {
	t.Helper()
	out, err := execute(t, append([]string{"verify", "--format", "json"}, flags...)...)
	var result verifier.Result
	if decodeErr := json.Unmarshal([]byte(out), &result); decodeErr != nil {
		t.Fatalf("invalid JSON %q: %v", out, decodeErr)
	}
	return result, err
}

func writeTool(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0755); err != nil {
		t.Fatal(err)
	}
}
