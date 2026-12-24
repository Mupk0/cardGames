// Utility functions module

/** Adds a line to the log panel. The message is shown as plain text: it may contain names of other players. */
export function log(msg: string): void {
    const logDiv = document.getElementById("log");
    if (!logDiv) return;
    const line = document.createElement("div");
    line.textContent = `[${new Date().toLocaleTimeString()}] ${msg}`;
    logDiv.append(line);
    // Auto-scroll disabled - user can manually scroll to view new messages
    // logDiv.scrollTop = logDiv.scrollHeight;
}
