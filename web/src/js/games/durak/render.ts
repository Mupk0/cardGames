import type { CardCode, GamePlayer } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import { createCardElement, sortCards } from "../../cards";
import { withCardMotion } from "../../gameUi/cardMotion";
import { type CardUse, type HandView, patchHand } from "../../gameUi/patchHand";
import { renderOpponents } from "../../gameUi/patchOpponents";
import { shouldApplySlice } from "../../gameUi/sliceCache";
import { bottomPlayerId, type GameStateShape, state } from "../../state";
import { type DurakHudSlice, patchDurakHud } from "./hud";
import { durakMotion } from "./motion";
import { markTrumpBeats } from "./moments";
import { playCard } from "./moves";
import {
  attackContext,
  attackProblem,
  canBeatAnyAttackCard,
  getPlayerTurnFlags,
  listUncoveredAttackCards,
  listUndefendedAttackCards,
  type PlayerTurnFlags,
} from "./rules";
import type { TableCards } from "./state";
import { type GameTablePatchSlice, patchGameTableFromSlice } from "./table";

/** The cards selected for the attack are on the table already, although the server counts them in the hand. */
function shownPlayers({ players, durak }: GameStateShape): GamePlayer[] {
  return players.map((p) =>
    p.id === durak.attackerId ? { ...p, hand_size: Math.max(0, (p.hand_size ?? 0) - durak.pendingAttacksCount) } : p
  );
}

function hudSlice(gs: GameStateShape, { isMyDefendTurn, canThrowIn }: PlayerTurnFlags): DurakHudSlice {
  const { round, deckSize, trumpSuit, phase, attackerId, defenderId, tableCards, pendingAttacks } = gs.durak;
  const uncovered = listUncoveredAttackCards(gs.durak);
  return {
    round, deckSize, trumpSuit, phase, attackerId, defenderId,
    currentPlayer: gs.currentPlayer,
    playerId: state.playerId,
    players: gs.players,
    finished: gs.finished,
    watching: gs.watching,
    selectedCount: pendingAttacks.length,
    // The beaten cards are only shown: the moves and the buttons depend on the real table
    hasCommittedCards: Object.keys(tableCards).length > 0,
    // Without the hints nothing tells whether a card fits
    hasCardToThrowIn: state.cardHints && canThrowIn && gs.hand.some((card) => !attackProblem(card, attackContext(gs))),
    hasNothingToBeatWith: state.cardHints && isMyDefendTurn && uncovered.length > 0 && !gs.hand.some((card) => canBeatAnyAttackCard(card, uncovered, trumpSuit)),
    defenceReady: isMyDefendTurn && uncovered.length === 0 && Object.keys(gs.durak.pendingDefence).length > 0,
  };
}

function tableSlice(gs: GameStateShape, { isMyDefendTurn }: PlayerTurnFlags): GameTablePatchSlice {
  const { durak } = gs;
  const beaten = durak.showBeatenCards ? durak.beatenCardsSnapshot : null;
  const tableCardsToRender = beaten ?? durak.tableCards;
  // The opponent's selected cards are hidden until they end the turn: only the number is known
  const hiddenPendingCount = durak.attackerId !== state.playerId ? durak.pendingAttacksCount : 0;
  return {
    tableCardsToRender,
    pendingAttacks: durak.pendingAttacks,
    pendingDefence: durak.pendingDefence,
    hiddenPendingCount,
    trumpCard: durak.trumpCard,
    trumpSuit: durak.trumpSuit,
    deckSize: durak.deckSize,
    discardSize: durak.discardSize - Object.entries(beaten ?? {}).flat().length, // these are still in sight
    defenderId: durak.defenderId,
    currentPlayer: gs.currentPlayer,
    finished: gs.finished,
    isMyDefendTurn,
    hasPendingAttacks: durak.pendingAttacks.length > 0 || hiddenPendingCount > 0,
    hasCommittedCards: Object.keys(tableCardsToRender).length > 0,
  };
}

interface HandSlice extends PlayerTurnFlags {
  hand: CardCode[];
  pendingAttacks: CardCode[];
  pendingDefence: Record<CardCode, CardCode>;
  tableCards: TableCards;
  trumpSuit: string | null;
  finished: boolean;
  defenderHandSize: number;
  cardHints: boolean;
  watched: HandView["watched"];
}

function handSlice(gs: GameStateShape, flags: PlayerTurnFlags): HandSlice {
  const { pendingAttacks, pendingDefence, tableCards, trumpSuit } = gs.durak;
  const player = gs.watching ? shownPlayers(gs)[0] : undefined;
  return {
    ...flags, pendingAttacks, pendingDefence, tableCards, trumpSuit,
    hand: gs.hand,
    finished: gs.finished,
    cardHints: state.cardHints,
    defenderHandSize: attackContext(gs).defenderHandSize,
    watched: player ? { name: player.username || player.id, size: player.hand_size ?? 0 } : null,
  };
}

function useOf(card: CardCode, slice: HandSlice): CardUse {
  const { isMyAttackTurn, isMyDefendTurn, canThrowIn, finished, cardHints } = slice;
  // playCard says what is wrong with the card
  if (!cardHints) return { playable: !finished && (isMyAttackTurn || isMyDefendTurn || canThrowIn), dimmed: false, problem: null };
  let fits = false;
  let problem: string | null = null;
  if (isMyAttackTurn || canThrowIn) {
    const reason = attackProblem(card, slice);
    fits = !reason;
    if (reason && isMyAttackTurn) problem = t(reason.key, reason.params); // throwing in is only an offer
  } else if (isMyDefendTurn) {
    const unbeaten = listUndefendedAttackCards(slice.tableCards);
    fits = unbeaten.length === 0 || canBeatAnyAttackCard(card, unbeaten, slice.trumpSuit);
    if (!fits) problem = t("hand.cannotBeatAny");
  }
  return { playable: fits && !finished, dimmed: !fits && !finished && (isMyAttackTurn || isMyDefendTurn), problem };
}

function showHand(slice: HandSlice): void {
  patchHand({
    watched: slice.watched,
    hand: sortCards(slice.hand, slice.trumpSuit),
    emptyText: t("game.handEmpty"),
    away: [...slice.pendingAttacks, ...Object.values(slice.pendingDefence)],
    createCard: (card) => createCardElement(card, slice.trumpSuit),
    useOf: (card) => useOf(card, slice),
    onPlay: (card) => void playCard(card),
  });
}

export function renderDurak(): void {
  const gs = state.gameState;
  const flags = getPlayerTurnFlags(gs, state.playerId);

  const hud = hudSlice(gs, flags);
  if (shouldApplySlice("durakHud", hud)) patchDurakHud(hud);

  const table = tableSlice(gs, flags);
  const hand = handSlice(gs, flags);
  // Both are checked: each check also remembers the slice
  const tableChanged = shouldApplySlice("table", table);
  const handChanged = shouldApplySlice("hand", hand);
  if (tableChanged || handChanged) {
    withCardMotion(durakMotion(gs), () => {
      if (tableChanged) patchGameTableFromSlice(table);
      if (handChanged) showHand(hand);
    });
  }
  const chosen = Object.fromEntries(Object.entries(table.pendingDefence).filter(([attack]) => !table.tableCardsToRender[attack]));
  markTrumpBeats(gs.gameId, { ...table.tableCardsToRender, ...chosen }, table.trumpSuit);
  renderOpponents({ players: shownPlayers(gs), playerId: bottomPlayerId(state) }, { gameId: gs.gameId, deckSize: gs.durak.deckSize });
}
