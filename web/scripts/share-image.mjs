// Draws web/public/share.jpg, the picture that messengers show next to a link to the game: `make share-image`.
// It is in git, because it changes only together with the name or the look of the game.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { chromium } from "@playwright/test";
import { aceSign, figure } from "../src/js/cardArt.ts";

const file = (path) => fileURLToPath(new URL(`../${path}`, import.meta.url));
const fonts = ["cyrillic", "latin"].map((letters) => {
  const font = readFileSync(file(`src/fonts/dela-gothic-one-${letters}-400-normal.woff2`)).toString("base64");
  const range = letters === "latin" ? "U+20-7E" : "U+400-45F";
  return `@font-face { font-family: Dela; src: url(data:font/woff2;base64,${font}); unicode-range: ${range}; }`;
});

// The four games in the colours of their posters
const posters = [
  ["Дурак", "Durak", "#c8242f", "#fff", "#15181f", figure("K")],
  ["21", "Twenty-one", "#f0b41c", "#15181f", "#c8242f", figure("Q")],
  ["Уно", "Uno", "#1f5fc4", "#fff", "#15181f", figure("J")],
  ["Покер", "Poker", "#1b7a3d", "#fff", "#15181f", aceSign("S")],
].map(([ru, en, back, text, ink, art]) =>
  `<section style="background:${back};color:${text}"><h2>${ru}</h2><p>${en}</p><div style="color:${ink}">${art}</div></section>`);

const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: 1200, height: 630 } });
  await page.setContent(`<style>
    ${fonts.join("\n")}
    body { display: grid; grid-template: 430px 200px / repeat(4, 1fr); height: 630px; margin: 0; overflow: hidden;
      color: #fff; font-family: Dela, sans-serif; background: #15181f; }
    section { position: relative; overflow: hidden; padding-top: 22px; text-align: center; }
    h2 { margin: 0; font-size: 52px; font-weight: 400; line-height: 1.1; }
    p { margin: 2px 0 0; font-size: 20px; }
    section div { position: absolute; inset: 128px 20px 0; }
    section svg { width: 100%; height: 100%; }
    section:last-of-type div { bottom: 24px; }
    .card-art__gold { fill: #e0a92b; }
    .card-art__paper { fill: #fffdf6; }
    .card-art__band, .card-art__ray, .card-art__mouth { fill: none; stroke: #e0a92b; stroke-width: 1.6; }
    .card-art__mouth { stroke: #fffdf6; stroke-width: 2; }
    header { grid-column: 1 / -1; align-self: center; padding: 0 48px; }
    h1 { margin: 0; font-size: 72px; font-weight: 400; line-height: 1.1; }
    header p { color: #f0b41c; font-size: 36px; }
  </style>${posters.join("")}<header><h1>Карты на двоих</h1><p>Cards for Two</p></header>`);
  await page.evaluate(() => document.fonts.ready);
  await page.screenshot({ path: file("public/share.jpg"), type: "jpeg", quality: 88 });
} finally {
  await browser.close();
}
