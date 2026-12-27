# Plan: a second game, Twenty-one

**This is a plan.** The second game, Twenty-one ("Очко"), works on the server and in the client: a player chooses the game in the lobby. Before the release the site needs a name for two games; a rating comes after it.

| Step | What | Size | Depends on |
|------|------|------|------------|
| 1–4 | Rules in packages, the position as JSON, the interface of engines, the kind of game in the lobby | done | — |
| 5 | Messages of several games | done | — |
| 6 | The border in the client | done | — |
| 7 | The rules of Twenty-one | done | — |
| 8 | Twenty-one on the server: messages, engine, bot, games without a rating | done | 7 |
| 9 | Twenty-one in the client: the choice in the lobby, the table, rules and texts | done, except the name of the site | 6, 8 |
| 10 | A rating for each kind, after the game has been released | M | 9 |

Durak works as before after every step. Steps 7–9 are separate commits, but go to `master` in one pull request: a merge deploys the game, and a server that knows Twenty-one without a client that shows it would let an invite lead to an empty table.

**Decisions**

- The second game is Twenty-one, with its Russian rules.
- It has no rating at first. The rating comes last, when it is clear that people play the game.
- No bets, chips or bank, not even play money: players compete for won deals only. So the game stays a card game and not gambling, which app stores and advertising treat differently.
- Only games of two players with turns, where one loses or there is a draw. Three and more players are a separate task.
- A player has one unfinished game at a time, of any kind.
- The interface is made for two real games, not for all possible ones.
- The messages of Durak do not change, so a page opened before an update keeps working.
- A missing kind means Durak everywhere. An unknown one is refused.

## The rules

- **Cards**: 36, a new shuffled deck for every deal. Points: from 6 to 10 as written, jack 2, queen 3, king 4, ace 11.
- **A deal**: both get two cards, seen only by their owner. The player moves first and takes cards one by one or stops. Then the dealer does the same.
- **More than 21** loses the deal at once. Two aces are not 22 but the best hand: they beat even 21.
- **The end of a deal**: both hands are shown. The one closer to 21 wins; if they are equal, the dealer does. So a deal always has a winner.
- **A game** goes on until somebody has won 5 deals, so there are 9 at most. A single deal takes seconds and is mostly luck. The dealer changes after every deal, because the dealer wins about 58% of the deals if both play sensibly (a simulation of this plan); who is the first is random.
- **With 21 or two aces** a player can only stop, but has to say so: a turn that ends by itself would tell the opponent about the hand.

## What is ready

- **Rules.** `internal/game/cards` has the deck and the shuffle, `internal/game/durak` and `internal/game/twentyone` the rules. What a card is worth belongs to a game: in Twenty-one a jack is 2 points.
- **Storage.** `games.position` holds the whole position and `games.kind` the game, see [STATE_CONTRACT.md](STATE_CONTRACT.md). The log `game_events` also keeps whole positions, so a new game needs no changes there.
- **Interface.** `internal/games` has `Engine` and `Position`. A new game is a new engine in `games.All`. `TestEveryEngine` then covers it, but it needs its own test that `View` hides the cards of others.
- **Bot.** `Engine.BotMove` chooses a move from the same `View` that a player in its place gets. Every engine must have it.
- **Client.** `web/src/js/games/durak` has everything of Durak, and the rest uses it through `GameModule` (`games/module.ts`). The linter forbids other imports. The buttons of the moves, the information panel, the rules and the reasons of the result are data of the module, which `gameUi/gameParts.ts` puts on the page; dragging cards is optional.
- **Two games in the state.** `gameState.kind` is the game on the table: it follows from the type of the message (`GameModule.messages`). `chosenKind` is the one that the player wants to play next; nothing changes it yet. The common code knows only the fields of `TableState`.
- **Lobby.** `set_ready` and `create_invite` take an optional `kind`; the lobby and the invites store it. Only players who look for the same game are paired. A rematch is the same game as the last one, and the bot plays the one that the player looks for. The tests in `internal/lobby/kinds_test.go` use a made-up second game.
- **Numbers of the lobby.** `searching_by_kind` in `lobby_update` counts the searching players of every game. The old `searching` counts Durak, so an open old page stays right.
- **Lists.** `invite`, `games` and `GET /api/games` tell the `kind`. The client shows it nowhere yet.
- **Messages.** `game_state` and `watch_state` belong to Durak. The fields that every game has are in the type `TableState`, which a message takes with `"includes"`; the server fills them with `games.Table.State`. A move of another game gets `wrong_game`.
- **Twenty-one on the server.** The kind is `twenty_one`: `internal/games/twentyone.go` has the engine and the bot, and [websocket_messages.md](websocket_messages.md#twenty_one_state) describes the messages. The end of a deal and the next one come in one message, with the open hands in `last_deal`; then the bot waits longer (`Position.HasNews`).
- **No rating.** `games.Rated` tells which kinds have one. A game of Twenty-one is stored with `rated = false`, also when the lobby has found the opponent. So it changes no ratings, wins and losses, is in the history, **cannot be watched**, and the players are paired by the time they have waited.
- **Twenty-one in the client.** `web/src/js/games/twentyone` has the table, the moves and the texts. The choice of game (`gameChoice.ts`) is remembered in the browser and sent with a search and an invite. A finished deal stays over the table for 4.5 seconds, although the next one has begun; a tap or a move takes it away. After the last deal the result waits 3.5 seconds.
- **Guard.** `TestMessagesOfAGame` compares all the messages of a recorded game of Durak with a saved copy.

## What is still tied to Durak

| Where | What | Step |
|-------|------|------|
| `users.rating`, `wins`, `losses` | One rating for everything | 10 |
| `internal/db/watch.go` | Reads the size of the deck from `position->'deck'`. It means little in Twenty-one: the list needs something else, for example the score | 10 |

## 9. Before the release

- **The name of the site**: "Durak online" is in `index.html`, `offline.html`, `manifest.json` and both languages.
- **Pictures**: `web/scripts/screenshots.mjs` plays only Durak. It needs the screens of Twenty-one, and the README new pictures of the lobby.
- **The pull request**: the label `minor`.

## 10. Ratings

Only when the game is played. Nothing is lost by waiting: every game keeps its kind, and the rating of today becomes that of Durak. The games of Twenty-one played before do not count: everybody starts with 1500.

- **Kinds**: `games.Rated` becomes true for Twenty-one.
- **Schema**: a new migration adds `ratings (user_id, kind, rating, wins, losses)` and fills it from `users` as Durak. No row means 1500 and no games. The down migration copies Durak back. The old columns of `users` are dropped later, when a rollback is no longer needed.
- **Results**: `ApplyMatchResultTx` still locks the rows of `users` in order, because a row in `ratings` may not exist yet. Repeated wins are counted within one kind. Games with a friend and with the bot change no rating, as now.
- **Luck**: Twenty-one depends on luck more than Durak, so the changes of the rating should be smaller. Look at the games played by then.
- **Reading**: the kind is added to matchmaking, the leaderboard (`GET /api/leaderboard?kind=`), the list of games to watch and the cache of users.
- **Watching**: rated games of Twenty-one can be watched, so it needs `twenty_one_watch_state` without any hidden cards.
- **Profile**: `user_info` gets `ratings`, a list by kind. The old fields stay and mean Durak.
- The store in memory (`internal/store/storetest`) changes together with PostgreSQL.

## Open questions

1. Is a game until 5 won deals right? The number is one constant.
2. What is the site called when it has two games? Needed for step 9.

## Later

- Three and more players, partners.
- Variants of Durak as separate kinds. They can share the messages of Durak and need no rating of their own.
