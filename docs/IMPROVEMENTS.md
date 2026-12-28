# Known limits and plans

What is worth improving. Finished work is in the git history.

## Operations

- **Thresholds of the alerts.** The first ones are guesses ([MONITORING.md](MONITORING.md)). Correct them by the metrics of a working server.
- **Dashboard.** The metrics can only be seen in Prometheus.
- **Analytics.** How long players search and whether they give up, how often the bot, invites and rematches are accepted is not saved anywhere.
- **Size of `game_events`.** The table is never cleaned. Decide how long to keep the log of a game.
- **Load test in CI.** `make load-test` is only run by hand: response times on shared CI machines vary too much.
- **Old columns of `users`.** `rating`, `wins` and `losses` were replaced by the table `ratings` and are only needed to return to the version before it. Drop them in a new migration when nobody will.
- **Rating of Twenty-one and Uno.** That it changes half as much as in Durak (`kindFactors` in `internal/rating`) is a guess. Check it when enough games have been played.
- **Old passwords.** Early versions of `.env` are in the git history. If such a password is used anywhere, change it.

## More than one server

Only one instance is supported now. A second one needs:

- a version of the row or `SELECT … FOR UPDATE` instead of the game lock in memory, or games bound to servers;
- shared rate limits, WebSocket tickets, invites and rematch offers;
- messages to players who are connected to another server;
- a start that neither clears the lobby nor restarts the current turns.

Sessions already work across servers, through `LISTEN/NOTIFY`. Decide by the metrics whether a second server is needed at all.

## Product

- Confirming the email with a link. Now a player who made a mistake in it cannot reset the password, and there is no way to change the email.
- Variants of the game: another deck or hand size, no throwing in, throwing in after the defender picks up. Each can be a kind of game of its own that shares the messages, and the rating, of Durak.
- Games for 3–6 players. Matchmaking, ratings and the order of players, which the database does not guarantee now, have to change.
- Telegram: [TELEGRAM_MINI_APP.md](TELEGRAM_MINI_APP.md).

## Rejected

- **Writing statistics in the background.** The result of a game could be lost or counted twice.
- **A timer for every game.** One query a second finds the expired turns, which is enough.
