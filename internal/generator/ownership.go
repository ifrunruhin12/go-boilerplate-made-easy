package generator

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"unicode"
)

const ManifestSchema = 2

// Ownership describes who may change an implementation, independently of the
// feature that originally generated it. SharedFiles remains feature bookkeeping.
type Ownership string

const (
	Managed     Ownership = "managed"
	Shared      Ownership = "shared"
	Application Ownership = "application"
)

func classify(path, feature string) Ownership {
	if strings.HasPrefix(feature, "resource:") {
		return Application
	}
	switch path {
	case "AGENTS.md", "README.md", "go.mod", "go.sum", ".env.example", ".gitignore", "Makefile", "internal/server/server.go", "internal/server/resources_gen.go", "openapi.json":
		return Shared
	default:
		return Managed
	}
}

// ValidProjectPath reports whether a path is a normalized, portable project-relative file path.
func ValidProjectPath(path string) bool {
	return path != "." && fs.ValidPath(path) && filepath.IsLocal(path) &&
		!strings.ContainsAny(path, `\:`) && strings.IndexFunc(path, unicode.IsControl) == -1
}

// validateOwnership checks that ownership metadata is complete and consistent.
// The strict "ownership only tracks generated files" rule applies to schema 2
// where ownership is authoritative. Schema 1 manifests carry inferred
// classifications that may reference untracked files such as go.mod/go.sum
// created by Go tooling; reading those projects must not require rewriting
// the legacy manifest.
func validateOwnership(m *Manifest) error {
	if m.Schema == 1 && m.Ownership == nil && m.OwnershipDefault == "" {
		// Infer the additive taxonomy in memory; reading never rewrites a project.
		m.OwnershipDefault = Application
		m.Ownership = map[string]Ownership{ManifestName: Managed}
		for path, file := range m.Files {
			m.Ownership[path] = classify(path, file.Feature)
		}
		return nil
	}
	if m.OwnershipDefault != Application || m.Ownership == nil {
		return fmt.Errorf("manifest schema %d requires complete ownership and ownership_default=application", m.Schema)
	}
	if m.Ownership[ManifestName] != Managed {
		return fmt.Errorf("inconsistent ownership: %s must be managed", ManifestName)
	}
	for path, file := range m.Files {
		owner, ok := m.Ownership[path]
		if !ok {
			return fmt.Errorf("unclassified generated file %s; restore its manifest ownership", path)
		}
		if owner != classify(path, file.Feature) {
			return fmt.Errorf("inconsistent ownership for %s: got %q, expected %q", path, owner, classify(path, file.Feature))
		}
	}
	strict := m.Schema != 1
	for path := range m.Ownership {
		if !ValidProjectPath(path) {
			return fmt.Errorf("invalid ownership path %q", path)
		}
		if path != ManifestName {
			if _, ok := m.Files[path]; !ok {
				if strict {
					return fmt.Errorf("ownership for untracked file %s; remove the inconsistent entry or restore file metadata", path)
				}
				// Schema 1: inferred classifications may track untracked files
				// created by Go tooling (go.mod/go.sum). Context reports them
				// as shared without recording hashes.
				if owner := m.Ownership[path]; owner != Shared {
					return fmt.Errorf("schema 1 ownership for untracked file %s must remain shared, got %q", path, owner)
				}
			}
		}
	}
	return nil
}
