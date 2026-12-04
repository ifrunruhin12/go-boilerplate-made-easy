# Validation record

## Milestone 2.1 interactive project inspection

The following passed with Go 1.27.4 on Linux. The Go checks used
`GOCACHE=/tmp/gbme-verify-buildcache`, `GOPROXY=off`, and `GONOPROXY=none`.

```sh
go fmt ./...
go test -count=1 ./...
go test -count=1 -race ./...
go vet ./...
go build ./...
git diff --check
```

- Model tests cover summary fields and ownership, canonical text and JSON
  context, context errors and scrolling, all verification statuses, strict
  mode, running and timed-out Go reports, cancellation, and existing projects.
- An interactive tmux PTY walkthrough generated a full preset with OpenAPI,
  opened context in both formats, completed offline and Go verification, and
  showed a strict-mode warning with its affected file. The walkthrough resized
  the terminal to 45×15 during Go verification and scrolled the result.
- A second PTY run opened an existing project and canceled a delayed Go test
  process with Esc. The process exited and the wizard returned to the summary.
- The built binary also passed non-interactive generation, both context formats,
  and offline, JSON, Go, and strict Go verification outside the wizard.

## Go dependency metadata follow-up

The original module template listed direct dependencies and curated indirect
pins. Only generation with `--verify` ran module resolution. On an old full
preset, `go mod download` produced 14 checksum lines and read-only package
loading still failed. The same failure reproduced with Gin, Fiber, PostgreSQL,
and Redis individually. Stdlib without dependencies passed. A scratch
`go mod tidy` removed the curated `testify` pin in several configurations.

Go 1.24.13 generated the bundled dependency metadata using
`go list -mod=mod -deps -test ./...` across Linux, macOS, and Windows package
loads. The refresh checked the Go directive and every existing pin. An offline
run of the read-only module matrix with Go 1.24.13 passed all 12 configurations.

The following passed with Go 1.27.4 on Linux, using
`GOCACHE=/tmp/gbme-verify-buildcache`, `GOPROXY=off`, and `GONOPROXY=none`.

```sh
go test -count=1 ./...
go test -count=1 -race ./...
go vet ./...
go build ./...
git diff --check
GBME_MATRIX=1 GBME_GIN_MATRIX=1 go test -count=1 ./...
```

- A fresh full-preset CLI run generated 53 checksum lines with no Go executable
  on PATH and an empty module cache. With Go 1.24.13 and a warm cache,
  `go test ./...`, `go vet ./...`, `go build ./...`, and
  `gbme verify --go --strict --format json` passed without dependency preparation.
- Removing the full preset's checksum file, then supplying only `/go.mod`
  checksums, produced `module_metadata` failures for test, vet, and build.
  Default and Go verification preserved the project files in both cases.
- A local fixture proxy regression distinguishes missing metadata from a cold
  cache and confirms that verifier scratch files are removed. A cold-cache
  `new --verify` failure removes its staging directory.
- The generated Dockerfile uses the bundled metadata and a read-only Go build.
  Docker image builds and live service checks were outside this validation.

## Milestone 2 project verification

Run the following with Go 1.27.4 on Linux. Local validation set
`GOCACHE=/tmp/gbme-verify-buildcache` to keep the build cache writable.

```sh
go test -count=1 ./...
go test -count=1 -race ./...
go vet ./...
go build ./...
git diff --check
GBME_MATRIX=1 GBME_GIN_MATRIX=1 go test -count=1 ./...
```

All passed. `TestVerificationMatrix` checks all 48 combinations of HTTP
framework, database, Redis, Docker, and OpenAPI both before and after an
endpoint or CRUD resource is added. The existing executable matrix also
ran its stdlib, Fiber, PostgreSQL, Redis, full, and Gin preview cases.

- Current and legacy generated projects, invalid manifest data, incorrect
  ownership, unsafe paths, missing and disabled-feature artifacts, resource
  wiring, and OpenAPI are covered by verifier tests. Tests compare the manifest
  bytes, file hashes, modes, and modification times across verification.
- CLI and process tests cover output formats, help, success and failure codes,
  strict mode, missing tools, and timeout behavior. The Go contract tests
  validate report JSON against the checked-in verification schema.
