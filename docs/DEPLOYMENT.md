# Deployment

Run **one** instance of the server. Connections, game locks and limits live in its memory, and at startup it clears the lobby, so a second instance on the same database would break the first.

## Docker Compose

### First start

You need Linux with Docker and Compose, about 2 GB of memory for the build, nginx and a certificate for the domain.

1. Clone the repository on the server and create `.env`:

   ```bash
   cp -n deploy/env.production.example .env && chmod 600 .env
   ```

2. Fill in `DOMAIN`, `POSTGRES_PASSWORD` and `JWT_SECRET`; the file has commands that generate the secrets. The database password must consist of letters and digits, because it becomes a part of a URL. It is set at the first start, and changing it in the file later does not change it in the database.

   To let players reset a forgotten password, also fill in `SMTP_ADDR`, `MAIL_FROM` and, if the mail server needs them, `SMTP_USERNAME` and `SMTP_PASSWORD` ([CONFIGURATION.md](CONFIGURATION.md#mail)). Ask for a letter after the start: errors of the mail server are in the log as `Could not send a password reset`.

3. Start the game and check that `curl http://127.0.0.1:8080/ready` answers `ok`:

   ```bash
   ./deploy/deploy.sh
   ```

4. Set up nginx with your domain:

   ```bash
   sed 's/game\.example\.com/YOUR_DOMAIN/g' deploy/nginx/cardsgo.conf | sudo tee /etc/nginx/conf.d/cardsgo.conf
   ```

   Check `ssl_certificate` and `ssl_certificate_key` in this file: the paths are those of Let's Encrypt. If the domain already has a `server` block (`sudo nginx -T | grep -n server_name` shows it), do not keep two: move `location /` and `gzip` into the existing one, and put `map` next to it, outside `server`. Then:

   ```bash
   sudo nginx -t && sudo systemctl reload nginx
   ```

   To put the game under a path of an existing site instead, see [Under a path](#under-a-path-of-a-site).

5. Check that `https://<domain>/ready` answers `ok`. With certbot, also check that the certificate can be renewed: `sudo certbot renew --dry-run`.

6. Turn on the alerts: [MONITORING.md](MONITORING.md).

The server listens only on `127.0.0.1:8080`; PostgreSQL and the metrics are not published.

### Under a path of a site

The game can be at `https://<domain>/games/` next to another site. The client takes all addresses relative to its page, so the build is the same, and the server does not know about the path: nginx removes it.

1. In `.env` set `DOMAIN` without the path and `PUBLIC_URL=https://<domain>/games`: it is used in letters.
2. Copy the locations: `sudo cp deploy/nginx/cardsgo-path.conf /etc/nginx/snippets/`. For another path replace `/games` in the copy.
3. Add `include snippets/cardsgo-path.conf;` to the `server` block of the site that listens on 443. If this block has a `return` or `rewrite` outside any `location`, it works before the locations and the game is never reached: move it into `location / { ... }`.
4. `sudo nginx -t && sudo systemctl reload nginx`, then check `https://<domain>/games/ready`.

Everything on the domain shares one origin: scripts of the other site can read the storage of the game and act for a signed-in player. Use this only next to a site you trust, otherwise take a subdomain. With `HTTPS_ONLY` browsers also remember for a year to open the whole domain only over HTTPS.

### Updates

Run `./deploy/deploy.sh` again. It pulls the current branch, builds the image, stops the server, backs up the database, applies the migrations and starts the new version. If something fails after the stop, the script says so and the server stays stopped: fix the error and run the script again.

A stopping server saves the moves in progress (up to 10 seconds) and closes WebSocket connections with the code 1012; clients reconnect by themselves. Players get the full time for their turns again. nginx answers `502` during the backup and the migrations.

#### Automatic updates from GitHub

After CI passes on `master`, `.github/workflows/deploy.yml` connects to the server over SSH and runs `deploy.sh`. It is skipped until `DEPLOY_HOST` is set. **Deploy → Run workflow** on `master` in GitHub repeats an update.

1. On the server the repository must be on the branch `master` and able to `git pull` without a password: for a private repository add a read-only deploy key. The user that runs the updates needs access to Docker, which is as powerful as root.
2. Create a separate key without a passphrase, `ssh-keygen -t ed25519 -N '' -f cardsgo-deploy`, and add its public part to `~/.ssh/authorized_keys` of this user. The beginning of the line lets the key only run the update:

   ```
   restrict,command="/opt/cardsgo/deploy/deploy.sh" ssh-ed25519 AAAA... cardsgo-deploy
   ```

3. In the settings of the repository, **Secrets and variables → Actions**, add the secret `DEPLOY_SSH_KEY` with the private key and the variables `DEPLOY_HOST`, `DEPLOY_USER`, `DEPLOY_KNOWN_HOSTS` (the output of `ssh-keyscan -t ed25519 <host>`; compare it with `/etc/ssh/ssh_host_ed25519_key.pub` on the server) and, if it is not 22, `DEPLOY_PORT`.

If the connection breaks during an update, the server may stay stopped: run the workflow again.

Do not change the major version of PostgreSQL in `compose.yaml` just by editing the number: the new version does not start on the files of the old one. Move the data through a backup.

### Backups

`./deploy/backup.sh` saves the database to `backups/` and deletes copies older than 14 days (`BACKUP_DAYS`). For daily copies add it to `crontab -e` with your path:

```
0 4 * * * /opt/cardsgo/deploy/backup.sh
```

The copies are on the same disk, so take them to another machine regularly. Restoring **replaces the current data**:

```bash
docker compose stop server
docker compose exec -T postgres pg_restore -U postgres -d cardgame --clean --if-exists --single-transaction < backups/cardgame-DATE.dump
docker compose up -d --wait server
```

### Another proxy

A proxy used instead of nginx must pass WebSocket (`/ws`), add the client's address to `X-Forwarded-For` and compress responses: the server does not compress HTTP itself. If there is one more proxy in front of nginx, such as Cloudflare, set up `real_ip` in nginx; otherwise many players share one address and its limits.

Leave caching to the server: browsers keep `/assets/` for a year and ask for the page every time.

## Without Docker

Build with `make build`, apply the migrations with `make migrate` and start `./server` from the directory that contains `web/dist`. The required variables are in [CONFIGURATION.md](CONFIGURATION.md#required-in-production).

## Client and API on different hosts

Build the client with `VITE_API_ORIGIN` and `VITE_WS_ORIGIN` ([CONFIGURATION.md](CONFIGURATION.md#web-client)) and add the address of the page to `ALLOWED_ORIGINS`.

- **Same site**, such as `game.example.com` and `api.example.com`: this is enough.
- **Different sites**: the refresh cookie needs [more settings](API.md#refresh-token-in-a-cookie).
- **The page is served by this server**, and only the API is elsewhere: add the API to the Content Security Policy in `internal/util/middleware.go`, which allows connections only to the server itself.

## Database connections

The server uses up to `DB_MAX_OPEN_CONNS` (25) connections and one more for notifications about sessions. Keep the total of everything that uses the database below `max_connections` of PostgreSQL (100 by default). If `db_client_operation_duration_seconds_count{db_operation_name="sql.conn.prepare"}` grows under load, connections are being reopened: raise `DB_MAX_IDLE_CONNS`.

Behind PgBouncer in the `transaction` mode the notifications do not work.

## Health checks

| Endpoint | `200` means | Use it for |
|----------|-------------|------------|
| `/live` | The process responds; the database is not checked | Restarting a stuck process (liveness) |
| `/ready` | The database responds within 2 seconds, otherwise `503` | Deciding whether to send requests here (readiness) |

Do not restart the server because of `/ready`: that does not bring the database back, but it interrupts the games.

## Logs

The server writes to stdout: text when `ENV` is empty or `development`, otherwise JSON. `LOG_LEVEL` sets the lowest level; `debug` adds received messages and rejected moves.

Records of one HTTP request or WebSocket connection share a `request_id`. For a connection, `action` is the number of the message in it. Records that belong to a saved trace have a `trace_id`.

In the code use the functions of `internal/util/logger.go`; those with `Context` in the name add these ids:

```go
util.LogInfoContext(ctx, "Player joined lobby", "player_id", playerID)
```

### Log of a game

The table `game_events` has every saved action of every game with the position after it ([STATE_CONTRACT.md](STATE_CONTRACT.md#in-the-database)). To see a game move by move, take its `game_id` from the log of the server:

```bash
make game-log GAME=<id>
```

With Docker Compose:

```bash
docker compose exec -T postgres psql -U postgres -d cardgame -v game=<id> < deploy/game-log.sql
```

The last games of a player:

```sql
SELECT g.id, g.created_at, g.finish_reason
FROM games g JOIN game_players gp ON gp.game_id = g.id JOIN users u ON u.id = gp.player_id
WHERE u.username = 'NAME' ORDER BY g.created_at DESC LIMIT 20;
```

Moves refused by the rules are not in the table, but in the log of the server with `LOG_LEVEL=debug` (`Move rejected`).

The table is never cleaned and grows with every move. Its size is `SELECT pg_size_pretty(pg_total_relation_size('game_events'));`. Old rows can be deleted: the games do not need them.

### Errors of the web client

Unexpected errors in players' browsers appear in the log as `Client error` with `category`, `client_message`, `stack` and `browser`. No third-party service is involved.

The `stack` points to the built file, for example `/assets/index-a1b2.js:1:2345`. Source maps are not published. To find the source line, build the same commit with a map into another directory:

```bash
cd web && npx vite build --sourcemap --outDir /tmp/cardsgo-map
```

## Metrics

Set `METRICS_ADDR`, for example `127.0.0.1:9090`, to serve Prometheus metrics at `/metrics` on this separate address. Do not make it public. In `compose.yaml` it is available to containers of the same network as `server:9090`. The alerts are in [MONITORING.md](MONITORING.md).

| Metric | Shows |
|--------|-------|
| `cardsgo_websocket_connections` | Open connections |
| `cardsgo_websocket_refused_total{reason}` | Refused connections: `auth` — not signed in, `ip_limit` — too many from one address |
| `cardsgo_websocket_slow_clients_total` | Connections closed because the client did not read its messages in time |
| `cardsgo_games_active` | Unfinished games in the database. Absent while the database does not respond |
| `cardsgo_games_overdue` | Unfinished games whose turn ended more than 30 seconds ago; the server should have moved for the player. Absent while the database does not respond |
| `cardsgo_save_errors_total{operation}` | Failed attempts to save a game: `move`, `finish` — the last action with the result, `create`. An expired turn is tried again every second |
| `cardsgo_mail_errors_total` | Letters that could not be sent |
| `cardsgo_games_started_total`, `cardsgo_games_finished_total` | Started and finished games |
| `cardsgo_action_duration_seconds{action}` | Time to handle a player's message, including saving. `give_up` includes a short deliberate pause |
| `cardsgo_panics_total` | Recovered panics. Each one is a bug; the stack is in the log (`Panic recovered`) |
| `cardsgo_client_errors_total{category}` | Errors reported by web clients. Anybody can send them, so the number can be inflated |
| `http_server_request_duration_seconds{http_route,http_request_method,http_response_status_code}` | Requests to `/api/` |
| `db_client_operation_duration_seconds{db_operation_name}` | Database operations |
| `go_*`, `process_*` | Memory, goroutines, CPU |

Useful queries:

```promql
# 95% of moves are handled faster than this
histogram_quantile(0.95, sum by (le) (rate(cardsgo_action_duration_seconds_bucket{action=~"play_card|end_turn|pickup"}[5m])))

# failed logins per second
sum(rate(http_server_request_duration_seconds_count{http_route="/api/login",http_response_status_code="401"}[5m]))

# server errors per second
sum(rate(http_server_request_duration_seconds_count{http_response_status_code=~"5.."}[5m]))
```

## Tracing

Set `OTEL_EXPORTER_OTLP_ENDPOINT` to the address of an OpenTelemetry collector (OTLP over HTTP), for example `http://localhost:4318`. The other standard variables work too: `OTEL_SERVICE_NAME`, `OTEL_EXPORTER_OTLP_HEADERS` and so on.

There is a trace for every request to `/api/`, every player's message and every expired turn, with the database operations inside. It contains no values of query parameters, and trace headers of clients are ignored. Under load keep only a part of the traces:

```
OTEL_TRACES_SAMPLER=parentbased_traceidratio
OTEL_TRACES_SAMPLER_ARG=0.1
```
