# minimal — agent guide
<!-- GBME-generated; context-schema: 1; manifest-schema: 2; generator: 0.1.0 -->
<!-- Integrity: .gbme.json files["AGENTS.md"].sha256; refresh: gbme add. -->

## 1. Project overview

Independently runnable Go 1.24+ backend; module `minimal`.
HTTP: **stdlib** (supported). Database: none.
Cache: none. Enabled features: core, http, resource:users.
- `internal/users/`: `/api/v1/users`, GET, POST; MemoryStore (bounded example; resets on restart).

## 2. Architecture

- `internal/api/api.go`: Envelope, Success, Failure, Decode, validation, pagination and error mapping.
- `internal/config/config.go`: Load validates exported environment variables; it does not read .env.
- `cmd/server/main.go`: run constructs dependencies, starts HTTP, handles signals and drains requests before closing clients.
- `internal/server/server.go`: New owns routing, middleware, health/readiness and the server lifecycle.
- `internal/users/`: model.go DTOs, service.go business rules/Store, handler.go HTTP and tests; MemoryStore (bounded example; resets on restart).
- `internal/server/resources_gen.go`: registerResources wires generated handlers, services and stores.

- cmd/server.run creates the slog logger, calls config.Load and builds server.Dependencies once.
- server.New builds middleware and routes; requests flow through middleware -> Handler -> Service -> Store -> api envelope.
- SIGINT/SIGTERM triggers bounded HTTP shutdown before deferred dependency closure.
Handlers pass `r.Context()`; decode `r.Body`. Router is `*http.ServeMux`.

## 3. Existing capabilities

- GET /health is liveness; GET /ready checks enabled dependencies with a two-second deadline.
- CORS uses exact CORS_ORIGINS; X-Request-ID is generated per request; OPTIONS is handled centrally.
- JSON bodies are limited to 1 MiB; api.Decode rejects unknown fields and trailing JSON.
- api.Success and api.Failure wrap JSON; panics and storage failures use error envelopes.
- slog JSON logs include request ID, method, path, status and duration.
- Environment validation, HTTP timeouts and graceful shutdown are already provided.

## 4. Coding conventions

- Use lowercase resource package names under internal/<name>; exported Go names use PascalCase and JSON/SQL fields use snake_case.
- Keep Record and pointer-valued Input DTOs in model.go; Input.Validate distinguishes missing fields from zero/false values.
- Put business rules in Service, storage behind its Store interface, and HTTP decoding/status handling in Handler.
- Inject dependencies explicitly: NewHandler(NewService(store)); use the existing server.Dependencies.
- Reuse api.Decode, api.Page, api.ID, api.Success, api.Failure and api.ErrorResponse; map missing records to api.ErrNotFound.
- Handler.Register owns /api/v1/<name> routes; keep resources_gen.go generated.
- Manifest features.*.shared_files records feature integration and composition independently of ownership classifications. Managed files can appear in these lists.
- POST returns 201; successful JSON reads/updates return 200; DELETE returns an empty 204 when enabled.
- `PartialInput = Input` reuses pointer fields; `ValidatePartial` checks present values.
- String fields use `api.ValidateString` (255 characters; email validation for `email`).
- Keep tests beside implementation in `*_test.go`; keep domain code in its resource package.

## 5. How to add a new feature

```sh
gbme add endpoint users --fields name:string,email:string --method GET,POST --verify
```

1. DTOs: edit `internal/users/model.go` (`Record` output and pointer-valued `Input`).
   Example: `Name *string` with JSON tag `name`; validate required input before dereferencing.
2. Service: add business rules to `internal/users/service.go`; `NewService(store Store)` injects storage.
3. Repository seam: extend the `Store` interface in that service file and every implementation/test double together.
   Generated endpoints use `NewMemoryStore()`; its data resets on restart. Implement Store for other application storage.
4. HTTP: edit `internal/users/handler.go`; `NewHandler(service *Service)` uses the service.
   Reuse `api.Decode`, validation, success/error envelopes and existing request contexts.
