// The poster next to the forms of a visitor: every form has its figure, title and colour.

import { t } from "../i18n/i18n";
import { aceSign, envelope, figure } from "./cardArt";
import { setText } from "./dom";
import { state } from "./state";
import type { AuthForm } from "./ui";

interface Poster {
  /** The game whose colour it has */
  kind: string;
  /** The key of the title; the first page has its title in the panel */
  title?: string;
  art: () => string;
}

const four = () =>
  [["durak", figure("K")], ["twenty_one", figure("Q")], ["uno", figure("J")], ["poker", aceSign("S")]]
    .map(([kind, art]) => `<div data-kind="${kind}">${art}</div>`)
    .join("");

const POSTERS: Record<AuthForm | "invited" | "sent", Poster> = {
  start: { kind: "", art: four },
  invited: { kind: "durak", title: "invite.title", art: () => figure("J") + figure("Q") },
  login: { kind: "durak", title: "auth.loginHeading", art: () => figure("K") },
  register: { kind: "twenty_one", title: "auth.registerHeading", art: () => figure("Q") },
  forgot: { kind: "uno", title: "auth.forgotLink", art: () => figure("J") },
  sent: { kind: "uno", title: "auth.sentTitle", art: envelope },
  reset: { kind: "poker", title: "auth.newPasswordLabel", art: () => aceSign("S") },
};

let form: AuthForm = "start";
let letterSent = false;
let drawn = "";

/** `sent`: the letter with a link for a new password is on its way. */
export function chooseAuthPoster(next: AuthForm, sent = false): void {
  form = next;
  letterSent = sent;
  renderAuthPoster();
}

/** Also called when the language changes. */
export function renderAuthPoster(): void {
  const name = letterSent ? "sent" : form === "start" && state.openedInvite ? "invited" : form;
  const { kind, title, art } = POSTERS[name];
  setText("authTitle", title ? t(title) : "");
  const back = form === "forgot" || form === "reset" ? "auth.backToLogin" : "guest.start";
  const button = document.getElementById("authBackBtn");
  button?.setAttribute("aria-label", t(back));
  button?.setAttribute("title", t(back));
  const box = document.getElementById("authArt");
  const poster = document.getElementById("authPoster");
  const section = document.getElementById("authSection");
  if (!box || !poster || !section || name === drawn) return;
  drawn = name;
  section.dataset.form = name;
  poster.dataset.kind = kind;
  box.innerHTML = art(); // our own, nothing from the server gets into it
}