- Compiled CLI smoke checks produced byte-identical JSON and left project trees
  unchanged. Go health checks succeeded with a relative module replacement
  and with vendored dependencies. An injected test failure produced exit 1
  and JSON while vet and build passed.
- The checked-in PostgreSQL and toolbox examples verified with a managed-file
  warning for existing `compose.yaml` baseline drift. The minimal example
  and the three legacy fixtures verified without failures.

Validation did not use live PostgreSQL or Redis services or a Docker daemon.
[Verification guide](verification.md)

## Milestone 1 finalization — legacy untracked files, audit and example refresh — 2026-12-03

Local toolchain: Go 1.27.x, Linux. No new project dependencies were introduced.

### Legacy untracked-file handling

- `Context` now reports schema 1 files that exist on disk without a recorded
  `files[path].sha256` baseline (most commonly `go.mod`/`go.sum` after a
  no-`--verify` creation) as **application-owned, untracked, no status**:
  `generated: false`, no `feature`, no `modified`. No historical hashes or
  feature metadata are invented, and the legacy manifest is never rewritten by
  a context read.
- The strict "ownership only tracks generated files" invariant remains
  schema-2-only; schema 1 loading keeps its additive in-memory inference.
- `Context` skips missing-baseline `go.mod`/`go.sum` expected-file and
  feature shared-file checks for schema 1, so legacy no-verify projects load.

### Audit and corrective verification

1. Project-wide Go formatting is `go fmt ./...` in CONTRIBUTING, the generated
   README, the generated AGENTS.md, all three context formats and the checked-in
   docs examples; no `gofmt -w .` instruction remains anywhere.
2. `modified` is only present with a verifiable baseline hash; the managed
   manifest never carries a self-hash or a status. Covered by
   `TestManifestBaselinesOnlyForGeneratedFiles`.
3. `features.*.shared_files` is documented as composition metadata independent
   of ownership (context conventions, schema description, AGENTS section 6,
   docs table); covered by `TestFeatureCompositionDoesNotAssignOwnership`.
4. Custom-route instructions are the single shared `server.go` workflow used by
   AGENTS.md, extension points and shared files, with registration before the
   catch-all and preservation of middleware/routes; covered by
   `assertRouteInstructions` across all formats.

### Examples and fixtures

- `examples/{minimal,postgres-api,toolbox}` were regenerated with the current
  CLI (`new --verify` + `add ... --verify`): schema 2 manifests, generated
  `AGENTS.md`, ownership maps, current resource code. Each passes
  `go test ./...` and `go vet ./...` in its own module.
- Dedicated schema 1 fixtures: `internal/generator/testdata/legacy-{minimal,postgres-api,toolbox}`
  (manifest + file tree, no `AGENTS.md`, no `ownership` key). Used by
  `TestLegacyContextAndUpgrade` and the new
  `TestLegacyContextDiscoversUntrackedFiles` regression tests.
- `docs/agent-context-example.{AGENTS.md,manifest.json,json,txt}` were
  regenerated from the compiled CLI against the refreshed toolbox example;
  `TestContextDocumentationExamples` verifies byte equality of the guide,
  hash consistency and the shared-file truthfulness filter.
- `Context.SharedFiles` now filters the documented shared workflows to files
  that exist on disk and are shared-classified in the active project selection,
  so a dependency-free stdlib project no longer documents an absent `go.sum`.

### Validation executed in this session

- `go test ./...` — pass.
- `go test -count=1 -race ./...` — pass.
- `GBME_MATRIX=1 go test -count=1 -race ./...` — pass.
- `GBME_MATRIX=1 GBME_GIN_MATRIX=1 go test -count=1 -race ./...` — pass.
- `go vet ./...`, `go build ./...`, `make build` equivalent (`bin/gbme`) — pass.
- `examples/minimal|postgres-api|toolbox`: `go test ./...` and `go vet ./...` — pass.

Limitations: no live PostgreSQL/Redis services or Docker builds; Gin remains
preview; minimum Go toolchains and remote CI were not executed in this session.

## Agent context milestone 1 — 2026-11-24

Local Go version: `go1.27.4-X:nodwarf5`. Checks used
`GOCACHE=/tmp/gbme-context-buildcache` to keep build-cache writes inside the
writable filesystem. No project dependencies were introduced.

