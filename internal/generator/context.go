package generator

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"go-boiletplate-made-easy/internal/config"
)

const ContextSchema = 1

type Component struct {
	Name           string `json:"name"`
	Path           string `json:"path"`
	Responsibility string `json:"responsibility"`
}
type ExtensionPoint struct {
	Name     string   `json:"name"`
	Paths    []string `json:"paths"`
	Symbol   string   `json:"symbol"`
	Workflow string   `json:"workflow"`
}
type SharedFile struct {
	Path     string `json:"path"`
	Workflow string `json:"workflow"`
}
type ContextResource struct {
	config.Resource
	Path    string `json:"path"`
	Route   string `json:"route"`
	Storage string `json:"storage"`
}
type ContextFile struct {
	Classification Ownership `json:"classification"`
	Generated      bool      `json:"generated"`
	Feature        string    `json:"feature,omitempty"`
	// Modified is omitted when no recorded hash exists, including the manifest itself.
	Modified *bool `json:"modified,omitempty"`
}
type FileContext struct {
	Default Ownership              `json:"default"`
	Files   map[string]ContextFile `json:"files"`
}
type DevelopmentCommand struct {
	Name    string `json:"name"`
	Command string `json:"command"`
}
type EnvironmentVariable struct {
	Name        string `json:"name"`
	Requirement string `json:"requirement"`
}

// ProjectContext is the offline context contract. Its JSON schema is checked in
// at docs/context.schema.json. No machine-specific root, timestamp or source body
// is included, so the same project state produces identical output.
type ProjectContext struct {
	Schema         int               `json:"schema"`
	ManifestSchema int               `json:"manifest_schema"`
	Generator      string            `json:"generator"`
	Project        config.Project    `json:"project"`
	HTTPStatus     string            `json:"http_status"`
	Database       string            `json:"database"`
	Cache          string            `json:"cache"`
	Features       []string          `json:"features"`
	Components     []Component       `json:"components"`
	Resources      []ContextResource `json:"resources"`
	Ownership      FileContext       `json:"ownership"`
	// SharedFiles documents ownership-level shared workflows. Feature composition
	// participation remains in Manifest.Features[*].SharedFiles.
	SharedFiles     []SharedFile          `json:"shared_files"`
	ExtensionPoints []ExtensionPoint      `json:"extension_points"`
	Capabilities    []string              `json:"capabilities"`
	Conventions     []string              `json:"conventions"`
	Lifecycle       []string              `json:"lifecycle"`
	Environment     []EnvironmentVariable `json:"environment"`
	Commands        []DevelopmentCommand  `json:"commands"`
	Warnings        []string              `json:"warnings"`
}

