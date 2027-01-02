# Cards for Two

Go server, TypeScript client without a UI framework, WebSocket, PostgreSQL. Setup, commands and the code map are in [README.md](README.md); `make help` lists all commands.

## Checks

- Go changes: `make go-verify`. Client changes: `make web-verify`.
- One test: `go test -race ./internal/play -run TestName`, `cd web && npx vitest run src/js/lobby.test.ts`.
- SQL, sessions, saving or locking: also `make test-integration`. It needs a migrated `DATABASE_URL`, and the server using that database must be stopped.
- User flows and layout: also `make test-e2e`.
- Tests in `internal/play` run in memory by default and on PostgreSQL with `-tags integration`. Keep both backends working.

## Ask before running

- `make clean-db`, `make migrate-down`: they destroy data.
- `make clean`: it also kills whatever uses port 8080.
- `make load-test`: only for a disposable database.

## Rules that must not break

Read [docs/STATE_CONTRACT.md](docs/STATE_CONTRACT.md) before changing `internal/play`, `internal/db` or `internal/store`.

- The database is the source of truth. Save moves only with `saveMove`, end games only with `finishGame`.
- Hold the lock of the game from loading until the state is saved and sent. It is not reentrant. Under it call `sendState`, elsewhere `SendState`.
- `internal/game` knows nothing about the database or network, and `internal/play` nothing about the rules: `internal/games` connects them.
- The server checks every move. Never send a player or a watcher the hands of others, the cards selected for an attack or a defence, or that the defender has nothing to beat with.
- Every saved action adds a row to `game_events`, in the same transaction. It has the hands of both players: never send it to clients.
- `games.winner` holds the id of the **loser**.
- Only one server instance is supported.
- In the client, what only one game has is in its directory, `web/src/js/games/durak`, `twentyone`, `uno` or `poker`; the rest uses it through `GameModule` (`games/module.ts`).
- In the client, change the state only with `setState`, `setGame` and, for the parts of the games, `setDurak`, `setTwentyOne`, `setUno` and `setPoker`; the screen follows from it in `web/src/js/view.ts`. Never put data from the server into `innerHTML`.
- In the client, take colours from the variables at the top of `web/src/styles.css`. The game is always dark; every kind of game has the colours of its poster there, by `data-kind`. The player chooses the colour of the tables, `data-table`; only Uno shows the color in play instead.

## Branches

Never push to `master`, with or without force: it changes only through a pull request from `dev`, and a merge deploys the game. Merge only after CI passes: it does not run on `master`. Put a label on the pull request: `major` or `minor` if players get something new, `improvement` or `bug` for a patch version ([Versions](docs/DEPLOYMENT.md#versions)); do not create tags by hand. Do not skip the hook from `make hooks` with `--no-verify`.

## Changes that go together

- WebSocket message: `schema/websocket.json`, `make messages`, the code of the server and the client, `docs/websocket_messages.md`. A new field of a client message also needs a check in `internal/message/message.go`.
- Error code: `internal/apperr/codes.go` and `serverError.<code>` in both files of `web/src/locales`. Do not rename existing codes.
- Interface text: `en.json` and `ru.json`, with the same keys and parameters.
- HTTP handler: its swagger comments, `make swagger`, `docs/API.md`.
- Field of `durak.State`: its JSON name is a storage format, so never rename one; `checkDurak` if it holds cards, and `savedDurak` in the test.
- Metric used by an alert: `deploy/monitoring/prometheus/alerts.yml` with its test, `deploy/monitoring/check-metrics.sh`, `docs/MONITORING.md`; then `make alerts-check`.
- Environment variable: `docs/CONFIGURATION.md`, and `.env.example` if it is a main one.
- Schema: a new pair of files in `migrations`, up and down, with the next number; never edit the existing ones, see [Migrations](README.md#migrations). Add a new table to the target `clean-db` in the `Makefile`.

## Style

- Code, comments, documentation and commits are in simple English.
- Commit subjects are imperative and say what changes, without prefixes such as `feat:`.
- Documentation describes the present; history belongs in git.
- Do not edit `swagger/` and `*.gen.*` files by hand.
