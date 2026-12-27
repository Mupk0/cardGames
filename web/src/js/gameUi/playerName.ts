import { t } from "../../i18n/i18n";
import type { GameStateShape } from "../state";

export function playerName(game: GameStateShape, id: string | null): string {
  return game.players.find((p) => p.id === id)?.username || t("unknownPlayer");
}
