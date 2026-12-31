# HTTP API

Accounts, sessions, game history and the leaderboard are available over HTTP. Matchmaking and the game itself use only WebSocket: see [websocket_messages.md](websocket_messages.md).

Outside production the server also shows the OpenAPI description at `/swagger/`. It is generated from the code with `make swagger`.

## Typical flow

1. `POST /api/register`, `POST /api/login` or, without an account, `POST /api/guest` returns an access token and a refresh token.
2. Connect to `/ws` with the access token in the `Authorization` header. A browser cannot set it, so it gets a one-time ticket from `POST /api/ws-ticket` and connects to `/ws?ticket=...`.
3. Before the access token expires (15 minutes), exchange the refresh token for a new pair with `POST /api/refresh`.

## Common rules

- **Bodies** are JSON of up to 1 MB (`MAX_REQUEST_BODY_SIZE`). A larger one gets `400`.
- **Authorization.** `/api/ws-ticket`, `/api/guest/register`, `/api/games` and `/api/leaderboard` need `Authorization: Bearer <access token>` and answer `401` if it is not valid. `503` means that the database did not answer and the session may still be valid: try again, do not sign the player out.
- **Wrong method**: `405`.
- **Rate limits** are counted per IP address; for IPv6, per `/64` subnet. Above the limit the answer is `429` with the code `rate_limited`. Behind a proxy set `TRUST_PROXY`, otherwise all players share one address.
- **CORS** allows the origins from `ALLOWED_ORIGINS`, with credentials.
- **`X-Request-ID`** is in every response and in the server log. A client may send its own: up to 64 characters `[A-Za-z0-9._-]`.

| Endpoint | Requests per minute |
|----------|---------------------|
| `/api/register`, `/api/login` and `/api/guest/register` together | 5 |
| `/api/guest` | 10 |
| `/api/forgot-password` and `/api/reset-password` together | 5 |
| `/api/refresh` and `/api/logout` together | 60 |
| `/api/ws-ticket`, `/api/games`, `/api/leaderboard`, `/ws` | 60 each |
| `/api/client-errors` | 10 |

### Response format

Success: `{"status": "ok", "data": {...}}`. Error:

```json
{
  "status": "error",
  "code": "password_too_short",
  "message": "password must be at least 8 characters long",
  "params": { "min": 8 }
}
```

- `code` never changes; clients choose the text for the user by it. All codes are in `internal/apperr/codes.go`.
- `message` is an explanation for developers and may change.
- `params` are values for the text; not every error has them.

## Accounts and sessions

### `POST /api/register`

