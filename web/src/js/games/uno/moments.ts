// The moments of Uno: a black card changes the colour of the table, and "+4" shakes it.

import type { CardCode } from "../../../gameTypes";
import { atMoment, floodTable, LANDING_MS, shakeTable } from "../../gameUi/moments";
import { isBlack, parseUnoCard } from "./rules";

interface Pile { gameId: string | null; top: CardCode; color: string }

/** What a new card on the pile does to the table. */
export function pileMoments(before: Pile, after: Pile): { flood: boolean; shake: boolean } {
  const played = (before.gameId === after.gameId || after.gameId === null) && !!before.top && before.top !== after.top && isBlack(after.top);
  return { flood: played && !!after.color, shake: played && parseUnoCard(after.top).value === "F" };
}

let shown: Pile = { gameId: null, top: "", color: "" };

const tableColor = () => getComputedStyle(document.getElementById("gameSection")!).getPropertyValue("--table");

/** Call around the rebuilding of the table. While the player chooses a color, the card has not been played yet. */
export function withPileMoments(after: Pile & { choosing: boolean }, rebuild: () => void): void {
  if (after.choosing) return rebuild();
  const { flood, shake } = pileMoments(shown, after);
  // The player's own card lies there already, while that of the opponent is on its way
  const delay = document.querySelector(".uno-colors") ? 0 : LANDING_MS;
  shown = { gameId: after.gameId, top: after.top, color: after.color };
  const from = flood ? tableColor() : "";
  rebuild();
  if (flood) floodTable(from, tableColor(), document.querySelector(".uno-pile .card:last-child"), delay);
  if (shake) atMoment(delay, shakeTable);
}
