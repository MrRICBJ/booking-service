# booking-service

[![ci](https://github.com/MrRICBJ/booking-service/actions/workflows/ci.yml/badge.svg)](https://github.com/MrRICBJ/booking-service/actions/workflows/ci.yml)

**English** · [Русский](README.ru.md)

A small but production-shaped **room booking** service in Go: a gRPC API for
holding and confirming reservations that makes **double-booking impossible**
under concurrency. Built with clean architecture, a booking state machine,
TTL holds, idempotent writes and full observability.

It is a focused showcase of how I handle the hard part of reservation systems —
concurrent writes competing for the same slot — at both the application and the
database level.

## Highlights

- **No double-booking under load** — a hold locks the room row for the whole
  transaction, re-checks availability, then inserts. A concurrency test fires
  100 parallel holds at the same room and overlapping dates and asserts that
  **exactly one** wins while the rest get a conflict.
- **Defense in depth in Postgres** — beyond the application lock, the schema
  carries a GiST **exclusion constraint** (`EXCLUDE USING gist (room_id WITH =,
  during WITH &&)`) that makes two overlapping active bookings physically
  impossible to store.
- **Booking state machine** — `free → held → confirmed / cancelled / expired`
  with guarded transitions; illegal moves (confirming a cancelled booking,
  confirming an expired hold) are rejected by the domain, not the caller.
- **TTL holds + sweep** — a hold reserves a slot only for its time-to-live; an
  `ExpireSweep` releases abandoned holds so their slots become bookable again.
- **Idempotency** — every mutating RPC carries an idempotency key; retries replay
  the original result instead of acting twice.
- **Half-open intervals** — `[start, end)` so back-to-back bookings (one ending
  exactly when the next begins) never count as a conflict.
- **Observability** — structured `slog` logging, Prometheus metrics, `/healthz`,
  and graceful shutdown.

## Architecture

Clean architecture: dependencies point inward, the domain knows nothing about
transport or storage, and every invariant lives in the domain.

```
        ┌────────────────────────────────────────────────────┐
 gRPC ─▶│  adapter/grpcsrv     proto ⇄ domain, error → status │
        └───────────────────────────┬────────────────────────┘
                                     ▼
        ┌────────────────────────────────────────────────────┐
        │  usecase             hold/confirm/cancel, room lock,│ ◀─ Clock,
        │                      idempotency, TTL sweep         │    IDGenerator
        └───────────────────────────┬────────────────────────┘
                                     ▼
        ┌────────────────────────────────────────────────────┐
        │  domain              Interval · Booking FSM         │  invariants
        └────────────────────────────────────────────────────┘
                                     ▲   (implements ports)
        ┌────────────────────────────┴───────────────────────┐
        │  adapter/memory      in-memory Repository (+ tests) │
        │  adapter/postgres    pgx: FOR UPDATE + EXCLUDE gist │
        └────────────────────────────────────────────────────┘
```

The `usecase` layer depends only on ports (`Repository`, `Tx`, `Clock`,
`IDGenerator`); the in-memory and PostgreSQL adapters are interchangeable, which
is what makes the core fully unit-testable without infrastructure.

## Quick start

The service defaults to an in-memory backend, so it runs with zero dependencies:

```bash
make run        # or: go run ./cmd/bookingd
```

It serves gRPC on `:9090` (with reflection) and metrics on `:2112`. With
[`grpcurl`](https://github.com/fullstorydev/grpcurl):

```bash
# create a room
grpcurl -plaintext -d '{"name":"Room 101"}' \
  localhost:9090 booking.v1.BookingService/CreateRoom

# hold a slot for 120s (idempotency_key makes the call safe to retry)
grpcurl -plaintext -d '{"idempotency_key":"h1","room_id":"<id>","interval":{"start":"2026-02-01T10:00:00Z","end":"2026-02-01T12:00:00Z"},"ttl_seconds":120}' \
  localhost:9090 booking.v1.BookingService/Hold

# confirm the hold
grpcurl -plaintext -d '{"idempotency_key":"c1","booking_id":"<id>"}' \
  localhost:9090 booking.v1.BookingService/Confirm
```

## Running the full stack

`deployments/docker-compose.yaml` brings up PostgreSQL and the service on the
PostgreSQL backend:

```bash
docker compose -f deployments/docker-compose.yaml up --build
```

Apply the schema from `internal/adapter/postgres/migrations/` first.

## Testing

```bash
make test-race    # go test ./... -race
```

Unit tests cover the domain (interval overlap, FSM guards) and the use-case
guarantees (no double-booking under concurrency, TTL expiry, idempotent confirm)
against the in-memory adapter and require no external services. Tests that need
a real PostgreSQL are kept out of the default run.

## Configuration

| Variable                | Default  | Description                            |
| ----------------------- | -------- | -------------------------------------- |
| `BOOKING_GRPC_ADDR`     | `:9090`  | gRPC listen address                    |
| `BOOKING_METRICS_ADDR`  | `:2112`  | metrics / health listen address        |
| `BOOKING_LOG_LEVEL`     | `info`   | `debug` \| `info` \| `warn` \| `error` |
| `BOOKING_BACKEND`       | `memory` | `memory` or `postgres`                 |
| `BOOKING_POSTGRES_DSN`  | —        | required when backend is `postgres`    |

## Layout

```
api/booking/v1         protobuf contract (source of truth)
gen/booking/v1         generated gRPC stubs (committed)
cmd/bookingd           service entrypoint, wiring, graceful shutdown
internal/domain        Interval, Booking state machine, availability
internal/usecase       application services + ports (Repository, Tx, Clock, IDGenerator)
internal/adapter       grpcsrv · memory · postgres
internal/platform      config · observability · system clock/uuid
```

## Regenerating gRPC code

The generated stubs are committed, so a plain `go build` works without any proto
tooling. To regenerate after editing the contract:

```bash
make generate   # buf lint && buf generate
```
