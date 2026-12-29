# Screenshots

`make screenshots` takes pictures of all the screens and states of the game on a desktop (1280×720) and a phone (390×844) and puts them in `screenshots/`:

```bash
make screenshots                  # both, about 5 minutes
make screenshots DEVICES=mobile   # only the phone
```

The directory is not kept in git: the pictures become outdated with every change of the interface, and the cards are random.

The pictures in the README are taken by another command. It plays in English, puts the pictures in `screenshots/en/` and smaller copies of six of them in `docs/images/`, which is in git:

```bash
make readme-images
```

Both need a running PostgreSQL where `DATABASE_URL` may create databases, `psql` and Chromium (once: `cd web && npx playwright install chromium`).

The picture that messengers show next to a link to the game, `web/public/share.jpg`, is drawn by `make share-image`. It is in git too.

## How it works

- `web/scripts/screenshots.mjs` builds the client and the server, starts them with temporary databases and plays real games. The databases are deleted at the end, also after an error or Ctrl+C. The database in `DATABASE_URL` is not changed.
- Twenty-one and Uno are played by other players while the second game of Durak waits for missed turns.
- The list `SHOTS` sets the numbers and names of the files. Add a new screen there and take it with `shot`.
- The pictures are in the dark theme, except for `lobby-light`, `game-light`, `twenty-one-light` and `uno-light`.
- `overview-*.png` show all the pictures together.
- A draw is too rare, so its state is made up; so is an opponent without cards if the games had no such moment. The lost connection is simulated.
- If some state did not occur, the script names the missing pictures. Run it again.
