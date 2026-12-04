package verifier

import "strings"

// The Go tool reports package-loading failures on stderr. Match its diagnostic
// labels and emit fixed guidance so paths and module output stay private.
func dependencyFailure(spec checkSpec, stderr string) (Check, bool) {
	switch {
	case strings.Contains(stderr, "checksum mismatch"):
		return goFailure(spec, "dependency_checksum", "A dependency checksum does not match the project metadata.",
			"Check the module cache and restore go.mod and go.sum from a trusted revision before retrying."), true
	case strings.Contains(stderr, "inconsistent vendoring"):
		return goFailure(spec, "vendor_inconsistent", "The vendor directory disagrees with go.mod.",
			"Restore the matching vendor directory or explicitly refresh it with go mod vendor, then rerun verification."), true
	case strings.Contains(stderr, "missing go.sum entry"),
		strings.Contains(stderr, "updates to go.mod needed"),
		strings.Contains(stderr, "go.mod needs updates"),
		strings.Contains(stderr, "no required module provides package"):
		return goFailure(spec, "module_metadata", "Go module requirements or checksums are incomplete.",
			"Restore the matching go.mod and go.sum, or explicitly run go list -mod=mod -deps -test ./... and review the changes before retrying."), true
	case strings.Contains(stderr, "module lookup disabled by GOPROXY=off"):
		return goFailure(spec, "dependency_unavailable", "A required module is unavailable in the local cache.",
			"Populate the module cache with go mod download when dependency access is available, or provide a matching vendor directory."), true
	default:
		return Check{}, false
	}
}
