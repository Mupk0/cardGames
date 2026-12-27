# Plan: a second game, Twenty-one

**This is a plan.** The border between Durak and the rest is ready on the server and in the client, and the lobby knows which game a player wants. The second game, Twenty-one ("Очко"), is not in the code yet, and players have nothing to choose from.

| Step | What | Size | Depends on |
|------|------|------|------------|
| 1–4 | Rules in packages, the position as JSON, the interface of engines, the kind of game in the lobby | done | — |
| 5 | Messages of several games | done | — |
| 6 | The border in the client | done, the rest is in step 9 | — |
| 7 | The rules of Twenty-one | S | — |
| 8 | Twenty-one on the server: messages, engine, bot, games without a rating | M | 7 |
| 9 | Twenty-one in the client | L | 8 |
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

- **Rules.** `internal/game/cards` has the deck and the shuffle, `internal/game/durak` the rules. What a card is worth belongs to a game: in Twenty-one a jack is 2 points.
- **Storage.** `games.position` holds the whole position and `games.kind` the game, see [STATE_CONTRACT.md](STATE_CONTRACT.md). The log `game_events` also keeps whole positions, so a new game needs no changes there.
- **Interface.** `internal/games` has `Engine` and `Position`. A new game is a new engine in `games.All`. `TestEveryEngine` then covers it, but it needs its own test that `View` hides the cards of others.
- **Bot.** `Engine.BotMove` chooses a move from the same `View` that a player in its place gets. Every engine must have it.
- **Client.** `web/src/js/games/durak` has everything of Durak, and the rest uses it through `GameModule`. The linter forbids other imports.
- **Lobby.** `set_ready` and `create_invite` take an optional `kind`; the lobby and the invites store it. Only players who look for the same game are paired. A rematch is the same game as the last one, and the bot plays the one that the player looks for. The tests in `internal/lobby/kinds_test.go` use a made-up second game.
- **Numbers of the lobby.** `searching_by_kind` in `lobby_update` counts the searching players of every game. The old `searching` counts Durak, so an open old page stays right.
- **Lists.** `invite`, `games` and `GET /api/games` tell the `kind`. The client shows it nowhere yet.
- **Messages.** `game_state` and `watch_state` belong to Durak. The fields that every game has are in the type `TableState`, which a message takes with `"includes"`; the server fills them with `games.Table.State`. A move of another game gets `wrong_game`.
- **Guard.** `TestMessagesOfAGame` compares all the messages of a recorded game of Durak with a saved copy.

Checked on paper for Twenty-one: `CurrentPlayer` stays the same after a card is taken, the next deal is made inside `Move`, and `Result` counts the won deals. The interface needs no changes.

## What is still tied to Durak

| Where | What | Step |
|-------|------|------|
| `schema/websocket.json` | The commands with moves; `MissedAction` and the finish reason `cards` | 8 |
| `internal/ws/router.go`, `internal/message` | The list of commands with moves and their checks | 8 |
| `internal/lobby` | Every pair found by the lobby plays a rated game and is chosen by the rating of Durak | 8 |
| `web/src/js/games/index.ts` | `currentModule` always returns Durak. It is asked for two different things: the game on the table, and the one chosen in the lobby | 9 |
| `web/src/gameTypes.ts`, `gameMessage.ts`, `state.ts` | `ServerGameStatePayload` is the message of Durak; the state has only the part `durak` | 9 |
| `web/src/js/games/module.ts` | A module must have the rules of dragging cards | 9 |
| `web/index.html` | The buttons of moves, the info panel and the rules | 9 |
| `web/src/js/gameUi/gameResult.ts` | The texts and the pause for a game that ended with an empty hand | 9 |
| `users.rating`, `wins`, `losses` | One rating for everything | 10 |
| `internal/db/watch.go` | Reads the size of the deck from `position->'deck'`. It means little in Twenty-one: the list needs something else, for example the score | 10 |

## 7. Rules

A package `internal/game/twentyone`, without a database and messages, like `internal/game/durak`:

- The state: players with their hands and won deals, the deck, the dealer, whether the player has stopped, the number of the deal, and the last finished deal with both hands. Its JSON names are a storage format.
- Moves: take a card, stop. The end of a deal makes the next one in the same move.
- On a timeout the player stops.
- Tests: the points of all cards, two aces, equal hands, too many points for each side, the change of the dealer, the end of the game, a saved position.

## 8. Server

- **Kind**: `twenty_one` in `games.All`, so `TestEveryEngine` covers it. A check of a decoded position, like `checkDurak`.
- **Commands**: `take_card` and `stand`, without fields, in the schema, `message.Validate` and the router.
- **State**: `twenty_one_state` with `TableState`, and besides it the own `hand`, the `dealer_id`, the number of the deal, the won deals of both, and `last_deal`: both hands, their points and who has won it. An old page ignores the message.
- **Never sent**: the cards and the points of the opponent during a deal, and the deck. Everybody may see the number of cards and that a player has stopped. A test for it is a must.
- **New values**: `stand` in `MissedAction`, `deals` in `FinishReason`. New error codes for a move out of turn and for a card on top of 21, in both languages.
- **Bot**: it takes a card while it has fewer than 16 points, as the dealer fewer than 17. In the simulation these limits were about the best, and they need nothing that the bot may not know. It moves card by card, with the usual pause. After a new deal the pause must be longer, so that the player sees how the last one ended.
- **No rating**: a game of Twenty-one is created with `rated = false`, also when the lobby has found the opponent. This already means that ratings, wins and losses stay the same, and a rematch is like the last game. It also means that the game **cannot be watched** and is not in that list. It is in the history, without a rating.
- **Pairs**: whoever waits longest plays first, whatever the ratings: the rating of Durak says nothing here.
- **Checks**: a saved copy of the messages of a whole game, as for Durak; games of two bots to the end; the integration tests.

## 9. Client

- **The rest of the border, first and as its own commit**: the common code uses only `TableState`; the module is chosen by the type of the message; the buttons of moves, the info panel, the rules and the reasons of the result come from the module; dragging is optional. Durak must look the same: compare the screenshots.
- **The lobby**: a choice of game, remembered in the browser and sent as `kind` in `set_ready` and `create_invite`. The number of searching players is that of the chosen game. The page of the guest says which game the invite is for.
- **The table**: both hands, the points of one's own, the score of the game, who deals. Two buttons, "Take" and "Stop", also from the keyboard. No dragging, trump or cards on the table.
- **The end of a deal**: both hands with their points and the winner stay in sight for a few seconds, although the next deal has begun. The time of the turn is running, so a tap skips it.
- **The rest**: the rules in both languages, the texts of the news for screen readers, the name of the game in the history. The lobby says that the game has no rating.
- **The name of the site**: "Durak online" is in `index.html`, `offline.html`, `manifest.json` and both languages.
- **Checks**: both themes, phones, a game of two browsers and one with the bot, a page opened before the update, `make screenshots`. The label `minor` on the pull request.

## 10. Ratings

Only when the game is played. Nothing is lost by waiting: every game keeps its kind, and the rating of today becomes that of Durak. The games of Twenty-one played before do not count: everybody starts with 1500.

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
