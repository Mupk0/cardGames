# Plan: posters instead of the green felt

**Status: release 1 is written. Of release 2, steps 2 to 7 are written in the branch `posters`: the foundation, the tables of all four games, the lobby, the result, sign-in and the game with a friend. Nobody has looked at them on a real phone yet.** Every game gets a colour of its own, and all the screens, also the table, look like its poster. The games to watch are grouped by game.

The mockups are on the page «Афиши» of the design canvas, which the owner of the project has. This plan names its screens by their titles there.

## Decisions

| Question | Decision |
|----------|----------|
| Colours | Durak is red, Twenty-one yellow, Uno blue, Poker green. The table is a deeper shade of the same colour; the table of Uno has the colour that is played now |
| Table | No oval and no rail. One large fact of each game on the background: the trump, the score, the colour, the pot |
| Result | A win is yellow with the queen, a loss is blue with the jack upside down |
| Theme | Only the dark one. The light theme and its choice in the settings are removed |
| Fonts | Dela Gothic One for titles, Golos Text for the rest, both from our own server |
| Rules, moves, rating | Do not change |
| Database | No migration |

## Releases

A merge to `master` deploys the game, so a half-painted game must never get there. A red lobby that leads to a green table is such a state.

| Release | What | Label | Steps |
|---------|------|-------|-------|
| 1 | Games to watch by game, in the present look | `minor` | 1 |
| 2 | The posters, all at once | `minor` | 2–9 |

Release 2 is made in the branch `posters`, from `dev`. Fixes and updates of dependencies go through `dev` as usual and are merged into `posters` often. CI runs only for pull requests to `dev` and `master`, so a draft pull request from `posters` to `dev` is opened at once.

## Release 1

### 1. Games to watch by game

Mockups: «Просмотр · выбор игры», «Просмотр · партии», «Просмотр · в игре никого», «Компьютер · партии по играм».

Now the server sends the 10 games with the strongest players, of all kinds together. Grouping them only in the client would be wrong: ten strong games of Durak would hide all games of Poker, and the numbers would be false.

Server:

- `ListRatedGames` returns up to 10 games **of every kind** and how many there are: `row_number()` and `count(*)` over `g.kind`. The same in `internal/store/storetest/memory.go`.
- The message `games` gets a new field with the number of games by kind. The number may be larger than the list.
- One query a second for everybody stays as it is (`listedGamesAge`).
- Together with it: `schema/websocket.json`, `make messages`, `docs/websocket_messages.md`.

Client, `watch.ts`:

- The first screen shows all four games with their numbers, also those with 0. A click opens the games of this kind without a new request.
- The number and the list come from the same answer, so they cannot contradict each other. "Refresh" asks for both.
- The Back button of the browser goes from the list to the choice of the game, as in `gameChoice.ts`. On a wide window the choice and the list are side by side.
- From the page of a game its own list opens at once.
- If nobody plays, the screen offers to find an opponent in this game.
- If the field with the numbers is missing, count the rows: the page may be newer than the server during an update.
- Guests still cannot watch.

Tests: kinds do not push each other out, the numbers with more than 10 games, an empty kind, games with a friend are neither listed nor counted; the e2e test of watching chooses the game first.

## Release 2

### 2. Foundation

- Both fonts as `woff2` with only Latin and Cyrillic, with their licences, in `web/src`. The Content Security Policy allows only our own files and no `data:` fonts, so Vite must not put them into the CSS.
- `font-display: swap`. Sizes that the code measures (`cardSize.ts`, the fan of the hand) must be measured again when the font has loaded.
- The variables at the top of `styles.css`: the poster, the table, the text on them and the buttons, by `data-kind`. Twenty-one and the yellow table of Uno have dark text, the others white.
- Remove the light theme: its variables in `styles.css`, `theme.ts` with its test, the choice in the settings and the texts `theme.*` in both languages. `public/theme.js` stays without the theme and gets another name: it also hides the sign-in form from a player who is signed in. A choice saved earlier under `cardsgo_theme` is ignored, and `color-scheme` is always dark.
- `contrast.test.ts` checks every one of these pairs: 4.5 for texts, 3 for signs. The present messages about errors and success are unreadable on red and green, so on posters they get a dark plate.
- The figures come from `cardArt.ts`, without new pictures.

### 3. Table of Durak

The first table, because it is the hardest: six attacks, a large hand and dragging. Show it to the owner on a real phone before the other tables.

- The common parts of all tables: the bars of the players, the yellow square with the time, the menu, the background.
- The trump as the background. Six pairs, and a hand in two rows.
- Suitable cards are raised and the others dimmed, if the player has not turned it off.
- The sizes of the cards in `game.css` are counted again, because the rail is gone.

### 4. Tables of Twenty-one, Uno and Poker

Independent of each other, one pull request or commit each, in the directory of the game and its part of `game.css`.

- **Twenty-one:** the score and the points; the end of a deal.
- **Uno:** the colour of the table follows the colour that is played; the choice of a colour in four fields. The name of the colour is also written, not only shown.
- **Poker:** the pot, the community cards, the choice of a bet, the showdown.

