import type { CardCode } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import { type MotionGame, withCardMotion } from "../../gameUi/cardMotion";
import { type CardUse, patchHand } from "../../gameUi/patchHand";
import { renderOpponents } from "../../gameUi/patchOpponents";
import { playerName } from "../../gameUi/playerName";
import { shouldApplySlice } from "../../gameUi/sliceCache";
import { bottomPlayerId, type GameStateShape, state } from "../../state";
import { createUnoCard } from "./card";
import { patchUnoHud } from "./hud";
import { withPileMoments } from "./moments";
import { playCard } from "./moves";
import { lastCardTexts } from "./news";
import { canMove, cardProblem, sortUnoCards } from "./rules";
import { patchUnoTable, type UnoTableSlice } from "./table";

function hint(game: GameStateShape, playerId: string): string {
  const { finished, watching, currentPlayer, hand, uno } = game;
  if (finished || !currentPlayer) return "";
  if (watching) return t("uno.watch.hint", { name: playerName(game, currentPlayer) });
  if (currentPlayer !== playerId) return t("uno.hint.opponent");
  if (uno.choosing) return t("uno.chooseColor");
  if (uno.drawnCard) return t("uno.hint.drawn");
  if (!state.cardHints) return t("uno.hint.play"); // not whether there is a card that fits
  return t(hand.some((card) => !cardProblem(card, game)) ? "uno.hint.play" : "uno.hint.draw");
}

/** The card that the player has laid on the table, although the server does not have it there yet. */
const laidCard = ({ uno }: GameStateShape): CardCode | null => uno.choosing ?? uno.sent?.card ?? null;

function tableSlice(game: GameStateShape, playerId: string): UnoTableSlice {
  const { pile, color, deckSize, choosing, sent, drawnCard } = game.uno;
  const laid = laidCard(game);
  return {
    deckSize,
    pile: laid ? [...pile.filter((card) => card !== laid), laid] : pile,
    color: sent?.color ?? (sent?.card ? sent.card[0] : color),
    choosing,
    canDraw: canMove(game, playerId) && !drawnCard && !choosing,
    notes: lastCardTexts(game, playerId),
  };
}

/** The last ones shown: after a move the turn is that of another player already. */
let shown: { gameId: string | null; moverId: string | null } | null = null;

/** Call once for every change of the table or the hand. */
function motion(game: GameStateShape, bottomId: string): MotionGame {
  const now = { gameId: game.gameId, moverId: game.currentPlayer };
  const { moverId } = shown?.gameId === game.gameId ? shown : now;
  shown = now;
  const find = (selector: string) => [...document.querySelectorAll<HTMLElement>(`.uno-pile .card${selector}`)];
  return {
    gameId: game.gameId,
    trumpSuit: null,
    watching: game.watching,
    bottomId,
    findCards: () => ({ table: find(":not(.card--selected)"), selected: find(".card--selected"), hidden: [], discarding: false, covered: true }),
    playedBy: () => moverId,
    selectorId: null,
    takerId: null,
  };
}

export function renderUno(): void {
  const { gameState: game, playerId } = state;
  const bottomId = bottomPlayerId(state);
  const laid = laidCard(game);
  const mine = canMove(game, playerId) && !game.uno.choosing;
  const player = game.watching ? game.players[0] : undefined;
  const watched = player ? { name: playerName(game, player.id), size: player.hand_size ?? 0 } : null;

  const table = tableSlice(game, playerId);
  // Without the hints any card can be tried. The drawn one is still shown: nothing else tells which it is
  const hints = state.cardHints || !!game.uno.drawnCard;
  const hand = {
    watched, laid, mine, hints,
    cards: game.hand.map((card) => ({ card, problem: cardProblem(card, game) })),
  };
  const useOf = (card: CardCode): CardUse => {
    if (!hints) return { playable: mine, dimmed: false, problem: null }; // playCard says what is wrong with the card
    const problem = cardProblem(card, game);
    return { playable: mine && !problem, dimmed: mine && !!problem, problem: mine && problem ? t(problem) : null };
  };
  // Both are checked: each check also remembers the slice
  const tableChanged = shouldApplySlice("table", table);
  const handChanged = shouldApplySlice("hand", hand);
  if (tableChanged || handChanged) {
    const choosing = !!document.querySelector(".uno-colors");
    const pile = { gameId: game.gameId, top: table.pile[table.pile.length - 1] ?? "", color: table.color, choosing: !!table.choosing };
    withCardMotion(motion(game, bottomId), () => {
      if (tableChanged) withPileMoments(pile, () => patchUnoTable(table));
      if (handChanged) {
        patchHand({
          watched, hand: sortUnoCards(game.hand), emptyText: t("game.handEmpty"), away: laid ? [laid] : [], createCard: createUnoCard, useOf, onPlay: playCard,
        });
      }
    });
    if (table.choosing && !choosing) document.querySelector<HTMLElement>(".uno-colors button")?.focus({ preventScroll: true });
  }
  const hud = {
    hint: hint(game, playerId), color: table.color, deckSize: table.deckSize, canDraw: table.canDraw,
    canKeep: mine && !!game.uno.drawnCard, canCancel: !!table.choosing,
  };
  if (shouldApplySlice("unoHud", hud)) patchUnoHud(hud); // after the hand, which may get the focus
  renderOpponents({ players: game.players, playerId: bottomId }, { gameId: game.gameId, deckSize: table.deckSize });
}
