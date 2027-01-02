import { t } from "../../../i18n/i18n";
import { createCardElement, sortCards } from "../../cards";
import { type MotionGame, withCardMotion } from "../../gameUi/cardMotion";
import { patchHand } from "../../gameUi/patchHand";
import { renderOpponents } from "../../gameUi/patchOpponents";
import { playerName } from "../../gameUi/playerName";
import { shouldApplySlice } from "../../gameUi/sliceCache";
import { bottomPlayerId, type GameStateShape, state } from "../../state";
import { patchTwentyOneHud, type TwentyOneHudSlice } from "./hud";
import { markBestHands } from "./moments";
import { dealerText, dealTitle, describeHand, isTie, stoppedText } from "./news";
import { isTwoAces } from "./points";
import { patchTwentyOneTable, type TwentyOneTableSlice } from "./table";

const DECK = 36;

/** Every deal has a full deck, so what is not in the hands is in the deck. */
function deckSize({ players }: GameStateShape): number {
  return players.reduce((left, p) => left - (p.hand_size ?? 0), DECK);
}

/** The game as it is on the screen: while a finished deal is shown, the next one is not. */
function shownGame(gs: GameStateShape, playerId: string): GameStateShape {
  const { shownDeal, dealLaid, deal, won } = gs.twentyOne;
  if (!shownDeal) return gs;
  const handOf = (id: string) => (dealLaid ? undefined : shownDeal.hands.find((hand) => hand.player_id === id));
  const winner = shownDeal.winner_id;
  return {
    ...gs,
    hand: handOf(playerId)?.cards ?? [],
    players: gs.players.map((p) => ({ ...p, hand_size: handOf(p.id)?.cards.length ?? 0 })),
    twentyOne: {
      ...gs.twentyOne,
      points: handOf(playerId)?.points ?? 0,
      dealerId: shownDeal.dealer_id,
      deal: gs.finished ? deal : deal - 1,
      won: dealLaid ? won : { ...won, [winner]: won[winner] - 1 },
      stopped: [],
    },
  };
}

function hudSlice(gs: GameStateShape, playerId: string): TwentyOneHudSlice {
  const { points, deal, dealerId, shownDeal, dealLaid } = gs.twentyOne;
  const watchHint = gs.finished || shownDeal ? "" : t("twentyOne.watch.hint", { name: playerName(gs, gs.currentPlayer) });
  return {
    watchHint: gs.watching ? watchHint : null,
    hand: gs.hand,
    points,
    deal,
    canMove: !gs.finished && !shownDeal && gs.currentPlayer === playerId,
    canGoOn: !gs.finished && !gs.watching && dealLaid,
    dealer: dealerId === playerId ? t("game.you") : playerName(gs, dealerId),
  };
}

function tableSlice(gs: GameStateShape, playerId: string, bottomId: string): TwentyOneTableSlice {
  const { points, won, deal, dealsToWin, shownDeal, dealLaid } = gs.twentyOne;
  const opponentId = gs.players.find((p) => p.id !== bottomId)?.id ?? null;
  // The opponent is at the top of the screen
  const hands = [...(shownDeal?.hands ?? [])].sort((a, b) => Number(a.player_id === bottomId) - Number(b.player_id === bottomId));
  const me = { name: gs.watching ? playerName(gs, bottomId) : t("game.you"), won: won[bottomId] ?? 0 };
  const opponent = { name: playerName(gs, opponentId), won: won[opponentId ?? ""] ?? 0 };
  const score = { me: me.name, mine: me.won, name: opponent.name, theirs: opponent.won };
  return {
    deckSize: gs.finished ? 0 : deckSize(gs),
    worth: gs.hand.length > 0 ? { label: t(isTwoAces(gs.hand) ? "twentyOne.twoAces" : "twentyOne.youHave"), total: points } : null,
    me,
    opponent,
    score: t(gs.watching ? "twentyOne.watch.score" : "twentyOne.score", score),
    notes: [t("twentyOne.dealOf", { n: deal, max: dealsToWin }), ...(gs.finished ? [] : [dealerText(gs, playerId)]), ...stoppedText(gs, playerId)],
    finished: shownDeal && dealLaid ? {
      title: `${dealTitle(shownDeal, gs, playerId)} · ${me.won} : ${opponent.won}`,
      tie: isTie(shownDeal),
      hands: hands.map((hand) => ({
        ...describeHand(hand, gs, playerId),
        playerId: hand.player_id,
        won: hand.player_id === shownDeal.winner_id,
        total: hand.points,
        cards: hand.cards,
      })),
    } : null,
  };
}

/** The game that is or was on the table: a finished one has no id, but its last cards still move. */
let lastGameId = "";

/** Every deal has a deck of its own, so for the motion of the cards it is another game. */
function motionId({ gameId, twentyOne }: GameStateShape): string {
  lastGameId = gameId ?? lastGameId;
  return `${lastGameId}:${twentyOne.deal}`;
}

/** Cards go from the deck to the hands, and from the hands to the table when the deal is over. */
function motion(gs: GameStateShape, bottomId: string): MotionGame {
  return {
    gameId: motionId(gs),
    trumpSuit: null,
    watching: gs.watching,
    bottomId,
    findCards: () => ({ table: [...document.querySelectorAll<HTMLElement>("#tableCards .deal-end .card")], selected: [], hidden: [], discarding: false }),
    playedBy: (card) => card.closest<HTMLElement>("[data-player]")?.dataset.player ?? null,
    selectorId: null,
    takerId: null,
  };
}

export function renderTwentyOne(): void {
  const { playerId } = state;
  const gs = shownGame(state.gameState, playerId);
  const bottomId = bottomPlayerId(state);
  const player = gs.watching ? gs.players[0] : undefined;
  const watched = player ? { name: playerName(gs, player.id), size: player.hand_size ?? 0 } : null;

  const hud = hudSlice(gs, playerId);
  const table = tableSlice(gs, playerId, bottomId);
  // Both are checked: each check also remembers the slice
  const tableChanged = shouldApplySlice("table", table);
  const handChanged = shouldApplySlice("hand", { deal: gs.twentyOne.deal, hand: gs.hand, watched });
  if (tableChanged || handChanged) {
    withCardMotion(motion(gs, bottomId), () => {
      if (tableChanged) patchTwentyOneTable(table);
      if (!handChanged) return;
      patchHand({
        watched,
        hand: sortCards(gs.hand, null),
        away: [],
        createCard: (card) => createCardElement(card),
        useOf: () => ({ playable: false, dimmed: false, problem: null }),
        onPlay: () => {},
      });
    });
  }
  // The cards of the opponent are known only when they lie on the table
  const laid = table.finished?.hands.map(({ playerId: id, cards, total }) => ({ playerId: id, cards, points: total, selector: `.deal-end__hand[data-player="${CSS.escape(id)}"] .deal-end__total` }));
  markBestHands(motionId(gs), laid ?? [{ playerId, cards: gs.hand, points: gs.twentyOne.points, selector: ".hand-worth__total" }]);
  if (shouldApplySlice("twentyOneHud", hud)) patchTwentyOneHud(hud); // after the hand, which may get the focus
  renderOpponents({ players: gs.players, playerId: bottomId }, { gameId: motionId(gs), deckSize: table.deckSize });
}
