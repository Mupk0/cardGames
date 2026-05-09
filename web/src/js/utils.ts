// Utility functions module

export function log(msg: string): void {
    const logDiv = document.getElementById("log");
    if (!logDiv) return;
    const time = new Date().toLocaleTimeString();
    logDiv.innerHTML += `[${time}] ${msg}<br>`;
    // Auto-scroll disabled - user can manually scroll to view new messages
    // logDiv.scrollTop = logDiv.scrollHeight;
}

