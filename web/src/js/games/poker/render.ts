import type { CardCode } from "../../../gameTypes";
import { cardCount, formatNumber, t } from "../../../i18n/i18n";
import { createCardElement } from "../../cards";
import { setText } from "../../dom";
import { expectDeal, type MotionGame, withCardMotion } from "../../gameUi/cardMotion";
import { patchHand } from "../../gameUi/patchHand";
import { renderOpponents } from "../../gameUi/patchOpponents";
import { playerName } from "../../gameUi/playerName";
import { shouldApplySlice } from "../../gameUi/sliceCache";
import { bottomPlayerId, type GameStateShape, state } from "../../state";
import { canMove, highestBet, potBet } from "./bets";
import { moveSlider, patchPokerHud, patchPokerPanel, type PokerHudSlice, type PokerPanelSlice } from "./hud";
import { withChipMoves } from "./moments";
import { kickerPlace, shownName } from "./names";
import { foldText, resultTitle } from "./news";
import { type ShownGame, shownGame } from "./shown";
import type { FinishedPokerHand } from "./state";
import { type BetSlice, markCards, patchPokerInfo, patchPokerTable, type PokerInfoSlice, type PokerTableSlice } from "./table";

const blindsText = (small: number, big: number) => `${formatNumber(small)}/${formatNumber(big)}`;

/** The chips of a player for the line under the name. Without any the player is all in, until the hand is over. */
const stackText = (chips: number, { result }: ShownGame) => (chips > 0 || result ? formatNumber(chips) : t("poker.allIn"));

const nameOf = (game: GameStateShape, id: string | null, playerId: string) => (id === playerId ? t("game.you") : playerName(game, id));

function betSlice(game: GameStateShape, shown: ShownGame, id: string, playerId: string): BetSlice | null {
  const bet = shown.bets[id] ?? 0;
  const label = nameOf(game, id, playerId);
  if (bet > 0) return { text: formatNumber(bet), label, chips: true };
  return !shown.hands && game.poker.checkedBy === id ? { text: t("poker.checked"), label, chips: false } : null;
}

/** One, or both if the pot is divided. */
const winningHands = ({ hands, winner_id: winner }: FinishedPokerHand) => hands.filter((hand) => !winner || hand.player_id === winner);

function tableSlice(game: GameStateShape, shown: ShownGame, bottomId: string, topId: string, playerId: string): PokerTableSlice {
  const { result, hands, pot } = shown;
  const { folded } = game.poker;
  let title: PokerTableSlice["title"] = pot > 0 ? { label: t("poker.pot"), text: formatNumber(pot) } : null;
  let note = "";
  let message = "";
  if (result) {
    title = { label: "", text: resultTitle(result, game, playerId) };
    const [best] = winningHands(result);
    note = shownName(best, kickerPlace(result.hands));
  } else if (hands) {
    note = t("poker.opening");
  } else if (folded && !game.finished) {
    message = foldText(folded, game, playerId);
  }
  return {
    hand: handId(shown),
    board: shown.board,
    theirs: betSlice(game, shown, topId, playerId),
    mine: betSlice(game, shown, bottomId, playerId),
    title,
    note,
    message,
  };
}

function infoSlice(game: GameStateShape, shown: ShownGame, bottomId: string, topId: string, playerId: string): PokerInfoSlice {
  const { smallBlind, bigBlind, nextLevel, nextSmallBlind, nextBigBlind } = game.poker;
  const chipsOf = (id: string) => (shown.stacks[id] ?? 0) + (shown.bets[id] ?? 0);
  const [mine, theirs] = [chipsOf(bottomId), chipsOf(topId)];
  const inPot = shown.result ? 0 : shown.pot / 2;
  return {
    blinds: t("poker.blinds", { blinds: blindsText(smallBlind, bigBlind) }),
    next: nextLevel > 0 ? t("poker.nextBlinds", { n: nextLevel, blinds: blindsText(nextSmallBlind, nextBigBlind) }) : "",
    share: (mine + inPot) / Math.max(1, mine + theirs + 2 * inPot),
    shareLabel: t("poker.share", { me: nameOf(game, bottomId, playerId), mine: formatNumber(mine), name: playerName(game, topId), theirs: formatNumber(theirs) }),
  };
}

function hudSlice(game: GameStateShape, shown: ShownGame, bottomId: string, playerId: string): PokerHudSlice {
  const { poker } = game;
  const { smallBlind, bigBlind, toCall, raiseMin, raiseMax, raising, settled } = poker;
  const mine = canMove(game, playerId);
  return {
    stack: stackText(shown.stacks[bottomId] ?? 0, shown),
    number: shown.number,
    blinds: blindsText(smallBlind, bigBlind),
    dealer: nameOf(game, shown.dealerId, playerId),
    canMove: mine,
    canGoOn: settled && !game.finished && !game.watching,
    toCall,
    canRaise: raiseMax > 0,
    first: highestBet(poker) === 0,
    onlyBet: raiseMax > 0 && raiseMin >= raiseMax ? raiseMax : null,
    raising: mine ? raising : null,
  };
}

