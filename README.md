# Entitlements

A ledger of what each owner may use in a [Laravel for Go](https://laravel.com/go/docs) application: credits granted by purchases or plans and consumed by usage, counted per meter.

Works on PostgreSQL, MySQL, MariaDB and SQLite.

## Install

```shell
go get github.com/whilesmartgo/entitlements
```

List `entitlements.New()` in `Packages` in `bootstrap/app.go`. It adds its migrations to `migrate`.

## Usage

```go
ledger := entitlements.From(r)
owner := entitlements.Owner{Type: "organization", ID: org.ID}

err := ledger.Grant(r, owner, "deliveries", "stripe:in_123", 100)
err = ledger.Consume(r, owner, "deliveries", "delivery:"+wrap.ID, 1)
units, err := ledger.Balance(r, owner, "deliveries")
```

Every grant and use names an operation after the business event, such as a paid invoice or a delivered order. The ledger records each operation once per owner and meter:

- Repeating an operation with the same units does nothing, so retries are safe.
- Repeating it with different units returns `ErrConflict`.
- A use the balance can't cover returns `ErrInsufficient` and records nothing, so it can be retried after a grant.

Grants and uses on one owner and meter run one at a time, so concurrent requests can't spend the same credit. They join the caller's transaction when there is one. `Entries` lists the recorded operations.

Owner types are at most 64 bytes, owner IDs 128, meters 64 and operations 191, so the unique keys fit MySQL's index limit.

## Errors

Handlers may return the errors with `web.Fail`. They answer with [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) problem details:

| Status | `code` | Error |
| --- | --- | --- |
| 402 | `insufficient_allowance` | `ErrInsufficient` |
| 409 | `operation_conflict` | `ErrConflict` |
| 422 | `invalid_ledger_input` | `ErrInput` |

## Tests

`go test ./...` runs on SQLite in memory. `make test` runs the suite on SQLite, PostgreSQL 17 and MySQL 8.4 in Docker, including the concurrency tests, which need a database server.
