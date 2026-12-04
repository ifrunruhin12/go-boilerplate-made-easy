package generator

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Verify resolves dependencies for an existing project and tests and builds it.
// Engine.Add calls it on a staging copy. Engine.New uses the bundled graph.
func Verify(ctx context.Context, dir string) error {
	if err := runProjectGo(ctx, dir, "list", "-mod=mod", "-buildvcs=false", "-deps", "-test", "./..."); err != nil {
		return err
	}
	return testAndBuild(ctx, dir)
}

func testAndBuild(ctx context.Context, dir string, flags ...string) error {
	for _, command := range []string{"test", "build"} {
		args := append([]string{command, "-buildvcs=false"}, flags...)
		if err := runProjectGo(ctx, dir, append(args, "./...")...); err != nil {
			return err
		}
	}
	return nil
}

func runProjectGo(ctx context.Context, dir string, args ...string) error {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GOWORK=off")
	var diagnostics bytes.Buffer
	cmd.Stdout, cmd.Stderr = &diagnostics, &diagnostics
	if args[0] == "list" {
		cmd.Stdout = io.Discard
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go %s failed: %w\n%s", strings.Join(args, " "), err, diagnostics.String())
	}
	return nil
}
