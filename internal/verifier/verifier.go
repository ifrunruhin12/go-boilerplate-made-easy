// Package verifier inspects a generated GBME project without changing its
// manifest or project files. Running Go tooling requires an explicit option.
package verifier

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"go-boiletplate-made-easy/internal/generator"
)

const DefaultTimeout = 5 * time.Minute

type Options struct {
	Strict  bool
	Go      bool
	Timeout time.Duration
}

var (
	manifestCheck  = checkSpec{"manifest.valid", "manifest", "Manifest validity"}
	ownershipCheck = checkSpec{"ownership.valid", "ownership", "File ownership metadata"}
)

// Verify produces a report even when the requested directory or manifest cannot
// be read. Cancellation is applied to optional external commands.
func Verify(ctx context.Context, project string, opts Options) Result {
	result := Result{Schema: Schema, Strict: opts.Strict}
	root, err := os.OpenRoot(project)
	if err != nil {
		check := manifestCheck.result(Failed, "Project directory could not be opened.", nil, "Select a readable GBME project directory with --project.")
		check.Metadata = &Metadata{Reason: "project_unreadable"}
		result.add(check)
		result.skipOffline("Project directory could not be opened.", true)
		result.skipGo("Project directory could not be opened.")
		return result
	}
	defer root.Close()

	m, check, ownership := inspectManifest(root)
	result.add(check)
	if result.Checks[0].Status != Passed {
		result.skipOffline("Requires a valid project manifest.", true)
		result.skipGo("Requires a valid project manifest.")
		return result
	}
	result.Project = &ProjectIdentity{Name: m.Project.Name, Module: m.Project.Module}
	result.add(ownership)
	if ownership.Status == Failed {
		result.skipOffline("Requires valid ownership metadata.", false)
		result.skipGo("Requires valid ownership metadata.")
		return result
	}

	checkGenerated(root, m, &result)
	result.add(checkFeatures(m))
	checkArchitecture(root, m, &result)
	checkGo(ctx, root, opts, &result)
	return result
}

func (r *Result) skipOffline(reason string, includeOwnership bool) {
	if includeOwnership {
		r.add(ownershipCheck.result(Skipped, reason, nil, ""))
	}
	for _, check := range []checkSpec{artifactMetadata, artifactRequired, artifactMissingShared, artifactUnsafe, artifactManaged, artifactShared, artifactUntracked,
		featureComposition, moduleCheck, registryCheck, routeHookCheck, migrationCheck, openAPICheck} {
		r.add(check.result(Skipped, reason, nil, ""))
	}
}

func inspectManifest(root *os.Root) (generator.Manifest, Check, Check) {
	paths := []string{generator.ManifestName}
	f, err := openProjectFile(root, generator.ManifestName)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			check := manifestCheck.result(Failed, "Project manifest is missing.", paths, "Select a generated project or restore its manifest from version control.")
			check.Metadata = &Metadata{Reason: "manifest_missing"}
			return generator.Manifest{}, check, Check{}
		}
		check := manifestCheck.result(Failed, "Project manifest is unreadable or is not a regular project file.", paths, "Restore a readable manifest inside the project.")
		check.Metadata = &Metadata{Reason: "manifest_unreadable"}
		return generator.Manifest{}, check, Check{}
	}
	defer f.Close()
	m, err := generator.DecodeManifest(f)
	if errors.Is(err, generator.ErrManifestVersion) {
		check := manifestCheck.result(Failed, "Manifest schema is unsupported.", paths, "Use a GBME release that supports this manifest schema.")
		check.Metadata = &Metadata{Reason: "unsupported_schema"}
		return m, check, Check{}
	}
	if err != nil && !errors.Is(err, generator.ErrManifestOwnership) {
		check := manifestCheck.result(Failed, "Manifest JSON, project choices, resource definitions, or tracked file metadata are invalid.", paths, "Review the manifest against the generated project or restore it from version control.")
		check.Metadata = &Metadata{Reason: "invalid_manifest"}
		return m, check, Check{}
	}
	check := manifestCheck.result(Passed, "Current manifest schema is valid.", paths, "")
	check.Metadata = &Metadata{ManifestSchema: m.Schema}
	ownership := ownershipCheck.result(Passed, "Recorded ownership matches the generator's ownership rules.", nil, "")
	switch {
	case err != nil:
		ownership = ownershipCheck.result(Failed, "Recorded ownership is incomplete or inconsistent.", paths, "Restore the manifest's generated ownership classifications from version control.")
	case m.Schema == 1:
		check.Message = "Legacy manifest schema is compatible."
		ownership = ownershipCheck.result(Skipped, "Legacy manifests can be verified using original tracked files.", nil, "")
	}
	return m, check, ownership
}

var errUnsafeFile = errors.New("not a regular project file")

// fileInfo rejects symlinks in every component, including dangling links.
// os.Root additionally confines the subsequent open if a component changes.
func fileInfo(root *os.Root, path string) (fs.FileInfo, error) {
	if !generator.ValidProjectPath(path) {
		return nil, errUnsafeFile
	}
	parts := strings.Split(path, "/")
	for i := range parts {
		info, err := root.Lstat(strings.Join(parts[:i+1], "/"))
		if err != nil {
			return nil, err
		}
		if i == len(parts)-1 && info.Mode().IsRegular() {
			return info, nil
		}
		if !info.IsDir() {
			return nil, errUnsafeFile
		}
	}
	return nil, errUnsafeFile
}

func openProjectFile(root *os.Root, path string) (*os.File, error) {
	if _, err := fileInfo(root, path); err != nil {
		return nil, err
	}
	f, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, errUnsafeFile
	}
	return f, nil
}

func readProjectFile(root *os.Root, path string) ([]byte, error) {
	f, err := openProjectFile(root, path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}
