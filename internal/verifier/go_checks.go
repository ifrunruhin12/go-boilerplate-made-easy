package verifier

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go-boiletplate-made-easy/internal/generator"
)

var (
	goFormat = checkSpec{"go.format", "go", "Go formatting"}
	goTest   = checkSpec{"go.test", "go", "Go tests"}
	goVet    = checkSpec{"go.vet", "go", "Go vet"}
	goBuild  = checkSpec{"go.build", "go", "Go build"}
)

func (r *Result) skipGo(reason string) {
	for _, spec := range []checkSpec{goFormat, goTest, goVet, goBuild} {
		r.add(spec.result(Skipped, reason, nil, ""))
	}
}

func checkGo(ctx context.Context, root *os.Root, opts Options, result *Result) {
	if !opts.Go {
		result.skipGo("Enable with --go.")
		return
	}
	if _, err := fileInfo(root, "go.mod"); err != nil {
		result.skipGo("Requires a regular go.mod.")
		return
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}

	output := &boundedOutput{}
	format := runGoCommand(ctx, root, opts.Timeout, goFormat, "gofmt", []string{"-l", "."}, output)
	format.Files = output.files(root)
	if format.Status == Passed && output.data.Len() > 0 {
		format = goFormat.result(Failed, "Go files need formatting.", format.Files, "Run gofmt on the reported files and review the changes.")
		if output.truncated {
			format.Message = "Files need formatting. The file list exceeded the reporting limit."
			format.Guidance = "Run gofmt -l . from the project root to see the complete list."
			format.Metadata = &Metadata{Reason: "output_limit"}
		}
	}
	result.add(format)

	if _, err := exec.LookPath("go"); err != nil {
		for _, spec := range []checkSpec{goTest, goVet, goBuild} {
			result.add(goFailure(spec, "tool_missing", "The go executable is unavailable.", "Install the Go toolchain and add it to PATH."))
		}
		return
	}
	modFlags, cleanup, err := goModuleFlags(root)
	if err != nil {
		for _, spec := range []checkSpec{goTest, goVet, goBuild} {
			result.add(goFailure(spec, "module_setup", "Could not prepare read-only Go module verification.", "Check go.mod, go.sum, and access to the temporary directory."))
		}
		return
	}
	defer cleanup()
	result.add(runGoCommand(ctx, root, opts.Timeout, goTest, "go", goArgs("test", modFlags, "-count=1", "-vet=off"), io.Discard))
	result.add(runGoCommand(ctx, root, opts.Timeout, goVet, "go", goArgs("vet", modFlags), io.Discard))
	result.add(runGoCommand(ctx, root, opts.Timeout, goBuild, "go", goArgs("build", modFlags, "-o", os.DevNull), io.Discard))
}

func goArgs(command string, moduleFlags []string, flags ...string) []string {
	args := append([]string{command}, moduleFlags...)
	args = append(args, flags...)
	return append(args, "./...")
}

// Go releases can update checksum metadata during package loading. Use an
// alternate module file for non-vendored projects so any writes stay private.
func goModuleFlags(root *os.Root) ([]string, func(), error) {
	if vendor, err := root.Lstat("vendor"); err == nil && vendor.IsDir() {
		return []string{"-mod=vendor"}, func() {}, nil
	}
	tmp, err := os.MkdirTemp("", "gbme-verify-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(tmp) }
	ready := false
	defer func() {
		if !ready {
			cleanup()
		}
	}()
	dir, err := filepath.Abs(tmp)
	if err != nil {
		return nil, nil, err
	}
	for _, path := range []string{"go.mod", "go.sum"} {
		body, err := readProjectFile(root, path)
		if path == "go.sum" && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		if err := os.WriteFile(filepath.Join(dir, path), body, 0600); err != nil {
			return nil, nil, err
		}
	}
	ready = true
	return []string{"-mod=readonly", "-modfile=" + filepath.Join(dir, "go.mod")}, cleanup, nil
}

func runGoCommand(ctx context.Context, root *os.Root, timeout time.Duration, spec checkSpec, tool string, args []string, stdout io.Writer) Check {
	commandCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(commandCtx, tool, args...)
	if cmd.Err != nil {
		return goFailure(spec, "tool_missing", "The "+tool+" executable is unavailable.", "Install the Go toolchain and add it to PATH.")
	}
	cmd.Dir = root.Name()
	cmd.Env = append(cmd.Environ(),
		"GO111MODULE=on", "GOENV=off", "GOFLAGS=-buildvcs=false", "GOWORK=off", "GOTOOLCHAIN=local",
		"GOPROXY=off", "GOSUMDB=off", "GONOPROXY=none", "GOVCS=*:off",
		"TEST_DATABASE_URL=", "TEST_REDIS_URL=",
	)
	diagnostics := &boundedOutput{}
	cmd.Stdout, cmd.Stderr = stdout, diagnostics
	cmd.WaitDelay = time.Second
	cancelProcessGroup(cmd)
	err := cmd.Run()
	switch {
	case errors.Is(commandCtx.Err(), context.DeadlineExceeded):
		return goFailure(spec, "timeout", spec.name+" timed out.", "Increase --timeout or run the check directly in the project.")
	case errors.Is(commandCtx.Err(), context.Canceled):
		return goFailure(spec, "canceled", spec.name+" was canceled.", "")
	case err != nil:
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return goFailure(spec, "command_error", spec.name+" could not run to completion.", "Check the local Go toolchain and run the command directly for diagnostics.")
		}
		if tool == "go" {
			if check, ok := dependencyFailure(spec, diagnostics.data.String()); ok {
				return check
			}
		}
		hint := "Run " + tool + " " + args[0] + " ./... in the project for diagnostics. Verification requires locally available dependencies."
		if tool == "gofmt" {
			hint = "Run gofmt -l . in the project to see formatting or syntax diagnostics."
		}
		return goFailure(spec, "command_failed", spec.name+" failed.", hint)
	default:
		return spec.result(Passed, spec.name+" passed.", nil, "")
	}
}

func goFailure(spec checkSpec, reason, message, guidance string) Check {
	check := spec.result(Failed, message, nil, guidance)
	check.Metadata = &Metadata{Reason: reason}
	return check
}

// Retain a bounded prefix for classification. Reports only use fixed diagnostics
// and the validated filenames from gofmt.
type boundedOutput struct {
	data      bytes.Buffer
	truncated bool
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	const limit = 64 << 10
	remaining := limit - b.data.Len()
	if len(p) > remaining {
		b.truncated = true
	}
	_, _ = b.data.Write(p[:min(len(p), remaining)])
	return len(p), nil
}

func (b *boundedOutput) files(root *os.Root) []string {
	lines := b.data.String()
	if b.truncated {
		lines = lines[:strings.LastIndex(lines, "\n")+1]
	}
	var paths []string
	for line := range strings.SplitSeq(lines, "\n") {
		path := filepath.ToSlash(strings.TrimSuffix(line, "\r"))
		path = strings.TrimPrefix(path, "./")
		if generator.ValidProjectPath(path) && strings.HasSuffix(path, ".go") {
			if _, err := fileInfo(root, path); err == nil {
				paths = append(paths, path)
			}
		}
	}
	return paths
}
