package verifier

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"go-boiletplate-made-easy/internal/config"
)

func TestGoHealthAndReadOnly(t *testing.T) {
	if testing.Short() {
		t.Skip("requires the local Go toolchain")
	}
	root := generate(t, config.Project{})
	writeFile(t, root, "unformatted.go", "package example\nfunc   add(a,b int)int{return a+b}\n")
	writeFile(t, root, "health_test.go", `package example

import "testing"

func TestExample(t *testing.T) {
	t.Fatal("PRIVATE_TEST_OUTPUT")
}
`)
	before := snapshot(t, root)
	result := Verify(t.Context(), root, Options{Go: true, Timeout: 90 * time.Second})
	requireFiles(t, requireStatus(t, result, "go.format", Failed), "unformatted.go")
	if test := requireStatus(t, result, "go.test", Failed); test.Metadata.Reason != "command_failed" {
		t.Fatal(test)
	}
	requireStatus(t, result, "go.vet", Passed)
	requireStatus(t, result, "go.build", Passed)
	assertResultSchema(t, result)
	var buf bytes.Buffer
	if err := WriteJSON(&buf, result); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), root) || strings.Contains(buf.String(), "PRIVATE_TEST_OUTPUT") {
		t.Fatal(buf.String())
	}
	assertSnapshot(t, root, before)
}

func TestFormatOutputLimitAndPathValidation(t *testing.T) {
	path := generate(t, config.Project{})
	root, err := os.OpenRoot(path)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	content := "./internal/config/config.go\n/absolute.go\n../outside.go\nmissing.go\n" + strings.Repeat("a", 128<<10)
	var output boundedOutput
	if n, err := output.Write([]byte(content)); n != len(content) || err != nil {
		t.Fatal(n, err)
	}
	if !output.truncated || output.data.Len() != 64<<10 {
		t.Fatal("format output cap failed")
	}
	requireFiles(t, Check{Files: output.files(root)}, "internal/config/config.go")
}
