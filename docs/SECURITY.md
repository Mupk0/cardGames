# Security measures

What protects accounts, games and the server, and where it is in the code. The settings are in [CONFIGURATION.md](CONFIGURATION.md).

## Accounts and sessions

- **Passwords** are hashed with bcrypt, cost 12; a weaker hash is replaced at the next login. An unknown username takes as long to check as a wrong password, so the response time does not reveal who is registered (`internal/auth/user.go`).
- **Guessing the password** of one account from many addresses is limited to 10 attempts in 15 minutes, on top of the limit per address. The addresses where the account is used do not count, so failed logins cannot lock its owner out; from a new address the owner can always sign in after setting a new password by email (`login_limit.go`).
- **Access tokens** live for 15 minutes and only in the memory of the web client. They carry the number of the session, which a login and a logout change, so old tokens stop working at once (`internal/auth/jwt.go`, `session.go`).
- The current session number is cached for 30 seconds. Other processes learn about changes through PostgreSQL `NOTIFY` (`session_listener.go`); without it, and after a manual change in the database, the delay is up to 30 seconds.
- **Refresh tokens** are stored as SHA-256 hashes and change on every use. The replaced one works for one more minute, in case the answer was lost; a login, a logout or a password reset revokes it immediately (`refresh.go`). They and the exchange of a token lock the row of the user first, so a token issued at the same moment does not survive (`session.go`).
- **A forgotten password** is replaced by a link from a letter (`password_reset.go`). Its secret works once and for an hour, is stored as a SHA-256 hash and ends all sessions of the account. It is after `#` in the link, so it does not get into the logs of servers. The address of the site is taken from the settings, not from the request, which could be forged.
- **Who is registered** is not revealed by `/api/forgot-password`: the account is looked up after the answer. The registration does tell that a name or an email is taken.
- **Letters** go only over an encrypted connection, up to 3 in 15 minutes to one address (`internal/mail`).
- **The refresh cookie** is `HttpOnly` and `SameSite=Strict`. Requests with it must be `application/json`, which another site cannot send without CORS permission (`session_response.go`).
- **Secrets.** In production the server does not start without a `JWT_SECRET` or with the example value from old versions of the code.
- **Settings** with a wrong value stop the server instead of being replaced by the default. `HTTPS_ONLY` works only with `ENV=production`, so a public server cannot show Swagger UI or write letters to the log by mistake (`internal/util/config.go`).
- **The sign-in forms** are cleared after a login and a logout, so the next person at the computer does not get the password.
- **The log** has failed logins with the IP address but without the username, where people sometimes type the password, every issued refresh token, and password resets without the email. Outside production, without a mail server, it also has the letters with their links.

## HTTP

- **CORS** allows only the origins from `ALLOWED_ORIGINS`.
- **Content Security Policy** allows scripts and connections only of the server itself. `X-Frame-Options`, `nosniff` and, with `HTTPS_ONLY`, HSTS for a year are set too (`internal/util/middleware.go`).
- **Permissions Policy** turns off the camera, the microphone, the location, payments and USB, which the game does not use.
- **Rate limits** are counted per IP address; the values are in [API.md](API.md#common-rules). An IPv6 `/64` subnet counts as one client. The limiter remembers up to 10,000 clients and then forgets the longest silent one instead of refusing new ones (`internal/util/ratelimit.go`).
- **The IP address** comes from `X-Forwarded-For` only with `TRUST_PROXY`, and only from the part added by trusted proxies (`internal/util/clientip.go`).
- **Request bodies** are limited in size and **connections** in time: 10 seconds for headers, 30 for a request, 60 for a response, 2 minutes idle.
- **Nothing extra is published**: no Swagger UI in production, no directory listings, source maps or debug messages in the client. `user_info` has no email.
- **Internal errors** reach the client only as `server_error`; the details are in the log (`internal/apperr`).

## WebSocket

- Browsers connect with a ticket that works once and for 30 seconds. An access token in the URL is not accepted, because URLs end up in logs (`internal/ws/ticket.go`).
- `Origin` is checked: other sites cannot connect.
- The size of messages (also after unpacking), their rate, the number of connections per IP address and how often they are opened are limited.
- The token and the session are checked at every message and ping. If the database does not answer, the message is refused, but the connection stays: the session may still be valid.
- Every field of a message is checked, and unknown ones are refused (`internal/message`).

## The game

- The server checks every move. Players never receive the opponent's hand, the cards selected for an attack or a defence, or the fact that the defender has nothing to beat with. The same is hidden from those who watch.
- The deck is shuffled with `crypto/rand`.
- Repeated wins over the same opponent change ratings less and less, and games with a friend do not change them.

## Database

- In production a connection to a remote host must be encrypted, unless `DB_ALLOW_PLAINTEXT=true`.
- Every operation has a time limit (`DB_QUERY_TIMEOUT`).

## Client error reports

`POST /api/client-errors` works without signing in, so it accepts little: 10 reports a minute per IP address, up to 16 KB each, with the fields cut to a fixed length.

- **Sent**: the text of the error, the stack, the category, the name and major version of the browser.
- **Removed before sending** (`web/src/js/errorReport.ts`): emails, UUIDs, access tokens, domains, URL parameters and everything in double quotes, where pieces of data occur.
- **Neither sent nor logged**: the account, cookies, the page address, the full `User-Agent`. The IP address is used only for the rate limit.
- A page sends at most five different errors, and none if the browser has Global Privacy Control or Do Not Track turned on.
