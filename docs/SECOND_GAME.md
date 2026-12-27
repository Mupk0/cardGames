# Plan: a second game

**This is a plan.** The border between Durak and the rest is ready on the server and in the client. The choice between games and the second game itself are not in the code yet.

| Step | What | Size | Depends on |
|------|------|------|------------|
| 1 | The rules of Durak and the shared card code in packages | done | — |
| 2 | The position as one JSON value | done | — |
| 3 | An interface between `internal/play` and the rules | done | — |
| 4 | The kind of game in the lobby, invites, rematches and history | M | — |
| 5 | A rating for each kind | M | 4 |
| 6 | Messages of several games | M | — |
| 7 | The border in the client | done, the rest is in step 8 | — |
| 8 | The second game | L | 4, 5, 6 |

After every step Durak works as before, and players see nothing new until step 8. A merge into `master` deploys the game, so each step must be ready for players on its own.

**Decisions**

- Only games of two players with turns, where one loses or there is a draw. Three and more players are a separate task.
- A player has one unfinished game at a time, of any kind.
- The interface is made for two real games, not for all possible ones.
- The messages of Durak do not change, so a page opened before an update keeps working.
- A missing kind means Durak everywhere. An unknown one is refused.

**Suggested second game: Sixty-six**, one deal per game. It is for two players, uses the same cards, hands, deck and trump, and is still different enough to test the border: the winner of a trick moves again, points decide the game, and there are special moves. Kozel is usually played by four in pairs. Draughts need no cards, so almost nothing of the table could be shared.

## What is ready

- **Rules.** `internal/game/cards` has the deck and the shuffle, `internal/game/durak` the rules. The order of ranks belongs to a game: in Sixty-six a ten is higher than a king.
- **Storage.** `games.position` holds the whole position and `games.kind` the game, see [STATE_CONTRACT.md](STATE_CONTRACT.md). The log `game_events` also keeps whole positions, so a new game needs no changes there.
- **Interface.** `internal/games` has `Engine` and `Position`. A new game is a new engine in `games.All`. `TestEveryEngine` then covers it, but it needs its own test that `View` hides the cards of others.
- **Bot.** `Engine.BotMove` chooses a move from the same `View` that a player in its place gets. Every engine must have it.
- **Client.** `web/src/js/games/durak` has everything of Durak, and the rest uses it through `GameModule`. The linter forbids other imports.
- **Guard.** `TestMessagesOfAGame` compares all the messages of a recorded game of Durak with a saved copy.

Checked on paper: in Sixty-six, `CurrentPlayer` stays the same after a won trick and `RestartTurn` is true.

## What is still tied to Durak

| Where | What |
|-------|------|
| `internal/lobby/lobby.go` | `startTwoPlayerGame` always starts Durak, also with a friend, in a rematch and with the bot |
| `users.rating`, `wins`, `losses` | One rating for everything |
| `internal/db/watch.go` | Reads the size of the deck from `position->'deck'` |
| `schema/websocket.json` | The commands with moves, `game_state` and `watch_state`; `MissedAction` and the finish reason `cards` |
| `internal/ws/router.go`, `internal/message` | The list of commands with moves and their checks |
| `web/src/js/games/index.ts` | `currentModule` always returns Durak |
| `web/index.html` | The buttons of moves, the info panel and the rules |
| `web/src/js/gameUi/gameResult.ts` | The texts and the pause for a game that ended with an empty hand |

## 4. The kind of game around a match

- **Schema**: a new migration adds `kind TEXT NOT NULL DEFAULT 'durak'` to `lobby` and `invites`. With the default, the previous version of the server also works after the migration.
- **Lobby**: `set_ready` gets an optional `kind`. Only players who look for the same game are paired. `searching` in `lobby_update` counts players of all games; decide whether to split it.
- **Starting**: `startTwoPlayerGame` gets the kind from its callers.
- **Invites**: `create_invite` gets an optional `kind`, and `invite` tells the guest which game it is.
- **Rematch**: `LastOpponent` also returns the kind of the last game, as it does with `rated`.
- **Bot**: `AcceptBot` starts the game that the player searches for.
- **History and watching**: `game` in `GET /api/games` and in `games`. The size of the deck becomes optional.

## 5. Ratings

- **Schema**: a new migration adds `ratings (user_id, kind, rating, wins, losses)` and fills it from `users` as Durak. No row means 1500 and no games. The down migration copies Durak back. The old columns of `users` are dropped later, when a rollback is no longer needed.
- **Results**: `ApplyMatchResultTx` still locks the rows of `users` in order, because a row in `ratings` may not exist yet. Repeated wins are counted within one kind. Games with a friend and with the bot change no rating, as now.
- **Reading**: the kind is added to matchmaking, the leaderboard (`GET /api/leaderboard?game=`), the list of games to watch and the cache of users.
- **Profile**: `user_info` gets `ratings`, a list by kind. The old fields stay and mean Durak.
- The store in memory (`internal/store/storetest`) changes together with PostgreSQL.

## 6. Messages

- Moves stay flat messages, as `message.Validate` and the metrics expect. The router already passes every move to the engine; it needs only the new types.
- `play_card` is common; `select_defence`, `unselect_card`, `end_turn` and `pickup` belong to Durak. Sixty-six adds `close_stock`, `exchange_trump`, `declare_marriage` and `claim_win`.
- `game_state` and `watch_state` stay those of Durak. Another game has its own pair, for example `sixty_six_state` and `sixty_six_watch_state`: TypeScript then knows the fields by the type, and an old page ignores them.
- `cmd/wsgen` learns `"includes": "TableState"` for the common fields, which `games.Table` has now: an embedded struct in Go, `extends` in TypeScript. The JSON of Durak stays the same. `same_as` is not enough: it repeats all the fields of a message.
- `turn_missed` and `finish_reason` get values for the new game, for example `play` and `points`.
- A new error code `wrong_game` for a command of another game.

Step 6 has nothing to use it before step 8, so it can also be the first part of that step.

## 8. Sixty-six

- **Rules** in `internal/game/sixtysix`, without a database: 24 cards, 6 in a hand, tricks, drawing, following suit when the stock is closed or empty, marriages, the exchange of the trump nine, 66 points.
- **Timeout**: the lowest legal card.
- **Bot**: a simple one is enough: the cheapest card that wins a valuable trick, otherwise the lowest legal one. A new game has few players at first, so the bot matters more than in Durak.
- **Client, the rest of the border**: `currentModule` chooses by kind; the buttons of moves, the info panel, the rules and the reasons of the result come from the module. `GameModule` was made from one game, so expect small changes to it.
- **Client, the game**: a choice of game in the lobby, remembered in the browser; it also applies to the leaderboard. A table for tricks, the points, the rules in both languages. The new table needs both themes and phones.
- **Name**: "Durak online" is in `index.html`, `offline.html`, `manifest.json` and both languages.
- **Checks**: the rules, the test of hidden cards, games of the bot to the end, a game of two browsers, `make screenshots`.

## Open questions

1. Is Sixty-six the second game?
2. Does a game of Sixty-six have one deal, or several up to 7 points? One is simpler and matches the length of Durak. Several need a position that lasts between deals; the interface allows it.
3. What is the site called when it has two games?

Steps 4 and 5 do not depend on the answers.

## Later

- Three and more players, partners.
- Variants of Durak as separate kinds. They need steps 4 and 5, but not 6.
