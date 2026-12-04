package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"go-boiletplate-made-easy/internal/config"
	"go-boiletplate-made-easy/internal/generator"
	"go-boiletplate-made-easy/internal/verifier"
)

func TestVerifyProcessExit(t *testing.T) {
	if os.Getenv("GBME_TEST_VERIFY_PROCESS") == "1" {
		os.Args = append([]string{"gbme"}, os.Args[3:]...)
		main()
		os.Exit(0)
	}
	root, err := (generator.Engine{Version: "test"}).New(t.Context(), t.TempDir(), config.Project{Name: "cli-exit"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("shared change"), 0644); err != nil {
		t.Fatal(err)
	}
	run := func(wantExit int, wantJSON bool, flags ...string) {
		t.Helper()
		args := append([]string{"-test.run=^TestVerifyProcessExit$", "--", "verify", "--project", root, "--format", "json"}, flags...)
		cmd := exec.CommandContext(t.Context(), os.Args[0], args...)
		cmd.Env = append(os.Environ(), "GBME_TEST_VERIFY_PROCESS=1")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if wantExit == 0 && err != nil {
			t.Fatalf("expected successful exit, got %v with %q", err, stderr.String())
		}
		if wantExit != 0 {
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != wantExit {
				t.Fatalf("expected exit %d, got %v with %q", wantExit, err, stderr.String())
			}
		}
		if wantJSON {
			var result verifier.Result
			if err := json.Unmarshal(out, &result); err != nil || result.Successful() != (wantExit == 0) {
				t.Fatalf("unexpected stdout %q, decode error %v", out, err)
			}
		} else if len(out) != 0 {
			t.Fatalf("unexpected stdout %q", out)
		}
	}
	run(0, true)
	run(1, true, "--strict")
	run(1, false, "--invalid-flag")
	if err := os.Remove(filepath.Join(root, "cmd", "server", "main.go")); err != nil {
		t.Fatal(err)
	}
	run(1, true)
}
