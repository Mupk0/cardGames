import type { GameStateShape } from "../../state";
import { emptyPokerState, type FinishedPokerHand, type PokerMessage, type PokerState } from "./state";

const isShowdown = (hand: FinishedPokerHand) => hand.hands.length > 0;

/** The hands that have ended with this message. After a reload nothing is known about the time before, so none has. */
export function endedHands(before: PokerState, data: Pick<PokerMessage, "last_hands">): FinishedPokerHand[] {
  if (before.number === 0) return [];
  return (data.last_hands ?? []).filter((hand) => hand.number >= before.number);
}

/** Who has just checked: the turn has passed, and no chips have moved. */
function checkedBy(game: GameStateShape, before: PokerState, now: PokerState, data: PokerMessage): string | null {
  if (now.number !== before.number || now.board.length !== before.board.length) return null;
  const mover = game.currentPlayer;
  if (!mover || data.current_player === undefined || data.current_player === mover) return before.checkedBy;
  return now.stacks[mover] === before.stacks[mover] ? mover : null;
}

/** The part of Poker after a message. */
export function applyPokerState(game: GameStateShape, data: PokerMessage): PokerState {
  const sameGame = !data.game_id || data.game_id === game.gameId;
  const before = sameGame ? game.poker : emptyPokerState();
  const now: PokerState = {
    ...before,
    number: data.number ?? before.number,
    dealerId: data.dealer_id ?? before.dealerId,
    board: data.board ?? before.board,
    smallBlind: data.small_blind ?? before.smallBlind,
    bigBlind: data.big_blind ?? before.bigBlind,
    nextLevel: data.next_level ?? before.nextLevel,
    nextSmallBlind: data.next_small_blind ?? before.nextSmallBlind,
    nextBigBlind: data.next_big_blind ?? before.nextBigBlind,
    stacks: data.stacks ?? before.stacks,
    bets: data.bets ?? before.bets,
    pot: data.pot ?? before.pot,
    toCall: data.to_call ?? 0,
    raiseMin: data.raise_min ?? 0,
    raiseMax: data.raise_max ?? 0,
    moveSent: false,
  };
  now.checkedBy = checkedBy(game, before, now, data);

  const sameTurn = now.number === before.number && data.current_player === game.currentPlayer && now.raiseMin === before.raiseMin && !data.finished;
  // The state may come again in the same turn, e.g. when the opponent loses the connection
  if (!sameTurn) now.raising = null;

  const ended = game.finished ? [] : endedHands(before, data);
  const last = ended[ended.length - 1];
  if (last) now.folded = isShowdown(last) ? null : last;
  else if (!sameTurn) now.folded = null;

  if (data.finished && data.finish_reason !== "chips") return { ...now, folded: null, showdowns: [], opened: 0, settled: false };
  const showdowns = ended.filter(isShowdown);
  if (before.showdowns.length === 0 && showdowns.length > 0) {
    const [first] = showdowns;
    // Only the cards that nobody has seen yet are opened one after another
    now.opened = first.number === before.number ? before.board.length : 0;
    now.settled = now.opened === first.board.length;
  }
  now.showdowns = [...before.showdowns, ...showdowns];
  return now;
}