5. Routes: `Handler.Register` registers `/api/v1/users` on
   `*http.ServeMux` using `router.HandleFunc("GET /api/v1/users", h.List)`.
6. Wiring: `gbme add` updates `internal/server/resources_gen.go` with
   `res_users.NewHandler(res_users.NewService(res_users.NewMemoryStore())).Register(router)`.
   Reuse `Dependencies`; follow the shared `server.go` registration workflow below for custom routes.
7. This selection has no database migrations; no schema step is required for in-memory endpoints.
8. Tests: extend `internal/users/service_test.go` and `handler_test.go` using `NewMemoryStore()`.
9. No API specification is generated for this selection.

## 6. Protected files and modification rules

`.gbme.json` schema 2 separates feature/hash tracking from `ownership` classifications.
- **managed**: entrypoint, config, API helpers, infrastructure tests, license and manifest.
  Do not manually rewrite managed infrastructure. A new dependency or middleware can require a deliberate, minimal coordinated change.
- **shared**: integration and documentation files listed below; preserve existing behavior.
- **application**: `internal/<resource>/`, resource migration pairs and additional user-created files.
  Implement business functionality here; `gbme add` never rewrites existing resource implementations.
- `.env.example`: Document application variables; config.Load reads exported variables.
- `.gitignore`: Add application-specific ignore rules.
- `AGENTS.md`: Generated context; gbme add refreshes it with hash protection. Put personal instructions in a separate application document.
- `Makefile`: Add application tasks alongside generated run/test/build targets.
- `README.md`: Project documentation; add application usage. gbme add preserves it.
- `go.mod`: Add application dependencies with Go tooling; keep the generated Go minimum version.
- `go.sum`: Maintained by Go tooling when dependencies require checksums.
- `internal/server/resources_gen.go`: Use gbme add; never hand-edit this hash-protected registry.
- `internal/server/server.go`: Keep custom handlers and business logic in application-owned packages. Register them with a minimal integration edit in internal/server/server.go inside New on mux (*http.ServeMux), before the catch-all, beside registerResources. Preserve existing middleware, health/readiness routes, generated resource registration (registerResources), and catch-all behavior. Route registration is an explicit integration site, not an independent plugin or hook system.

Untracked files/directories default to application ownership; a folder name alone grants no infrastructure edit permission.
`.gbme.json` has no self-hash; context omits `modified` when status is unknown, including untracked files.
Edited registry, AGENTS or OpenAPI artifacts block `gbme add`; preserve edits separately and restore the recorded generated version before retrying.

## 7. Development and verification

Export environment variables; the app does not load `.env` itself.
- `CORS_ORIGINS`: optional comma-separated exact http(s) origins; empty denies cross-origin requests.
- `HOST`: default 0.0.0.0.
- `IDLE_TIMEOUT`: default 60s.
- `PORT`: default 8080.
- `READ_TIMEOUT`: default 10s.
- `SHUTDOWN_TIMEOUT`: default 10s.
- `WRITE_TIMEOUT`: default 15s.
Commands from the project root:
- build: `make build`.
- dependencies: `go mod tidy`.
- environment: `cp .env.example .env; set -a; . ./.env; set +a`.
- format: `go fmt ./...`.
- race: `go test -race ./...`.
- run: `go run ./cmd/server`.
- test: `go test ./...`.
- vet: `go vet ./...`.
Generated default tests do not require external services.

## 8. AI agent instructions

- Read this AGENTS.md before making changes; inspect `gbme context --format json` when GBME is installed.
- Reuse infrastructure; avoid duplicate database connections, configuration loaders, loggers, middleware and server initialization.
- Follow existing DTO/service/Store/Handler patterns and explicit dependency injection.
- Prefer application files; use documented shared extension points and avoid unnecessary infrastructure edits.
- Never silently remove existing functionality; preserve the generated layout and architecture.
- Add tests for new functionality and run the relevant development checks above.
