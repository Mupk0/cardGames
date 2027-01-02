# Cards for Two

Real-time one-on-one card games, [durak](https://en.wikipedia.org/wiki/Durak), twenty-one, Uno and poker: a Go server, a TypeScript client without a UI framework, WebSocket between them and PostgreSQL behind.

![A game of Durak in a desktop browser: two cards to beat, and the cards in the hand that cannot beat them are dimmed](docs/images/game-desktop.webp)

<p align="center">
  <img src="docs/images/lobby-phone.webp" width="16%" alt="The main screen on a phone">
  <img src="docs/images/game-phone.webp" width="16%" alt="A game of Durak on a phone">
  <img src="docs/images/twenty-one-phone.webp" width="16%" alt="A game of Twenty-one on a phone">
  <img src="docs/images/uno-phone.webp" width="16%" alt="A game of Uno on a phone">
  <img src="docs/images/poker-phone.webp" width="16%" alt="A game of Poker on a phone">
  <img src="docs/images/result-phone.webp" width="16%" alt="The result of a won game with the new rating">
</p>

## Features

- Matchmaking by Elo rating, separate for each game, rematches, private games with a friend by a link, and a bot, at once or when nobody is found
- Playing at once without an account, with other guests or the bot; the guest can register later and keep the games
- Leaderboard, game history, and watching rated games without seeing the hands
- Resetting a forgotten password by email
- Reconnection to an unfinished game, even after a restart of the server, and the result of a game that ended without the player
- Sound and system notifications about a new game, and a sign that the opponent has lost the connection
- Sounds of the cards and vibration, off until the player turns them on
- Posters that grow into the pages of their games, an introduction of the players, and effects for the special moments of every game. They hold up no move, and can be turned off
- Cards that cannot be played are dimmed, which can be turned off
- Mouse, touch and keyboard controls, moves read aloud, four-colour suits
- A colour and a poster for every game, and four colours of the table to choose from, always dark and with the contrast of WCAG AA
- English and Russian, desktop and phone in both orientations
- Installation as an app: from the settings, or from the menu of the browser if it does not offer it itself

## Quick start

You need Go 1.27.5+, Node.js with npm (CI uses 26) and a running PostgreSQL 12+ with the role `postgres` and the password `postgres`.

```bash
./setup.sh       # creates the database "cardgame" and applies the migrations
make web-build   # builds the client into web/dist
make run         # http://localhost:8080
```

To play against yourself, open a second browser or a private window: an account has one active session.

To use another database, create it, set `DATABASE_URL` and run `make migrate` instead of `./setup.sh`:

```bash
export DATABASE_URL='postgres://user:password@localhost:5432/cardgame?sslmode=disable'
```

Nothing else has to be configured for local use: letters with links for a new password are written to the log of the server. The server reads environment variables and does not load `.env` itself; [.env.example](.env.example) shows the main ones and how to load them, and [docs/CONFIGURATION.md](docs/CONFIGURATION.md) lists all.

Installation as an app needs HTTPS or `localhost`. The game itself needs a connection: without one the app only says so.

For production with Docker Compose, nginx, backups and metrics, see [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md).

## Development

For hot reload of the client, keep `make run` going and start Vite in another terminal. It opens on http://localhost:5173 and passes API and WebSocket requests to the server:

```bash
cd web && npm install && npm run dev
```

| Command | What it does |
|---------|--------------|
| `make test` | Go tests with the race detector, no database needed |
| `make test-integration` | Go tests on a real database; stop the server that uses it |
| `make test-random` | 2000 random games of every kind: no card is lost or shown to the wrong player, and every game ends. `make test` plays 10 |
| `make test-e2e` | Browser tests, on databases of their own that are made next to the one of `DATABASE_URL` and need `psql`; `E2E_ARGS="--project=webkit --workers=2"` passes options to Playwright. Once before: `cd web && npx playwright install chromium webkit` |
| `make go-verify`, `make web-verify` | The Go and client checks of CI: formatting, linters, types, tests, build |
| `make messages` | Updates the types of the WebSocket messages, for Go and TypeScript, from `schema/websocket.json` |
| `make swagger` | Updates the OpenAPI description, served at `/swagger/` outside production |
| `make alerts-check` | The settings of the monitoring and the tests of the alert rules; needs Docker |
| `make game-log GAME=<id>` | Everything that happened in a game, move by move |
| `make screenshots` | Pictures of every screen ([Screenshots](#screenshots)) |
| `make release` | `release.tar.gz` for a server without Docker |
| `make load-test` | Simulated players; only for a disposable database |

The integration tests need `DATABASE_URL` with the migrations applied; for the browser tests its user must be allowed to create databases. `make help` lists all the commands.

### Branches

Dependabot (`.github/dependabot.yml`) offers new versions of the dependencies in pull requests to `dev`: every month for npm, every week for the rest. Actions and Docker images are fixed by hash, so a tag that somebody moves changes nothing here; Dependabot updates the hashes too, except for the images inside the CI workflow: change those by hand, `postgres` together with `compose.yaml`.

Work goes to `dev`, and `master` changes only through a pull request from `dev`. Run `make hooks` once after cloning: then git refuses to push to `master`. The rules of the branch on GitHub refuse it too, and only a merged pull request from `dev` that has passed CI is [deployed](docs/DEPLOYMENT.md#updates-without-docker).

### Migrations

`make migrate` runs [golang-migrate](https://github.com/golang-migrate/migrate) with `go run`, so there is nothing to install.

Every change of the schema is a new pair of files with the next number, `migrations/NNNNNN_name.up.sql` and `NNNNNN_name.down.sql`. Never edit a migration that has been released: a database that already has it does not notice the change.

To start again with an empty local database, recreate the tables. This **deletes all the data** of the database in `DATABASE_URL`:

```bash
make clean-db migrate
```

### Screenshots

Two browsers play real games on temporary servers and databases, which are deleted at the end; the database in `DATABASE_URL` is not changed. Its user must be allowed to create databases, and `psql` and Chromium are needed (once: `cd web && npx playwright install chromium`).

| Command | What it makes |
|---------|---------------|
| `make screenshots` | All the screens on a desktop and a phone, in `screenshots/`, about 5 minutes; `DEVICES=mobile` for the phone only. Not kept in git: the cards are random, and the pictures become outdated with every change of the interface |
| `make readme-images` | The same in English, in `screenshots/en/`, with smaller copies of seven pictures in `docs/images/` for this page |
| `make share-image` | `web/public/share.jpg`, which messengers show next to a link to the game |
| `make icons` | The icons of the app in all sizes, from `web/src/assets/icon.svg` |

To add a screen, put its name in the list `SHOTS` of `web/scripts/screenshots.mjs` and take it with `shot`. The script names the pictures of states that did not occur in the games: run it again.

## How it works

- **The database is the source of truth.** Every move saves the whole game in one transaction, and the copy in memory can be restored from it at any time ([docs/STATE_CONTRACT.md](docs/STATE_CONTRACT.md)).
- **The server checks every move.** The client only sends intentions. It never receives the opponent's cards, just their number, and the cards chosen for an attack stay hidden until the turn ends.
- **The moves of a game go one at a time.** Each game has its own lock, and on shutdown the server waits for the moves in progress.
- **A turn takes 30 seconds in Durak and Poker and 20 in Twenty-one and Uno.** Then the server moves for the player: it plays the chosen or the lowest card, picks up, or says "Done"; in Uno it draws a card, in Poker it checks or folds. After a missed turn the next ones are half as long until the player moves, and three in a row lose the game. For a player who has been without a connection for more than 20 seconds a turn takes at most 10, so that the opponent does not wait long.
- **Matchmaking widens with time.** The allowed difference in rating starts at 50 and grows by 50 every 10 seconds; after a minute any opponent will do.
- **Ratings cannot be farmed.** Each further win over the same opponent within 3 days changes both ratings half as much as the one before, and games by a link do not change them. In Twenty-one, Uno and Poker, where more depends on luck, the changes are half of those in Durak.
- **One session per account.** A new sign-in ends the previous one. Access tokens live for 15 minutes; refresh tokens change on every use and stay in an `HttpOnly` cookie.
- **One server instance.** Connections, locks and limits live in memory, so a second instance on the same database is not supported.

```
cmd/server        entry point and HTTP routes
cmd/loadtest      load test
cmd/wsgen         generator of the message types
schema            the WebSocket messages, the source of their types
internal/game     cards and the rules of the games, without a database or network
internal/games    engines: connect the rules of a game with commands and messages
internal/play     games: moves of players and the bot, timeouts, giving up, watching
internal/lobby    matchmaking, invites, rematches, the offer of the bot
internal/ws       WebSocket connections and message routing
internal/auth     accounts, tokens, sessions, password resets
internal/mail     letters over SMTP
internal/db       queries and caches
migrations        database schema
web               client: Vite and TypeScript
web/public        files served under their own names: the manifest and the worker of the app, the offline page
web/src/js/games  the client part of each game: its state, table, moves and texts
web/src/*.css     the colours are at the top of styles.css, and the other files are named after their screens
deploy            nginx, updates, backups and monitoring for a server
```

## Rules

### Durak

The goal is to get rid of your cards: the player left with cards is the *durak*, the fool. If both run out at once, it is a draw. A card is beaten by a higher one of the same suit or by a trump.

- There are 36 cards, from sixes to aces. Hands are refilled to 6 after every round, the attacker first.
- The player with the lowest trump goes first.
- An attack starts with one or more cards of the same rank. During and after the defence the attacker may throw in cards of the ranks already on the table.
- A round has at most 6 attacking cards, and no more unbeaten ones than the defender has cards.
- When everything is beaten, the attacker says "Done" and the defender attacks next. A defender who picks up the cards is attacked again.

### Twenty-one

The goal is to have more points than the opponent, but not more than 21. Whoever is the first to win 5 deals wins the game. There are no bets.

- There are 36 cards. A jack is 2 points, a queen 3, a king 4, an ace 11, the others are worth their number.
- Both players get two cards. Then they take cards in turn, one at a time, the one who does not deal first. A player who has stopped takes no more in this deal, and the other one goes on alone.
- All the cards, also those of the dealer, stay hidden until the end of the deal and are then opened on the table.
- More than 21 points lose the deal at once. With equal points the dealer wins. Two aces beat everything.
- The players deal in turn, each time from a full deck.

### Uno

The goal is to be the first to play all the cards. A game is one deal, without points and without a penalty for not saying "Uno": the game says it itself.

- There are 108 cards in four colors. Both players get 7, and a card with a number is opened on the table. Who goes first is random.
- A card goes on one of the same color or with the same value. A wild card goes on anything, and its player chooses the next color.
- After a skip or a reverse the same player moves again.
- After a "draw two" or a "wild draw four" the opponent draws the cards and misses the turn. A "wild draw four" is allowed only without cards of the color in play.
- A player may draw one card instead of playing, and may then play it at once if it fits.
- When the deck runs out, the played cards except the top one are shuffled into a new deck. If nobody can draw or play, it is a draw.

### Poker

This is no-limit Texas hold'em for two. The goal is to take all the chips of the opponent; both start with 1,500.

- There are 52 cards. Both players get two, and five more are opened for both: three, then one, then one. The best five of the seven count.
- There are bets before the first open cards and after each step. A player can check, call, raise or fold. A raise is at least as large as the one before, and nobody can bet more than the opponent is able to call.
- The players deal in turn. The dealer puts the small blind and moves first before the open cards, and second after them.
- The blinds rise every 5 hands, so that a game comes to an end.
- When a player is all in, both hands and the rest of the cards are opened. After a fold nobody sees the cards.
- With equal combinations the ranks decide, then the kicker. If all are equal, the pot is split.

## Documentation

| Document | About |
|----------|-------|
| [API.md](docs/API.md) | HTTP API: accounts, sessions, history, leaderboard |
| [websocket_messages.md](docs/websocket_messages.md) | WebSocket: connection, commands, the state of a game |
| [CONFIGURATION.md](docs/CONFIGURATION.md) | Environment variables |
| [DEPLOYMENT.md](docs/DEPLOYMENT.md) | Production, backups, logs, metrics, tracing |
| [MONITORING.md](docs/MONITORING.md) | Alerts: how to turn them on and what to do about them |
| [STATE_CONTRACT.md](docs/STATE_CONTRACT.md) | What is in the database and what is in memory |
| [SECURITY.md](docs/SECURITY.md) | Security measures |
| [IMPROVEMENTS.md](docs/IMPROVEMENTS.md) | Known limits and plans, including a Telegram Mini App |

## License

[MIT](LICENSE)
