# Plan: archive of game logs

**Status: accepted, nothing of this is written yet.** Once a week the logs of old games move from the database to a file on the server, which the owner takes away together with the backups.

## Why

`game_events` keeps the whole position after every action and is never cleaned. It is probably the largest table, and every daily backup of the last 14 days has a copy of it. The server never reads it: it is only for looking for errors and analysing games.

## Decisions

| Data | How long it stays in the database |
|------|-----------------------------------|
| `game_events` | 30 days after the end of the game, then in the archive |
| `games`, `game_players`, `ratings` | Forever |

- Players notice nothing: the history, the rating, wins and losses stay.
- The archive runs every Sunday at 04:30, after the daily backup at 04:00. Both the schedule and the number of days can be changed.
- No migration is needed, and the game does not stop: a finished game and its log do not change any more.
- Archives are never deleted automatically. The owner copies them to another machine and then deletes them by hand.
- It is for the server [without Docker](DEPLOYMENT.md#without-docker). With Docker Compose the same can be done later with cron, as for `deploy/backup.sh`.

### Rejected: only the last 10 games of every player

- Players would lose their history, which now has no limit.
- The rating counts wins over the same opponent in the last 3 days (`rating.RepeatWindow`) from `games`. An active player finishes 10 games in an evening, so repeated wins would bring too much again.
- The log of an active player would be gone in a day, when it may still be needed, and that of an inactive one would stay forever.
- A game has two players, so it could go only when it is not among the last 10 of either. Games with the bot, which the history does not show, would need a rule of their own.

If `games` itself becomes too large, give it a separate limit by age, such as a year. It must never be shorter than `RepeatWindow`.

## Before the work

Measure the tables on the server. The local database is empty, so the gain is not known:

```bash
sudo -u postgres psql cardgame -c "SELECT relname, n_live_tup, pg_size_pretty(pg_total_relation_size(relid)) FROM pg_stat_user_tables ORDER BY pg_total_relation_size(relid) DESC"
```

If `game_events` takes only tens of megabytes, the work can wait. If `games` is large too, decide on its limit first.

## The archive file

`/var/backups/cardsgo/archive/games-DATE.jsonl.gz`, one JSON object per line and game:

| Field | Contents |
|-------|----------|
| `id`, `kind`, `rated`, `created_at`, `finished_at`, `finish_reason` | From `games` |
| `loser` | `games.winner`, which holds the id of the loser; empty for a draw |
| `players` | The id and the rating before and after of every player |
| `events` | All rows of `game_events` in the order of `seq`: `seq`, `action`, `player_id`, `details`, `position`, `created_at` |

- It can be read without restoring a database, for example with `zcat` and `jq`.
- It has ids of players, but no usernames and emails.
- It has the hands of both players, so only `cardsgo` and root can read it, like the backups.
- The backup script deletes only `cardgame-*.dump`, so it does not touch these files.

## How the script works

`deploy/vps/archive.sh`, run as the user `cardsgo`:

1. Stop if an update is running (`/run/lock/cardsgo-update.lock`, as in `monitor.sh`) or there is no backup of the last 26 hours.
2. In one transaction with one snapshot, choose the games with `finished` and `finished_at` older than `ARCHIVE_DAYS` that still have rows in `game_events`, save their ids and export them. If there are none, finish without a file.
3. Write to a `.part` file, compressed.
4. Check it: `gzip -t`, and the number of lines equals the number of ids. Then flush it to the disk and rename it.
5. Delete the events of exactly these ids, 100 games in a transaction, so that the small server is not overloaded. Do not delete rows of `games`.
6. Run `VACUUM (ANALYZE) game_events` and print the number of games and the size of the file.

Any error before step 5 leaves the database unchanged. If the script stops during step 5, the remaining games are in the next archive again: **a game can be in two archives, but is never lost.** The same happens after restoring an old backup. Whoever reads the archives should skip repeated `id`s.

## Steps

1. **The script** `deploy/vps/archive.sh`, with `ARCHIVE_DAYS` (30 by default, whole numbers from 7).
2. **The schedule**: `cardsgo-archive.service` and `cardsgo-archive.timer`, with `Persistent=yes`, like those of the backup. `ARCHIVE_DAYS` is set in the service.
3. **Installation**: `install.sh` installs the script as `/usr/local/sbin/cardsgo-archive`, creates the directory with the mode 700 and turns the timer on.
4. **Tests** in the job `vps` of `ci.yml`:
   - an old finished game goes to the file with all its events, and its rows in `games` and `game_players` stay;
   - a recent game and an unfinished one are not touched;
   - a second run creates no file;
   - when the file cannot be written, nothing is deleted.
5. **Documentation**: the commands and the archive in `DEPLOYMENT.md`, including that `make game-log` does not show archived games; free space in `MONITORING.md`; how long the log is kept in `STATE_CONTRACT.md`. Remove the item from `IMPROVEMENTS.md`, and this plan.

## Starting it on the server

Changes in `deploy/vps` are not a part of releases.

1. Copy the folder `deploy` to the server and run `install.sh` again.
2. Make a backup and copy it to another machine.
3. Run `systemctl start cardsgo-archive` by hand. The first run is the largest: before it, check that the disk has enough free space for the file.
4. Look at the file and at `journalctl -u cardsgo-archive`, and take the archive away.

Deleting rows does not make the files of the database smaller: PostgreSQL reuses the space. If the disk needs it back, run `VACUUM FULL game_events` once. It needs free space for a new copy of the table and blocks the saving of moves, so stop the game first.

## Known limits

- The server itself deletes lost guests with the games in which nobody else has an account. The logs of such games may never get into the archive.
- A failed archive sends no message at first: the only signs are `systemctl status cardsgo-archive` and the usual alerts about the disk. A check in `monitor.sh` and `alerts.gs` can be added later.
- The archives are on the same disk as the database until somebody takes them away.
