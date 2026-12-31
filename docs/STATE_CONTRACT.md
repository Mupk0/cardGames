# Where the state of a game lives

The database is the only source of truth. Every action loads the game from it, checks the move and saves the result, so after a crash the game continues from the last saved move. A reconnected player gets the same table, selected cards and last beaten pair as before.

## In the database

`games` holds a game, and `game_players` who plays it. The model is `db.GameModel`. The less obvious columns:

| Column | Meaning |
|--------|---------|
| `games.kind` | Which game is played: `durak`, `twenty_one`, `uno` or `poker` |
| `games.position` | Everything the rules depend on, including the hands and the order of the players, as JSON. Only the engine of this kind reads it. |
| `games.winner` | The id of the **loser**. Empty in an unfinished game; empty with `finished = true` is a draw |
| `games.finish_reason` | `cards`, `deals`, `chips`, `give_up` or `missed_turns` |
| `games.turn_start_time` | When the turn began, for the time limit |
| `games.rated` | `false` for a game with a friend or the bot, or of guests |
| `games.current_player` | A copy from the position, for the time limit; empty in a finished game |
| `game_players.result_unseen` | The game ended while the player had no connection: they get the result when they return, once. Only the last game of a player can have it |
| `game_players.rating_before`, `rating_after` | Written together with the result, for the history |

`ratings` holds the rating, wins and losses of a player in one kind of game. **No row means 1500 and no games.** A result locks the rows of `users`, which always exist, and then reads the ratings. The columns `rating`, `wins` and `losses` of `users` are not used any more.

A guest is a row in `users` with `is_guest`, a name `guest-<number>` and no email or password. Registration turns the same row into an account. A guest without a refresh token cannot come back and is deleted, with the games in which nobody else has a user.

The bot is one player, `db.BotID`, with a row in `players` but not in `users`. It plays many games at once, so its moves (`internal/play/bot.go`) go by the id of the game, never by the player.

The position of Durak is `durak.State`. **Its JSON names are a storage format**: add fields, but do not rename them, because games in progress have them. `TestSavedDurakFormat` checks this. A finished game keeps its last position, so whether a game is over is in `games.finished`, not in the phase.

`game_events` is the log of every game: a row for its start and for each saved action, with the player, the fields of the command and the whole position after it. `action` is one of:

| Action | Meaning |
|--------|---------|
| `start` | The game was dealt |
| `play_card`, `select_defence`, `unselect_card`, `end_turn`, `pickup`; `take_card`, `stand`; `uno_play`, `uno_draw`, `uno_pass`; `poker_fold`, `poker_check`, `poker_call`, `poker_raise` | The command of a player in Durak, Twenty-one, Uno and Poker |
| `timeout` | The server moved for the player; `details` say what it did |
| `give_up`, `missed_turns` | The game ended without a move |

The log is for looking for errors and analysing games ([how to read it](DEPLOYMENT.md#log-of-a-game)); the server never reads it. Rejected moves are not in it. It has the hands of both players, so never send it to clients. Deleting a game deletes its log.

Invites are stored too and survive a restart. The lobby is stored, but cleared at startup.

## Only in memory

Losing this in a restart does not harm a game:

- WebSocket connections (`internal/hub`), limits per IP address and rematch offers.
- The list of games to watch, which is a second old at most.
- Caches of users and sessions, which fill up again.
- Which game a player is in (`states.gameOf`): a hint that saves a query; the loaded game is checked anyway.
- The next move of the bot. After a restart it is scheduled again when the player connects, or when the time of the turn is up. Which searching players have been offered the bot is forgotten too: they have to search again anyway.
- Which players have lost their connection (`GameState.away`), and since when: their turns are shorter after a while. After a restart it is found out again when the opponent connects.
- The number of turns missed in a row (`GameState.missedTurns`): the turns of such a player are shorter. After a restart it is zero, and current turns start again (`db.RestartTurns`), so that players have time to come back.

## Rules for the code

1. **The rules do not know about the database, and `internal/play` does not know the rules.** The rules are in `internal/game/<kind>`. An engine in `internal/games` connects them with the commands and messages, and `play` works with any `games.Position`. Only its `View` decides what a player or a watcher may see. The bot gets the same `View`, never the position.
2. **Save moves only with `saveMove`** (`internal/play/moves.go`), before sending the state, together with the event for `game_events`. It also restarts the turn timer when the engine asks for it (`games.Effect`). If the move decides the game, it calls `finishGame`, so the move and the result are one transaction.
3. **End games only with `finishGame`** (`internal/play/state.go`): it saves the final state, the last event, wins, losses, ratings and who has not seen the result in one transaction. A finished game cannot be changed: saving it again returns `db.ErrGameFinished`, so the result counts once.
4. **Hold the lock of the game during the whole action** (`internal/play/game_lock.go`), from loading until the state is saved and sent: `lockPlayerGame` for moves, `tryLockGame` for timeouts. The lock is not reentrant and works within one process.
5. **Call `sendState` only under this lock** and with the game exactly as it was loaded or saved. Elsewhere use `SendState`, which takes the lock itself.
6. **If saving fails, drop the changed copy.** What is in the database is still valid, and the player can repeat the move.
7. **New games are created by the lobby** with `CreateGame`. `SaveGame` only updates an existing one.
