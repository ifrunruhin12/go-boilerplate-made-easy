//go:build !unix

package verifier

import "os/exec"

func cancelProcessGroup(*exec.Cmd) {}
