---
name: go-adapters
description: Implements Go adapters in app packages. Use when building or reviewing net/http or chi handlers, pgx and sqlc Postgres repositories, migrations, outbox consumers, workers, Cobra CLIs, config, slog or shutdown. Use go-security for auth and go-application for port interfaces.
license: MIT
metadata:
  author: kenesparta
  version: "1.1.0"
---

# Go adapters

Rules for app packages under `internal/{api,worker,cli}` and thin entrypoints under `cmd/*`, which hold every adapter (HTTP, Postgres, messaging, CLI) and wiring while bounded-context packages stay free of I/O. The shared conventions win over this skill, and this skill wins over `go-best-practices`. In an existing project, the code is the source of truth for patterns (naming, layout) and this skill for rules. Authentication, authorization, tokens and secrets live in `go-security`; port interfaces live in `go-application`.

Use `go-api-design` for the published contract and `go-hexagonal` for the dependency graph and shared adapter tests.

## Rules

### HTTP

- **ADP-01** Write each handler as a thin `http.HandlerFunc`: decode bounded JSON, convert the Request DTO into a Command, execute a pre-built use case, and write the Response DTO. Ownership checks and transitions stay in the use case and domain. [→ details](references/http-stdlib.md#adp-01-handlers-are-thin)
- **ADP-02** Keep `*Request`/`*Response` DTOs with `json` tags inside the app package (`tools/checkrules`). Never JSON-marshal domain entities; write one response DTO per audience so wire shapes and domain types evolve independently. [→ details](references/http-stdlib.md#adp-02-dtos-live-in-the-app-package)
- **ADP-03** Cap every string and slice length in request DTOs, apply `http.MaxBytesReader`, set `dec.DisallowUnknownFields()`, and reject trailing JSON tokens. Unbounded input becomes unbounded work. [→ details](references/http-stdlib.md#adp-03-cap-lengths-and-the-body)
- **ADP-07** Return 201 with the new ID and a `Location` header on create; never answer 2xx for a no-op. PUT is idempotent; appends and transitions use POST. [→ details](references/http-stdlib.md#adp-07-success-statuses)
- **ADP-08** Keep one route registration table per module (`http.ServeMux` `"METHOD /path/{id}"`, or `chi.Router`), literal segments before parameters; put IDs in the path and never put PII in query strings. Separate public routes (health probes, login) from protected routes wrapped with authentication and per-route permissions (see `go-security`). [→ details](references/http-stdlib.md#adp-08-one-route-table-per-module)
- **ADP-09** Never emit hand-typed hypermedia links; generate them from route constants covered by a router contract test, or omit links. [→ details](references/http-stdlib.md#adp-09-no-hand-typed-links)

### Errors on the wire

- **ADP-04** Maintain one `APIError` and `WriteProblem` mapper per app that switches exhaustively over each aggregate's error kind (`exhaustive`) with no hidden domain catch-all. A new error kind then fails lint until mapped. [→ details](references/errors.md#adp-04-one-apierror-matched-exhaustively)
- **ADP-05** Map statuses by category (table below). A 5xx returns a generic body and logs the cause once via `slog` (BP-04); a non-owner receives 404. [→ details](references/errors.md#adp-05-status-categories)
- **ADP-28** Format every error body as RFC 9457 `application/problem+json` with extension members `code` (from `<Agg>Error.Code()`) and, on 422, `fields`. Clients key on `code`; never derive `code` from `err.Error()` or wrapped causes. [→ details](references/errors.md#adp-28-problem-details-with-a-stable-code)
- **ADP-06** Answer decode, path, query, body-limit (413), content-type (415) and routing rejections with the same RFC 9457 problem-details shape (ADP-28), never plain-text `http.Error` defaults. [→ details](references/errors.md#adp-06-decode-and-routing-rejections-use-the-same-shape)
- **ADP-29** Validate every field during Request-to-Command conversion and collect all `[]sharedkernel.ValidationError` into one 422 response while individual VOs still fail fast. [→ details](references/errors.md#adp-29-collect-every-field-error)

| Category | Status |
|---|---|
| Malformed request (bad JSON, unknown field, bad path/query param) | 400 |
| `Validation` and whole-request domain rejections | 422 |
| Missing or invalid credentials / role not allowed | 401 (`WWW-Authenticate`) / 403 |
| `NotFound` (missing or not yours) | 404 |
| `Conflict`, wrong state, unique violation (`EmailTaken`) | 409 |
| Payload exceeds `http.MaxBytesReader` / wrong `Content-Type` | 413 / 415 |
| Rate limit exceeded (login, SEC-09) | 429 (`Retry-After`) |
| `Corrupt`, `Infrastructure`, unexpected error | 500, generic body, logged once |

### Persistence (`pgx/v5`, `sqlc`, Postgres)

- **ADP-10** Define one `<Agg>Row` (or `sqlc` struct) per stored shape and map via `toDomain<Agg>(row)` through VOs and `<Agg>FromPersistence`. Never ignore parse errors, default malformed fields, or silently drop rows. [→ details](references/postgres-pgx.md#adp-10-rows-go-through-the-vos)
- **ADP-11** Scope reads and updates by ID and owner, guard updates by expected revision (`WHERE id = $1 AND customer_id = $2 AND revision = $3`), and check `tag.RowsAffected() == 0` for `Conflict`. [→ details](references/postgres-pgx.md#adp-11-scope-writes-and-owned-reads)
- **ADP-12** Enforce uniqueness in the database and map SQLSTATE `23505` (`*pgconn.PgError`) to `Conflict` or a named variant (`ErrUserEmailTaken`). Pre-checks are only a fast path. [→ details](references/postgres-pgx.md#adp-12-uniqueness-lives-in-the-database)
- **ADP-13** Make creation insert-only with application-generated IDs, explicit column lists, no client-reachable upsert, and never persist request DTOs directly. [→ details](references/postgres-pgx.md#adp-13-creation-is-insert-only)
- **ADP-14** Bind parameters only (`$1`, checked by `sqlc`); never build SQL with `fmt.Sprintf` (`gosec` G201/G202). Identifiers and sort keys come from a closed enum `switch`. [→ details](references/postgres-pgx.md#adp-14-bind-values-never-identifiers)
- **ADP-15** Select only needed columns and never load secrets for lists; paginate or limit every list, avoid N+1 queries (`= ANY($1)`, joins), close `pgx.Rows` and check `rows.Err()` (`sqlclosecheck`, `rowserrcheck`). [→ details](references/postgres-pgx.md#adp-15-select-what-you-return)
- **ADP-16** Store instants as `TIMESTAMPTZ` (UTC) and map nullable columns to pointers or `pgtype` nullables (`tools/checkrules` rejects bare `TIMESTAMP` in `migrations/*.sql`). Writer and reader agree on optionality. [→ details](references/postgres-pgx.md#adp-16-instants-and-nulls)
- **ADP-17** Wrap driver and I/O failures as the cause of `Infrastructure` (`NewOrderInfraError`); map known codes to domain variants and never discard errors or collapse unreadable reads into empty slices. [→ details](references/postgres-pgx.md#adp-17-keep-the-driver-error)
- **ADP-18** Evolve root and desktop schemas only through new SQL files in `migrations/`; never edit, rename or delete an applied migration (`tools/checkrules --base`, CI). Added columns on populated tables are nullable or backfilled; index frequent filters and sorts. [→ details](references/postgres-pgx.md#adp-18-migrations-and-indexes)
- **ADP-19** Test Postgres adapters against real Postgres via `testcontainers-go`: constraints, conditional updates, unique violations and NULL round trips. [→ details](references/postgres-pgx.md#adp-19-test-against-real-postgres)
- **ADP-30** Never pass user text to `to_tsquery` (`tools/checkrules`); use `websearch_to_tsquery` or `plainto_tsquery`, and escape `\`, `%` and `_` in `LIKE` input. [→ details](references/postgres-pgx.md#adp-30-search-input)

### Outbox (only when needed)

- **ADP-31** Only when an event has a real consumer: append outbox rows through a helper requiring `pgx.Tx` with typed envelope columns; claim only the earliest unpublished row per aggregate via `FOR UPDATE SKIP LOCKED`, blocking successors on locked, delayed or failed predecessors, preserving `occurred_at`, bounding publish attempts, computing retry backoff from `statement_timestamp()`, and recording `(consumer, message_id)` atomically when the app owns the write. [→ details](references/outbox.md#adp-31-append-in-the-aggregates-transaction)

### Workers and CLIs

- **ADP-20** Make worker handlers idempotent, ack after commit, bound concurrency (`errgroup.SetLimit` or bounded semaphore), and dead-letter poison messages after bounded attempts instead of requeuing forever. [→ details](references/workers-cli.md#adp-20-idempotent-bounded-workers)
- **ADP-21** Build CLIs with `cobra`, wiring local adapters to the same use cases without importing `internal/api` (ARC-04). Send data to `os.Stdout`, send logs and human/child output to `os.Stderr` when stdout is structured (`--json`, pipes), prompt only when both stdin and stdout are terminals and quiet/test modes are off, and return `error` from library code so only `cmd/cli/main.go` calls `os.Exit` (`forbidigo`). [→ details](references/workers-cli.md#adp-21-cobra-clis)

### Runtime

- **ADP-22** Split every app into an `internal/<app>` library plus a thin `cmd/<app>/main.go`; `Build(cfg, deps)` constructs use cases once and `Run(ctx, ln, app)` serves an injected `net.Listener` (`127.0.0.1:0` in tests). [→ details](references/runtime.md#adp-22-an-app-library-thin-main-and-use-cases-built-once)
- **ADP-23** Create `pgxpool.Pool` and `*http.Client` once, share them through state, set explicit connect/query/server timeouts, and ping pools with a short timeout before serving. [→ details](references/runtime.md#adp-23-one-pool-pinged-with-timeouts)
- **ADP-24** Layer `APP_*` environment variables over an optional file opened from an explicit root directory (`os.OpenRoot`, never cwd-relative paths, `forbidigo`); decode into an unvalidated `rawConfig` checking `version` before validating at startup, discard secret-bearing parser text (SEC-14), and ship a valid example config. [→ details](references/runtime.md#adp-24-configuration-from-the-environment)
- **ADP-25** Configure one `log/slog` logger in `main`, add an outermost access-log middleware recording method, path without query string, status, latency and request ID, and keep liveness separate from readiness. [→ details](references/runtime.md#adp-25-one-slog-logger-and-an-access-log)
- **ADP-26** Shut down gracefully on `os.Interrupt` and `syscall.SIGTERM` via `signal.NotifyContext` and `srv.Shutdown` with a bounded deadline in both API and worker (`forbidigo`). [→ details](references/runtime.md#adp-26-graceful-shutdown)
- **ADP-27** Share one `*http.Client` with explicit timeouts (`noctx`, `forbidigo` banning `http.DefaultClient`/`http.Get`), refuse redirects by default, validate status, media type and bounded decoded bytes, close bodies (`bodyclose`) and retry only transient failures of idempotent operations with bounded backoff and jitter. [→ details](references/runtime.md#adp-27-one-http-client-retries-only-when-idempotent)

## Review checklist

- Handlers & DTOs: ADP-01, ADP-02, ADP-03, ADP-07, ADP-08, ADP-09, ADP-22; owner never taken from body (SEC-05).
- Wire errors: ADP-04 (exhaustive switch), ADP-05 (404 non-owner, generic 500), ADP-06, ADP-28, ADP-29.
- Persistence: ADP-10 (`toDomain*` via VOs), ADP-11 (`RowsAffected`), ADP-12 (`23505`), ADP-13, ADP-14, ADP-15 (`rows.Close`/`rows.Err`), ADP-16, ADP-17, ADP-18, ADP-19, ADP-30.
- Events & jobs: ADP-31 (`pgx.Tx` outbox, ordered claims), ADP-20 (bounded drain, DLQ), ADP-21 (Cobra streams, TTY guard).
- Runtime: ADP-23, ADP-24, ADP-25, ADP-26, ADP-27.

## References

- [http-stdlib.md](references/http-stdlib.md): read when writing stdlib `net/http` `ServeMux` handlers, DTOs, route tables or `httptest` tests.
- [http-chi.md](references/http-chi.md): read when an app uses `github.com/go-chi/chi/v5` instead of stdlib `ServeMux`.
- [errors.md](references/errors.md): read when mapping aggregate errors to HTTP, collecting validation errors or formatting RFC 9457 bodies.
- [postgres-pgx.md](references/postgres-pgx.md): read when writing `pgx/v5` and `sqlc` repositories, query ports, migrations or `testcontainers-go` tests.
- [outbox.md](references/outbox.md): read when an event must reach a broker or projection reliably, or when writing an idempotent consumer.
- [workers-cli.md](references/workers-cli.md): read when building a bounded `errgroup` worker or a Cobra CLI.
- [runtime.md](references/runtime.md): read when wiring `Build`/`Run`, `pgxpool` startup, config loading, `slog` access logs, graceful shutdown or outbound `*http.Client`.
