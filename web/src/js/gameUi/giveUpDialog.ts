// Giving up ends the game at once, so it has to be confirmed.

function dialog(): HTMLDialogElement | null {
  return document.getElementById("giveUpDialog") as HTMLDialogElement | null;
}

export function openGiveUpDialog(): void {
  const el = dialog();
  if (el && !el.open) el.showModal();
}

export function closeGiveUpDialog(): void {
  dialog()?.close();
}
