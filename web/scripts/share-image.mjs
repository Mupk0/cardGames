// Draws web/public/share.jpg, the picture that messengers show next to a link to the game: `make share-image`.
// It is in git, because it changes only together with the name or the look of the game.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { chromium } from "@playwright/test";

const file = (path) => fileURLToPath(new URL(`../${path}`, import.meta.url));
const icon = readFileSync(file("src/assets/icon.svg"), "utf8");

const cards = [
  ["6", "♣", "#14261e"],
  ["J", "♦", "#c22f2f"],
  ["Q", "♠", "#14261e"],
  ["A", "♥", "#c22f2f"],
];
const fan = cards.map(([rank, suit, color], i) => {
  const turn = (i - (cards.length - 1) / 2) * 13;
  return `<div class="card" style="color:${color};transform:rotate(${turn}deg)"><b>${rank}<br>${suit}</b><i>${suit}</i></div>`;
});

const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: 1200, height: 630 } });
  await page.setContent(`<style>
    body { position: relative; box-sizing: border-box; height: 630px; margin: 0; padding: 0 0 0 80px; overflow: hidden;
      display: flex; flex-direction: column; justify-content: center; color: #fff;
      font-family: "Helvetica Neue", Arial, sans-serif; background: radial-gradient(circle at 75% 45%, #1f6b4f, #0c2a20 75%); }
    svg { width: 96px; margin-bottom: 28px; }
    h1 { margin: 0; font-size: 76px; line-height: 1.1; letter-spacing: -1px; }
    h2 { margin: 6px 0 34px; color: #cfe0d8; font-size: 46px; font-weight: 500; }
    p { margin: 0; color: #f2c14e; font-size: 34px; line-height: 1.4; }
    .card { position: absolute; left: 810px; top: 165px; box-sizing: border-box; width: 220px; height: 310px; padding: 14px 18px;
      background: #fffdf6; border: 2px solid #b9b5a8; border-radius: 20px; box-shadow: 0 8px 26px rgb(0 0 0 / 40%); transform-origin: 50% 135%; }
    .card b { display: inline-block; font-size: 44px; line-height: 1; text-align: center; }
    .card i { position: absolute; right: 22px; bottom: 14px; font-size: 130px; font-style: normal; line-height: 1; }
  </style>${icon}<h1>Карты на двоих</h1><h2>Cards for Two</h2><p>Дурак · 21 · Уно · Покер<br>Durak · 21 · Uno · Poker</p>${fan.join("")}`);
  await page.screenshot({ path: file("public/share.jpg"), type: "jpeg", quality: 88 });
} finally {
  await browser.close();
}
