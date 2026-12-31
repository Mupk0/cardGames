# Known limits and plans

What is worth improving. Finished work is in the git history.

## Operations

- **Thresholds of the alerts.** The first ones are guesses ([MONITORING.md](MONITORING.md)). Correct them by the metrics of a working server.
- **Dashboard.** The metrics can only be seen in Prometheus.
- **Analytics.** How long players search and whether they give up, how often the bot, invites and rematches are accepted is not saved anywhere.
- **Size of `game_events`.** The table is never cleaned. Logs older than 30 days will move to a file once a week: [the plan](GAME_LOG_ARCHIVE.md).
- **Load test in CI.** `make load-test` is only run by hand: response times on shared CI machines vary too much.
- **Old columns of `users`.** `rating`, `wins` and `losses` were replaced by the table `ratings` and are only needed to return to the version before it. Drop them in a new migration when nobody will.
- **Rating of Twenty-one, Uno and Poker.** That it changes half as much as in Durak (`kindFactors` in `internal/rating`) is a guess. Check it when enough games have been played.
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
- The game inside Telegram: [the plan](#telegram-mini-app).

## Rejected

- **Writing statistics in the background.** The result of a game could be lost or counted twice.
- **A timer for every game.** One query a second finds the expired turns, which is enough.

## Telegram Mini App

Nothing of this is written yet, except the invites on the website that it will use. The same web client opens inside Telegram at a separate address, `/tg`. Players sign in by Telegram's signature, without a password or cookies. The first version needs only settings in BotFather and the bot token on the server; it does not have to handle messages to the bot.

| Step | What | Depends on |
|------|------|------------|
| 1 | Sign-in on the server and a migration | — |
| 2 | The page `/tg`, its CSP and the client | 1 |
| 3 | Invites in Telegram | 2 |
| 4 | Testing | 1–3 |

Decisions:

- Players confirm their name at the first sign-in.
- Games with a friend do not change ratings, wins and losses.
- Linking Telegram to an existing account is postponed. Until then a player of the website has a separate account in Telegram, with its own rating.

Needed from the owner of the project:

- A bot and a Mini App created in BotFather.
- A public domain with HTTPS.
- The bot token, set only in the server environment. It must not get into the repository, chats or the client.

### 1. Sign-in

- A new route `POST /api/telegram-login` takes the `initData` string. The bot token is in `TELEGRAM_BOT_TOKEN`; without it the route is off.
- The signature is checked as the [Telegram documentation](https://core.telegram.org/bots/webapps) says:
  - the secret key is HMAC-SHA-256 of the bot token with the key `WebAppData`;
  - the checked string is all fields except `hash`, in alphabetical order, as `key=value`, joined by line feeds;
  - `hash` is compared with HMAC-SHA-256 of this string in constant time.
- `initData` older than 24 hours is refused. The limit is our choice: Telegram advises checking `auth_date` but names no limit.
- A migration adds `users.telegram_id BIGINT UNIQUE`. `password_hash` stays `NOT NULL` and is empty for players from Telegram: the previous version of the server, which still works during the migration, cannot read `NULL`.
- The password login must compare with `dummyHash` when the hash is empty, as it does for guests. Otherwise a quick answer reveals that the account exists.
- The route needs its own limit, about 60 requests a minute per IP address. The limit of the usual login (5 a minute) would stop players who share the address of a mobile operator.
- Like the usual login, it ends the previous session of the account.

**The name.** A name in the game is 3–20 Latin letters, digits, `_` and `-`. A Telegram username is optional and may not fit. So the first sign-in shows one field, filled in from Telegram if possible, and players decide whether opponents and the leaderboard see their username.

For a new player the server answers that a name is needed, and the client repeats the request with `initData` and the name. If it is taken, the player chooses another. Two simultaneous first sign-ins of one person must not create two accounts.

In the client:

- On `/tg` the client signs in with `initData` instead of `restoreSession()`.
- The refresh token stays in memory and is sent in the body. Third-party cookies are not needed, and `COOKIE_SAMESITE` stays `strict`.
- If the refresh is refused, the client signs in with `initData` again, once. It must not do so after the close code 4003: two devices would end each other's sessions forever.

### 2. The page `/tg`

The server returns the same `index.html` with other headers. The rest of the site stays as protected as before.

| Header | Site | `/tg` |
|--------|------|-------|
| CSP `script-src` | `'self'` (from `default-src`) | `'self' https://telegram.org` |
| CSP `frame-ancestors` | `'none'` | `https://web.telegram.org` |
| `X-Frame-Options` | `DENY` | not sent |

`telegram-web-app.js` is loaded only on `/tg`, before the client starts.

Inside Telegram the interface should:

- turn off vertical swipes, otherwise dragging a card may minimize the window (Bot API 7.7 and later);
- respect safe areas and the "Back" button;
- ask for confirmation when closed during a game;
- take the language from Telegram;
- hide the sign-in form and the logout button.

Methods missing in an old version of Telegram must not break the start.

### 3. Invites

The code of an invite is the same as [on the website](websocket_messages.md#game-with-a-friend), only the link is different:

- The link is `https://t.me/<bot>/<app>?startapp=CODE`; the code arrives in `start_param`.
- "Play with a friend" opens `https://t.me/share/url` with the link, and the player chooses a chat.
- Telegram may minimize the app and break the connection meanwhile. Invites already survive this.

### 4. Testing

- **Go**: signatures (valid, changed, expired), simultaneous first sign-ins, headers of `/tg` and of other pages.
- **Playwright**: sign-in with a fake Telegram, a game of two players by a link.
- **By hand, with a test bot**: iOS, Android, Desktop and the web version of Telegram.

Not verified yet:

- `https://web.telegram.org` in `frame-ancestors`: the documentation does not say directly which address the web version embeds the app from;
- in the Telegram clients: dragging cards, safe areas, the connection when minimized, a repeated sign-in after the page is reloaded.

Later:

- Messages from the bot, "your friend is waiting" and "your turn", with the player's permission.
- An invite card with `shareMessage` (Bot API 8.0).
- Linking Telegram to an existing account.
