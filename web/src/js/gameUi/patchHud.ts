import type { GamePlayer } from "../../gameTypes";
import { t, tPhase } from "../../i18n/i18n";
import type { GameStateShape } from "../state";
import { getSuitColor, getSuitSymbol, TEXT_STYLE } from "../cards";
import { buttonStateManager } from "../loading";
import { setAvatarPlayer } from "../timers";
import { missedTurnsText } from "./missedTurns";

export interface GameHudPatchSlice {
  round: number;
  deckSize: number | undefined;
  currentPlayer: string | null;
  playerId: string;
  players: GamePlayer[];
  trumpSuit: string | null;
  phase: string;
  attackerId: string | null;
  defenderId: string | null;
  finished: boolean;
  winner: string | null;
  hasCommittedCards: boolean;
  /** Cards the player has selected for the attack */
  selectedCount: number;
  /** I have a card to add while the opponent is defending */
  hasCardToThrowIn: boolean;
  /** I am defending, and none of my cards beats anything on the table */
  hasNothingToBeatWith: boolean;
  /** Missed in a row by this player */
  missedTurns: number;
  maxMissedTurns: number;
  watching: boolean;
}

/** Result of a finished game for the player. `loserId` is the `winner` field: the server puts the loser there, empty for a draw. */
export function gameResult(loserId: string | null, playerId: string): "draw" | "lost" | "won" {
  if (!loserId) return "draw";
  return loserId === playerId ? "lost" : "won";
}

const RESULT_TEXT = {
  draw: "game.statusDraw",
  lost: "game.statusYouLost",
  won: "game.statusYouWon",
} as const;

/** Key of the text that says what is going on, or null if there is nothing to say. */
export function turnHint(
  slice: Pick<GameHudPatchSlice, "currentPlayer" | "playerId" | "phase" | "finished" | "selectedCount" | "hasCommittedCards" | "hasCardToThrowIn" | "hasNothingToBeatWith">
): string | null {
  if (slice.finished || !slice.currentPlayer || !["attack", "defend", "pickup"].includes(slice.phase)) return null;
  // Whether the opponent has anything to beat with is not known, so there is no hint for "pickup"
  const mine = slice.currentPlayer === slice.playerId;
  if (!mine && slice.phase !== "attack") {
    return slice.hasCardToThrowIn ? "game.hint.opponent.defendThrowIn" : "game.hint.opponent.defend";
  }
  if (!mine) return slice.hasCommittedCards ? "game.hint.opponent.throwIn" : "game.hint.opponent.attack";
  if (slice.phase === "attack" && slice.selectedCount > 0) return "game.hint.attackMore";
  if (slice.phase === "attack" && slice.hasCommittedCards) return "game.hint.throwIn";
  if (slice.hasNothingToBeatWith) return "game.hint.pickup";
  return `game.hint.${slice.phase}`;
}

/** For a watcher: who is to move and what they do. */
function watchHint(slice: GameHudPatchSlice, nameOf: (id: string) => string): string {
  if (slice.finished || !slice.currentPlayer) return "";
  const action = slice.phase !== "attack" ? "defend" : slice.hasCommittedCards ? "throwIn" : "attack";
  return t(`watch.hint.${action}`, { name: nameOf(slice.currentPlayer) });
}

