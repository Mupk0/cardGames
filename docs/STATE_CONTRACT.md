# Where the state of a game lives

The database is the only source of truth. Every action loads the game from it, checks the move and saves the result, so after a crash the game continues from the last saved move. A reconnected player gets the same table, selected cards and last beaten pair as before.

## In the database

`games` holds a game, and `game_players` who plays it. The model is `db.GameModel`. The less obvious columns:

| Column | Meaning |
|--------|---------|
| `games.kind` | Which game is played: `durak` |
| `games.position` | Everything the rules depend on, including the hands and the order of the players, as JSON. Only the engine of this kind reads it. Empty in games that ended before the column was added |
| `games.winner` | The id of the **loser**. Empty in an unfinished game; empty with `finished = true` is a draw |
| `games.finish_reason` | `cards`, `give_up` or `missed_turns` |
| `games.turn_start_time` | When the turn began, for the time limit |
| `games.rated` | `false` for a game with a friend |
| `games.current_player` | A copy from the position, for the time limit; empty in a finished game |
| `game_players.rating_before`, `rating_after` | Written together with the result, for the history |

The position of Durak is `durak.State`. **Its JSON names are a storage format**: add fields, but do not rename them, because games in progress have them. `TestSavedDurakFormat` checks this. A finished game keeps its last position, so whether a game is over is in `games.finished`, not in the phase.

The columns `attacker_id`, `defender_id`, `phase`, `current_round`, `trump_card`, `deck`, `pending_attacks`, `discarded_cards`, `table_cards`, `last_defend_attack`, `last_defend_card` and `game_players.hand` are not used. They stay for the down migration.

Invites are stored too and survive a restart. The lobby is stored, but cleared at startup.

## Only in memory

Losing this in a restart does not harm a game:

- WebSocket connections (`internal/hub`), limits per IP address and rematch offers.
- Caches of users and sessions, which fill up again.
- Which game a player is in (`states.gameOf`): a hint that saves a query; the loaded game is checked anyway.
- The number of turns missed in a row (`GameState.missedTurns`). After a restart it is zero, and current turns start again (`db.RestartTurns`), so that players have time to come back.

## Rules for the code

1. **The rules do not know about the database, and `internal/play` does not know the rules.** The rules are in `internal/game/<kind>`. An engine in `internal/games` connects them with the commands and messages, and `play` works with any `games.Position`. Only its `View` decides what a player or a watcher may see.
2. **Save moves only with `saveMove`** (`internal/play/moves.go`), before sending the state. It also restarts the turn timer when the engine asks for it (`games.Effect`). If the move decides the game, it calls `finishGame`, so the move and the result are one transaction.
3. **End games only with `finishGame`** (`internal/play/state.go`): it saves the final state, wins, losses and ratings in one transaction. A finished game cannot be changed: saving it again returns `db.ErrGameFinished`, so the result counts once.
4. **Hold the lock of the game during the whole action** (`internal/play/game_lock.go`), from loading until the state is saved and sent: `lockPlayerGame` for moves, `tryLockGame` for timeouts. The lock is not reentrant and works within one process.
5. **Call `sendState` only under this lock** and with the game exactly as it was loaded or saved. Elsewhere use `SendState`, which takes the lock itself.
6. **If saving fails, drop the changed copy.** What is in the database is still valid, and the player can repeat the move.
7. **New games are created by the lobby** with `CreateGame`. `SaveGame` only updates an existing one.
