// Draws the icons of the app in all their sizes from web/src/assets/icon.svg: `make icons`.
// They are in git, because they change only together with that file.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { chromium } from "@playwright/test";

const file = (path) => fileURLToPath(new URL(`../${path}`, import.meta.url));
const rounded = readFileSync(file("src/assets/icon.svg"), "utf8");
const square = rounded.replace(' rx="14"', "");
if (square === rounded) throw new Error("icon.svg has no round corners to remove");

// Android and iOS cut the corners themselves, so their icons are square
const ICONS = [
  ["src/assets/icon-64.png", 64, rounded],
  ["src/assets/icon-180.png", 180, square],
  ["public/icons/icon-192.png", 192, rounded],
  ["public/icons/icon-512.png", 512, rounded],
  ["public/icons/icon-maskable-512.png", 512, square],
];

const browser = await chromium.launch();
try {
  const page = await browser.newPage();
  for (const [path, size, svg] of ICONS) {
    await page.setViewportSize({ width: size, height: size });
    await page.setContent(`<style>body { margin: 0; } svg { display: block; width: 100vw; height: 100vh; }</style>${svg}`);
    await page.screenshot({ path: file(path), omitBackground: svg === rounded });
  }
} finally {
  await browser.close();
}
