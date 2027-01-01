// Runs before the page is drawn, or a player who is signed in would see the sign-in form for a moment. The rest is in
// src/main.ts.
// A separate file: the Content Security Policy forbids scripts inside the page.
if (localStorage.getItem("playerId") && localStorage.getItem("username")) document.documentElement.dataset.entering = "";
