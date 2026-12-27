// Sends unexpected client errors to our own server, which writes them to its log.
// Privacy: no account, page address or full User-Agent, and personal data is removed from the texts.

import { apiUrl } from "../env";

const MAX_REPORTS_PER_PAGE = 5;
const MAX_MESSAGE = 300;
const MAX_STACK = 3000;

const sent = new Set<string>();
let disabled = false;

/** Removes everything that may identify a person or give access to an account. */
export function redact(text: string): string {
    return text
        .replace(/\beyJ[\w-]+\.[\w-]+\.[\w-]+/g, "<token>")
        .replace(/[^\s@"'<>()]+@[^\s@"'<>()]+\.[a-z]{2,}/gi, "<email>")
        .replace(/\b[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}\b/gi, "<id>")
        .replace(/\b(?:https?|wss?):\/\/[^\s/?#)]+/gi, "") // leaves the path, e.g. /assets/index.js:1:2
        .replace(/[?#][^\s:)]*/g, "")
        .replace(/"[^"\n]*("|$)/gm, '"…"'); // JSON.parse quotes the data it could not read
}

function browserName(): string {
    const ua = navigator.userAgent ?? "";
    const match = /(Firefox|FxiOS|Edg|OPR)\/(\d+)/.exec(ua) ?? /(Chrome|CriOS)\/(\d+)/.exec(ua) ?? /(Version)\/(\d+)/.exec(ua);
    return match ? `${match[1] === "Version" ? "Safari" : match[1]} ${match[2]}` : "other";
}

function userOptedOut(): boolean {
    const nav = navigator as Navigator & { globalPrivacyControl?: boolean };
    return nav.globalPrivacyControl === true || nav.doNotTrack === "1";
}

/** Reports an error once per page load. Never throws and never tells the user about its own failures. */
export function reportClientError(category: string, error: { message: string; stack?: string }): void {
    const rawStack = error.stack ?? "";
    // Errors of browser extensions and of scripts from other sites are not ours
    if (disabled || userOptedOut() || rawStack.includes("-extension://") || error.message === "Script error.") {
        return;
    }
    // Chrome repeats the message at the beginning of the stack
    const message = redact(error.message).slice(0, MAX_MESSAGE);
    const stack = redact(rawStack).slice(0, MAX_STACK);
    const key = `${message}\n${stack}`;
    if (sent.has(key) || sent.size >= MAX_REPORTS_PER_PAGE) {
        return;
    }
    sent.add(key);
    fetch(apiUrl("/api/client-errors"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        credentials: "omit", // the report must not be linked to the account
        keepalive: true,
        body: JSON.stringify({ category, message, stack, browser: browserName() }),
    }).then(
        (response) => {
            disabled ||= response.status === 404; // reports are turned off on the server
        },
        () => undefined
    );
}
