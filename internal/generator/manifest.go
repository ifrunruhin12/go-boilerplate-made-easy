package generator

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

var (
	ErrManifestVersion   = errors.New("unsupported manifest schema")
	ErrManifestOwnership = errors.New("invalid manifest ownership")
)

func Load(root string) (Manifest, error) {
	f, err := os.Open(filepath.Join(root, ManifestName))
	if err != nil {
		return Manifest{}, fmt.Errorf("not a gbme project: %w", err)
	}
	defer f.Close()
	return DecodeManifest(f)
}

// DecodeManifest is the read-only decoder used by the generator and verifier.
// Schema 1 ownership is inferred only in memory for files with original metadata.
func DecodeManifest(r io.Reader) (Manifest, error) {
	var m Manifest
	var raw json.RawMessage
	dec := json.NewDecoder(r)
	if err := dec.Decode(&raw); err != nil {
		return m, fmt.Errorf("invalid %s: %w", ManifestName, err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return m, fmt.Errorf("manifest must contain one JSON object")
	}
	var header struct {
		Schema *int `json:"schema"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return m, fmt.Errorf("invalid %s: %w", ManifestName, err)
	}
	if header.Schema == nil {
		return m, fmt.Errorf("manifest is missing a valid schema")
	}
	if schema := *header.Schema; schema != 1 && schema != ManifestSchema {
		return m, fmt.Errorf("%w %d; supported: 1, %d; upgrade gbme for newer projects", ErrManifestVersion, schema, ManifestSchema)
	}
	dec = json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return m, fmt.Errorf("invalid %s: %w", ManifestName, err)
	}
	if m.Files == nil || m.Features == nil {
		return m, fmt.Errorf("manifest is missing file ownership or feature metadata")
	}
	if err := m.Project.Validate(); err != nil {
		return m, err
	}
	seen := map[string]bool{}
	for _, r := range m.Resources {
		if err := r.Validate(); err != nil {
			return m, err
		}
		if seen[r.Name] {
			return m, fmt.Errorf("duplicate resource in manifest: %s", r.Name)
		}
		seen[r.Name] = true
		if r.Persistent && m.Project.Database == "none" {
			return m, fmt.Errorf("persistent resource requires a database")
		}
		if r.MigrationVersion < 0 {
			return m, fmt.Errorf("invalid migration version")
		}
	}
	for path, owned := range m.Files {
		if !ValidProjectPath(path) || path == ManifestName {
			return m, fmt.Errorf("invalid owned file path %q", path)
		}
		if decoded, err := hex.DecodeString(owned.SHA256); err != nil || len(decoded) != 32 {
			return m, fmt.Errorf("invalid ownership hash for %s", path)
		}
		if _, ok := m.Features[owned.Feature]; !ok {
			return m, fmt.Errorf("unknown feature owner %q for %s", owned.Feature, path)
		}
	}
	if err := validateOwnership(&m); err != nil {
		return m, fmt.Errorf("%w: %v", ErrManifestOwnership, err)
	}
	return m, nil
}
