import { t } from "../../../i18n/i18n";
import { type MotionGame, withCardMotion } from "../../gameUi/cardMotion";
import { patchHand } from "../../gameUi/patchHand";
import { renderOpponents } from "../../gameUi/patchOpponents";
import { playerName } from "../../gameUi/playerName";
import { shouldApplySlice } from "../../gameUi/sliceCache";
import { type GameStateShape, state } from "../../state";
import { patchTwentyOneHud, type TwentyOneHudSlice } from "./hud";
import { dealerText, dealTitle, describeHand, isTie } from "./news";
import { patchTwentyOneTable, type TwentyOneTableSlice } from "./table";

const DECK = 36;

/** Every deal has a full deck, so what is not in the hands is in the deck. */
function deckSize({ players }: GameStateShape): number {
  return players.reduce((left, p) => left - (p.hand_size ?? 0), DECK);
}

function hudSlice(gs: GameStateShape, playerId: string): TwentyOneHudSlice {
  const { points, deal, dealerId } = gs.twentyOne;
  return {
    hand: gs.hand,
    points,
    deal,
    myTurn: !gs.finished && gs.currentPlayer === playerId,
    dealer: dealerId === playerId ? t("game.you") : playerName(gs, dealerId),
  };
}

function tableSlice(gs: GameStateShape, playerId: string): TwentyOneTableSlice {
  const { won, deal, dealsToWin, shownDeal } = gs.twentyOne;
  const opponentId = gs.players.find((p) => p.id !== playerId)?.id ?? null;
  // The opponent is at the top of the screen
  const hands = [...(shownDeal?.hands ?? [])].sort((a, b) => Number(a.player_id === playerId) - Number(b.player_id === playerId));
  return {
    deckSize: gs.finished ? 0 : deckSize(gs),
    me: { name: t("game.you"), won: won[playerId] ?? 0 },
    opponent: { name: playerName(gs, opponentId), won: won[opponentId ?? ""] ?? 0 },
    notes: [t("twentyOne.dealOf", { n: deal, max: dealsToWin }), ...(gs.finished ? [] : [dealerText(gs, playerId)])],
    finished: shownDeal && {
      number: deal,
      won: shownDeal.winner_id === playerId,
      title: dealTitle(shownDeal, gs, playerId),
      tie: isTie(shownDeal),
      hands: hands.map((hand) => ({ ...describeHand(hand, gs, playerId), cards: hand.cards })),
    },
  };
}

/** Cards only go from the deck to the hands: none of them is played. */
function motion({ gameId }: GameStateShape, playerId: string): MotionGame {
  return {
    gameId,
    trumpSuit: null,
    watching: false,
    bottomId: playerId,
    findCards: () => ({ table: [], selected: [], hidden: [], discarding: false }),
    playedBy: () => null,
    selectorId: null,
    takerId: null,
  };
}

export function renderTwentyOne(): void {
  const gs = state.gameState;
  const { playerId } = state;

  const hud = hudSlice(gs, playerId);
  const table = tableSlice(gs, playerId);
  // Both are checked: each check also remembers the slice
  const tableChanged = shouldApplySlice("table", table);
  const handChanged = shouldApplySlice("hand", { deal: gs.twentyOne.deal, hand: gs.hand });
  if (tableChanged || handChanged) {
    withCardMotion(motion(gs, playerId), () => {
      if (tableChanged) patchTwentyOneTable(table);
      if (!handChanged) return;
      patchHand({
        watched: null,
        hand: gs.hand,
        away: [],
        trumpSuit: null,
        useOf: () => ({ playable: false, dimmed: false, problem: null }),
        onPlay: () => {},
      });
    });
  }
  if (shouldApplySlice("twentyOneHud", hud)) patchTwentyOneHud(hud); // after the hand, which may get the focus
  renderOpponents({ players: gs.players, playerId }, { gameId: gs.gameId, deckSize: table.deckSize });
}
