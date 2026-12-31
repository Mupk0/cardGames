# Deployment

Run **one** instance of the server. Connections, game locks and limits live in its memory, and at startup it clears the lobby, so a second instance on the same database would break the first.

There are two ways: [Docker Compose](#docker-compose) with monitoring, for a server with 2 GB of memory or more, and [without Docker](#without-docker), for a smaller one and with automatic updates from GitHub.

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

1. In `.env` set `DOMAIN` without the path and `PUBLIC_URL=https://<domain>/games`: it is used in letters. Without Docker `install.sh` does this step and the next one.
2. Copy the locations: `sudo cp deploy/nginx/cardsgo-path.conf /etc/nginx/snippets/`. For another path replace `/games` in the copy.
3. Add `include snippets/cardsgo-path.conf;` to the `server` block of the site that listens on 443. If this block has a `return` or `rewrite` outside any `location`, it works before the locations and the game is never reached: move it into `location / { ... }`.
4. `sudo nginx -t && sudo systemctl reload nginx`, then check `https://<domain>/games/ready`.

Everything on the domain shares one origin: scripts of the other site can read the storage of the game and act for a signed-in player. Use this only next to a site you trust, otherwise take a subdomain. With `HTTPS_ONLY` browsers also remember for a year to open the whole domain only over HTTPS.

### Updates

Run `./deploy/deploy.sh` again. It pulls the current branch, builds the image, stops the server, backs up the database, applies the migrations and starts the new version. If something fails after the stop, the script says so and the server stays stopped: fix the error and run the script again.

A stopping server saves the moves in progress (up to 10 seconds) and closes WebSocket connections with the code 1012; clients reconnect by themselves. Players get the full time for their turns again. nginx answers `502` during the backup and the migrations.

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

For a small server: Ubuntu 24.04 on amd64 with nginx, a certificate and about 1.5 GB of free disk. GitHub builds the game, and the server only runs it. The game takes about 40 MB of memory and PostgreSQL is set up for a machine with 512 MB. The monitoring from `compose.monitoring.yaml` does not work here, there are [other alerts](MONITORING.md#without-docker).

### First start without Docker

1. On your computer create a key for the updates and copy the folder `deploy` to the server:

   ```bash
   ssh-keygen -t ed25519 -N '' -C cardsgo-deploy -f ~/.ssh/cardsgo-deploy
   ```

   ```bash
   scp -r deploy ~/.ssh/cardsgo-deploy.pub root@<server>:
   ```

2. On the server run the installation with the full address of the game. It installs PostgreSQL, creates the users `cardsgo` and `cardsgo-deploy`, the service, a daily backup and `/etc/cardsgo/env` with a random `JWT_SECRET`. It can be repeated: the data and the settings stay.

   ```bash
   sudo ./deploy/vps/install.sh https://<domain>/games cardsgo-deploy.pub
   ```

3. Add `include snippets/cardsgo-path.conf;` to nginx, as in step 3 of [Under a path of a site](#under-a-path-of-a-site). If the game has the whole domain, give `install.sh` the address without a path and use `deploy/nginx/cardsgo.conf` instead, as in [step 4](#first-start) for Docker.
4. To let players reset a forgotten password, fill in the mail server in `/etc/cardsgo/env`.
5. In the settings of the repository on GitHub, **Environments**, create `production` and allow it only for the branch `master`: then a workflow of another branch cannot read the key. Add to it:

   | Kind | Name | Value |
   |------|------|-------|
   | Secret | `DEPLOY_SSH_KEY` | The private key, `~/.ssh/cardsgo-deploy` |
   | Secret | `DEPLOY_HOST` | The address of the server |
   | Secret | `DEPLOY_KNOWN_HOSTS` | The output of `ssh-keyscan -t ed25519 <server>`. Compare it with `/etc/ssh/ssh_host_ed25519_key.pub` on the server |
   | Secret | `DEPLOY_PORT` | The port of SSH if it is not 22 |

   The address is a secret only to keep it out of the logs of Actions, which are public. Then in **Secrets and variables → Actions → Variables** add `DEPLOY_ENABLED` with the value `true`: without it nothing is deployed.

6. Run **Actions → Deploy → Run workflow** on `master`, then open `https://<domain>/games/`.
7. Turn on the alerts: [MONITORING.md](MONITORING.md#without-docker).

### Updates without Docker

After a pull request from `dev` is merged to `master`, `.github/workflows/deploy.yml` builds the merge commit and sends it to the server. CI runs in the pull request and not again on `master`, so merge only after it passes: the deployment refuses a pull request without a successful CI and any commit that is not such a merge, also when it is started by hand. If CI passes later, run the failed deployment again. The key can only run `cardsgo-update`, which stops the game, saves a backup, applies the migrations and starts the new version. If something fails, it starts the previous version again. The migrations are not undone, so the previous version must be able to work with the new schema; otherwise restore the backup.

To send a release by hand: `make release`, then `ssh -T -i ~/.ssh/cardsgo-deploy cardsgo-deploy@<server> < release.tar.gz`. Changes in `deploy/vps` are not a part of releases: copy the folder and run `install.sh` again.

### Versions

Every merge to `master` is a release with its own version, `MAJOR.MINOR.PATCH`. The version tells players what to expect, not whether the API is compatible. A label of the pull request from `dev` to `master` says what grows; with several changes take the largest:

| Label | Grows | When |
|-------|-------|------|
| `major` | `1.4.2` → `2.0.0` | The product becomes something else: the public launch, a second game |
| `minor` | `1.4.2` → `1.5.0` | Players notice something new: a mode, a screen, other rules or rating |
| `improvement` | `1.4.2` → `1.4.3` | Something that players already have works better |
| `bug` | `1.4.2` → `1.4.3` | A fix |
| None of these | `1.4.2` → `1.4.3` | Everything else: refactoring, dependencies, monitoring |

Put the label before the merge. `deploy/next-version.sh` counts from the last tag, and the version with the commit goes to the file `VERSION` of the release, which the alerts show. After the new version has started, the workflow tags the merge commit and creates a release on GitHub with the list of pull requests. So a tag means that this version has worked on the server:

- A failed deployment leaves no tag. The next one takes its number and also counts its labels.
- A commit that has a tag keeps its version when it is deployed again.
- Never move or reuse a tag: fix a bad release with the next one.
- Do not create tags by hand. If the head of `dev` has one, the merge takes this version.

If only the job `tag` has failed, run it again: the game is not touched. Migrations have their own numbers. A release made by hand has no version, only its commit.

### On the server

| What | How |
|------|-----|
| State, memory | `systemctl status cardsgo` |
| Log | `journalctl -u cardsgo -n 100` |
| Restart after a change of `/etc/cardsgo/env` | `systemctl restart cardsgo` |
| Database | `sudo -u postgres psql cardgame` |
| Backup now | `systemctl start cardsgo-backup` |
| Last backups | `systemctl list-timers cardsgo-backup; ls -lh /var/backups/cardsgo` |

Backups are made every day at 04:00 and before every update, and kept for 14 days on the same disk, so copy them to another machine regularly. Restoring **replaces the current data**:

```bash
sudo systemctl stop cardsgo
sudo -u cardsgo pg_restore -d cardgame --clean --if-exists --single-transaction /var/backups/cardsgo/cardgame-DATE.dump
sudo systemctl start cardsgo
```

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
| `cardsgo_games_started_total{kind}`, `cardsgo_games_finished_total{kind}` | Started and finished games of each kind: `durak`, `twenty_one`, `uno`, `poker`. Games with a friend and with the bot are counted too |
| `cardsgo_guests_created_total`, `cardsgo_guests_registered_total` | Players who began without an account, and those of them who have made one |
| `cardsgo_action_duration_seconds{action}` | Time to handle a player's message, including saving. `give_up` includes a short deliberate pause |
| `cardsgo_panics_total` | Recovered panics. Each one is a bug; the stack is in the log (`Panic recovered`) |
| `cardsgo_client_errors_total{category}` | Errors reported by web clients. Anybody can send them, so the number can be inflated |
| `http_server_request_duration_seconds{http_route,http_request_method,http_response_status_code}` | Requests to `/api/` |
| `db_client_operation_duration_seconds{db_operation_name}` | Database operations |
| `go_*`, `process_*` | Memory, goroutines, CPU |

Useful queries:

```promql
# 95% of moves are handled faster than this
histogram_quantile(0.95, sum by (le) (rate(cardsgo_action_duration_seconds_bucket{action=~"play_card|end_turn|pickup|take_card|stand"}[5m])))

# games of each kind started in a day
sum by (kind) (increase(cardsgo_games_started_total[1d]))

# failed logins per second
sum(rate(http_server_request_duration_seconds_count{http_route="/api/login",http_response_status_code="401"}[5m]))

# server errors per second
sum(rate(http_server_request_duration_seconds_count{http_response_status_code=~"5.."}[5m]))
```

### How many players are online

Players do not see this number in the interface; it is in the metric `cardsgo_websocket_connections`. An account has one connection, so these are the signed-in players with the game open, also those who play or watch. On a server without Docker, where `install.sh` sets `METRICS_ADDR`:

```bash
curl -s http://127.0.0.1:9090/metrics | grep '^cardsgo_websocket_connections '
```

With Docker, where `compose.yaml` sets it:

```bash
docker compose exec server wget -qO- http://127.0.0.1:9090/metrics | grep '^cardsgo_websocket_connections '
```

With [Prometheus](MONITORING.md) there is also the history: open its page and draw a graph of `cardsgo_websocket_connections`, or ask for the peak of a day with `max_over_time(cardsgo_websocket_connections[1d])`.

## Tracing

Set `OTEL_EXPORTER_OTLP_ENDPOINT` to the address of an OpenTelemetry collector (OTLP over HTTP), for example `http://localhost:4318`. The other standard variables work too: `OTEL_SERVICE_NAME`, `OTEL_EXPORTER_OTLP_HEADERS` and so on.

There is a trace for every request to `/api/`, every player's message and every expired turn, with the database operations inside. It contains no values of query parameters, and trace headers of clients are ignored. Under load keep only a part of the traces:

```
OTEL_TRACES_SAMPLER=parentbased_traceidratio
OTEL_TRACES_SAMPLER_ARG=0.1
```
