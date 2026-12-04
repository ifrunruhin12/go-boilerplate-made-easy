# Standalone generated examples

| Directory | Composition | Connected examples |
|---|---|---|
| minimal | stdlib, no database/Redis/Docker | GET/POST users |
| postgres-api | stdlib, PostgreSQL/sql, Docker | Persistent products CRUD |
| toolbox | Fiber, PostgreSQL/sql, Redis, Docker | Products CRUD and in-memory users |

OpenAPI is available on all projects via `--openapi` or the wizard. It emits an OpenAPI 3.0.3 document (`openapi.json`) that is embedded and served at `GET /openapi.json`, with no additional dependency. Add it to any example when recreating: `gbme new my-api --openapi ...`.

Each directory has its own Go module, schema 2 manifest, generated `AGENTS.md`
agent guide, README, configuration and tests. They were generated through the
compiled CLI with `--verify`. No example imports the generator. Gin remains a
preview; use `gbme new gin-api --http gin --verify` to validate it in your
environment.

The checked-in examples are schema 2 compatibility fixtures for the current CLI.
Schema 1 legacy fixtures live in `internal/generator/testdata/legacy-*` and are
covered by the generator's compatibility tests; reading a legacy manifest never
rewrites it, and the next successful `gbme add` upgrades it to schema 2.

From the repository root, `gbme verify --project examples/minimal` checks the
minimal example offline. The PostgreSQL and toolbox examples contain
`compose.yaml` edits relative to their recorded baselines. Those edits produce
managed-file warnings and pass default verification. [Verification guide](../docs/verification.md)

```sh
cd minimal
go test ./...
go run ./cmd/server
```

Database/Redis examples require the documented exported environment values and services for native startup. For Compose, copy `.env.example` to `.env`, then run `docker compose up --build`. Tests run without services; integration tests explicitly skip until TEST_DATABASE_URL/TEST_REDIS_URL are set.

Recreate examples into a fresh temporary directory using:

```sh
gbme new minimal --dir /tmp --non-interactive --verify
gbme add endpoint users --project /tmp/minimal --fields name:string,email:string --verify
gbme new postgres-api --dir /tmp --http stdlib --database postgres --docker --verify
gbme add resource products --project /tmp/postgres-api --fields name:string,price:float64,active:bool --crud --verify
gbme new toolbox --dir /tmp --preset full --verify
gbme add resource products --project /tmp/toolbox --fields name:string,price:float64,quantity:int64,active:bool --crud --verify
gbme add endpoint users --project /tmp/toolbox --fields name:string,email:string --verify
```

Choose an unused parent/name when recreating; gbme will refuse existing destinations.
