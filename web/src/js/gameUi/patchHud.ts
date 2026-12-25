import type { GamePlayer } from "../../gameTypes";
import { t, tPhase } from "../../i18n/i18n";
import type { GameStateShape } from "../state";
import { getSuitColor, getSuitSymbol } from "../cards";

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

  const currentPlayerEl = document.getElementById("currentPlayer");
  if (currentPlayerEl) {
    const isYouCurrent = slice.currentPlayer === slice.playerId;
    currentPlayerEl.className = `info-value current-player-label ${isYouCurrent ? "current-player-label--self" : "current-player-label--other"}`;
    if (isYouCurrent) {
      currentPlayerEl.textContent = t("game.currentPlayerYou");
    } else {
      const currentPlayer = slice.players.find((p) => p.id === slice.currentPlayer);
      const displayName = currentPlayer
        ? currentPlayer.username || slice.currentPlayer
        : slice.currentPlayer;
      currentPlayerEl.textContent = displayName || t("game.waiting");
    }
  }

  const trumpSuitEl = document.getElementById("trumpSuit");
  if (trumpSuitEl) {
    if (slice.trumpSuit) {
      const suitSymbol = getSuitSymbol(slice.trumpSuit);
      const suitColor = getSuitColor(slice.trumpSuit);
      trumpSuitEl.textContent = suitSymbol;
      trumpSuitEl.className = `info-value trump-suit trump-suit--${suitColor}`;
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
  const pickUpHint = document.getElementById("pickUpHint");
  const isDefender = slice.defenderId === slice.playerId;
  const showPickUp = isDefender && slice.hasCommittedCards && !slice.finished;

  if (pickUpBtn && pickUpHint && showPickUp) {
    pickUpBtn.classList.remove("hidden");
    pickUpHint.classList.remove("hidden");
    if (slice.phase === "pickup") {
      pickUpHint.textContent = t("game.pickUpHintPickup");
    } else {
      pickUpHint.textContent = t("game.pickUpHintDefend");
    }
  } else if (pickUpBtn && pickUpHint) {
    pickUpBtn.classList.add("hidden");
    pickUpHint.classList.add("hidden");
  }

  const statusEl = document.getElementById("gameStatus");
  const giveUpBtn = document.querySelector<HTMLButtonElement>("#giveUpBtn");
  if (statusEl) {
    statusEl.className = "info-value";
    if (slice.finished) {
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

/** Build HUD slice from full game state + layout flags. */
export function hudSliceFromGameState(
  gameState: GameStateShape,
  playerId: string,
  hasCommittedCards: boolean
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
  };
}
