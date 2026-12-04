# Project verification

Run `gbme verify` from a generated project's root or point it at the project
with `--project`. GBME reads that directory's `.gbme.json` and inspects the
project without modifying it. The default checks run offline and need only the
GBME executable and readable project files.

```sh
gbme verify
gbme verify --project ./my-api --format text
gbme verify --project ./my-api --format json
gbme verify --format json --strict
gbme verify --go --timeout 5m
```

| Flag | Default | Behavior |
|---|---|---|
| `--project PATH` | Current directory | Reads the manifest at the given root |
| `--format text\|json` | `text` | Selects a human-readable report or the structured result |
| `--strict` | Off | Any warning makes the command exit with status 1 |
| `--go` | Off | Runs formatting, tests, vet, and build sequentially |
| `--timeout DURATION` | `5m` | Bounds each Go command independently. Accepts positive Go durations such as `30s` or `1m30s` |

## Interactive verification

From the wizard's project summary, press `3` for offline verification or `4`
to include Go formatting, tests, vet, and build. Press `s` on the summary to
toggle strict mode before running either action. Go commands use the verifier's
five-minute per-command timeout and locally available dependencies.

The report shows the verifier's outcome, all four status counts, and each
check, including skipped checks. Use the arrow or page keys to scroll. Press
Esc to cancel an active check and return to the summary after cleanup, or
Ctrl+C to cancel and finish. The wizard's separate **Verify before publishing**
option runs tests and builds in staging and can download dependencies.

For an existing project, press Ctrl+O on the first wizard screen and enter the
project directory. The same verification actions are available from its summary.

## Checks

| Check ID | Category | Scope |
|---|---|---|
| `manifest.valid` | `manifest` | Manifest availability, JSON, schema, project selections, resource definitions, hash and path syntax, and tracked file references |
| `ownership.valid` | `ownership` | Schema 2 ownership default, completeness, and classifications |
| `generated_files.metadata` | `generated_files` | Expected artifact baselines, generating feature attribution, and tracked artifacts for disabled features |
| `generated_files.required` | `generated_files` | Presence of required infrastructure, registration files, and declared resource sources and migrations |
| `generated_files.missing_shared` | `generated_files` | Missing generated support files such as the guide, README, and a recorded `go.sum` |
| `generated_files.unsafe` | `generated_files` | Expected or tracked files that are unreadable, non-regular, or reached through a symlink |
| `generated_files.modified_managed` | `generated_files` | SHA-256 baseline drift in managed files |
| `generated_files.modified_shared` | `generated_files` | SHA-256 baseline drift in shared files |
| `generated_files.untracked` | `generated_files` | Legacy file discovery without assigning new metadata |
| `features.composition` | `features` | Declared features, dependency and requirement metadata, and composition file references |
| `architecture.module` | `architecture` | Agreement between the module directive in `go.mod` and the manifest |
| `resources.registration` | `resources` | Resource registry function and generated handler registration calls |
| `architecture.route_hook` | `architecture` | Direct registry call in the shared server when resources are declared |
| `resources.migrations` | `resources` | Distinct generated migration versions, including the initial PostgreSQL migration |
| `features.openapi` | `features` | Expected health and resource operations and agreement between standalone and embedded JSON |
| `go.format` | `go` | `gofmt -l .`, reporting project paths that need formatting |
| `go.test` | `go` | `go test -count=1 -vet=off ./...` to run tests without a cached test result |
| `go.vet` | `go` | `go vet ./...` as its own check |
| `go.build` | `go` | `go build ./...` with executable output discarded |

### Ownership and legacy projects

- Managed and shared content changes produce warnings. An independent broken
  contract can fail, such as a missing entrypoint or a changed module directive.
- Missing managed artifacts and required shared integration files fail. Missing
  shared support files warn. Support files are `AGENTS.md`, `README.md`,
  `go.sum` when tracked, `.env.example`, `.gitignore`, and `Makefile`.
- Application-owned content changes produce no baseline finding, and a missing
  generated resource test is allowed. Sources and migration pairs for a
  manifest-declared resource are expected at their generated paths.
- Untracked application files are allowed, including custom Docker or other
  integration files. A disabled feature's reserved artifact fails if the
  manifest claims it as generated infrastructure.
- The publication rules for `gbme add` still apply to modified `AGENTS.md`,
  the generated registry, and OpenAPI artifacts. Verification leaves their
  content and baselines intact. [Ownership and publication rules](agent-context.md)

Schema 1 is reported as legacy-compatible. Verification uses original tracked
baselines and the existing in-memory ownership classification for those files.
It lists untracked legacy files without assigning hashes or feature ownership.
A legacy project can pass strict mode without generated `AGENTS.md` or recorded
`go.mod` and `go.sum` baselines. The physical `go.mod` is required. Discovery
excludes `.git`, `vendor`, `bin`, `.gbme`, `node_modules`, and the transient
root lock file.

### Go tooling

Use `--go` for a project with a local Go toolchain and cached or vendored
dependencies. A missing or unsafe `go.mod` skips the four Go checks. Unavailable
executables, failed commands, formatting problems, and timeouts produce failed
checks. Go checks run from the selected project root, and each has its own timeout.

