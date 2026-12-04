# {{.Name}} — agent guide
<!-- GBME-generated; context-schema: {{.Context.Schema}}; manifest-schema: {{.Context.ManifestSchema}}; generator: {{.Generator}} -->
<!-- Integrity: .gbme.json files["AGENTS.md"].sha256; refresh: gbme add. -->

## 1. Project overview

Independently runnable Go 1.24+ backend; module `{{.Module}}`.
HTTP: **{{.HTTP}}** ({{.Context.HTTPStatus}}). Database: {{.Context.Database}}.
Cache: {{.Context.Cache}}. Enabled features: {{join .Context.Features ", "}}.
{{if .Resources}}{{range .Context.Resources}}- `{{.Path}}`: `{{.Route}}`, {{join .Methods ", "}}; {{.Storage}}.
{{end}}{{else}}No application resources registered yet; the feature guide below shows paths created by `gbme add`.
{{end}}
## 2. Architecture

{{range .Context.Components}}- `{{.Path}}`: {{.Responsibility}}
{{end}}
{{range .Context.Lifecycle}}- {{.}}
{{end}}{{if eq .HTTP "fiber"}}Handlers pass `f.UserContext()`; decode `bytes.NewReader(f.Body())`.
{{else if eq .HTTP "gin"}}Handlers pass `g.Request.Context()`; decode `g.Request.Body`. Gin trusts no proxies by default.
{{else}}Handlers pass `r.Context()`; decode `r.Body`. Router is `*http.ServeMux`.
{{end}}
## 3. Existing capabilities

{{range .Context.Capabilities}}- {{.}}
{{end}}
## 4. Coding conventions

{{range .Context.Conventions}}- {{.}}
{{end}}- `PartialInput = Input` reuses pointer fields; `ValidatePartial` checks present values.
- String fields use `api.ValidateString` (255 characters; email validation for `email`).
- Keep tests beside implementation in `*_test.go`; keep domain code in its resource package.

## 5. How to add a new feature

```sh
gbme add endpoint users --fields name:string,email:string --method GET,POST --verify
{{if eq .Database "postgres"}}gbme add resource products --fields name:string,price:float64 --crud --verify
make migrate-up
{{end}}```

1. DTOs: edit `internal/users/model.go` (`Record` output and pointer-valued `Input`).
   Example: `Name *string` with JSON tag `name`; validate required input before dereferencing.
2. Service: add business rules to `internal/users/service.go`; `NewService(store Store)` injects storage.
3. Repository seam: extend the `Store` interface in that service file and every implementation/test double together.
{{if eq .Database "postgres"}}   Persistent `internal/products/repository.go` uses `NewRepository(db *sql.DB)`,
   `QueryContext` / `QueryRowContext` / `ExecContext`, SQL placeholders, and `api.ErrNotFound`.
{{else}}   Generated endpoints use `NewMemoryStore()`; its data resets on restart. Implement Store for other application storage.
{{end}}4. HTTP: edit `internal/users/handler.go`; `NewHandler(service *Service)` uses the service.
   Reuse `api.Decode`, validation, success/error envelopes and existing request contexts.
5. Routes: `Handler.Register` registers `/api/v1/users` on
   {{if eq .HTTP "fiber"}}`*fiber.App` using `router.Group` and `group.Get/Post`.
   {{else if eq .HTTP "gin"}}`*gin.Engine` using `router.Group` and `group.GET/POST`.
   {{else}}`*http.ServeMux` using `router.HandleFunc("GET /api/v1/users", h.List)`.
{{end}}6. Wiring: `gbme add` updates `internal/server/resources_gen.go` with
   `res_users.NewHandler(res_users.NewService(res_users.NewMemoryStore())).Register(router)`.
{{if eq .Database "postgres"}}   Persistent resources substitute `res_products.NewRepository(d.DB)`.
{{end}}   Reuse `Dependencies`; follow the shared `server.go` registration workflow below for custom routes.
{{if eq .Database "postgres"}}7. Migrations: generated CRUD adds `migrations/NNNNNN_products.up.sql` and `.down.sql`.
   Create additional SQL with `NAME=add_index make migrate-create`; apply with `make migrate-up`.
   Allocate new versions; never rewrite applied SQL. Startup does not run migrations.
{{else}}7. This selection has no database migrations; no schema step is required for in-memory endpoints.
{{end}}8. Tests: extend `internal/users/service_test.go` and `handler_test.go` using `NewMemoryStore()`.
{{if eq .Database "postgres"}}   Persistent `repository_test.go` uses a disposable `TEST_DATABASE_URL` and a temporary table.
{{end}}{{if .OpenAPI}}9. OpenAPI: `gbme add` refreshes `openapi.json` and `internal/server/openapi.go`.
   For custom routes/DTO changes, update both deliberately and test the served spec; there is no custom merge hook.
{{else}}9. No API specification is generated for this selection.
{{end}}
## 6. Protected files and modification rules

`.gbme.json` schema 2 separates feature/hash tracking from `ownership` classifications.
- **managed**: entrypoint, config, API helpers{{if eq .Database "postgres"}}, database helpers/notes example and initial notes migration{{end}}{{if .Redis}}, cache helpers{{end}}{{if .Docker}}, Docker artifacts{{end}}{{if .OpenAPI}}, embedded OpenAPI Go artifact{{end}}, infrastructure tests, license and manifest.
  Do not manually rewrite managed infrastructure. A new dependency or middleware can require a deliberate, minimal coordinated change.
- **shared**: integration and documentation files listed below; preserve existing behavior.
- **application**: `internal/<resource>/`, resource migration pairs and additional user-created files.
  Implement business functionality here; `gbme add` never rewrites existing resource implementations.
{{range .Context.SharedFiles}}- `{{.Path}}`: {{.Workflow}}
{{end}}
Untracked files/directories default to application ownership; a folder name alone grants no infrastructure edit permission.
{{if .Docker}}A managed `Dockerfile` can appear in feature-level `features.*.shared_files`; those lists describe composition, independently of ownership.
{{end}}`.gbme.json` has no self-hash; context omits `modified` when status is unknown, including untracked files.
Edited registry, AGENTS or OpenAPI artifacts block `gbme add`; preserve edits separately and restore the recorded generated version before retrying.

## 7. Development and verification

Export environment variables; the app does not load `.env` itself.
{{range .Context.Environment}}- `{{.Name}}`: {{.Requirement}}.
{{end}}Commands from the project root:
{{range .Context.Commands}}- {{.Name}}: `{{.Command}}`.
{{end}}{{if eq .Database "postgres"}}Start PostgreSQL with matching credentials before native run/migrations; Make uses pinned golang-migrate (first use needs download).
{{end}}{{if .Redis}}Cache unit tests use an in-process RESP fixture; integration tests skip without `TEST_REDIS_URL`.
{{end}}{{if .Docker}}Copy `.env.example` to `.env` before Compose. Rebuild/restart the app after adding routes.
{{end}}Generated default tests do not require external services.

## 8. AI agent instructions

- Read this AGENTS.md before making changes; inspect `gbme context --format json` when GBME is installed.
- Reuse infrastructure; avoid duplicate database connections, configuration loaders, loggers, middleware and server initialization.
- Follow existing DTO/service/Store/Handler patterns and explicit dependency injection.
- Prefer application files; use documented shared extension points and avoid unnecessary infrastructure edits.
- Never silently remove existing functionality; preserve the generated layout and architecture.
- Add tests for new functionality and run the relevant development checks above.
