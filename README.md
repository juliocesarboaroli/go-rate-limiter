# Rate Limiter in Go

A **rate limiter implemented as an HTTP middleware** in Go, capable of
throttling requests per second based on the client's **IP address** or on
an **access token** (`API_KEY` header), using **Redis** for persistence and
orchestration of counters and blocks.

## Table of Contents

- [Architecture](#architecture)
- [Business Rules](#business-rules)
- [How to Run the Project](#how-to-run-the-project)
- [How to Run the Tests](#how-to-run-the-tests)
- [Configuration (Environment Variables)](#configuration-environment-variables)
- [Testing Manually with curl](#testing-manually-with-curl)
- [Swapping the Persistence Strategy](#swapping-the-persistence-strategy)

## Architecture

```
cmd/server/main.go          -> entry point: wires config, Redis, limiter and middleware
internal/config/             -> reads environment variables / .env
internal/limiter/
  strategy.go                 -> PersistenceStrategy interface (Strategy design pattern)
  limiter.go                  -> pure business logic (counting, Token > IP precedence)
  redis_strategy.go           -> strategy implementation backed by Redis
internal/middleware/
  ratelimiter.go               -> HTTP middleware (extracts IP/Token, calls the limiter, responds 429)
```

The project follows a clear separation of concerns:

- **`internal/limiter`** contains 100% of the business logic (what counts as
  a limit, when to block, for how long, and the Token > IP precedence rule).
  This package **knows nothing about HTTP or Redis directly** — it only
  depends on the `PersistenceStrategy` interface.
- **`internal/middleware`** is the HTTP layer: it extracts the IP and the
  Token from the request, calls `limiter.Allow(...)`, and translates the
  result into an HTTP response (200 and pass-through, or 429 with the
  required message).
- **`RedisStrategy`** is the only piece of the system that knows Redis
  exists. It implements `PersistenceStrategy` using `INCR` + `EXPIRE NX`
  (fixed 1-second window) for counting and `SET` with a TTL for blocking.

This separation is what allows Redis to be swapped for any other
persistence mechanism without touching `limiter.go` or `ratelimiter.go` —
see [Swapping the Persistence Strategy](#swapping-the-persistence-strategy).

## Business Rules

- **IP-based limiting**: maximum number of requests per second coming from
  a single IP (`RATE_LIMIT_IP`).
- **Token-based limiting**: maximum number of requests per second for a
  token sent in the `API_KEY: <TOKEN>` header (`RATE_LIMIT_TOKEN`, with the
  option to override the limit for specific tokens via `TOKEN_LIMITS`).
- **Golden Rule (precedence)**: if the request carries a valid token, the
  TOKEN's limit always takes precedence over the IP's limit — even if the
  IP is already blocked, the token uses its own counter/block state,
  independent of the IP's state.
- **When the limit is exceeded**:
  - HTTP status: `429 Too Many Requests`
  - Response body (exact plain text):
    `you have reached the maximum number of requests or actions allowed within a certain time frame`
  - The offending key (IP or Token) is blocked for a configurable amount of
    time (`RATE_LIMIT_IP_BLOCK_SECONDS` / `RATE_LIMIT_TOKEN_BLOCK_SECONDS`),
    rejecting any new request during that period.

## How to Run the Project

Prerequisite: only **Docker** and **Docker Compose**.

```bash
# 1. (optional) copy the example .env and adjust the values
cp .env.example .env

# 2. start the application (port 8080) and Redis
docker compose up --build
```

The application will be available at `http://localhost:8080`.

To run in the background: `docker compose up --build -d`.
To tear it down: `docker compose down`.

> Note: the image build downloads Go dependencies during `docker build`
> (there is no committed `go.sum`), so internet access is required only at
> `docker compose build`/`up` time.

## How to Run the Tests

The tests are 100% automated and **do not require an external Redis** —
they use [`miniredis`](https://github.com/alicebob/miniredis) (an in-memory
Redis server written in Go) to validate the real behavior of
`RedisStrategy`, in addition to pure unit tests for the `Limiter` business
logic (using an in-memory mock strategy) and HTTP integration tests for the
middleware.

Running via Docker (no local Go installation required):

```bash
docker compose run --rm tests
```

If you prefer to run it locally with Go installed (>= 1.22):

```bash
go mod tidy
go test ./... -v
```

Test coverage:

- `internal/limiter/limiter_test.go` — pure business logic, including:
  - respecting the IP limit;
  - blocking after exceeding the limit;
  - the block persisting for the configured period;
  - **Token > IP precedence** (IP blocked, but the same IP with a valid
    token keeps being served within the token's limit);
  - overriding the limit for a specific token (`TokenLimits`).
- `internal/limiter/redis_strategy_test.go` — the real behavior of
  `RedisStrategy` (incrementing, window expiration, blocking and block
  expiration) using miniredis.
- `internal/middleware/ratelimiter_test.go` — end-to-end HTTP behavior:
  status 200 within the limit, status 429 with the exact message when
  exceeded, persistent blocking, and Token > IP precedence at the HTTP
  level.
- `internal/config/config_test.go` — parsing of the `TOKEN_LIMITS`
  variable.

## Configuration (Environment Variables)

All configuration is done via environment variables (or a `.env` file at
the project root — see [`.env.example`](.env.example)):

| Variable                          | Description                                                                | Default            |
|------------------------------------|----------------------------------------------------------------------------|---------------------|
| `SERVER_PORT`                     | HTTP server port                                                            | `8080`              |
| `REDIS_ADDR`                      | Redis `host:port` address                                                   | `localhost:6379`    |
| `REDIS_PASSWORD`                  | Redis password (if any)                                                     | *(empty)*           |
| `REDIS_DB`                        | Redis logical database index                                                | `0`                 |
| `RATE_LIMIT_IP`                   | Maximum requests/second per IP                                              | `5`                 |
| `RATE_LIMIT_IP_BLOCK_SECONDS`     | Block time (seconds) after exceeding the IP limit                           | `300`               |
| `RATE_LIMIT_TOKEN`                | Maximum requests/second per Token (default, without a specific override)    | `10`                |
| `RATE_LIMIT_TOKEN_BLOCK_SECONDS`  | Block time (seconds) after exceeding the default Token limit                | `300`               |
| `TOKEN_LIMITS`                    | Per-token overrides: `token:limit:blockSeconds`, comma-separated            | `abc123:100:300`    |

Example of `TOKEN_LIMITS` with multiple tokens:

```
TOKEN_LIMITS=abc123:100:300,vip-token:200:60
```

In this example, the token `abc123` is allowed 100 req/s (300s block if
exceeded) and the token `vip-token` is allowed 200 req/s (60s block if
exceeded). Any other token not listed falls back to the defaults in
`RATE_LIMIT_TOKEN` / `RATE_LIMIT_TOKEN_BLOCK_SECONDS`.

## Testing Manually with curl

With the application running (`docker compose up`), assuming
`RATE_LIMIT_IP=5` (default):

```bash
# Fires 6 fast requests without a token: the 6th should return 429
for i in $(seq 1 6); do
  curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/
done
```

Using a token with a higher limit (`abc123`, configured in
`.env.example` with 100 req/s):

```bash
curl -i -H "API_KEY: abc123" http://localhost:8080/
```

Even if the IP is already blocked by the token-less requests above, calls
sending `API_KEY: abc123` keep being accepted until the token's own limit
is reached — demonstrating the Token > IP precedence.

> Tip: since the limit is per second, plain sequential `curl` loops are
> often too slow to actually exceed a limit like 100 req/s. To generate
> real concurrent load, use something like:
> ```bash
> seq 1 150 | xargs -P 50 -I{} curl -s -o /dev/null -w "%{http_code}\n" \
>   -H "API_KEY: abc123" http://localhost:8080/ | sort | uniq -c
> ```

## Swapping the Persistence Strategy

The whole system depends only on the `PersistenceStrategy` interface
(`internal/limiter/strategy.go`):

```go
type PersistenceStrategy interface {
    Increment(ctx context.Context, key string, window time.Duration) (int64, error)
    IsBlocked(ctx context.Context, key string) (bool, error)
    Block(ctx context.Context, key string, duration time.Duration) error
}
```

To swap Redis for another mechanism (local memory, Memcached, a relational
database, etc.), you just need to:

1. Create a new struct in `internal/limiter/` (e.g. `memory_strategy.go`)
   implementing the interface's three methods.
2. Change the line that instantiates the strategy in `cmd/server/main.go`:

   ```go
   // before:
   strategy := limiter.NewRedisStrategy(redisClient)

   // after:
   strategy := limiter.NewMemoryStrategy()
   ```

No line in `limiter.go` (business logic) or in
`internal/middleware/ratelimiter.go` (HTTP middleware) needs to change.
The automated tests themselves already demonstrate this decoupling: the
same business-rule suite in `limiter_test.go` runs against an in-memory
mock strategy (`mock_strategy_test.go`), while `redis_strategy_test.go`
validates the real Redis-backed implementation in isolation.