// architecture documents existing template contracts using the same normalized
// choices and resource specifications used by compose. It never discovers or
// guesses capabilities from arbitrary directory names.
func architecture(p config.Project, resources []config.Resource) ProjectContext {
	c := ProjectContext{
		Schema: ContextSchema, ManifestSchema: ManifestSchema, Project: p,
		HTTPStatus: "supported", Database: "none", Cache: "none",
		Features: []string{}, Resources: []ContextResource{}, Warnings: []string{},
		Ownership: FileContext{Default: Application, Files: map[string]ContextFile{}},
		Components: []Component{
			{"entrypoint", "cmd/server/main.go", "run constructs dependencies, starts HTTP, handles signals and drains requests before closing clients."},
			{"configuration", "internal/config/config.go", "Load validates exported environment variables; it does not read .env."},
			{"api", "internal/api/api.go", "Envelope, Success, Failure, Decode, validation, pagination and error mapping."},
			{"http", "internal/server/server.go", "New owns routing, middleware, health/readiness and the server lifecycle."},
			{"resource_registry", "internal/server/resources_gen.go", "registerResources wires generated handlers, services and stores."},
		},
		Capabilities: []string{
			"GET /health is liveness; GET /ready checks enabled dependencies with a two-second deadline.",
			"CORS uses exact CORS_ORIGINS; X-Request-ID is generated per request; OPTIONS is handled centrally.",
			"JSON bodies are limited to 1 MiB; api.Decode rejects unknown fields and trailing JSON.",
			"api.Success and api.Failure wrap JSON; panics and storage failures use error envelopes.",
			"slog JSON logs include request ID, method, path, status and duration.",
			"Environment validation, HTTP timeouts and graceful shutdown are already provided.",
		},
		Conventions: []string{
			"Use lowercase resource package names under internal/<name>; exported Go names use PascalCase and JSON/SQL fields use snake_case.",
			"Keep Record and pointer-valued Input DTOs in model.go; Input.Validate distinguishes missing fields from zero/false values.",
			"Put business rules in Service, storage behind its Store interface, and HTTP decoding/status handling in Handler.",
			"Inject dependencies explicitly: NewHandler(NewService(store)); use the existing server.Dependencies.",
			"Reuse api.Decode, api.Page, api.ID, api.Success, api.Failure and api.ErrorResponse; map missing records to api.ErrNotFound.",
			"Handler.Register owns /api/v1/<name> routes; keep resources_gen.go generated.",
			"Manifest features.*.shared_files records feature integration and composition independently of ownership classifications. Managed files can appear in these lists.",
			"POST returns 201; successful JSON reads/updates return 200; DELETE returns an empty 204 when enabled.",
		},
		Lifecycle: []string{
			"cmd/server.run creates the slog logger, calls config.Load and builds server.Dependencies once.",
		},
		Environment: []EnvironmentVariable{
			{"HOST", "default 0.0.0.0"}, {"PORT", "default 8080"},
			{"READ_TIMEOUT", "default 10s"}, {"WRITE_TIMEOUT", "default 15s"},
			{"IDLE_TIMEOUT", "default 60s"}, {"SHUTDOWN_TIMEOUT", "default 10s"},
			{"CORS_ORIGINS", "optional comma-separated exact http(s) origins; empty denies cross-origin requests"},
		},
		Commands: []DevelopmentCommand{
			{"dependencies", "go mod download"},
			{"environment", "cp .env.example .env; set -a; . ./.env; set +a"},
			{"run", "go run ./cmd/server"},
			{"test", "go test ./..."},
			{"race", "go test -race ./..."},
			{"format", "go fmt ./..."},
			{"vet", "go vet ./..."},
			{"build", "make build"},
		},
	}
	if p.HTTP == "gin" {
		c.HTTPStatus = "preview"
	}
	c.ExtensionPoints = []ExtensionPoint{
		{"resources", []string{"internal/server/resources_gen.go"}, "registerResources",
			"Use gbme add endpoint NAME --fields name:string --verify; GBME wires Handler -> Service -> MemoryStore and refreshes generated context."},
		{"routes", []string{"internal/server/server.go"}, "New",
			routeWorkflow(p)},
		{"dependencies", []string{"cmd/server/main.go", "internal/server/server.go"}, "run / Dependencies / New",
			"Reuse existing dependencies in application constructors. A genuinely new dependency requires a deliberate coordinated infrastructure change to run and Dependencies, including shutdown; no plugin hook exists."},
		{"middleware", []string{"internal/server/server.go"}, "New",
			"Existing explicit integration site: " + map[string]string{"stdlib": "middleware wraps the mux", "fiber": "app.Use installs middleware before routes", "gin": "router.Use installs middleware before routes"}[p.HTTP] + ". Extend deliberately here; no external middleware registry exists."},
	}
	if p.Database == "postgres" {
		c.Database = "PostgreSQL via database/sql with pgx/v5 driver; one shared *sql.DB pool"
		c.Components = append(c.Components, Component{"database", "internal/database/database.go", "Open configures and pings the pool; Transaction scopes commit/rollback."}, Component{"notes_example", "internal/database/notes.go", "AddNote demonstrates parameterized SQL in a transaction."}, Component{"migrations", "migrations/", "Numbered up/down SQL, applied separately from application startup."})
		c.Capabilities = append(c.Capabilities, "PostgreSQL pool, parameterized SQL, transaction helper and numbered golang-migrate migrations.")
		c.Lifecycle = append(c.Lifecycle, "database.Open pings at startup; inject deps.DB into NewRepository. Reuse database.Transaction for atomic work.")
		c.Environment = append(c.Environment, EnvironmentVariable{"DATABASE_URL", "required PostgreSQL URL"}, EnvironmentVariable{"DB_MAX_OPEN", "default 10"}, EnvironmentVariable{"DB_MAX_IDLE", "default 5; must not exceed DB_MAX_OPEN"}, EnvironmentVariable{"TEST_DATABASE_URL", "optional disposable database for integration tests"})
		c.Commands = append(c.Commands, DevelopmentCommand{"migrate_up", "make migrate-up"}, DevelopmentCommand{"migrate_down", "make migrate-down"}, DevelopmentCommand{"migrate_status", "make migrate-status"}, DevelopmentCommand{"migrate_create", "NAME=add_index make migrate-create"})
		c.ExtensionPoints[0].Workflow += " For persistence use gbme add resource NAME --fields name:string --crud --verify, then make migrate-up."
		c.ExtensionPoints = append(c.ExtensionPoints, ExtensionPoint{"migrations", []string{"migrations/"}, "", "Create application SQL with NAME=add_index make migrate-create. gbme add allocates resource migrations after the highest existing version. Never rewrite applied migrations."})
		c.Conventions = append(c.Conventions, "Persistent repositories accept *sql.DB, use context-aware parameterized queries and translate sql.ErrNoRows to api.ErrNotFound. PUT replaces fields; PATCH keeps omitted fields and rejects empty input.")
	}
	if p.Redis {
		c.Cache = "Redis via internal/cache.Client (go-redis/v9)"
		c.Components = append(c.Components, Component{"cache", "internal/cache/cache.go", "Open, Ping, Get, Set and Example; keys use gbme: prefix and positive TTLs."})
		c.Capabilities = append(c.Capabilities, "Redis client and GET /api/v1/cache/example; cache misses populate a value with a 60-second TTL.")
		c.Lifecycle = append(c.Lifecycle, "cache.Open pings at startup; reuse deps.Cache.Get/Set with request context and a positive TTL.")
		c.Environment = append(c.Environment, EnvironmentVariable{"REDIS_URL", "default redis://localhost:6379/0; rediss:// supported"}, EnvironmentVariable{"TEST_REDIS_URL", "optional Redis instance for integration tests"})
	}
	c.Lifecycle = append(c.Lifecycle, "server.New builds middleware and routes; requests flow through middleware -> Handler -> Service -> Store -> api envelope.", "SIGINT/SIGTERM triggers bounded HTTP shutdown before deferred dependency closure.")
	if p.Docker {
		c.Components = append(c.Components, Component{"docker", "compose.yaml", "Dockerfile builds a non-root server; Compose starts selected services and checks health."})
		c.Capabilities = append(c.Capabilities, "Multi-stage Dockerfile and Docker Compose with only selected services.")
		c.Commands = append(c.Commands, DevelopmentCommand{"compose_up", "docker compose up --build"}, DevelopmentCommand{"compose_down", "docker compose down"})
		if p.Database == "postgres" {
			c.Environment = append(c.Environment, EnvironmentVariable{"POSTGRES_PASSWORD", "required by Compose; local example supplied in .env.example"})
			c.Commands = append(c.Commands, DevelopmentCommand{"compose_migrate", "docker compose build && docker compose run --rm migrate"})
			c.Lifecycle = append(c.Lifecycle, "Compose waits for the one-shot migrate service before starting HTTP.")
		}
	}
	if p.OpenAPI {
		c.Components = append(c.Components, Component{"openapi", "openapi.json", "OpenAPI 3.0.3 document, mirrored into internal/server/openapi.go and served at GET /openapi.json."})
		c.Capabilities = append(c.Capabilities, "OpenAPI 3.0.3 covers health/readiness and generated resource routes and DTOs.")
		c.ExtensionPoints = append(c.ExtensionPoints, ExtensionPoint{"openapi", []string{"openapi.json", "internal/server/openapi.go"}, "openapiSpec", "gbme add regenerates both artifacts. No custom-spec merge hook exists: custom routes need coordinated document and embedded-spec updates, which block further add until generated artifacts are restored."})
	}
	rs := append([]config.Resource{}, resources...)
	sort.Slice(rs, func(i, j int) bool { return rs[i].Name < rs[j].Name })
	for _, r := range rs {
		r.Fields = append([]config.Field{}, r.Fields...)
		r.Methods = append([]string{}, r.Methods...)
		sort.Strings(r.Methods)
		path := "internal/" + r.Name
		storage := "MemoryStore (bounded example; resets on restart)"
		if r.Persistent {
			storage = "Repository using shared *sql.DB"
		}
		c.Resources = append(c.Resources, ContextResource{r, path + "/", "/api/v1/" + r.Name, storage})
		c.Components = append(c.Components, Component{"resource:" + r.Name, path + "/", "model.go DTOs, service.go business rules/Store, handler.go HTTP and tests; " + storage + "."})
		c.ExtensionPoints = append(c.ExtensionPoints, ExtensionPoint{"store:" + r.Name, []string{path + "/service.go"}, "Store / NewService", "Implement Store in the application package and inject it; unit tests can use MemoryStore or a failingStore. Keep HTTP concerns in Handler."})
	}
	for name := range ExpectedFeatures(p, resources) {
		c.Features = append(c.Features, name)
	}
	sort.Slice(c.Components, func(i, j int) bool { return c.Components[i].Name < c.Components[j].Name })
	c.SharedFiles = sharedWorkflows(p)
	if len(c.SharedFiles) == 0 {
		c.SharedFiles = []SharedFile{}
	}
	sort.Slice(c.ExtensionPoints, func(i, j int) bool { return c.ExtensionPoints[i].Name < c.ExtensionPoints[j].Name })
	sort.Slice(c.Environment, func(i, j int) bool { return c.Environment[i].Name < c.Environment[j].Name })
	sort.Slice(c.Commands, func(i, j int) bool { return c.Commands[i].Name < c.Commands[j].Name })
	sort.Strings(c.Features)
	return c
}

