// Typed access to page elements that may be missing.

/** Value of a text field, or "" if the field is not on the page. */
export function inputValue(id: string): string {
    const el = document.getElementById(id);
    return el instanceof HTMLInputElement ? el.value : "";
}

export function setText(id: string, text: string): void {
    const el = document.getElementById(id);
    if (el && el.textContent !== text) el.textContent = text; // or a screen reader would repeat it
}

/** False if nobody sees the page, or the system asks for less motion. */
export function motionAllowed(): boolean {
    return !document.hidden && !matchMedia("(prefers-reduced-motion: reduce)").matches;
}

/** Whether a list of games and the contents of one of them are next to each other. The same width as in pages.css. */
export const isWide = () => matchMedia("(min-width: 800px)").matches;

/**
 * Notes where the time and the buttons of the move are, so that a menu or a question over the table leaves them in sight:
 * at the bottom, or on the right of a phone on its side.
 */
export function measureBar(): void {
    const bar = document.querySelector(".game-section:not(.hidden, .game-over) .player-bar")?.getBoundingClientRect();
    const aside = !!bar && bar.width < innerWidth / 2;
    const style = document.documentElement?.style;
    if (!style) return; // tests have no page
    style.setProperty("--bar-right", `${bar && aside ? innerWidth - bar.left : 0}px`);
    style.setProperty("--bar-bottom", `${bar && !aside ? innerHeight - bar.top : 0}px`);
}

/** Opens or closes a modal dialog, if it is not so yet. */
export function setDialogOpen(id: string, open: boolean): void {
    const dialog = document.getElementById(id) as HTMLDialogElement | null;
    if (!dialog || !!dialog.open === open) return;
    if (!open) return dialog.close();
    measureBar();
    dialog.showModal();
}

/** Calls `onClose` when the player presses Escape, and closes the dialog by a click outside of it. */
export function bindDialog(id: string, onClose: () => void): void {
    const dialog = document.getElementById(id) as HTMLDialogElement | null;
    dialog?.addEventListener("close", () => {
        if (!dialog.open) onClose();
    });
    dialog?.addEventListener("click", (e) => {
        if (e.target === dialog) dialog.close(); // the content is inside of .dialog__body
    });
}

/** After the end of something, when the button that was pressed has disappeared. */
export function focusLobby(): void {
    const search = document.getElementById("searchBtn");
    (search?.offsetParent ? search : document.querySelector<HTMLElement>("#gameChoiceButtons button"))?.focus();
}

export function setVisible(id: string, visible: boolean): void {
    document.getElementById(id)?.classList.toggle("hidden", !visible);
}
