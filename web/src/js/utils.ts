// Utility functions module

/** Pure: next log panel HTML after appending one line (used by `log` and unit tests). */
export function appendLogLineHtml(
    previousHtml: string,
    msg: string,
    time: Date | string
): string {
    const timeLabel = typeof time === "string" ? time : time.toLocaleTimeString();
    return `${previousHtml}[${timeLabel}] ${msg}<br>`;
}

export function log(msg: string): void {
    const logDiv = document.getElementById("log");
    if (!logDiv) return;
    logDiv.innerHTML = appendLogLineHtml(logDiv.innerHTML, msg, new Date());
    // Auto-scroll disabled - user can manually scroll to view new messages
    // logDiv.scrollTop = logDiv.scrollHeight;
}