/** Patch round, deck, roles, phase, trump, pick-up affordance, and win/loss status from a state slice. */
export function patchGameHudFromSlice(slice: GameHudPatchSlice): void {
  const roundEl = document.getElementById("round");
  if (roundEl) {
    roundEl.textContent = t("game.round", { n: slice.round + 1 });
  }

  const deckSizeEl = document.getElementById("deckSize");
  if (deckSizeEl) {
    if (slice.deckSize !== undefined) {
      deckSizeEl.textContent = t("game.deckCards", { n: slice.deckSize });
    } else {
      deckSizeEl.textContent = "-";
    }
  }

  const nameOf = (id: string) => slice.players.find((p) => p.id === id)?.username || id;
  const bottomId = slice.watching ? (slice.players[0]?.id ?? "") : slice.playerId;
  const currentPlayerEl = document.getElementById("currentPlayer");
  if (currentPlayerEl) {
    if (slice.watching) {
      currentPlayerEl.textContent = nameOf(bottomId);
    } else if (slice.currentPlayer === slice.playerId) {
      currentPlayerEl.textContent = t("game.currentPlayerYou");
    } else {
      currentPlayerEl.textContent = slice.currentPlayer
        ? t("game.turnOf", { name: nameOf(slice.currentPlayer) })
        : t("game.waiting");
    }
  }
  const hintEl = document.getElementById("turnHint");
  if (hintEl) {
    const hint = turnHint(slice);
    hintEl.textContent = slice.watching ? watchHint(slice, nameOf) : hint ? t(hint) : "";
  }
  const missedEl = document.getElementById("missedTurns");
  if (missedEl) missedEl.textContent = slice.finished ? "" : slice.watching ? t("watch.badge") : missedTurnsText(slice.missedTurns, slice.maxMissedTurns);
  const myAvatar = document.getElementById("myAvatar");
  if (myAvatar) {
    setAvatarPlayer(myAvatar, bottomId, nameOf(bottomId));
  }

  const trumpSuitEl = document.getElementById("trumpSuit");
  if (trumpSuitEl) {
    if (slice.trumpSuit) {
      const suitSymbol = getSuitSymbol(slice.trumpSuit) + TEXT_STYLE;
      const suitColor = getSuitColor(slice.trumpSuit);
      trumpSuitEl.textContent = suitSymbol;
      trumpSuitEl.className = `info-value trump-suit trump-suit--${suitColor}`;
      trumpSuitEl.setAttribute("data-suit", slice.trumpSuit);
      trumpSuitEl.setAttribute("role", "img");
      trumpSuitEl.setAttribute("aria-label", t(`card.suit.${slice.trumpSuit}`));
    } else {
      trumpSuitEl.textContent = "-";
    }
  }

  const phaseEl = document.getElementById("gamePhase");
  if (phaseEl) {
    phaseEl.className = "info-value phase-capitalize";
    if (slice.phase) {
      phaseEl.textContent = tPhase(slice.phase);
      if (slice.phase === "attack") {
        phaseEl.classList.add("phase-attack");
      } else if (slice.phase === "defend") {
        phaseEl.classList.add("phase-defend");
      } else if (slice.phase === "pickup") {
        phaseEl.classList.add("phase-pickup");
      }
    } else {
      phaseEl.textContent = "-";
    }
  }

  const attackerEl = document.getElementById("attacker");
  if (attackerEl) {
    attackerEl.className = "info-value";
    if (slice.attackerId) {
      const attacker = slice.players.find((p) => p.id === slice.attackerId);
      const attackerName = attacker
        ? attacker.username || slice.attackerId
        : slice.attackerId;
      attackerEl.textContent = slice.attackerId === slice.playerId ? t("game.you") : attackerName;
      if (slice.attackerId === slice.playerId) {
        attackerEl.classList.add("current-player");
      } else {
        attackerEl.classList.add("attacker");
      }
    } else {
      attackerEl.textContent = "-";
    }
  }

  const defenderEl = document.getElementById("defender");
  if (defenderEl) {
    defenderEl.className = "info-value";
    if (slice.defenderId) {
      const defender = slice.players.find((p) => p.id === slice.defenderId);
      const defenderName = defender
        ? defender.username || slice.defenderId
        : slice.defenderId;
      defenderEl.textContent = slice.defenderId === slice.playerId ? t("game.you") : defenderName;
      if (slice.defenderId === slice.playerId) {
        defenderEl.classList.add("current-player");
      } else {
        defenderEl.classList.add("defender");
      }
    } else {
      defenderEl.textContent = "-";
    }
  }

  const pickUpBtn = document.getElementById("pickUpBtn");
  const isDefender = slice.defenderId === slice.playerId;
  // In the attack phase all the cards on the table are beaten: there is nothing to pick up
  const canPickUp = isDefender && slice.hasCommittedCards && slice.phase !== "attack" && !slice.finished;
  pickUpBtn?.classList.toggle("hidden", !canPickUp);
  patchEndTurnButton(slice);

  const statusEl = document.getElementById("gameStatus");
  const giveUpBtn = document.querySelector<HTMLButtonElement>("#giveUpBtn");
  if (statusEl) {
    statusEl.className = "info-value";
    if (slice.finished && slice.watching) {
      statusEl.textContent = t("watch.over");
    } else if (slice.finished) {
      const result = gameResult(slice.winner, slice.playerId);
      statusEl.textContent = t(RESULT_TEXT[result]);
      statusEl.classList.add(`status-${result}`);
      if (giveUpBtn) {
        giveUpBtn.disabled = true;
      }
    } else {
      statusEl.textContent = t("game.statusInProgress");
      statusEl.classList.add("status-progress");
      if (giveUpBtn) {
        giveUpBtn.disabled = false;
      }
    }
  }
}

/** The attacker plays the selected cards, or ends the round when everything on the table is beaten. */
function patchEndTurnButton(slice: GameHudPatchSlice): void {
  const button = document.getElementById("endTurnBtn");
  if (!button) return;
  const myAttack =
    slice.phase === "attack" && slice.attackerId === slice.playerId && slice.currentPlayer === slice.playerId;
  const visible = myAttack && !slice.finished && (slice.selectedCount > 0 || slice.hasCommittedCards);
  button.classList.toggle("hidden", !visible);
  const label = slice.selectedCount > 0 ? "game.endTurnBtn" : "game.beatenBtn";
  if (visible && button.dataset.i18n !== label) {
    buttonStateManager.reset("endTurnBtn"); // or it would bring the old label back
    button.dataset.i18n = label;
    button.textContent = t(label);
  }
}

/** Build HUD slice from full game state + layout flags. */
export function hudSliceFromGameState(
  gameState: GameStateShape,
  playerId: string,
  hasCommittedCards: boolean,
  hasCardToThrowIn: boolean,
  hasNothingToBeatWith: boolean
): GameHudPatchSlice {
  return {
    round: gameState.round,
    deckSize: gameState.deckSize,
    currentPlayer: gameState.currentPlayer,
    playerId,
    players: gameState.players,
    trumpSuit: gameState.trumpSuit,
    phase: gameState.phase,
    attackerId: gameState.attackerId,
    defenderId: gameState.defenderId,
    finished: gameState.finished,
    winner: gameState.winner,
    hasCommittedCards,
    hasCardToThrowIn,
    hasNothingToBeatWith,
    missedTurns: gameState.missedTurns,
    maxMissedTurns: gameState.maxMissedTurns,
    watching: gameState.watching,
    selectedCount: gameState.pendingAttacks?.length ?? 0,
  };
}
