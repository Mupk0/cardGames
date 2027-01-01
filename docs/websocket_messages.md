# WebSocket messages

Matchmaking and the game go over one long-lived connection to `/ws`. Messages are text frames with a JSON object that has a `type`.

The server also sends messages on its own, and one command may cause several of them: a move, for example, sends `game_state` to both players.

## Connection

Authenticate in one of two ways:

- `/ws?ticket=<ticket>` with a one-time ticket from [`POST /api/ws-ticket`](API.md#post-apiws-ticket), for browsers;
- the header `Authorization: Bearer <access token>`, for other clients.

An access token in the URL is not accepted, because URLs end up in logs. If the request has an `Origin`, it must be the server's own host or one from `ALLOWED_ORIGINS`.

Refusals before the connection is open: `401` — the ticket or the token is not valid, `429` — too many open connections from one IP address, or more than 60 attempts in a minute, `503` — the server is stopping or could not check the session: try again.

What comes first:

- **An unfinished game exists**: `game_state`. There is no `new_game`, because the game is not new.
- **Otherwise** the player enters the lobby, not searching, and gets `lobby_update`. If they wait for a friend, `invite` comes too.

A player has one connection; a newer one replaces it, and the old one is closed with the code 4004 or 4003. A game in progress goes on in the new connection. After a game both players are in the lobby again. If a game ended while the player had no connection, the next one begins with the final state of their last game, with `ended_while_away`; it is sent only once. A lost connection stops the search: send `set_ready` again after reconnecting.

### Limits

| Limit | Default | Variable |
|-------|---------|----------|
| Size of a client message, also after unpacking | 512 bytes | `WS_MAX_MESSAGE_SIZE` |
| Messages per second, with a burst | 20, burst 40 | `WS_MAX_MESSAGES_PER_SEC`, `WS_MESSAGE_BURST` |
| Connections from one IP address (IPv6: `/64` subnet) | 50 | `WS_MAX_CONN_PER_IP` |
| Messages waiting for a slow client | 64 | — |

The server sends pings and expects pongs; browsers answer them by themselves. Messages from 512 bytes are compressed if the client supports `permessage-deflate`.

### Close codes

| Code | Reason | What to do |
|------|--------|------------|
| 1009 | The message is too big | Fix the client |
| 1011 | Internal error; the last saved state is kept | Reconnect |
| 1012 | The server restarts; the move in progress is saved | Reconnect |
| 4001 | The access token has expired | Refresh the session, then reconnect |
| 4002 | Too many messages. Warnings with the code `rate_limited` come first | Slow down |
| 4003 | The session has ended: a new login or a logout | Do not reconnect; ask to sign in |
| 4004 | The same session has opened a newer connection, usually in another tab | Do not reconnect until the player asks, or the tabs will replace each other forever |

A client that does not read its messages in time is disconnected without a code. After any reconnection the server sends the current state. A browser needs a new ticket each time.

## Client → server

Only the listed fields are allowed; an unknown or missing one gets `error` with the code `invalid_request`.

### Lobby

| `type` | Fields | Description |
|--------|--------|-------------|
| `set_ready` | `ready`: boolean, or `"true"` / `"false"`; `kind`, optional: [which game](#kinds-of-games) | Start or stop looking for an opponent. Choosing another game starts the search again. If the search could not start, `search_failed` comes, and the request can be repeated |
| `leave_lobby` | — | Leave the lobby |
| `get_user_info` | — | Ask for `user_info` |

Only players who look for the same game are paired: by their rating in it, every 2 seconds and whenever the lobby changes. The allowed difference starts at 50 and grows by 50 every 10 seconds; after a minute any opponent will do.

### Guests

A player without an account, see [`POST /api/guest`](API.md#post-apiguest), is paired only with other guests, and these games do not change ratings, wins and losses. The bot is offered to them after 15 seconds, or after `BOT_OFFER_DELAY` if it is shorter. They can play with a registered friend by an invite.

`list_games` and `watch_game` get `error` with the code `account_required`. `lobby_update` counts guests for guests, and the others for the others.

### Kinds of games

`kind` is the name of a game. `durak` is also meant when a client sends no `kind`; the others are `twenty_one`, `uno` and `poker`. Every game has its own rating, wins and losses. An unknown one gets `error` with the code `invalid_request`.

### Game with a friend

| `type` | Fields | Description |
|--------|--------|-------------|
| `create_invite` | `kind`, optional: [which game](#kinds-of-games) | Get `invite` with a code for the link `/?invite=CODE`. A repeated request returns the same code until it expires, also after the invite was cancelled. With another `kind` it closes the old invite, and the code is another one |
| `accept_invite` | `code`, up to 64 characters | Accept an invite. The game starts at once, or when its creator is back in the lobby |
| `cancel_invite` | — | The creator closes the invite: its code does not work until they send `create_invite` again. A guest only leaves it |

- An invite is good for one game and 10 minutes. It survives a lost connection and a restart of the server; the code of a cancelled one is forgotten at a restart.
- Creating or accepting one stops the search. `set_ready` with `true` and `leave_lobby` cancel it.
- The game does not change ratings, wins and losses.
- Errors: `invite_not_found` (expired, cancelled or used), `invite_taken` (another guest is waiting), `already_in_game`.

### Game with the bot

| `type` | Fields | Description |
|--------|--------|-------------|
| `accept_bot` | `kind`, optional: [which game](#kinds-of-games) | Play with the bot. With `kind` this game starts at once, instead of a search, an invite or a rematch. Without it the bot must have been offered, and plays the game that the player looks for |

- The server sends `bot_offer` once in every search, when it has lasted for a minute (`BOT_OFFER_DELAY`; 15 seconds for [guests](#guests)) and there is still no opponent. To refuse, send nothing: the search goes on.
- The game does not change ratings, wins and losses, cannot be watched and is not in the history. There is no rematch.
- The bot has the same time for a turn and knows only what a player in its place would.
- If there is no offer or the game cannot start, the error is `bot_unavailable`, and the search goes on. A player with an unfinished game gets `already_in_game`.

### Rematch

| `type` | Fields | Description |
|--------|--------|-------------|
| `offer_rematch` | — | Offer the last opponent another game, or accept their offer. The game starts when both have asked |
| `decline_rematch` | — | Refuse the offer or take one's own back |

- An offer can be made within 10 minutes after the game, while the opponent is in the lobby and neither has played with somebody else. A player can offer it 3 times after the same game. Otherwise the error is `rematch_unavailable`.
- The opponent has 15 seconds to answer.
- Starting a search, an invite, leaving the lobby and a lost connection also end the offer.
- The game is rated if the previous one was.

### Moves

| `type` | Fields | Description |
|--------|--------|-------------|
| `play_card` | `card`; `attack_card` is required in defence | **Attack:** select a card. **Defence:** beat `attack_card` with `card` at once. The attacker may also send it in the phase `defend` to throw a card in: it goes to the table at once |
| `select_defence` | `card`, `attack_card` | Choose a card to beat `attack_card` with. Until `end_turn` the defender may choose again: a card has one place, and takes the place of the one chosen before it. Nobody else gets a message about it |
| `unselect_card` | `card` | Take a card selected for the attack or the defence back before `end_turn`. The time of the turn is not extended |
| `end_turn` | — | Put the selected cards on the table. After a defence, with nothing selected, it means "Done": the defender attacks next. For the defender: beat the attack with the chosen cards. All of it must be covered, otherwise the error is `not_all_beaten` |
| `pickup` | — | The defender takes the cards |
| `give_up` | — | Lose the game |

`play_card` also accepts `card_index` and `defending_card`, which are not used.

**A card** is a rank (`2`–`10`, `J`, `Q`, `K`, `A`) and a suit (`S`, `H`, `D`, `C`): `AS`, `10H`. The game has no cards below `6`.

These are the moves of Durak; `give_up` works in every game. Twenty-one has its own:

| `type` | Fields | Description |
|--------|--------|-------------|
| `take_card` | — | Take one more card. More than 21 points lose the deal at once. With 21 or two aces the error is `hand_complete` |
| `stand` | — | Take no more cards. Then the dealer moves, and after the dealer the hands are compared |

And these are the moves of Uno:

| `type` | Fields | Description |
|--------|--------|-------------|
| `uno_play` | `card`; `color` is required for a black card | Play a card that has the color or the value of the last one, or a black one. Errors: `card_not_playable`, `color_required`, `wild_four_not_allowed` with a card of the color in play, and `only_drawn_card` for another card than the one just drawn |
| `uno_draw` | — | Draw a card. If it can be played, the player may play it or pass; otherwise the turn is over. The second time in a turn the error is `already_drawn` |
| `uno_pass` | — | Keep the card just drawn. Without one the error is `draw_first` |

**A card of Uno** is a color (`R`, `Y`, `G`, `B`), a value (`0`–`9`, `S` for skip, `R` for reverse, `D` for draw two) and the letter `a` or `b`, which tells apart two equal cards: `R7a`, `BDb`. The black cards are `Wa`–`Wd`, a wild card, and `Fa`–`Fd`, a wild draw four.

The moves of Poker, which is Texas hold'em without a limit:

| `type` | Fields | Description |
|--------|--------|-------------|
| `poker_fold` | — | Give up this hand. The opponent takes the pot, and nobody sees the cards |
| `poker_check` | — | Pass the move without a bet. If there is one, the error is `cannot_check` |
| `poker_call` | — | Make the bet equal to the one of the opponent, or put in all the chips if there are fewer. Without a bet the error is `nothing_to_call` |
| `poker_raise` | `amount` | Bet or raise. `amount` is what the whole bet of this round becomes, and not how much is added: from `raise_min` to `raise_max` of the state. Errors: `raise_too_small` with `min`, `raise_too_large` with `max`, and `cannot_raise` if one of the players has no more chips to bet |

Out of turn the error is `not_your_turn`. A move that the game of the player does not have gets `wrong_game`.

A successful move sends the state of the game to both players; choosing cards for the defence, only to the defender. Otherwise the player gets an error:

```json
{ "type": "error", "code": "card_cannot_beat", "message": "Card 7S cannot beat 8S", "params": { "card": "7S", "attack_card": "8S" } }
```

### State and watching

| `type` | Fields | Description |
|--------|--------|-------------|
| `get_active_game` | — | Ask for `active_game` |
| `get_game_state` | `game_id` | Ask for `game_state` of one's own unfinished game. **Without a `game_id` nothing is sent** |
| `list_games` | — | Ask for `games`, which can be watched |
| `watch_game` | `game_id` | Get `watch_state`, `twenty_one_watch_state`, `uno_watch_state` or `poker_watch_state` now and after every move |
| `stop_watching` | — | Stop it |

Only rated games can be watched, and only by those who do not play. Watching ends with the connection and when the watcher's own game starts. Errors: `game_not_found`, `game_finished`, `already_in_game`.

## Server → client

| `type` | Fields | Description |
|--------|--------|-------------|
| `lobby_update` | `online`, `searching`, `searching_by_kind` | How many players are connected, including those who play, and how many look for an opponent. `searching_by_kind` counts them for every game, for example `{"durak": 2}`, without the games that nobody looks for; `searching` counts only Durak. Only for players in the lobby; changes within 150 ms are sent together. The web client does not show it |
| `new_game` | `game_id` | A game has started; its state follows |
| `game_state` | [see below](#game_state) | The game of Durak as this player may see it |
| `twenty_one_state` | [see below](#twenty_one_state) | The same for Twenty-one |
| `uno_state` | [see below](#uno_state) | The same for Uno |
| `poker_state` | [see below](#poker_state) | The same for Poker |
| `turn_missed` | `game_id`, `action`, `cards` | The time was up, and the server moved for the player: `attack` — played `cards`, `defend` — beat with the `cards` chosen for the whole attack, `end_round` — said "Done", `pickup` — took the cards, `stand` — took no more cards in Twenty-one, `draw` — drew `cards` in Uno, `pass` — did not play the card drawn in Uno, or there was none to draw, `check` — passed the move in Poker, `fold` — gave up the hand of Poker, because there was a bet. Follows the state with the result; not sent if the game has ended |
| `invite` | `code`, `host`, `kind` | The player waits for a friend to play the game `kind`. `host` is `true` for the creator of the link |
| `invite_closed` | — | The creator has cancelled the invite, or it has expired |
| `bot_offer` | — | Nobody has been found for a while: the player may go on searching or send `accept_bot` |
| `rematch` | `status`, `seconds` | `offered` — the offer is sent; `received` — the opponent offers a rematch and waits for `seconds`; `closed` — the opponent has refused or cannot play; `expired` — the player has not answered in time |
| `games` | `games`: `game_id`, `kind`, `players` (`username`, `rating` in this game), `deck_size`, `elapsed_time`; `count_by_kind` | Up to 10 games to watch of every kind, the strongest players first. `count_by_kind` says how many there are, also those that are not listed, for example `{"durak": 12, "uno": 1}`, without the games that nobody plays |
| `watch_state` | as in `game_state` | Somebody else's game. `hand`, `pending_attacks` and `pending_defence` are empty, `pickup` is shown as `defend`, and the order of `players` never changes |
| `twenty_one_watch_state` | as in `twenty_one_state` | The same for Twenty-one. `hand` is empty and `points` is 0; `last_deal` has the open cards, as for the players |
| `uno_watch_state` | as in `uno_state` | The same for Uno. `hand` is empty, and `drawn_card` is not sent |
| `poker_watch_state` | as in `poker_state` | The same for Poker. `hand` is empty, and `combination` is not sent; `last_hands` has the cards shown at a showdown, as for the players |
| `active_game` | `data.game_id` | The unfinished game of the player, or an empty string |
| `user_info` | `data`: `user_id`, `username`, `wins`, `losses`, `rating`, `ratings`, `guest` | The profile. `guest` is `true` for a player without an account. `ratings` is a list of `kind`, `rating`, `wins` and `losses` for the games that the player has finished; in the others the rating is 1500. The fields next to it are those of Durak, for old clients |
| `error` | `code`, `message`, `params` | As in [HTTP answers](API.md#response-format) |

### `game_state`

The state of a game of Durak. The fields `game_id`, `players`, `current_player`, `finished`, `winner`, `finish_reason` and those about time and missed turns are the same for every kind of game: they are in the type `TableState` of the schema.

| Field | Type | Description |
|-------|------|-------------|
| `game_id` | string | |
| `players` | array | `id`, `username`, `hand_size`; `bot` is `true` for the bot and is not sent for others; `rating` is the one in this kind of game, after the end already the new one, and is not sent for the bot and guests; `offline` is `true` for a player without a connection for more than 3 seconds, and is not sent for others. The state is sent again when it changes |
| `hand` | string[] | The cards of the receiver |
| `round` | number | |
| `current_player`, `attacker_id`, `defender_id` | string | Ids of players |
| `phase` | string | `attack`, `defend`, `pickup` or `finished`, [see below](#phases) |
| `trump_card` | string | |
| `deck_size` | number | |
| `table_cards` | object | Attacking card → the card that has beaten it, or an empty string |
| `table_order` | string[] | The attacking cards of `table_cards`, or of `last_table` if it is sent, in the order in which they were put on the table. Do not rely on the order of the keys in those objects |
| `pending_attacks` | string[] | The cards selected by the attacker. Always empty for the defender |
| `pending_attacks_count` | number | Their number, for both players |
| `pending_defence` | object | Attacking card → the card chosen to beat it. Always empty for everybody but the defender |
| `last_defended_pair` | object? | `attack_card` and `defend_card` of the last successful defence |
| `last_table` | object? | All the pairs, if `end_turn` of the defender has ended the round at once and nobody has seen them in `table_cards` |
| `elapsed_time`, `turn_elapsed_time` | number | Seconds since the start of the game and of the turn |
| `turn_timeout` | number | Seconds for this turn. It depends on the game. Half as many if the player has missed their last turn, except right after the end of a deal in Twenty-one or a showdown in Poker. Fewer if the player has been `offline` for long when it begins; a player who comes back gets the usual time |
| `missed_turns` | number | How many turns in a row the receiver has missed. The opponent's number is not sent |
| `max_missed_turns` | number | After so many the game is lost |
| `finished` | boolean | |
| `winner` | string | **The id of the loser**; the name is historical. Empty during the game and for a draw |
| `finish_reason` | string? | `cards` — somebody has run out of cards, `deals` — somebody has won enough deals of Twenty-one, `chips` — somebody has lost all their chips in Poker, `give_up`, or `missed_turns`. Only in the last message of the game |
| `ended_while_away` | boolean? | `true` if the game ended while the receiver had no connection, and they learn about it only now; otherwise not sent |

### Phases

- `attack` with an empty table: the attacker starts the round.
- `attack` with cards on the table: all of them are beaten, and the attacker may throw in more or say "Done".
- `defend`: the defender beats the cards or takes them.
- `pickup`: the defender has nothing to beat with. Only the defender sees it; the attacker gets `defend`, because this would reveal something about the hand.
- `finished`: the game is over.

### `twenty_one_state`

It has the fields of `TableState`, as `game_state` does, and these:

| Field | Type | Description |
|-------|------|-------------|
| `hand` | string[] | The cards of the receiver. Of the opponent's cards only `hand_size` in `players` is sent |
| `points` | number | The points of this hand; 22 are two aces, the best one |
| `dealer_id` | string | Who deals. The other player moves first |
| `stopped` | string[] | The ids of the players who take no more cards in this deal. The others take cards in turn, one at a time |
| `deal` | number | The number of the deal, from 1 |
| `won` | object | Player id → how many deals they have won |
| `deals_to_win` | number | So many win the game |
| `last_deal` | object? | The deal before this one: `dealer_id`, `winner_id` (here it is really the winner) and `hands` of both players with `player_id`, `cards` and `points`. Not sent in the first deal |

The next deal begins in the same message that tells the end of the last one: `deal` grows, and `last_deal` has the open cards. The last deal of a game leaves `deal` as it is.

### `uno_state`

It has the fields of `TableState`, as `game_state` does, and these:

| Field | Type | Description |
|-------|------|-------------|
| `hand` | string[] | The cards of the receiver. Of the opponent's cards only `hand_size` in `players` is sent |
| `top_card` | string | The last played card |
| `color` | string | The color in play: of the top card, or the one chosen for a black card |
| `drawn_card` | string? | The card just drawn, which may be played now. Only for the player who has drawn it |
| `deck_size` | number | When the deck is over, the played cards become a new one |

After a skip, a reverse, a draw two and a wild draw four `current_player` stays the same. If nobody can draw or play, the game is a draw with the `finish_reason` `cards`.

### `poker_state`

It has the fields of `TableState`, as `game_state` does, and these:

| Field | Type | Description |
|-------|------|-------------|
| `hand` | string[] | The two cards of the receiver. Those of the opponent are only sent at a showdown, in `last_hands` |
| `combination` | object? | The best combination of the receiver with the open cards: `category` and the `cards` that count, at most five, the most important first. The categories are `high_card`, `pair`, `two_pairs`, `three_of_a_kind`, `straight`, `flush`, `full_house`, `four_of_a_kind` and `straight_flush`, which is also the royal one |
| `board` | string[] | The open cards: none, 3, 4 or 5 |
| `number` | number | The number of the hand, from 1 |
| `dealer_id` | string | Who deals. They put the small blind, and move first before the flop and second after it |
| `small_blind`, `big_blind` | number | In this hand |
| `next_level`, `next_small_blind`, `next_big_blind` | number | The number of the first hand with higher blinds, and those blinds. 0 if they do not rise any more |
| `stacks` | object | Player id → chips, without the bet |
| `bets` | object | Player id → chips put in this round of betting |
| `pot` | number | Chips from the earlier rounds of betting, without `bets` |
| `to_call` | number | How many chips `current_player` needs to call, not more than they have. 0 if they may check |
| `raise_min`, `raise_max` | number | The limits of `amount` for `poker_raise` of `current_player`; 0 if they cannot raise. Nobody can bet more than the opponent is able to call |
| `last_hands` | array | The hands that ended with the last move that has ended any, the latest at the end; empty in the first hand |

A hand in `last_hands` has `number`, `dealer_id`, `board`, `pot` without the part of a bet that nobody has called, `winner_id` (here it is really the winner, or an empty string if the pot was divided) and `hands`. After a showdown these are the `player_id`, `cards` and `combination` of both players, and after a fold the list is empty.

The next hand begins in the same message that tells the end of the last one: `number` grows. When somebody is all in and the bet is called, the rest of the board is only in `last_hands`: the client opens the cards one by one itself. **Several hands may end with one move**: when a blind takes all the chips of a player, nobody has anything to decide, and the hand is played at once.

## In the code

| What | Where |
|------|-------|
| Names, fields and types of all messages | `schema/websocket.json` |
| Types made from it by `make messages` | `internal/message/messages.gen.go`, `web/src/wsproto/messages.gen.ts` |
| Connections, close codes, tickets | `internal/ws` |
| Checks of client messages, which become typed commands there | `internal/message/message.go` |
| `game_state`, `twenty_one_state`, `uno_state`, `poker_state` | `internal/games/durak.go`, `twentyone.go`, `uno.go`, `poker.go` |
| Codec of the web client | `web/src/wsproto/index.ts` |

A move has the `game` that it belongs to in the schema. From it the server gets the interface `message.Move`, and the client a type with the moves of each game, such as `PokerCommand`. It is not sent: the server knows which game the player is in.

To change the messages, edit the schema, run `make messages` and update this file. `make test` fails if the generated files are out of date, or if a message or a field is missing here.

A message of the server may have `"includes": "TableState"`: then it has the fields of this type besides its own. `"same_as"` repeats another message.

A field in the schema has a `name`, a `type`, and may have a `doc` and `optional`. The types are:

- `string`, `int`, `bool`, `card`;
- `flag` — a boolean or the text `"true"` / `"false"`, only from the client;
- the name of one of the `enums` or `types` of the schema;
- `T[]` — a list, `map<T>` — an object with any keys. `map<scalar>` has strings and numbers as values.