Verification disables automatic toolchain and module downloads, Go workspace
mode, and inherited Go flags. For non-vendored projects it copies `go.mod` and
any `go.sum` into a private temporary directory and checks them in read-only
module mode. The copies are removed after verification. This checks the
metadata the project supplies. It writes no executables to the project and
clears the two environment variables that enable GBME's generated database
and Redis integration tests. Go tooling may use its usual caches. Project
tests execute as local code and can have side effects of their own.

New projects with external dependencies include a resolved `go.mod` and
`go.sum` even when generated offline. A dependency-free stdlib project
requires no checksum file. A complete checksum file describes the dependency
sources and Go still needs those sources in its cache or in `vendor`.

| `metadata.reason` | Finding | How to proceed |
|---|---|---|
| `module_metadata` | Go reported missing requirements or checksums | Restore the matching `go.mod` and `go.sum`, or run `go list -mod=mod -deps -test ./...` explicitly and review the changes |
| `dependency_unavailable` | The offline Go lookup could not find a required module in the cache | Populate the cache with `go mod download` when access is available, or provide matching vendored sources |
| `dependency_checksum` | Go reported a checksum mismatch | Check the cache and restore module metadata from a trusted revision |
| `vendor_inconsistent` | Go reported vendor metadata that disagrees with `go.mod` | Restore the matching vendor directory or explicitly run `go mod vendor` |

Tool diagnostics stay out of reports because they can contain project source,
machine paths, or secrets. Run the failed command directly for its diagnostics.

## Exit status and JSON

| Outcome | Exit code |
|---|---:|
| No failures, with warnings allowed | 0 |
| At least one failed check | 1 |
| At least one warning with `--strict` | 1 |
| Invalid CLI arguments | 1 |

A failed check or strict-mode warning still yields a full report on stdout.
The CLI error message goes to stderr. Invalid arguments are rejected before a
report is produced. Strict mode affects the exit status and the `strict` flag.
Check statuses, severity, and counts stay the same.

JSON result schema 1 is independent of manifest schema 1 and 2. The stable check
order is given above and also in the JSON Schema. Each report contains `schema`,
`strict`, `summary`, and `checks`. `project` is present once a readable manifest
yields a validated name and module. Each check has `id`, `category`, `name`,
`status`, `severity`, and `message`. Optional fields are `files`, `guidance`,
and `metadata`. File paths are sorted, unique, and relative to the project,
using forward slashes. Metadata can carry the source manifest schema or a
machine-readable reason. It never carries raw command output.

Statuses are `passed`, `warning`, `failed`, and `skipped`. Severity is `info`
for passes and skips, `warning` for warnings, and `error` for failures.
The summary counts the checks in each status. Agents and CI should use
`id`, `status`, `severity`, and optional `metadata.reason` for decisions.
Reports omit timestamps, absolute machine paths, and file contents. With fixed
project state, options, and check outcomes, repeat runs produce identical
reports. [JSON Schema](verification.schema.json)

## Examples

Generate a project to reproduce the reports below, then run verification from
its root. The output snippets show the findings and final status.

```sh
demo_parent=$(mktemp -d)
gbme new verify-demo --module example.com/verify-demo --openapi --dir "$demo_parent"
cd "$demo_parent/verify-demo"
gbme add endpoint items --fields name:string
gbme verify
```

```text
13 passed, 0 warnings, 0 failed, 6 skipped. Verification passed.
```

With a deliberate edit to `internal/server/server.go`, plain verification
reports the change and exits 0. `gbme verify --strict` reports the same warning
and exits 1.

```text
[warning] generated_files.modified_shared Shared files differ from their recorded baselines.
  internal/server/server.go
12 passed, 1 warning, 0 failed, 6 skipped. Verification failed (strict mode).
```

If `cmd/server/main.go` is missing, `gbme verify` exits 1 even without strict mode.

```text
[failed] generated_files.required Required generated infrastructure or declared resource artifacts are missing.
  cmd/server/main.go
12 passed, 0 warnings, 1 failed, 6 skipped. Verification failed.
```

For a project with a failing Go test, `gbme verify --go --timeout 1m` reports
the failed test check and still runs vet and build.

```text
[failed] go.test Go tests failed.
  Run go test ./... in the project for diagnostics. Verification requires locally available dependencies.
[passed] go.vet Go vet passed.
[passed] go.build Go build passed.
16 passed, 0 warnings, 1 failed, 2 skipped. Verification failed.
```

In CI, keep the process status and save the structured findings.

```sh
gbme verify --project ./my-api --format json --strict > verification.json
```

The following is one check from that JSON report for the shared edit.

```json
{
  "id": "generated_files.modified_shared",
  "category": "generated_files",
  "name": "Shared baseline changes",
  "status": "warning",
  "severity": "warning",
  "message": "Shared files differ from their recorded baselines.",
  "files": ["internal/server/server.go"],
  "guidance": "Review the edits. Changes to AGENTS.md, the generated registry, or OpenAPI can block gbme add."
}
```

## Scope limits

The offline checks cover manifest and generated layout consistency. They
recognize the generated registration shape and can flag customized wiring that
needs review. OpenAPI comparison reads the generated Go byte-slice literal.
Arbitrary application routes, Go type checking, SQL and Compose semantics, and
full OpenAPI schema validation are outside the offline checks. Verification
also leaves application startup, service connectivity, Docker builds, live
migrations, and application correctness outside its scope.