- `go test -short ./...` and `go test ./...` passed.
- `GBME_MATRIX=1 GBME_GIN_MATRIX=1 go test -race -count=1 ./...` passed, including
  stdlib/Fiber/Gin executable generation, optional infrastructure/OpenAPI,
  verified endpoint/CRUD additions and existing PATCH behavior.
- New tests cover 48 independent HTTP/database/Redis/Docker/OpenAPI combinations,
  before/after resource additions, context JSON against the documented schema,
  deterministic manifests and output, all three checked-in schema 1 projects,
  upgrade-on-add, unknown/unclassified files, application edits, protected guides,
  malformed/unsupported manifests, missing generated files and ownership errors.
- Existing publication tests now also protect AGENTS.md and check it during rollback;
  targeted publication tests passed with race detection.
- `go vet ./...`, `make build`, formatting and `git diff --check` passed.
- The compiled CLI created a Fiber/PostgreSQL/Redis/Docker/OpenAPI project with
  `new --verify` and added persistent products with `add resource --crud --verify`.
  Its standalone `go test -race ./...` and `go vet ./...` passed.
  Documentation includes the real generated guide (161 lines), manifest and both
  context formats. All generated hashes and ownership entries were retained.
- Docker Compose configuration checks passed for that project and the checked-in
  toolbox and postgres-api examples.

No live PostgreSQL/Redis services or Docker image builds/startup were exercised.
Service-gated integration tests skip without TEST_DATABASE_URL/TEST_REDIS_URL;
the passing matrix does not establish live deployment behavior. Gin remains
labeled preview. Minimum Go toolchains and remote CI were not run in this session.

One initial verified example command failed because Go's default home build cache
was read-only in the sandbox; rerunning with approved filesystem access passed.
A separate Python JSON Schema validator probe was unavailable (`jsonschema` is
not installed). The Go tests validate output against all schema constructs used
by the checked-in contract; no Python validator or dependency was added.

The local toolchain is Go 1.27.3 on Linux. The CLI now requires Go 1.25 for Charm v2; generated applications still declare Go 1.24. Compatibility with those minimum toolchains is assigned to the checked-in CI jobs and has not been executed locally.

## PATCH support for persistent resources — 2026-11-24

- Added `PATCH /api/v1/NAME/{id}` to every persistent resource generated by `gbme add resource --crud`. The route is registered in the generated stdlib/Fiber/Gin handlers and is guarded by a 405 catch-all with an `Allow: GET, PUT, PATCH, DELETE` header on the `/api/v1/NAME/{id}` base.
- `add resource --crud` now emits `Methods: GET, POST, PUT, PATCH, DELETE` (was `GET, POST, PUT, DELETE`). The OpenAPI document gains a `patch` operation on `/{id}` that references a new `PatchInput` component schema (no `required` field list; `additionalProperties: false` so unknown fields are still rejected).
- Generated `model.go` gains a `PartialInput = Input` type alias, `ValidatePartial` (enforces per-field validation only for present fields), `IsEmpty`, and `PatchRecord(current Record)` helpers. Generated `service.go` adds `Patch` to the `Store` interface and both `MemoryStore` and the service layer. Generated `repository.go` implements `Patch` with a parameterized `UPDATE ... SET "col"=COALESCE($n,"col")` so omitted fields keep their stored values; the parameter slice carries each field's pointer (nil = keep, non-nil = overwrite).
- Generated handler tests add two PATCH assertions per persistent resource: a partial PATCH that touches only the first field returns 200 with the expected overlay; an empty PATCH `{}` returns 400. The service test adds a PATCH overlay assertion plus an empty-patch rejection.
- Updated CORS `Access-Control-Allow-Methods` headers in stdlib/Fiber/Gin to include `PATCH`.
- Refreshed the root `README.md`, the generated `README.md` template, and all three checked-in example READMEs to replace "PATCH is deferred" with the new semantics.
- `go test -race ./...`, `GBME_MATRIX=1 go test -count=1 ./...`, `go vet ./...`, and `make build` all pass locally. A generated stdlib + PostgreSQL project was built, tested, and vetted in this environment; live PostgreSQL/Redis/Docker execution was not rerun.

## OpenAPI merge-readiness fixes — 2026-11-10

