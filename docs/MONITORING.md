# Monitoring and alerts

With Docker, Prometheus, Alertmanager and node_exporter run next to the game and send alerts to Telegram. They are described in `compose.monitoring.yaml`, and their settings are in `deploy/monitoring`. Two things are watched from outside, because a machine that is down cannot tell about itself:

- the address of the game, which also covers nginx, DNS and the certificate;
- the heartbeat of the monitoring itself.

A server without Docker is too small for this and has [its own checks](#without-docker).

## Turning it on

1. Create a bot with [@BotFather](https://t.me/BotFather) and send it any message, or add it to a group. The id of the chat is in `message.chat.id` of `https://api.telegram.org/bot<token>/getUpdates`; for a group it is negative.
2. In an external service for cron jobs and heartbeats, such as Healthchecks.io, create a check with a period of 5 minutes and a grace time of 10 minutes. It must accept `POST` and tell you by something other than this Telegram bot, for example by email.
3. In an external uptime service create a check of `https://<domain>/ready` (with the path of the game, if it has one) every minute: the answer must be `200`, the alert comes after 3 minutes, and a warning 14 days before the end of the certificate.
4. Fill in `.env` on the server:

   ```
   COMPOSE_FILE=compose.yaml:compose.prod.yaml:compose.monitoring.yaml
   TELEGRAM_BOT_TOKEN=
   TELEGRAM_CHAT_ID=
   HEARTBEAT_URL=
   ```

5. Run `./deploy/deploy.sh`, then `./deploy/monitoring/check-metrics.sh`: it checks that Prometheus gets everything the alerts need.
6. Send a test alert. The message comes in a few seconds, and in some minutes another one says that it is over:

   ```bash
   docker compose exec alertmanager amtool --alertmanager.url=http://127.0.0.1:9093 alert add Test severity=critical --annotation='summary="Test alert"'
   ```

7. Run `./deploy/backup.sh` once and add it to cron ([Backups](DEPLOYMENT.md#backups)), otherwise there will be an alert about it.

Prometheus and Alertmanager have no passwords and listen only on `127.0.0.1` of the server. To open them at http://localhost:9090 and http://localhost:9093:

```bash
ssh -L 9090:127.0.0.1:9090 -L 9093:127.0.0.1:9093 <server>
```

Prometheus keeps 90 days of metrics, but at most 2 GB.

## Alerts

The rules are in `deploy/monitoring/prometheus/alerts.yml`. 🔴 critical alerts are sent at once and repeated every hour. 🟡 warnings are sent together and repeated every 12 hours. The thresholds are first guesses: correct them by the metrics of the working server.

| Alert | Means | What to do |
|-------|-------|------------|
| 🔴 `ServerDown` | No metrics from the server for 2 minutes | `docker compose ps`, `docker compose logs --tail 100 server`. After a failed update run `deploy.sh` again |
| 🔴 `DatabaseDown` | The server cannot read the database for 2 minutes | `docker compose logs --tail 100 postgres`, `df -h`. Do not restart the server |
| 🔴 `SaveErrors` | A game was not saved in the last 5 minutes. `operation` is `move`, `finish` or `create` | Look for `Error saving`, `Error ending` and `Error trying to start` in the log. The number of errors is not the number of games: an expired turn is tried every second |
| 🔴 `GamesStuck` | A turn ended more than 30 seconds ago, but the server has not moved for the player | Look for `timeout` and `expired turn` in the log. If there are no errors, restart the server: games continue from the last move |
| 🔴 `DiskAlmostFull` | Less than 10% is free | [Free space](#free-space) |
| 🟡 `DiskLow`, `DiskFillsUp` | Less than 20% is free, or the disk will be full in 4 days | [Free space](#free-space) |
| 🟡 `BackupOld`, `BackupMissing` | No successful backup for 26 hours, or none at all | Run `./deploy/backup.sh`, check cron |
| 🟡 `ServerRestarts` | More than 3 restarts in 30 minutes | The end of the log before each start; `docker inspect` shows `OOMKilled` |
| 🟡 `Panic` | A bug in the server | `Panic recovered` in the log has the stack |
| 🟡 `ServerErrors` | More than 1% of API requests fail | Errors in the log |
| 🟡 `SlowMoves` | 5% of moves take longer than 0.5 seconds | The load of the machine and the database |
| 🟡 `MailErrors` | A letter for a new password was not sent | `Could not send a password reset` in the log has the answer of the mail server |
| 🟡 `MonitoringTargetDown`, `DiskNotWatched` | A part of the monitoring does not work | `docker compose ps`, http://localhost:9090/targets |

If the **heartbeat** stops, then the machine, Prometheus or Alertmanager is down, or Telegram does not accept the messages: `docker compose logs alertmanager`.

Errors of web clients (`cardsgo_client_errors_total`) have no alert, because anybody can send them.

### Free space

```bash
df -h; du -sh backups; docker system df
docker compose exec postgres psql -U postgres -d cardgame -c "SELECT pg_size_pretty(pg_total_relation_size('game_events'))"
```

- Move old files from `backups/` to another machine, or keep fewer of them with `BACKUP_DAYS`.
- `docker image prune` and `docker builder prune` delete unused images and the build cache.
- Old rows of `game_events` can be deleted ([Log of a game](DEPLOYMENT.md#log-of-a-game)). PostgreSQL reuses their place, but does not return it to the disk without `VACUUM FULL`, which needs free space itself and stops the games while it works.

### Planned work

`deploy.sh` pauses `ServerDown` while it works, for at most 15 minutes. The external check knows nothing about it: pause it there before a long update. To pause an alert by hand:

```bash
docker compose exec alertmanager amtool --alertmanager.url=http://127.0.0.1:9093 silence add --author=me --comment="Disk replacement" --duration=1h alertname=ServerDown
```

## Changing the rules

`make alerts-check` checks the settings and runs the tests of the rules, `deploy/monitoring/prometheus/alerts_test.yml`. It needs Docker with Compose; CI runs it too. On a server `deploy.sh` applies the changes.

A rule about a metric that does not exist never fires and gives no error, so add the metric to `check-metrics.sh`. A counter with labels must report zero from the start, otherwise its first error is not an increase.

## Without Docker

`cardsgo-monitor` looks at the game every minute and marks the result at a service like Healthchecks.io. The service sends the alerts, for example to Telegram, so the server needs no access to Telegram. If the marks stop, it sends an alert too: then the machine or its network is down.

1. Register at the service and connect Telegram there.
2. Create five checks with a period of 1 minute:

   | Check | Grace time | Variable |
   |-------|-----------|----------|
   | 🔴 Game | 3 minutes | `MARK_GAME` |
   | 🔴 Saving | 1 hour | `MARK_SAVES` |
   | 🔴 Disk and memory | 1 hour | `MARK_RESOURCES` |
   | 🟡 Backup | 1 hour | `MARK_BACKUP` |
   | 🟡 Errors | 1 hour | `MARK_ERRORS` |

   A failure is reported at once and does not wait for the grace time. It is long so that one message comes and not five when the machine is down.
3. Write the addresses of the checks into `/etc/cardsgo/monitor` on the server. They are read at the next run. Keep them secret: whoever knows an address can mark a check.
4. Try it: `systemctl stop cardsgo`, wait for the message in 2–3 minutes, then `systemctl start cardsgo`.
5. The checks are made from the inside. Nginx, DNS and the certificate are covered only by an external check of `https://<domain>/games/ready`.

| Check | Fails when | What to do |
|-------|------------|------------|
| Game | The game or its database does not answer for 2 minutes | `systemctl status cardsgo postgresql@16-main`, `journalctl -u cardsgo -n 100` |
| Saving | A game was not saved in the last 10 minutes, or a turn ended more than 30 seconds ago and the server has not moved for the player | As for `SaveErrors` and `GamesStuck` [above](#alerts) |
| Disk and memory | Less than 15% of the disk, or of the memory together with swap, is free | `df -h /`, `du -xh / --max-depth=3 \| sort -rh \| head`, `free -h` |
| Backup | No backup for 26 hours | `systemctl start cardsgo-backup`, `journalctl -u cardsgo-backup` |
| Errors | In the last 30 minutes the game crashed, had a `Panic recovered` in the log or could not send a letter | `journalctl -u cardsgo -o cat \| grep -E "WARN\|ERROR"` |

The reason is in the text of the failed mark at the service and in `journalctl -u cardsgo-monitor`. During an update nothing is marked.
