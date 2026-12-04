package verifier

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"go-boiletplate-made-easy/internal/generator"
)

var (
	artifactMetadata      = checkSpec{"generated_files.metadata", "generated_files", "Artifact metadata"}
	artifactRequired      = checkSpec{"generated_files.required", "generated_files", "Required artifacts"}
	artifactMissingShared = checkSpec{"generated_files.missing_shared", "generated_files", "Missing shared support files"}
	artifactUnsafe        = checkSpec{"generated_files.unsafe", "generated_files", "Artifact accessibility"}
	artifactManaged       = checkSpec{"generated_files.modified_managed", "generated_files", "Managed baseline changes"}
	artifactShared        = checkSpec{"generated_files.modified_shared", "generated_files", "Shared baseline changes"}
	artifactUntracked     = checkSpec{"generated_files.untracked", "generated_files", "Legacy untracked files"}
)

func checkGenerated(root *os.Root, m generator.Manifest, result *Result) {
	expected := generator.ExpectedArtifacts(m.Project, m.Resources)
	all := m.Project
	all.Database, all.Redis, all.Docker, all.OpenAPI = "postgres", true, true, true
	reserved := generator.ExpectedArtifacts(all, nil)
	paths := make(map[string]struct{}, len(expected))
	var metadata, missing, missingShared, unsafe, managed, shared []string
	for path, feature := range expected {
		if m.Schema == 1 && path == "AGENTS.md" {
			continue
		}
		paths[path] = struct{}{}
		if file, ok := m.Files[path]; !(m.Schema == 1 && path == "go.mod" && !ok) && file.Feature != feature {
			metadata = append(metadata, path)
		}
	}
	for path, file := range m.Files {
		paths[path] = struct{}{}
		if feature, ok := reserved[path]; (ok && (expected[path] != feature || file.Feature != feature)) || (path == "go.sum" && file.Feature != "core") {
			metadata = append(metadata, path)
		}
	}
	for path := range paths {
		file, tracked := m.Files[path]
		owner := m.Ownership[path]
		f, err := openProjectFile(root, path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			switch {
			case owner == generator.Application && optionalResourceTest(path):
			case optionalShared(path):
				missingShared = append(missingShared, path)
			default:
				missing = append(missing, path)
			}
		case err != nil:
			unsafe = append(unsafe, path)
		default:
			if tracked && owner != generator.Application {
				hash := sha256.New()
				if _, err := io.Copy(hash, f); err != nil {
					unsafe = append(unsafe, path)
				} else if !strings.EqualFold(fmt.Sprintf("%x", hash.Sum(nil)), file.SHA256) {
					if owner == generator.Managed {
						managed = append(managed, path)
					} else {
						shared = append(shared, path)
					}
				}
			}
			f.Close()
		}
	}

	result.add(artifactMetadata.compare(metadata, Failed,
		"Expected artifacts have consistent manifest entries.",
		"Artifact metadata is missing, assigned to the wrong feature, or recorded for a disabled feature.",
		"Restore the manifest entries for the selected features and resources."))
	result.add(artifactRequired.compare(missing, Failed,
		"Required project artifacts are present.",
		"Required generated infrastructure or declared resource artifacts are missing.",
		"Restore the files or reconcile the project structure with its manifest."))
	result.add(artifactMissingShared.compare(missingShared, Warning,
		"No shared support files are missing.",
		"Generated shared support files are missing.",
		"Review whether these shared files are still needed by the project workflow."))
	result.add(artifactUnsafe.compare(unsafe, Failed,
		"Expected and tracked artifacts are regular, accessible project files.",
		"Some artifacts are unreadable, non-regular, or use a symlink.",
		"Restore regular, readable artifacts beneath the project root."))
	result.add(artifactManaged.compare(managed, Warning,
		"No managed files differ from their recorded baselines.",
		"Managed files differ from their recorded baselines.",
		"Review infrastructure changes and verify the generated contracts still hold."))
	result.add(artifactShared.compare(shared, Warning,
		"No shared files differ from their recorded baselines.",
		"Shared files differ from their recorded baselines.",
		"Review the edits. Changes to AGENTS.md, the generated registry, or OpenAPI can block gbme add."))
	result.add(checkUntracked(root, m))
}

func optionalShared(path string) bool {
	switch path {
	case "AGENTS.md", "README.md", "go.sum", ".env.example", ".gitignore", "Makefile":
		return true
	default:
		return false
	}
}

func optionalResourceTest(path string) bool { return strings.HasSuffix(path, "_test.go") }

func checkUntracked(root *os.Root, m generator.Manifest) Check {
	if m.Schema != 1 {
		return artifactUntracked.result(Skipped, "Untracked files default to application ownership.", nil, "")
	}
	var paths []string
	err := fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "vendor", "bin", ".gbme", "node_modules":
				return fs.SkipDir
			}
			return nil
		}
		if _, tracked := m.Files[path]; !tracked && path != generator.ManifestName && path != ".gbme.lock" && generator.ValidProjectPath(path) {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return artifactUntracked.result(Skipped, "Legacy untracked file discovery could not be completed.", nil, "")
	}
	return artifactUntracked.compare(paths, Passed,
		"No untracked legacy project files were discovered.",
		"Untracked legacy files were discovered without recorded baselines.",
		"")
}
