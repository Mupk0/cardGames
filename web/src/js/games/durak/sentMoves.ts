// The player's moves are shown at once, before the server confirms them. A state that the server has sent before
// it got a move does not have it: without the moves that are still on their way, the card would jump back into the
// hand for a moment.

import type { CardCode } from "../../../gameTypes";
import { sendMessage } from "../../socket";
import { type GameStateShape, setGame, state } from "../../state";
import type { SentMove } from "./state";

/** The connection of the moves. Another one begins with a state that already has all the moves that arrived. */
let sentOver: WebSocket | null = null;

/** Remembers a move that has just been sent, and shows it. */
export function showMove(move: SentMove): void {
  const game = afterMove(state.gameState, move, state.playerId);
  if (!game) return;
  const earlier = sentOver === state.socket ? game.durak.sentMoves : [];
  sentOver = state.socket;
  setGame({ ...game, durak: { ...game.durak, sentMoves: [...earlier, move] } });
}

/** The server has refused something: what is on the table may be wrong, so ask for the real state. */
export function forgetSentMoves(): void {
  const { gameId, durak } = state.gameState;
  if (durak.sentMoves.length === 0) return;
  setGame({ durak: { ...durak, sentMoves: [] } });
  if (gameId) sendMessage({ type: "get_game_state", game_id: gameId });
}

/** The moves that a new state of the server may not have yet. */
export function movesOnTheWay(before: GameStateShape): SentMove[] {
  return sentOver === state.socket ? before.durak.sentMoves : [];
}

/** The state of the server together with the moves that it does not have yet. */
export function withSentMoves(game: GameStateShape, moves: readonly SentMove[], playerId: string): GameStateShape {
  // The server answers the moves in their order, so the first one without an answer is followed only by such
  const first = moves.findIndex((move) => !isConfirmed(game, move));
  const waiting = first < 0 || game.finished ? [] : moves.slice(first);
  let shown = game;
  for (const move of waiting) {
    const next = afterMove(shown, move, playerId);
    // The game has moved on, and the server is about to refuse the move
    if (!next) return { ...game, durak: { ...game.durak, sentMoves: [] } };
    shown = next;
  }
  return { ...shown, durak: { ...shown.durak, sentMoves: waiting } };
}

function isConfirmed({ hand, durak }: GameStateShape, move: SentMove): boolean {
  switch (move.type) {
    case "attack":
      return !hand.includes(move.card) || durak.pendingAttacks.includes(move.card);
    case "unselect":
      return !durak.pendingAttacks.includes(move.card) && !Object.values(durak.pendingDefence).includes(move.card);
    case "defend":
      return durak.pendingDefence[move.attackCard] === move.card || !hand.includes(move.card);
    case "endDefence":
    case "endTurn":
      return !move.cards.some((card) => hand.includes(card));
  }
}

/** The game after the move, or null if the move is impossible. */
function afterMove(game: GameStateShape, move: SentMove, playerId: string): GameStateShape | null {
  const { hand, durak } = game;
  const { tableCards, pendingAttacks, pendingDefence } = durak;
  const defenceWithout = (card: CardCode) => Object.fromEntries(Object.entries(pendingDefence).filter(([, chosen]) => chosen !== card));
  const without = (cards: readonly CardCode[]) => hand.filter((card) => !cards.includes(card));
  const attacking = durak.attackerId === playerId;
  switch (move.type) {
    case "attack":
      if (!attacking || !hand.includes(move.card)) return null;
      if (durak.phase === "attack") {
        // Selected cards stay in the hand until the end of the turn
        const selected = pendingAttacks.includes(move.card) ? pendingAttacks : [...pendingAttacks, move.card];
        return { ...game, durak: { ...durak, pendingAttacks: selected } };
      }
      // Thrown in: it goes straight to the table
      return { ...game, hand: without([move.card]), durak: { ...durak, tableCards: { ...tableCards, [move.card]: "" } } };
    case "unselect":
      return {
        ...game,
        durak: { ...durak, pendingAttacks: pendingAttacks.filter((card) => card !== move.card), pendingDefence: defenceWithout(move.card) },
      };
    case "defend":
      if (!hand.includes(move.card) || tableCards[move.attackCard] !== "") return null;
      // The card stays in the hand until the end of the turn, like the ones selected for an attack
      return { ...game, durak: { ...durak, pendingDefence: { ...defenceWithout(move.card), [move.attackCard]: move.card } } };
    case "endDefence":
      if (attacking || durak.phase !== "defend" || !move.cards.every((card) => hand.includes(card))) return null;
      return { ...game, hand: without(move.cards), durak: { ...durak, tableCards: { ...tableCards, ...pendingDefence }, pendingDefence: {} } };
    case "endTurn":
      if (!attacking || durak.phase !== "attack") return null;
      return {
        ...game,
        hand: without(move.cards),
        durak: {
          ...durak,
          tableCards: { ...tableCards, ...Object.fromEntries(move.cards.map((card) => [card, ""])) },
          pendingAttacks: [],
          phase: "defend",
        },
      };
  }
}
