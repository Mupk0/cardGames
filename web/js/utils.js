// Utility functions module

export function log(msg) {
    const logDiv = document.getElementById("log");
    const time = new Date().toLocaleTimeString();
    logDiv.innerHTML += `[${time}] ${msg}<br>`;
    // Auto-scroll disabled - user can manually scroll to view new messages
    // logDiv.scrollTop = logDiv.scrollHeight;
}