### 5. Lobby

The choice of a game, the page of a game, the search, the offer of the bot, a guest, the strips "the game is waiting for you" and "rematch". `gameChoice.ts`, `lobbyView.ts`, `index.html`.

### 6. Result

Win, loss and draw in every game, for a player, a guest and a watcher. `gameResult.ts`. The last move still has to be seen before the result.

### 7. Sign-in and a friend

Sign-in, registration, a forgotten and a new password; waiting for a friend, an opened link, a friend who is away.

### 8. Menu, settings, watching and everything else

- The menu of the player is a screen of its own on a phone and a panel under the name on a computer: the ratings, watching, own games, settings, logout. A guest has the offer of an account, sign-in and settings.
- The menu of a game lies over the table, but never over the time and the buttons of the move: the turn goes on. The items stay in one element that moves between the two menus (`placePlayerMenu` in `view.ts`).
- The settings are in two groups: the look (language, suitable cards, four colours of suits) and the sounds. Vibration, notifications and the installation are still shown only where the device has them.
- The screens of release 1 and the table of a watcher in the new look.
- My games: the four games with their ratings, then the finished games of one. The change of the rating is the largest thing in a row; a game with a friend says that it has none.
- The best players: the first three on a podium, the others in a table, and the row of the player at the end, also if they are far below. On a phone the wins and losses share a column, and those of the first three are under their rating on the podium, named in full for screen readers.
- The rules: a page of the game with small pictures of cards. The texts stay, except the ring around the avatar in `*.rules.time.text`, which becomes the yellow square, in both languages.
- Loading: four cards of the colours of the games jump in turn, without a web font in the first moment. "Dealing the cards" has the colour of the game. Both stand still with `prefers-reduced-motion`.
- The dialogs are panels at the bottom of a phone and in the middle of a computer. Over a table they leave the time and the buttons of the move free, like the menu.
- Messages are white with a coloured sign, so that they stand out on the dark panels. During a game they lie over the bar of the opponent, not over the trump and the cards.
- A lost connection keeps the small icon to reconnect, as now: next to the menu, in the lobby and during a game, where it takes the place of the backs of the opponent's cards. There is no panel for it.
- "The game is open in another tab", the page without internet (`offline.html`, which has no scripts and is in both languages), a sent email, a list that loads or has failed.
- The colours outside the CSS: `theme-color` in `index.html`, `manifest.json`, `offline.css` (with a new number of the cache in `sw.js`), `share-image.mjs`.

### 9. Check and release

- `make web-verify`, `make go-verify`, `make test-integration`, `make test-e2e`, `make screenshots`, and new pictures for the READMEs.
- `AGENTS.md`: the rule that the felt stays dark becomes a rule about posters and tables, without the two themes. `README.md`: the line about the light and dark themes.
- Remove the unused variables and styles of the felt, and this plan.
- A long game by hand on an iPhone and an Android phone.

Steps 5, 6, 7 and the menu of step 8 do not depend on each other, and only need step 2.

## Tests that have to change

These check the old look, not mistakes. Change them together with the step, and keep what they protect:

| Test | What changes | What stays |
|------|--------------|------------|
| `table.spec.ts` | The proportions of the oval | Nothing scrolls in any size, nothing moves during a game |
| `poker.spec.ts` | The cards, the note and the blinds against the rail | 15 sizes of the window, nothing overlaps or is cut, the community cards are large enough |
| `screens.spec.ts` | The spaces around the block of the lobby | Everything fits, also on a phone on its side |
| `screens.spec.ts`, `poker.spec.ts` | The test of the choice of a theme, the checks in the light theme | The checks in the dark one |
| `theme.test.ts` | Removed | Nothing |
| `contrast.test.ts` | The pairs of colours, without the light theme | The limits |
| `accessibility.spec.ts` | The runs in the light theme | Everything else |

## Risks

- **Tired eyes.** A bright table for half an hour is not a poster. If a long game on a phone is tiring, make only the shade of the table deeper: it is one variable for a game.
- **A phone on its side and small phones.** There are mockups of 844×390, 568×320, 360×640 and 320×568. On its side the bars of both players become one column on the left; at 568×320 the menu is next to the name of the opponent, without their initials, so that the three buttons of poker fit. The page of a game, the result and signing in have the poster on the left and the panel on the right there. The sizes from 320×568 and 568×320 stay in the tests, and the large titles get smaller there.
- **Old browsers.** The build is made for Safari 14 and Chrome 87 too. The present styles already use `:has()`, which they do not know; the new ones must not add more such dependencies, for example container queries.
- **English texts.** The mockups are in Russian. Every new text needs both languages and has to fit in both.
- **Return.** There is no migration, so a bad release is undone by deploying the previous one.

## Left for later

A personal score against an opponent and a series of wins, points to the next place in the leaderboard, and inviting a past opponent from the lobby. They need new data from the server and do not belong to the new look.