- Fixed the Fiber OpenAPI route to use the native response-header API. Generated OpenAPI-enabled stdlib, Gin and Fiber applications now compile, test and build, both at creation and after adding resources.
- POST and PUT document required JSON input bodies containing the resource fields, excluding the ID and rejecting unknown properties. Responses use the actual success/error envelopes; DELETE 204 has no response body. Readiness 503 and CORS 403 errors use the same documented error envelope.
- Resource additions recheck routes, the manifest and both OpenAPI artifacts after verification and immediately before replacement. Existing edits and symlinks introduced during verification are refused. Publication keeps originals and restores every replaced file on failure, preserving original permissions; if restoration itself fails, the error reports retained backups for recovery.
- Regression tests cover missing request bodies, required input fields, response envelopes, empty 204 responses, modified files, concurrent edits, verification-time symlinks and failed publication after the first OpenAPI replacement. Generated tests request `/openapi.json` and compare the served JSON with the on-disk document.
- `GBME_MATRIX=1 GBME_GIN_MATRIX=1 go test -race -count=1 ./...`, `go vet ./...` and `make build` passed locally. The matrix includes OpenAPI-enabled no-database and PostgreSQL applications, optional Redis/Docker combinations, and verified resource additions. Live PostgreSQL/Redis services and Docker startup were not rerun locally for these fixes.
- The generated-minimum CI job now enables OpenAPI for stdlib/Gin/Fiber on Go 1.24. The prior branch head (`f35dd4b`) passed all GitHub validation jobs, including Docker and minimum toolchains, but its executable matrix omitted OpenAPI. The new commit still needs its own CI run after pushing.

The records below describe earlier validation and its environmental limits.

## Interactive wizard update

- Added the actual Bubble Tea v2 wizard, Bubbles inputs/spinner/viewport, and Lip Gloss styling. `gbme` starts the wizard on a suitable terminal; explicit `new` calls use flags unless `--interactive` is requested. Non-terminal input/output, CI and dumb terminals receive an actionable error instead of prompting.
- Model tests drive navigation, text editing, selections, conditional SQL visibility, project/module persistence, compatibility errors, invalid/existing/symlink destinations, cancellation and cleanup waiting, failure/retry, duplicate-submission prevention, narrow layouts, plain output and next commands. The real generator is exercised across all 12 framework/database/optional-feature combinations; a stdlib wizard flow additionally verifies the generated module.
- `go test -short ./...`, `GBME_MATRIX=1 go test -race -count=1 ./...`, `go vet ./...` and `make build` passed during implementation using the offline cache described below. These do not establish Gin compilation or live database/Redis/Docker startup.
- A real pseudo-terminal smoke test launched bare `gbme`, entered a name, changed HTTP/database choices with arrow keys, enabled Redis/Docker with Space, reviewed the summary, generated, and exited. No project existed before confirmation. The generated manifest/files matched stdlib + PostgreSQL/sql + Redis + Docker, and persistent success output showed the correct absolute path, `.env` copy and Compose startup commands. Terminal modes were restored on exit.
- The separate Gin executable test was attempted and remains blocked by the missing cached Gin v1.11.0 dependency. Its templates and wizard integration render successfully; it remains labeled preview.
- CI now builds/tests the CLI on Go 1.25 and stable. A separate job builds the CLI on 1.25, switches to Go 1.24, and verifies generated stdlib/Gin/Fiber PostgreSQL/Redis/Docker apps and CRUD additions. This keeps generated-app minimum-version coverage independent of the TUI's requirements.

The original pre-TUI validation record follows; its coverage figures refer to that earlier implementation.

## Passed

