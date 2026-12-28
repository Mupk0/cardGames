// A game with a friend: one player sends a link, the other one opens it.

import type { Incoming } from "../gameTypes";
import { t } from "../i18n/i18n";
import { CLIENT_MESSAGE_TYPES, type InviteMessage } from "../wsproto/messages.gen";
import { chosenModule, modules } from "./games";
import { focusLobby } from "./dom";
import { dismissGameResult } from "./gameUi/gameResult";
import { showError, showInfo, showSuccess, showWarning } from "./notifications";
import { sendMessage } from "./socket";
import { batch, setState, state } from "./state";
import { connectWebSocket } from "./websocket";

const CODE = /^[\w-]{1,64}$/;

function codeInAddress(): string {
  const code = new URLSearchParams(location.search).get("invite") ?? "";
  return CODE.test(code) ? code : "";
}

export function inviteLink(code: string): string {
  return `${location.origin}${location.pathname}?invite=${code}`;
}

/** The connection on which the server has last been asked about the invite. */
let askedSocket: WebSocket | null = null;
/** The player has just asked for a link. */
let requested = false;

/**
 * Notes the invite in the address of the page. It stays there until the server answers: a reload is harmless.
 * The server is asked when the player has signed in, see continueInvite.
 */
export function readInviteLink(): void {
  setState({ openedInvite: codeInAddress() });
}

/** Called on every connection when it is known that there is no active game. */
export function continueInvite(): void {
  if ((state.openedInvite || state.invite) && askedSocket !== state.socket) sendInviteRequest();
}

function sendInviteRequest(): void {
  const code = state.openedInvite || (state.invite && !state.invite.host ? state.invite.code : "");
  const sent = code
    ? sendMessage({ type: CLIENT_MESSAGE_TYPES.ACCEPT_INVITE, code })
    : sendMessage({ type: CLIENT_MESSAGE_TYPES.CREATE_INVITE, kind: state.invite?.kind ?? chosenModule().kind });
  if (sent) askedSocket = state.socket;
}

export function createInvite(): void {
  if (sendMessage({ type: CLIENT_MESSAGE_TYPES.CREATE_INVITE, kind: chosenModule().kind })) {
    requested = true;
    askedSocket = state.socket;
    return;
  }
  showWarning(t("invite.offline"));
  void connectWebSocket();
}

export function handleInvite(data: Incoming<InviteMessage>): void {
  const code = data.code ?? "";
  const host = data.host === true;
  if (host && state.invite?.host && state.invite.code !== code) {
    showWarning(t("invite.linkChanged"), 8000); // the old one has expired meanwhile
  }
  batch(() => {
    forgetLink();
    dismissGameResult();
    setState({ invite: { code, host, kind: data.kind || "durak" }, isSearchingForGame: false, rematch: null });
  });
  if (requested) document.getElementById("copyInviteBtn")?.focus();
  requested = false;
}

/** The host has cancelled the invite, or its time is over. */
export function handleInviteClosed(): void {
  if (!state.invite) return;
  setState({ invite: null });
  showInfo(t("invite.closed"), 6000);
}

export function cancelInvite(): void {
  sendMessage({ type: CLIENT_MESSAGE_TYPES.CANCEL_INVITE });
  setState({ invite: null });
  focusLobby();
}

/** The invite has led to a game or to nothing. The server is not told about it. */
export function endInvite(): void {
  batch(() => {
    forgetLink();
    setState({ invite: null });
  });
}

function forgetLink(): void {
  if (!state.openedInvite) return;
  setState({ openedInvite: "" });
  if (codeInAddress()) history.replaceState(null, "", location.pathname);
}

export async function copyInvite(): Promise<void> {
  if (!state.invite) return;
  try {
    await navigator.clipboard.writeText(inviteLink(state.invite.code));
    showSuccess(t("invite.copied"));
  } catch {
    // Not allowed, or the page is not served over HTTPS
    (document.getElementById("inviteLink") as HTMLInputElement | null)?.select();
    showError(t("invite.copyFailed"));
  }
}

export function canShare(): boolean {
  return typeof navigator.share === "function";
}

export async function shareInvite(): Promise<void> {
  const { invite } = state;
  if (!invite) return;
  const { shareText } = modules.find((m) => m.kind === invite.kind) ?? chosenModule();
  try {
    await navigator.share({ text: t(shareText), url: inviteLink(invite.code) });
  } catch {
    // The player has closed the menu
  }
}
