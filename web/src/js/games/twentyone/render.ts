import { t } from "../../../i18n/i18n";
import { type MotionGame, withCardMotion } from "../../gameUi/cardMotion";
import { patchHand } from "../../gameUi/patchHand";
import { renderOpponents } from "../../gameUi/patchOpponents";
import { playerName } from "../../gameUi/playerName";
import { shouldApplySlice } from "../../gameUi/sliceCache";
import { bottomPlayerId, type GameStateShape, state } from "../../state";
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
  const watchHint = gs.finished ? "" : t("twentyOne.watch.hint", { name: playerName(gs, gs.currentPlayer) });
  return {
    watchHint: gs.watching ? watchHint : null,
    hand: gs.hand,
    points,
    deal,
    myTurn: !gs.finished && gs.currentPlayer === playerId,
    dealer: dealerId === playerId ? t("game.you") : playerName(gs, dealerId),
  };
}

function tableSlice(gs: GameStateShape, playerId: string, bottomId: string): TwentyOneTableSlice {
  const { won, deal, dealsToWin, shownDeal } = gs.twentyOne;
  const opponentId = gs.players.find((p) => p.id !== bottomId)?.id ?? null;
  // The opponent is at the top of the screen
  const hands = [...(shownDeal?.hands ?? [])].sort((a, b) => Number(a.player_id === bottomId) - Number(b.player_id === bottomId));
  const me = { name: gs.watching ? playerName(gs, bottomId) : t("game.you"), won: won[bottomId] ?? 0 };
  const opponent = { name: playerName(gs, opponentId), won: won[opponentId ?? ""] ?? 0 };
  const score = { me: me.name, mine: me.won, name: opponent.name, theirs: opponent.won };
  return {
    deckSize: gs.finished ? 0 : deckSize(gs),
    me,
    opponent,
    score: t(gs.watching ? "twentyOne.watch.score" : "twentyOne.score", score),
    notes: [t("twentyOne.dealOf", { n: deal, max: dealsToWin }), ...(gs.finished ? [] : [dealerText(gs, playerId)])],
    finished: shownDeal && {
      number: deal,
      won: gs.watching || shownDeal.winner_id === playerId,
      title: dealTitle(shownDeal, gs, playerId),
      tie: isTie(shownDeal),
      hands: hands.map((hand) => ({ ...describeHand(hand, gs, playerId), cards: hand.cards })),
    },
  };
}

/** Cards only go from the deck to the hands: none of them is played. */
function motion({ gameId, watching }: GameStateShape, bottomId: string): MotionGame {
  return {
    gameId,
    trumpSuit: null,
    watching,
    bottomId,
    findCards: () => ({ table: [], selected: [], hidden: [], discarding: false }),
    playedBy: () => null,
    selectorId: null,
    takerId: null,
  };
}

export function renderTwentyOne(): void {
  const gs = state.gameState;
  const { playerId } = state;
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
        hand: gs.hand,
        away: [],
        trumpSuit: null,
        useOf: () => ({ playable: false, dimmed: false, problem: null }),
        onPlay: () => {},
      });
    });
  }
  if (shouldApplySlice("twentyOneHud", hud)) patchTwentyOneHud(hud); // after the hand, which may get the focus
  renderOpponents({ players: gs.players, playerId: bottomId }, { gameId: gs.gameId, deckSize: table.deckSize });
}
