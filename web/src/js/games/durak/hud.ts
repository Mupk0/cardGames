import type { GamePlayer } from "../../../gameTypes";
import { cardCount, t, tPhase } from "../../../i18n/i18n";
import { getSuitColor, getSuitSymbol, TEXT_STYLE } from "../../cards";
import { buttonStateManager } from "../../loading";

export interface DurakHudSlice {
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
  hasCommittedCards: boolean;
  /** Cards the player has selected for the attack */
  selectedCount: number;
  /** I have a card to add while the opponent is defending */
  hasCardToThrowIn: boolean;
  /** I am defending, and none of my cards beats anything on the table */
  hasNothingToBeatWith: boolean;
  /** I am defending, and there is a card for everything on the table: the turn can be ended */
  defenceReady: boolean;
  watching: boolean;
}

/** Key of the text that says what is going on, or null if there is nothing to say. */
export function turnHint(
  slice: Pick<DurakHudSlice, "currentPlayer" | "playerId" | "phase" | "finished" | "selectedCount" | "hasCommittedCards" | "hasCardToThrowIn" | "hasNothingToBeatWith" | "defenceReady">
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
  if (slice.defenceReady) return "game.hint.defenceReady";
  if (slice.hasNothingToBeatWith) return "game.hint.pickup";
  return `game.hint.${slice.phase}`;
}

/** For a watcher: who is to move and what they do. */
function watchHint(slice: DurakHudSlice, nameOf: (id: string) => string): string {
  if (slice.finished || !slice.currentPlayer) return "";
  const action = slice.phase !== "attack" ? "defend" : slice.hasCommittedCards ? "throwIn" : "attack";
  return t(`watch.hint.${action}`, { name: nameOf(slice.currentPlayer) });
}

/** The hint, the information about the round, and the buttons of the moves. */
export function patchDurakHud(slice: DurakHudSlice): void {
  const roundEl = document.getElementById("round");
  if (roundEl) {
    roundEl.textContent = t("game.round", { n: slice.round + 1 });
  }

  const deckSizeEl = document.getElementById("deckSize");
  if (deckSizeEl) {
    if (slice.deckSize !== undefined) {
      deckSizeEl.textContent = cardCount(slice.deckSize);
    } else {
      deckSizeEl.textContent = "-";
    }
  }

  const nameOf = (id: string) => slice.players.find((p) => p.id === id)?.username || id;
  const hintEl = document.getElementById("turnHint");
  if (hintEl) {
    const hint = turnHint(slice);
    hintEl.textContent = slice.watching ? watchHint(slice, nameOf) : hint ? t(hint) : "";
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
  // In the attack phase all the cards on the table are beaten: there is nothing to pick up. When the defence is
  // ready, there is one button for it: whoever wants the cards after all takes one of theirs back first
  const canPickUp = isDefender && slice.hasCommittedCards && slice.phase !== "attack" && !slice.finished && !slice.defenceReady;
  pickUpBtn?.classList.toggle("hidden", !canPickUp);
  patchEndTurnButton(slice);
}

/**
 * The attacker plays the selected cards, or ends the round when everything on the table is beaten. The defender
 * beats the attack with the chosen cards.
 */
function patchEndTurnButton(slice: DurakHudSlice): void {
  const button = document.getElementById("endTurnBtn");
  if (!button) return;
  const myAttack =
    slice.phase === "attack" && slice.attackerId === slice.playerId && slice.currentPlayer === slice.playerId;
  const visible = !slice.finished && (slice.defenceReady || (myAttack && (slice.selectedCount > 0 || slice.hasCommittedCards)));
  button.classList.toggle("hidden", !visible);
  const label = slice.defenceReady ? "game.endDefenceBtn" : slice.selectedCount > 0 ? "game.endTurnBtn" : "game.beatenBtn";
  if (visible && button.dataset.i18n !== label) {
    buttonStateManager.reset("endTurnBtn"); // or it would bring the old label back
    button.dataset.i18n = label;
    button.textContent = t(label);
  }
}