| Field | Required | Description |
|-------|----------|-------------|
| `username` | yes | 3–20 characters `[a-zA-Z0-9_-]` |
| `password` | yes | 8–72 characters |
| `email` | yes | Up to 254 characters, unique; the case is ignored. A link for a new password is sent to it. The server does not check that the address belongs to the player |
| `use_cookie` | no | `true` puts the refresh token in a [cookie](#refresh-token-in-a-cookie) |

Answer `201`:

```json
{
  "status": "ok",
  "data": {
    "token": "<access token>",
    "refresh_token": "<refresh token>",
    "user_id": "<UUID>",
    "username": "alice",
    "guest": false
  }
}
```

`guest` is `true` for a player without an account.

Errors: `400` with a code such as `username_taken`, `email_invalid`, `email_taken` or `password_too_short`.

### `POST /api/guest`

Starts a session without an account. Takes optional `use_cookie`; answers `201` with the same `data`, where `guest` is `true` and `username` is `guest-` with a number, for example `guest-48213`. Nobody else can register such a name. The body must be `application/json`, otherwise the answer is `415`.

A guest cannot sign in again: when the session has ended by a logout or because its refresh token has expired, the guest is deleted, with the games in which nobody with an account has taken part. What guests may play: [websocket_messages.md](websocket_messages.md#guests).

### `POST /api/guest/register`

Makes an account of the guest who asks. Takes `username`, `email` and `password` as [`/api/register`](#post-apiregister) does. The id, the session, its refresh token and an open WebSocket stay, and so do the games with other players. The answer is `200` with `token`, `user_id`, `username` and `guest`.

Errors: `400` — as for `/api/register`, or `already_registered`; `401` — the access token is not valid.

### `POST /api/login`

Takes `username`, `password` and optional `use_cookie`; answers `200` with the same `data`. Wrong credentials: `401`, `invalid_credentials`.

One username also has its own limit: 10 attempts in 15 minutes from all addresses together, then `429` with the code `too_many_logins` and `minutes` in `params`. It is the same for names that do not exist. An address where the account has been used in the last 30 days, or where its password has just been reset, is not limited by it. The server keeps these addresses in memory, so after a restart they become known again with the next request that signs in or renews the session.

A login ends the previous session of the account: its tokens stop working, and its WebSocket is closed with the code 4003.

### `POST /api/forgot-password`

Sends a letter with a link for a new password. Takes `email` and optional `locale`, the language of the letter: `en` (default) or `ru`.

The answer is `200` whether or not there is such an account, and does not tell whether the letter was delivered: errors are only in the log. One address gets up to 3 letters in 15 minutes; further requests are answered the same way, but nothing is sent.

The link is `<PUBLIC_URL>/#reset=<token>`. The token works once and for an hour, and a newer letter replaces it.

Errors: `400` — `email_required` or `email_invalid`, `503` — `email_unavailable`, the server has no [mail settings](CONFIGURATION.md#mail).

### `POST /api/reset-password`

Takes `token` from the link and the new `password`; answers `200` with `{"username": "..."}` in `data`. It does not sign the player in, and it ends the current session of the account like a login does.

Errors: `400` — `reset_link_invalid` or a wrong password, such as `password_too_short`; then the token can still be used.

### `POST /api/refresh`

Exchanges a refresh token for a new pair; `data` is the same as after a login.

| Field | Description |
|-------|-------------|
| `refresh_token` | Required if the token is not in the cookie |
| `use_cookie` | `true` moves the token from the body to the cookie |

The replaced token works for one more minute. If the answer was lost, repeat the request with the same token.

Errors: `400` — no token, `401` — the token is unknown or expired, `415` — a request with the cookie is not `application/json`.

### `POST /api/logout`

Takes the refresh token the same way as `/api/refresh`, ends its session and removes the cookie. All tokens of the session stop working. An open WebSocket is closed with the code 4003 at the next message or ping.

The answer is `200` even without a valid token. Then the access token works until it expires.

### `POST /api/ws-ticket`

Returns `{"ticket": "..."}` in `data`. The ticket works once and for 30 seconds. No body is needed.

### Access token

A JWT signed with HS256 that lives for 15 minutes (`ACCESS_TOKEN_TTL`). Its claims are `user_id`, `username` and `auth_sid`, the number of the session: when the session ends, the token is refused before it expires. `user_id` is also the id of the player in games.

To change the key without signing players out, move the old one to `JWT_SECRET_PREVIOUS`. The `kid` header tells which key has signed the token.

### Refresh token in a cookie

With `use_cookie: true` the answer has no `refresh_token`. The token is in the cookie `refresh_token` (`HttpOnly`, `SameSite=Strict`, `Path=/api`), where scripts of the page cannot read it. Then call `/api/refresh` with the body `{}` and `credentials: "include"`.

If the client and the API are on **different sites**, set `COOKIE_SAMESITE=none`, `HTTPS_ONLY=true` and `ALLOWED_ORIGINS`. The cookie also becomes `Partitioned`, so browsers that block third-party cookies accept it. Or keep the token in the body.

## Games and players

### `GET /api/games?kind=&before=`

The finished games of the player, the latest first, 20 at a time. Games with the bot are not among them. A guest gets `403`, `account_required`. `kind` leaves only one game: `durak`, `twenty_one`, `uno` or `poker`; without it the games of all kinds are returned. For the next page pass the last `game_id` as `?before=`.

```json
{
  "status": "ok",
  "data": {
    "games": [
      {
        "game_id": "game-1",
        "kind": "durak",
        "finished_at": "2026-12-25T12:00:00Z",
        "outcome": "won",
        "finish_reason": "give_up",
        "opponent": "bob",
        "rating_before": 1500,
        "rating_after": 1524
      }
    ],
    "has_more": false
  }
}
```

- `kind`: which game it was: `durak`, `twenty_one`, `uno` or `poker`.
- `outcome`: `won`, `lost` or `draw` for this player.
- `finish_reason`: as in [`game_state`](websocket_messages.md#game_state).
- `opponent` is absent if that account no longer exists.

An invalid `before` or an unknown `kind` gets `400`.

### `GET /api/leaderboard?kind=`

The 10 players with the highest rating in one kind of game among those who have won or lost it at least once. `kind` is `durak`, also when it is absent, `twenty_one`, `uno` or `poker`; another one gets `400`.

```json
{
  "status": "ok",
  "data": {
    "players": [
      { "place": 1, "username": "bob", "rating": 1600, "wins": 5, "losses": 1 },
      { "place": 42, "username": "alice", "rating": 1476, "wins": 0, "losses": 1, "me": true }
    ]
  }
}
```

- Players with the same rating share a place; the one with more wins is listed first.
- `me: true` marks the player who asks. If they are not among the first 10, their row is added at the end.

## Service endpoints

### `GET /live`, `GET /ready`

`/live` answers `200` while the process works. `/ready` also checks the database and answers `503` if it does not respond within 2 seconds. `/health` is the old name of `/ready`. How to use them: [DEPLOYMENT.md](DEPLOYMENT.md#health-checks).

### `POST /api/client-errors`

The web client reports its unexpected errors here, without signing in. They go to the server log and the metric `cardsgo_client_errors_total`.

The body is up to 16 KB: `message` (required), `category` (`game_logic`, `rendering` or `unknown`), `stack`, `browser`. The answer is `204`. With `CLIENT_ERROR_REPORTS=false` it is `404`, and the client stops sending reports. What the reports contain: [SECURITY.md](SECURITY.md#client-error-reports).
