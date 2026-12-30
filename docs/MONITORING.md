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

`cardsgo-monitor` looks at the game every minute and writes its state to a file, which nginx shows at `https://<domain>/games/status` only to requests with the right key; all others get 404. It has no data of single players, only their number. The script [alerts.gs](../deploy/vps/alerts.gs) works at Google Apps Script, reads the page every 5 minutes and sends messages to Telegram, so the server needs no access to Telegram. The messages are in Russian. It also notices what the server cannot tell about itself: the machine, nginx, DNS or the certificate does not work.

The page exists only when the game is under a path: `cardsgo.conf`, for a whole domain, does not have it, and `install.sh` makes no key for it then.

1. `install.sh` has created the key of the page in `/etc/nginx/snippets/cardsgo-status-key.conf` and does not change it later. If the file is not there, run `install.sh` again from a fresh copy of `deploy`, then `systemctl restart cardsgo` and `nginx -t && systemctl reload nginx`. Print the key, and check that the page shows `"problems":[]`, or the problems that there are:

   ```bash
   key=$(sudo sed -n 's/^set .* \([0-9a-f]*\);$/\1/p' /etc/nginx/snippets/cardsgo-status-key.conf); echo "$key"
   curl -H "Authorization: Bearer $key" https://<domain>/games/status
   ```

2. Create a bot with [@BotFather](https://t.me/BotFather) and send it any message. `setup` takes the chat of the last message, so do this right before step 5.
3. At [script.google.com](https://script.google.com) create a project and replace its code with `alerts.gs`. In **Project Settings** set your time zone.
4. There, in **Script properties**, add `STATUS_URL` (`https://<domain>/games/status`), `STATUS_KEY` (the key from step 1) and `BOT_TOKEN`. Keep the token only there.
5. In the editor choose the function `setup` and press **Run**. Google asks for access to other sites and to the schedule of the script. The bot must write that the alerts are on and send the summary.
6. Try it: `systemctl stop cardsgo`, wait for the message for up to 10 minutes, then `systemctl start cardsgo`.

**To update the script**, replace its code and save it: the schedule and the properties stay. **To change the key**, delete its file, run `install.sh`, put the new key in `STATUS_KEY` and reload nginx.

A critical problem is repeated every hour, a warning every 12 hours, and there is a message when it is over. A message says since when the problem lasts and what to check. Only critical problems and failed updates come with a sound. There is also a message after every update of the game.

Every day after 10:00 comes a summary: open problems and those of the last day, the games and the players of the last 24 hours compared with the 24 hours before, the disk, the memory, the backup and the version. **If it has not come, the alerts themselves do not work:** look at **Executions** in the project.

| Message | When | What to do |
|---------|------|------------|
| 🔴 Сайт не отвечает | Three attempts in a minute have failed | With the code 404 check `STATUS_URL` and `STATUS_KEY`. Open the site, then the panel of the hosting; `systemctl status nginx` |
| 🔴 Сервер перестал проверять себя | The state is older than 5 minutes; also during a very long update | `systemctl status cardsgo-monitor.timer`, `journalctl -u cardsgo-monitor` |
| 🔴 Игра или её база не отвечает | Two checks in a row | `systemctl status cardsgo postgresql@16-main`, `journalctl -u cardsgo -n 100` |
| 🔴 Не удалось сохранить партию | In the last 10 minutes | As for `SaveErrors` [above](#alerts) |
| 🔴 Сервер не сходил за игрока | Two checks in a row | As for `GamesStuck` [above](#alerts) |
| 🔴 🟡 Диск | Less than 10% or 20% is free | `df -h /`, `du -xh / --max-depth=3 \| sort -rh \| head` |
| 🟡 Память | Less than 15% together with swap is free | `free -h`, `systemctl status cardsgo` |
| 🟡 Нет бэкапа | For 26 hours | `systemctl start cardsgo-backup`, `journalctl -u cardsgo-backup` |
| 🟡 Игра упала, ошибка в коде, письмо не отправлено | In the last 30 minutes | `journalctl -u cardsgo -o cat \| grep -E "WARN\|ERROR"` |
| 🔴 Обновление не удалось | The new version did not start or could not be installed | The log of the job Deploy on GitHub, `journalctl -u cardsgo -n 100` |

During an update the state is not changed.
