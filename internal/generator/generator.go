package generator

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go-boiletplate-made-easy/internal/config"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/template"
)

//go:embed templates
var templates embed.FS

const ManifestName = ".gbme.json"

type OwnedFile struct {
	Feature string `json:"feature"`
	SHA256  string `json:"sha256"`
}
type Feature struct {
	Dependencies []string `json:"go_dependencies,omitempty"`
	Requires     []string `json:"requires,omitempty"`
	// SharedFiles records feature integration and template composition paths.
	// It does not assign ownership: managed files such as Dockerfile may appear.
	SharedFiles []string `json:"shared_files,omitempty"`
}
type Manifest struct {
	Schema           int                  `json:"schema"`
	Generator        string               `json:"generator"`
	Project          config.Project       `json:"project"`
	Resources        []config.Resource    `json:"resources"`
	Files            map[string]OwnedFile `json:"files"`
	Features         map[string]Feature   `json:"features"`
	Ownership        map[string]Ownership `json:"ownership,omitempty"`
	OwnershipDefault Ownership            `json:"ownership_default,omitempty"`
}
type artifact struct {
	body    []byte
	feature string
}
type Data struct {
	config.Project
	Resources []config.Resource
	Resource  config.Resource
	Version   int
	Spec      string
	Context   ProjectContext
	Generator string
}
type Engine struct{ Version string }

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func rejectSymlinks(root, path string) error {
	cur := root
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink %s", cur)
		}
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func render(name string, d Data) ([]byte, error) {
	path := "templates/" + name + ".tmpl"
	if name == "base/AGENTS.md" {
		path = "templates/base/AGENTS.md"
	}
	b, err := templates.ReadFile(path)
	if err != nil {
		return nil, err
	}
	t, err := template.New(name).Funcs(template.FuncMap{"join": strings.Join, "add": func(a, b int) int { return a + b }}).Option("missingkey=error").Parse(string(b))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err = t.Execute(&out, d); err != nil {
		return nil, fmt.Errorf("render %s: %w", name, err)
	}
	return out.Bytes(), nil
}
func add(files map[string]artifact, path, name, feature string, d Data) error {
	b, err := render(name, d)
	if err != nil {
		return err
	}
	if strings.HasSuffix(path, ".go") {
		b, err = format.Source(b)
		if err != nil {
			return fmt.Errorf("format %s: %w", path, err)
		}
	}
	files[path] = artifact{b, feature}
	return nil
}
func (e Engine) compose(p config.Project, resources []config.Resource) (map[string]artifact, error) {
	files, err := e.composeSource(p, resources)
	if err != nil {
		return nil, err
	}
	if err := applyModuleData(p, files); err != nil {
		return nil, err
	}
	return files, nil
}

