# booking-service

[![ci](https://github.com/MrRICBJ/booking-service/actions/workflows/ci.yml/badge.svg)](https://github.com/MrRICBJ/booking-service/actions/workflows/ci.yml)

[English](README.md) · **Русский**

Небольшой, но приближённый к проду сервис **бронирования комнат** на Go: gRPC-API
для удержания и подтверждения броней, который делает **двойное бронирование
невозможным** под конкурентной нагрузкой. На чистой архитектуре, с конечным
автоматом брони, TTL-удержаниями, идемпотентными записями и полноценной
observability.

Это сфокусированная демонстрация того, как я решаю самую сложную часть систем
бронирования — конкурентные записи, борющиеся за один и тот же слот — сразу на
двух уровнях: приложения и базы данных.

## Ключевое

- **Нет двойного бронирования под нагрузкой** — удержание блокирует строку
  комнаты на всю транзакцию, перепроверяет доступность и только потом вставляет
  бронь. Конкурентный тест запускает 100 параллельных удержаний на одну комнату и
  пересекающиеся даты и проверяет, что побеждает **ровно одно**, а остальные
  получают конфликт.
- **Защита в глубину в Postgres** — помимо блокировки на уровне приложения, в
  схеме есть GiST **exclusion-констрейнт** (`EXCLUDE USING gist (room_id WITH =,
  during WITH &&)`), который физически не даёт сохранить две пересекающиеся
  активные брони.
- **Конечный автомат брони** — `free → held → confirmed / cancelled / expired` с
  защищёнными переходами; недопустимые (подтвердить отменённую бронь, подтвердить
  истёкшее удержание) отклоняются доменом, а не вызывающей стороной.
- **TTL-удержания + sweep** — удержание резервирует слот только на свой
  time-to-live; `ExpireSweep` освобождает брошенные удержания, и их слоты снова
  доступны.
- **Идемпотентность** — каждый мутирующий RPC несёт ключ идемпотентности; повтор
  воспроизводит исходный результат, а не выполняет операцию дважды.
- **Полуоткрытые интервалы** — `[start, end)`, поэтому встык идущие брони (одна
  заканчивается ровно тогда, когда начинается следующая) не считаются конфликтом.
- **Observability** — структурные логи `slog`, метрики Prometheus, `/healthz` и
  graceful shutdown.

## Архитектура

Чистая архитектура: зависимости направлены внутрь, домен ничего не знает о
транспорте и хранилище, и каждый инвариант живёт в домене.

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

Слой `usecase` зависит только от портов (`Repository`, `Tx`, `Clock`,
`IDGenerator`); in-memory и PostgreSQL адаптеры взаимозаменяемы — именно поэтому
ядро полностью покрывается юнит-тестами без инфраструктуры.

## Быстрый старт

Сервис по умолчанию использует in-memory backend и запускается без зависимостей:

```bash
make run        # или: go run ./cmd/bookingd
```

Поднимает gRPC на `:9090` (с reflection) и метрики на `:2112`. С помощью
[`grpcurl`](https://github.com/fullstorydev/grpcurl):

```bash
# создать комнату
grpcurl -plaintext -d '{"name":"Room 101"}' \
  localhost:9090 booking.v1.BookingService/CreateRoom

# удержать слот на 120с (idempotency_key делает вызов безопасным для повтора)
grpcurl -plaintext -d '{"idempotency_key":"h1","room_id":"<id>","interval":{"start":"2026-02-01T10:00:00Z","end":"2026-02-01T12:00:00Z"},"ttl_seconds":120}' \
  localhost:9090 booking.v1.BookingService/Hold

# подтвердить удержание
grpcurl -plaintext -d '{"idempotency_key":"c1","booking_id":"<id>"}' \
  localhost:9090 booking.v1.BookingService/Confirm
```

## Полный стек

`deployments/docker-compose.yaml` поднимает PostgreSQL и сам сервис на
PostgreSQL-бэкенде:

```bash
docker compose -f deployments/docker-compose.yaml up --build
```

Сначала примените схему из `internal/adapter/postgres/migrations/`.

## Тесты

```bash
make test-race    # go test ./... -race
```

Юнит-тесты покрывают домен (пересечение интервалов, переходы FSM) и гарантии
юзкейса (нет двойного бронирования под конкуренцией, истечение TTL, идемпотентный
confirm) на in-memory адаптере и не требуют внешних сервисов. Тесты, которым
нужен реальный PostgreSQL, вынесены из дефолтного прогона.

## Конфигурация

| Переменная              | По умолчанию | Описание                                |
| ----------------------- | ------------ | --------------------------------------- |
| `BOOKING_GRPC_ADDR`     | `:9090`      | адрес gRPC                              |
| `BOOKING_METRICS_ADDR`  | `:2112`      | адрес метрик / health                  |
| `BOOKING_LOG_LEVEL`     | `info`       | `debug` \| `info` \| `warn` \| `error` |
| `BOOKING_BACKEND`       | `memory`     | `memory` или `postgres`                |
| `BOOKING_POSTGRES_DSN`  | —            | обязателен при бэкенде `postgres`      |

## Структура

```
api/booking/v1         protobuf-контракт (источник истины)
gen/booking/v1         сгенерированные gRPC-стабы (закоммичены)
cmd/bookingd           точка входа, wiring, graceful shutdown
internal/domain        Interval, конечный автомат Booking, доступность
internal/usecase       сервисы приложения + порты (Repository, Tx, Clock, IDGenerator)
internal/adapter       grpcsrv · memory · postgres
internal/platform      config · observability · системные clock/uuid
```

## Перегенерация gRPC-кода

Сгенерированные стабы закоммичены, поэтому обычный `go build` работает без
proto-тулинга. Чтобы перегенерировать после изменения контракта:

```bash
make generate   # buf lint && buf generate
```
