// Typed access to page elements that may be missing.

/** Value of a text field, or "" if the field is not on the page. */
export function inputValue(id: string): string {
    const el = document.getElementById(id);
    return el instanceof HTMLInputElement ? el.value : "";
}

export function setText(id: string, text: string): void {
    const el = document.getElementById(id);
    if (el) el.textContent = text;
}