func (e Engine) composeSource(p config.Project, resources []config.Resource) (map[string]artifact, error) {
	d := Data{Project: p, Resources: resources, Context: architecture(p, resources), Generator: e.Version}
	files := map[string]artifact{}
	if p.OpenAPI {
		spec, err := OpenAPISpec(p, resources)
		if err != nil {
			return nil, err
		}
		d.Spec = string(spec)
	}
	for _, spec := range projectArtifacts(p) {
		if err := add(files, spec.path, spec.template, spec.feature, d); err != nil {
			return nil, err
		}
	}
	for _, set := range resourceArtifactSpecs(p, resources) {
		d.Resource, d.Version = set.resource, set.version
		for _, spec := range set.specs {
			if err := add(files, spec.path, spec.template, spec.feature, d); err != nil {
				return nil, err
			}
		}
	}
	return files, nil
}
func manifest(p config.Project, rs []config.Resource, v string, files map[string]artifact) Manifest {
	m := Manifest{Schema: ManifestSchema, Generator: v, Project: p, Resources: rs, Files: map[string]OwnedFile{}, Features: ExpectedFeatures(p, rs), Ownership: map[string]Ownership{ManifestName: Managed}, OwnershipDefault: Application}
	for path, a := range files {
		m.Files[path] = OwnedFile{Feature: a.feature, SHA256: digest(a.body)}
		m.Ownership[path] = classify(path, a.feature)
	}
	return m
}
func writeFiles(root string, files map[string]artifact, m Manifest) error {
	for path, a := range files {
		target := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(target, a.body, 0644); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, ManifestName), append(b, '\n'), 0644)
}
func (e Engine) New(ctx context.Context, parent string, p config.Project, verify bool) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	p.Defaults()
	if err := p.Validate(); err != nil {
		return "", err
	}
	parent, err := filepath.Abs(parent)
	if err != nil {
		return "", err
	}
	target := filepath.Join(parent, p.Name)
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		return "", fmt.Errorf("destination %s exists or cannot be inspected; choose a new project name", target)
	}
	stage, err := os.MkdirTemp(parent, ".gbme-stage-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	files, err := e.compose(p, nil)
	if err != nil {
		return "", err
	}
	m := manifest(p, nil, e.Version, files)
	if err = writeFiles(stage, files, m); err != nil {
		return "", err
	}
	if verify {
		if err = testAndBuild(ctx, stage, "-mod=readonly"); err != nil {
			return "", err
		}
		for _, path := range []string{"go.mod", "go.sum"} {
			b, err := os.ReadFile(filepath.Join(stage, path))
			if err == nil {
				m.Files[path] = OwnedFile{Feature: "core", SHA256: digest(b)}
				m.Ownership[path] = Shared
			}
		}
		b, _ := json.MarshalIndent(m, "", "  ")
		if err = os.WriteFile(filepath.Join(stage, ManifestName), append(b, '\n'), 0644); err != nil {
			return "", err
		}
	}
	// Reserve the destination exclusively. Publish with exclusive file creation,
	// and clean up only files/directories created by this invocation on failure.
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if err = os.Mkdir(target, 0755); err != nil {
		return "", err
	}
	var published []string
	directories := []string{target}
	cleanup := func() {
		for _, path := range published {
			_ = os.Remove(path)
		}
		for i := len(directories) - 1; i >= 0; i-- {
			_ = os.Remove(directories[i])
		}
	}
	err = filepath.WalkDir(stage, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		dest := filepath.Join(target, rel)
		if entry.IsDir() {
			if err = os.Mkdir(dest, 0755); err != nil {
				return err
			}
			directories = append(directories, dest)
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		published = append(published, dest)
		_, err = f.Write(body)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		return closeErr
	})
	if err != nil {
		cleanup()
		return "", err
	}
	return target, nil
}
func (e Engine) Add(ctx context.Context, root string, r config.Resource, verify bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := r.Validate(); err != nil {
		return err
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(root, ".gbme.lock"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("cannot lock project; another generation may be running: %w", err)
	}
	lock.Close()
	defer os.Remove(filepath.Join(root, ".gbme.lock"))
	m, err := Load(root)
	if err != nil {
		return err
	}
	legacy := m.Schema == 1
	oldManifest, err := os.ReadFile(filepath.Join(root, ManifestName))
	if err != nil {
		return err
	}
	oldRoutes, err := os.ReadFile(filepath.Join(root, ResourceRegistryPath))
	if err != nil {
		return err
	}
	originals := map[string][]byte{ManifestName: oldManifest, ResourceRegistryPath: oldRoutes}
	if r.Persistent && m.Project.Database == "none" {
		return fmt.Errorf("database-backed CRUD requires --database postgres --data-access sql at project creation; use add endpoint for an in-memory example")
	}
	for _, existing := range m.Resources {
		if existing.Name == r.Name {
			return fmt.Errorf("resource %q already exists", r.Name)
		}
	}
	if r.Persistent {
		entries, err := os.ReadDir(filepath.Join(root, "migrations"))
		if err != nil {
			return err
		}
		highest := 1
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".up.sql") && !strings.HasSuffix(name, ".down.sql") {
				continue
			}
			version, err := strconv.Atoi(strings.SplitN(name, "_", 2)[0])
			if err != nil || version < 1 {
				return fmt.Errorf("invalid migration name %q", name)
			}
			if version > highest {
				highest = version
			}
		}
		r.MigrationVersion = highest + 1
	}
	rs := append(append([]config.Resource{}, m.Resources...), r)
	files, err := e.compose(m.Project, rs)
	if err != nil {
		return err
	}
	updates := map[string]artifact{}
	route := ResourceRegistryPath
	for path, a := range files {
		isOpenAPI := path == "openapi.json" || path == "internal/server/openapi.go"
		if path == "AGENTS.md" || path == route || strings.HasPrefix(path, "internal/"+r.Name+"/") || (strings.HasPrefix(path, "migrations/") && strings.Contains(path, "_"+r.Name+".")) || (m.Project.OpenAPI && isOpenAPI) {
			updates[path] = a
		}
	}
	for path := range updates {
		// Reject symlinks at every ancestor, including a user-replaced resource directory.
		if err := rejectSymlinks(root, path); err != nil {
			return err
		}
		b, err := os.ReadFile(filepath.Join(root, path))
		if m.Ownership[path] == Application {
			return fmt.Errorf("refusing to regenerate application-owned file %s", path)
		}
		if path == route || (path == "AGENTS.md" && !(legacy && os.IsNotExist(err))) || (m.Project.OpenAPI && (path == "openapi.json" || path == "internal/server/openapi.go")) {
			owner, ok := m.Files[path]
			if err != nil || !ok || digest(b) != owner.SHA256 {
				return fmt.Errorf("%s was modified; restore the generated file before regenerating", path)
			}
			originals[path] = b
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("refusing to overwrite %s", path)
		}
	}
	stage, err := os.MkdirTemp(filepath.Dir(root), ".gbme-add-")
	if err != nil {
		return err
	}
	retainStage := false
	defer func() {
		if !retainStage {
			os.RemoveAll(stage)
		}
	}()
	if verify {
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			if entry.IsDir() {
				if entry.Name() == ".git" {
					return filepath.SkipDir
				}
				return os.MkdirAll(filepath.Join(stage, rel), 0755)
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("cannot verify project containing symlink %s", rel)
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(stage, rel), b, info.Mode().Perm())
		})
		if err != nil {
			return err
		}
	}
	m.Resources = rs
	m.Generator = e.Version
	next := manifest(m.Project, rs, e.Version, files)
	m.Features = next.Features
	m.Schema = ManifestSchema
	for path, a := range updates {
		m.Files[path] = OwnedFile{a.feature, digest(a.body)}
		m.Ownership[path] = next.Ownership[path]
	}
	if err = writeFiles(stage, updates, m); err != nil {
		return err
	}
	if verify {
		if err = Verify(ctx, stage); err != nil {
			return err
		}
	}
	// Roll back published files and the registry if a write fails.
	if err = ctx.Err(); err != nil {
		return err
	}
	checkOriginal := func(path string) error {
		if err := rejectSymlinks(root, path); err != nil {
			return err
		}
		current, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			return err
		}
		if !bytes.Equal(current, originals[path]) {
			return fmt.Errorf("%s changed during verification; refusing to overwrite it", path)
		}
		return nil
	}
	for path := range originals {
		if err := checkOriginal(path); err != nil {
			return err
		}
	}
	// Keep every replaced file in staging so a later publication failure can
	// restore routes, both OpenAPI artifacts, and their ownership manifest.
	backup, err := os.MkdirTemp(stage, ".gbme-backup-")
	if err != nil {
		return err
	}
	for path, body := range originals {
		info, err := os.Stat(filepath.Join(root, path))
		if err != nil {
			return err
		}
		dest := filepath.Join(backup, path)
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(dest, body, info.Mode().Perm()); err != nil {
			return err
		}
	}
	var created []string
	var dirs []string
	var replaced []string
	rollback := func(cause error) error {
		for _, p := range created {
			if err := os.Remove(filepath.Join(root, p)); err != nil && !os.IsNotExist(err) {
				cause = errors.Join(cause, fmt.Errorf("remove %s during rollback: %w", p, err))
			}
		}
		for i := len(dirs) - 1; i >= 0; i-- {
			if err := os.Remove(dirs[i]); err != nil && !os.IsNotExist(err) {
				cause = errors.Join(cause, fmt.Errorf("remove directory during rollback: %w", err))
			}
		}
		for i := len(replaced) - 1; i >= 0; i-- {
			path := replaced[i]
			if err := os.Rename(filepath.Join(backup, path), filepath.Join(root, path)); err != nil {
				retainStage = true
				cause = errors.Join(cause, fmt.Errorf("restore %s during rollback: %w; original files retained at %s", path, err, backup))
			}
		}
		return cause
	}
	paths := make([]string, 0, len(updates))
	for path := range updates {
		if path != route {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	// Files that already exist and are regenerated (openapi.json / openapi.go)
	// are moved atomically from staging rather than created exclusively.
	renamed := []string{}
	for _, path := range paths {
		if _, ok := originals[path]; ok {
			if path != "AGENTS.md" {
				renamed = append(renamed, path)
			}
			continue
		}
		dest := filepath.Join(root, path)
		dir := filepath.Dir(dest)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			if err = os.MkdirAll(dir, 0755); err != nil {
				return rollback(err)
			}
			dirs = append(dirs, dir)
		}
		f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return rollback(err)
		}
		created = append(created, path)
		_, err = f.Write(updates[path].body)
		closeErr := f.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			return rollback(err)
		}
	}
	replacements := append(renamed, route)
	if _, ok := originals["AGENTS.md"]; ok {
		replacements = append(replacements, "AGENTS.md")
	}
	for _, path := range append(replacements, ManifestName) {
		if err := checkOriginal(path); err != nil {
			return rollback(err)
		}
		if err = os.Rename(filepath.Join(stage, path), filepath.Join(root, path)); err != nil {
			return rollback(err)
		}
		replaced = append(replaced, path)
	}
	return nil
}