func routeWorkflow(p config.Project) string {
	router := map[string]string{"stdlib": "mux (*http.ServeMux)", "fiber": "app (*fiber.App)", "gin": "router (*gin.Engine)"}[p.HTTP]
	return "Keep custom handlers and business logic in application-owned packages. Register them with a minimal integration edit in internal/server/server.go inside New on " + router + ", before the catch-all, beside registerResources. Preserve existing middleware, health/readiness routes, generated resource registration (registerResources), and catch-all behavior. Route registration is an explicit integration site, not an independent plugin or hook system."
}

func sharedWorkflows(p config.Project) []SharedFile {
	files := []SharedFile{
		{"AGENTS.md", "Generated context; gbme add refreshes it with hash protection. Put personal instructions in a separate application document."},
		{"README.md", "Project documentation; add application usage. gbme add preserves it."},
		{"go.mod", "Add application dependencies with Go tooling; keep the generated Go minimum version."},
		{"go.sum", "Maintained by Go tooling when dependencies require checksums."},
		{".env.example", "Document application variables; config.Load reads exported variables."},
		{".gitignore", "Add application-specific ignore rules."},
		{"Makefile", "Add application tasks alongside generated run/test/build targets."},
		{"internal/server/server.go", routeWorkflow(p)},
		{"internal/server/resources_gen.go", "Use gbme add; never hand-edit this hash-protected registry."},
	}
	if p.OpenAPI {
		files = append(files, SharedFile{"openapi.json", "gbme add regenerates the document and embedded spec together; edited artifacts block regeneration. No custom merge hook exists."})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files
}

// Context reads and validates a project without invoking Go, network services,
// or changing files. Hash differences are observations, not permission to edit.
func Context(root string) (ProjectContext, error) {
	m, err := Load(root)
	if err != nil {
		return ProjectContext{}, err
	}
	c := architecture(m.Project, m.Resources)
	c.ManifestSchema, c.Generator = m.Schema, m.Generator
	expected := ExpectedArtifacts(m.Project, m.Resources)
	expectedFeatures := ExpectedFeatures(m.Project, m.Resources)
	if len(m.Features) != len(expectedFeatures) {
		return c, fmt.Errorf("inconsistent manifest features; restore feature metadata to match project choices and resources")
	}
	for name, want := range expectedFeatures {
		got, ok := m.Features[name]
		if !ok || !sameStrings(got.Requires, want.Requires) || !sameStrings(got.Dependencies, want.Dependencies) {
			return c, fmt.Errorf("inconsistent manifest feature %s; restore its dependencies and requirements", name)
		}
		for _, path := range got.SharedFiles {
			if _, ok := m.Files[path]; !ok {
				if m.Schema == 1 && (path == "go.mod" || path == "go.sum") {
					continue
				}
				return c, fmt.Errorf("feature %s references missing shared file metadata %s", name, path)
			}
		}
	}
	for path, feature := range expected {
		if path == "AGENTS.md" && m.Schema == 1 {
			continue
		}
		file, ok := m.Files[path]
		if m.Schema == 1 && !ok {
			// Schema 1 manifests created without --verify may lack baselines
			// for go.mod/go.sum. Context reports them as untracked shared
			// files without inventing metadata, and add will upgrade the
			// manifest on the next successful run.
			if path == "go.mod" || path == "go.sum" {
				continue
			}
		}
		if !ok || file.Feature != feature {
			return c, fmt.Errorf("missing or inconsistent generated file metadata for %s; restore %s from version control", path, ManifestName)
		}
	}
	c.Ownership.Files[ManifestName] = ContextFile{Classification: Managed, Generated: true}
	paths := make([]string, 0, len(m.Files))
	for path := range m.Files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		file := m.Files[path]
		if err := rejectSymlinks(root, path); err != nil {
			return c, err
		}
		body, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			return c, fmt.Errorf("missing or unreadable generated file %s; restore it from version control: %w", path, err)
		}
		modified := digest(body) != file.SHA256
		c.Ownership.Files[path] = ContextFile{
			Classification: m.Ownership[path], Generated: true, Feature: file.Feature, Modified: &modified,
		}
	}
	// Schema 1 manifests created without --verify may lack baselines for
	// files that exist on disk, most commonly go.mod/go.sum. Report those
	// discovered files with their schema 1 classifications but never
	// invent historical hashes or feature metadata for them.
	if m.Schema == 1 {
		known := map[string]bool{ManifestName: true}
		for path, file := range c.Ownership.Files {
			if file.Generated {
				known[path] = true
			}
		}
		for path, file := range c.Ownership.Files {
			if file.Generated || known[path] {
				continue
			}
			owner := file.Classification
			if _, ok := m.Files[path]; !ok {
				owner = classify(path, "")
			}
			c.Ownership.Files[path] = ContextFile{Classification: owner, Generated: false}
		}
	}
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return c, err
	}
	if ModulePath(mod) != m.Project.Module {
		return c, fmt.Errorf("go.mod module does not match manifest project.module; reconcile the module path")
	}
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "vendor", "bin", ".gbme", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		rel = filepath.ToSlash(rel)
		if rel == ".gbme.lock" {
			return nil
		}
		if _, ok := c.Ownership.Files[rel]; !ok {
			c.Ownership.Files[rel] = ContextFile{Classification: Application}
		}
		return nil
	})
	if err != nil {
		return c, fmt.Errorf("inspect project files: %w", err)
	}
	shared := c.SharedFiles[:0]
	for _, file := range c.SharedFiles {
		if owned, ok := c.Ownership.Files[file.Path]; ok && owned.Classification == Shared {
			shared = append(shared, file)
		}
	}
	// Documented shared workflows only cover files that exist in this
	// project and are classified shared. Optional artifacts (go.sum,
	// openapi.json, ...) remain listed by their feature in the manifest.
	c.SharedFiles = shared
	if len(c.SharedFiles) == 0 {
		c.SharedFiles = []SharedFile{}
	}
	if m.Schema == 1 {
		c.Warnings = append(c.Warnings, "Legacy manifest: ownership inferred in memory; the next successful gbme add upgrades to schema 2 and generates AGENTS.md.")
	}
	if file, ok := c.Ownership.Files["AGENTS.md"]; ok && file.Modified != nil && *file.Modified {
		c.Warnings = append(c.Warnings, "AGENTS.md differs from its recorded hash; review context edits before regeneration.")
	}
	return c, nil
}

