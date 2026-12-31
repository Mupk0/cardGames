# Configuration

The server reads environment variables and does not load `.env` itself. All of them are optional for local use; [.env.example](../.env.example) shows how to load them from a file. The code is in `internal/util/config.go`.

Durations are whole numbers of seconds. Switches are `true`, `yes` or `1` and `false`, `no` or `0`. With a wrong value the server does not start.

## Required in production

| Variable | Description |
|----------|-------------|
| `ENV` | `production` or `development`, the default. `production` makes the server check the settings below, turns off Swagger UI and the connection status in the client, and writes logs as JSON. `ENVIRONMENT` works too, except for the log format |
| `DATABASE_URL` | PostgreSQL. For a remote host `sslmode=disable` is refused, unless `DB_ALLOW_PLAINTEXT=true` says that the network is trusted |
| `JWT_SECRET` | The key of access tokens, at least 32 characters: `openssl rand -hex 32`. Outside production the default is random at every start |

Behind an HTTPS proxy also set `HTTPS_ONLY`, `TRUST_PROXY` and `ALLOWED_ORIGINS`. Without the [mail settings](#mail) players cannot reset a forgotten password.

## HTTP and sessions

| Variable | Default | Description |
|----------|---------|-------------|
| `HTTP_ADDR` | `0.0.0.0:8080` | Address to listen on |
| `ALLOWED_ORIGINS` | `http://localhost:8080,http://127.0.0.1:8080` | Origins of web clients for CORS and WebSocket, separated by commas |
| `HTTPS_ONLY` | off | The site is available only over HTTPS: turns on HSTS and `Secure` cookies. Needs `ENV=production`; in production without it there is a warning in the log |
| `TRUST_PROXY` | off | The number of trusted proxies in front of the server; `true` is 1. The client's IP is taken from `X-Forwarded-For`, that many entries from the end. Leave it off without a proxy: clients could forge their IP and avoid the limits |
| `COOKIE_SAMESITE` | `strict` | `strict`, `lax` or `none` for the refresh cookie. `none` is for a client on another site and needs `HTTPS_ONLY` |
| `ACCESS_TOKEN_TTL` | 900 | Lifetime of an access token |
| `REFRESH_TOKEN_TTL` | 604800 | Lifetime of a refresh token, 7 days |
| `JWT_SECRET_PREVIOUS` | — | The previous key, while tokens signed with it are still in use |
| `MAX_REQUEST_BODY_SIZE` | 1048576 | Bytes in a request body |

## Mail

The server sends letters with links for a new password. Without `SMTP_ADDR` it does not: in production `/api/forgot-password` answers `503`, elsewhere the letters are written to the log.

| Variable | Default | Description |
|----------|---------|-------------|
| `SMTP_ADDR` | off | The mail server, `host:port`. On port 465 the connection is encrypted from the start, on others with STARTTLS. Without encryption only a server on `localhost` is accepted |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | — | If the mail server needs them |
| `MAIL_FROM` | — | The sender, for example `Cards for Two <game@example.com>`. Required with `SMTP_ADDR` |
| `PUBLIC_URL` | the first of `ALLOWED_ORIGINS` | The address of the web client for the links in letters and for the picture next to a link in messengers, with its path if it has one: `https://example.com/games`. The server also introduces itself to the mail server by this domain |

## Database

| Variable | Default | Description |
|----------|---------|-------------|
| `DB_QUERY_TIMEOUT` | 10 | Time limit of one operation |
| `DB_MAX_OPEN_CONNS` | 25 | Connections at most. One more, outside this number, listens for changes of sessions |
| `DB_MAX_IDLE_CONNS` | as `DB_MAX_OPEN_CONNS` | Free connections to keep. Those idle for 5 minutes are closed anyway |
| `DB_CONN_MAX_LIFETIME` | 1800 | Age at which a connection is replaced; `0` is never |

## Game and WebSocket

| Variable | Default | Description |
|----------|---------|-------------|
| `TURN_TIMEOUT_DURATION` | 30 | Time for a turn in Durak and Poker; in Twenty-one and Uno it is two thirds of it. After a missed turn a player has half of the time until they move. It is at most 10 seconds for a player who has been without a connection for more than 20 |
| `BOT_OFFER_DELAY` | 60 | How long a player looks for an opponent before a game with the bot is offered; `0` is never. Guests wait for 15 seconds at most. The button on the page of a game starts one at any time |
| `WS_MAX_MESSAGE_SIZE` | 512 | Bytes in a client message |
| `WS_MAX_MESSAGES_PER_SEC` | 20 | Messages per second from one connection; `0` is no limit |
| `WS_MESSAGE_BURST` | 40 | How many may come at once |
| `WS_MAX_CONN_PER_IP` | 50 | Connections from one IP address; `0` is no limit |
| `WS_WRITE_WAIT` | 10 | Time to write one message |
| `WS_PONG_WAIT` | 60 | A connection without pongs is closed after this time |
| `WS_COMPRESSION` | on | `false` turns off compression |

## Observability

| Variable | Default | Description |
|----------|---------|-------------|
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `METRICS_ADDR` | off | A separate address for Prometheus metrics. It must not be public |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | off | An OpenTelemetry collector for traces. Other standard `OTEL_*` variables work too |
| `CLIENT_ERROR_REPORTS` | on | `false` refuses error reports of the web client |

How to use them: [DEPLOYMENT.md](DEPLOYMENT.md).

## Web client

These are read when the client is built, from the environment or `web/.env.production`. They are needed only if the API is on another host, see [DEPLOYMENT.md](DEPLOYMENT.md#client-and-api-on-different-hosts).

| Variable | Default | Description |
|----------|---------|-------------|
| `VITE_API_ORIGIN` | next to the page | For example `https://api.example.com`, without a slash at the end |
| `VITE_WS_ORIGIN` | next to the page | For example `wss://api.example.com`, without a path |