- Generator CLI build and local installation: `go build -buildvcs=false -trimpath -o bin/gbme ./cmd/gbme`, `go install -buildvcs=false ./cmd/gbme`, installed `gbme version` prints `0.1.0`.
- `go vet ./...`.
- `GBME_MATRIX=1 go test -race -count=1 -cover ./...`: all generator packages passed. Coverage: CLI 87.5%, config 71.1%, generator 78.3%. Main executable wrapper has no direct unit test; CLI behavior and installation were exercised.
- Matrix renders/parses/formats 12 combinations across stdlib/Gin/Fiber, no database/Postgres, and selected optional features. Executable matrix resolves/tests/builds Fiber-only, Postgres-only, Redis-only, Fiber toolbox and stdlib toolbox projects, plus the default stdlib executable test. Resources/endpoints are then added and the staged projects tested/built again. GET-only bool fields, POST-only string fields, mixed numeric/bool/string fields and zero-value replacement are exercised.
- Generator tests cover CLI flags, defaults/wizard/EOF, invalid combinations, name/path checks, manifest ownership, framework output, conditional dependencies, required files, duplicate generation, modified registries, symlinks, project locks, migration sequencing, canceled work, failed verification cleanup and publication rollback preserving a raced-in user file.
- All three checked-in standalone examples were generated through the compiled CLI with `--verify`; each subsequently passed `go test -race -count=1 ./...`, `go vet ./...` and `go mod verify`. The generator module also passed `go mod verify`.
- Redis default tests use go-redis itself over an in-process RESP fixture with net.Pipe: ping, miss, set/get, example population, error propagation, invalid TTL and cancellation pass. No replacement/mock Redis client is substituted.
- PostgreSQL 18.6 standalone backend (no sockets) executed the generated example schema/up/down SQL, create/read/update/delete operations, zero/false updates and transaction rollback. This verifies SQL execution, not network pgx integration or migration version bookkeeping.
- `docker compose --env-file examples/toolbox/.env.example -f examples/toolbox/compose.yaml config --quiet` and the equivalent postgres-api command passed.
- SHA-256 comparisons confirm all 326 reference-repository files are unchanged. Every owned file in the refreshed examples matches its manifest hash (19 minimal, 32 PostgreSQL, 39 toolbox files).

## Environmental limits and failed probes

- DNS/network access is unavailable (`proxy.golang.org` could not resolve). Dependency resolution used the existing module download cache as a read-only file proxy. Compatible Go 1.24 transitive versions are pinned in templates. Cache writes were redirected to /tmp.
- Gin v1.11.0 is absent from that cache. `gbme new gin-validation --http gin --verify` failed dependency resolution and cleaned up its staged output. Gin source/handler/middleware tests are implemented and its templates render/parse/format, but executable validation is pending. It remains a preview.
- Docker CLI/Compose are installed; daemon access is denied. Images, container startup, dependency health and one-shot migrations were not executed.
- Local TCP and Unix sockets are forbidden. Initializing an isolated PostgreSQL cluster succeeded; starting its listener failed with operation not permitted. A generated native server likewise returned a clear bind error and exit status 1. In-process stdlib handlers and Fiber App.Test requests work, but live listener/graceful-drain integration was not exercised.
- No Redis server is installed, and sockets are unavailable. External PostgreSQL/Redis tests explicitly skip without TEST_DATABASE_URL/TEST_REDIS_URL. The RESP fixture passes; that is not proof against an actual Redis service.
- golang-migrate is not installed/cached. The pinned Make/Docker workflows are present, but their executable download/version tracking has not been verified here. SQL up/down files were separately executed with PostgreSQL standalone mode.
- The workspace's enclosing .git metadata is inaccessible to Go VCS stamping. Local builds/installations and generator validation use `-buildvcs=false`; this does not affect application functionality.

## Reproduce the offline checks in this sandbox

```sh
export GOPATH=/tmp/gbme-go
export GOMODCACHE=/tmp/gbme-modcache
export GOCACHE=/tmp/gbme-buildcache
export GOPROXY=file:///home/ruhin/go/pkg/mod/cache/download
export GOSUMDB=off
go mod tidy
go vet ./...
GBME_MATRIX=1 go test -race -count=1 -cover ./...
make build
go install -buildvcs=false ./cmd/gbme
```

GOSUMDB=off is only for this offline reproduction; normal online workflows should retain Go's default checksum verification. Local module archive integrity was checked by go mod verify.

The checked-in CI workflow includes Go 1.24/stable, Gin, actual PostgreSQL/Redis service tests and a separate Docker startup job. CI has not been run in this session. In a network/service-enabled environment, run `GBME_MATRIX=1 GBME_GIN_MATRIX=1 go test -count=1 ./...` with disposable TEST_DATABASE_URL/TEST_REDIS_URL, then build/start the toolbox with Compose and exercise CRUD, cache, readiness and shutdown before promoting previews or claiming deployment validation.