func sameStrings(a, b []string) bool {
	x, y := append([]string{}, a...), append([]string{}, b...)
	sort.Strings(x)
	sort.Strings(y)
	return reflect.DeepEqual(x, y)
}

func WriteContext(w io.Writer, c ProjectContext, format string) error {
	if format == "json" {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(c)
	}
	if format != "text" && format != "markdown" {
		return fmt.Errorf("unknown context format %q; choose text, json, or markdown", format)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s — GBME context\n\nContext schema: %d; manifest schema: %d; generator: %s\nModule: %s\nHTTP: %s (%s)\nDatabase: %s\nCache: %s\nFeatures: %s\n", c.Project.Name, c.Schema, c.ManifestSchema, c.Generator, c.Project.Module, c.Project.HTTP, c.HTTPStatus, c.Database, c.Cache, strings.Join(c.Features, ", "))
	b.WriteString("\n## Architecture\n")
	for _, v := range c.Components {
		fmt.Fprintf(&b, "- %s: %s\n", v.Path, v.Responsibility)
	}
	for _, v := range c.Lifecycle {
		fmt.Fprintf(&b, "- %s\n", v)
	}
	b.WriteString("\n## Capabilities\n")
	for _, v := range c.Capabilities {
		fmt.Fprintf(&b, "- %s\n", v)
	}
	b.WriteString("\n## Resources\n")
	if len(c.Resources) == 0 {
		b.WriteString("- None registered.\n")
	}
	for _, v := range c.Resources {
		fmt.Fprintf(&b, "- %s: %s [%s]; %s\n", v.Path, v.Route, strings.Join(v.Methods, ", "), v.Storage)
	}
	b.WriteString("\n## Ownership\n")
	paths := make([]string, 0, len(c.Ownership.Files))
	for path := range c.Ownership.Files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	fmt.Fprintf(&b, "Untracked files default to %s; ignored build/VCS directories are omitted.\n", c.Ownership.Default)
	for _, path := range paths {
		file := c.Ownership.Files[path]
		state := ""
		if file.Modified == nil {
			state = " (modification status unknown)"
		} else if *file.Modified {
			state = " (modified)"
		}
		fmt.Fprintf(&b, "- %s: %s%s\n", path, file.Classification, state)
	}
	b.WriteString("\n## Shared files\n")
	for _, v := range c.SharedFiles {
		fmt.Fprintf(&b, "- %s: %s\n", v.Path, v.Workflow)
	}
	b.WriteString("\n## Extension points\n")
	for _, v := range c.ExtensionPoints {
		fmt.Fprintf(&b, "- %s [%s; %s]: %s\n", v.Name, strings.Join(v.Paths, ", "), v.Symbol, v.Workflow)
	}
	b.WriteString("\n## Conventions\n")
	for _, v := range c.Conventions {
		fmt.Fprintf(&b, "- %s\n", v)
	}
	b.WriteString("\n## Environment\n")
	for _, v := range c.Environment {
		fmt.Fprintf(&b, "- %s: %s\n", v.Name, v.Requirement)
	}
	b.WriteString("\n## Development and verification\n")
	for _, v := range c.Commands {
		fmt.Fprintf(&b, "- %s: %s\n", v.Name, v.Command)
	}
	if len(c.Warnings) > 0 {
		b.WriteString("\n## Warnings\n")
		for _, v := range c.Warnings {
			fmt.Fprintf(&b, "- %s\n", v)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// ModulePath reads the module directive without invoking Go tooling.
func ModulePath(mod []byte) string {
	module := ""
	for _, line := range strings.Split(string(mod), "\n") {
		words := strings.Fields(line)
		if len(words) >= 2 && words[0] == "module" {
			module = words[1]
			if unquoted, err := strconv.Unquote(module); err == nil {
				module = unquoted
			}
			break
		}
	}
	return module
}
