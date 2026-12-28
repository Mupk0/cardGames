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

/** Opens or closes a modal dialog, if it is not so yet. */
export function setDialogOpen(id: string, open: boolean): void {
    const dialog = document.getElementById(id) as HTMLDialogElement | null;
    if (!dialog || !!dialog.open === open) return;
    if (open) dialog.showModal();
    else dialog.close();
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