function panelSlice({ poker }: GameStateShape): PokerPanelSlice {
  const { raiseMin: min, raiseMax: max, bigBlind } = poker;
  return {
    min,
    max,
    step: bigBlind,
    presets: [
      { label: t("poker.min"), amount: min },
      { label: t("poker.halfPot"), amount: potBet(poker, 0.5) },
      { label: t("poker.pot"), amount: potBet(poker, 1) },
      { label: t("poker.allIn"), amount: max },
    ],
  };
}

/** The game that is or was on the table: a finished one has no id. */
let lastGameId = "";
let lastHand = { gameId: "", number: 0 };

/** Every hand has a deck of its own, so for the motion of the cards it is another game. */
const handId = ({ number }: ShownGame) => `${lastGameId}:${number}`;

/** The board turns its new cards up by itself, see table.ts. */
function motion(game: GameStateShape, shown: ShownGame, bottomId: string): MotionGame {
  return {
    gameId: handId(shown),
    trumpSuit: null,
    watching: game.watching,
    bottomId,
    findCards: () => ({ table: [], selected: [], hidden: [], discarding: false }),
    playedBy: () => null,
    selectorId: null,
    takerId: null,
  };
}

function showHand(game: GameStateShape, shown: ShownGame, bottomId: string): void {
  const player = game.watching ? game.players[0] : undefined;
  const open = shown.hands?.[bottomId];
  const name = player ? playerName(game, player.id) : "";
  const watched = player && !open ? { name, size: player.hand_size ?? 0 } : null;
  const hand: CardCode[] = open ?? (game.finished ? [] : game.hand);
  if (!shouldApplySlice("hand", { id: handId(shown), hand, watched })) return;
  withCardMotion(motion(game, shown, bottomId), () =>
    patchHand({
      watched,
      hand, // in the order of the deal, as at a table
      away: [],
      createCard: (card) => createCardElement(card),
      useOf: () => ({ playable: false, dimmed: false, problem: null }),
      onPlay: () => {},
    })
  );
  if (player && open) setText("hand-heading", t("watch.hand", { name, cards: cardCount(open.length) }));
}

function markDealer(dealerId: string | null): void {
  for (const avatar of document.querySelectorAll<HTMLElement>(".player-avatar")) {
    avatar.toggleAttribute("data-dealer", avatar.dataset.player === dealerId);
  }
}

export function renderPoker(): void {
  const { gameState: game, playerId } = state;
  const { poker } = game;
  const shown = shownGame(game);
  const bottomId = bottomPlayerId(state);
  const topId = game.players.find((p) => p.id !== bottomId)?.id ?? "";
  lastGameId = game.gameId ?? lastGameId;
  if (lastHand.gameId === lastGameId && lastHand.number > 0 && shown.number > lastHand.number) expectDeal();
  lastHand = { gameId: lastGameId, number: shown.number };

  const table = tableSlice(game, shown, bottomId, topId, playerId);
  if (shouldApplySlice("table", table)) {
    const ended = shown.result ?? (shown.hands ? null : poker.folded);
    const winner = ended && { number: ended.number, id: ended.winner_id };
    const { number, pot, stacks, bets } = shown;
    // The cards are dealt from it
    withChipMoves({ gameId: lastGameId, number, pot, stacks, bets, winner }, bottomId, () => patchPokerTable(table));
  }
  const info = infoSlice(game, shown, bottomId, topId, playerId);
  if (shouldApplySlice("pokerInfo", info)) patchPokerInfo(info);
  showHand(game, shown, bottomId);

  const hud = hudSlice(game, shown, bottomId, playerId);
  if (shouldApplySlice("pokerHud", hud)) patchPokerHud(hud, poker.raiseMax); // after the hand, which may get the focus
  const panel = hud.raising !== null ? panelSlice(game) : null;
  if (shouldApplySlice("pokerPanel", panel)) patchPokerPanel(panel, () => state.gameState.poker.raising ?? 0);
  if (hud.raising !== null) moveSlider(hud.raising, poker.raiseMin);

  const notes = Object.fromEntries(Object.entries(shown.stacks).map(([id, chips]) => [id, stackText(chips, shown)]));
  const players = shown.hands ? game.players.map((p) => ({ ...p, hand_size: 2 })) : game.players;
  renderOpponents({ players, playerId: bottomId, notes, openHands: shown.hands }, { gameId: handId(shown), deckSize: 0 });
  markDealer(shown.dealerId);
  const { result } = shown;
  markCards(result ? new Set(winningHands(result).flatMap((hand) => hand.combination.cards)) : null);
}
