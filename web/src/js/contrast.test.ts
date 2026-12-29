import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const read = (name: string) => readFileSync(new URL(`../${name}`, import.meta.url), "utf8");
const styles = read("styles.css");

/** The custom properties of the first block of the CSS that begins with the selector. */
function tokens(css: string, selector: string): Record<string, string> {
  const start = css.indexOf(selector);
  if (start < 0) throw new Error(`No ${selector}`);
  const block = css.slice(css.indexOf("{", start) + 1, css.indexOf("}", start));
  return Object.fromEntries([...block.matchAll(/(--[\w-]+):\s*([^;]+);/g)].map(([, name, value]) => [name, value]));
}

const fixed = tokens(read("game.css"), ":root {");
const dark = { ...fixed, ...tokens(styles, ":root,") };
const themes: Record<string, Record<string, string>> = {
  dark,
  light: { ...dark, ...tokens(styles, ':root[data-theme="light"]') },
};
const felt = { ...dark, ...tokens(styles, "/* The felt is lighter") };

function luminance(color: string): number {
  if (!/^#[0-9a-f]{6}$/.test(color)) throw new Error(`Not a plain colour: ${color}`);
  const [r, g, b] = [1, 3, 5]
    .map((i) => parseInt(color.slice(i, i + 2), 16) / 255)
    .map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: string, b: string): number {
  const [low, high] = [luminance(a), luminance(b)].sort((x, y) => x - y);
  return (high + 0.05) / (low + 0.05);
}

/** Every pair of these colours that is less clear than WCAG AA asks for: 4.5 for text, 3 for signs. */
function unclear(colors: Record<string, string>, min: number, front: string[], back: string[]): string[] {
  return front.flatMap((f) =>
    back
      .filter((b) => contrast(colors[f], colors[b]) < min)
      .map((b) => `${f} on ${b}: ${contrast(colors[f], colors[b]).toFixed(2)}`)
  );
}

describe.each(Object.entries(themes))("the %s theme", (_, theme) => {
  it("has clear texts", () => {
    const surfaces = ["--color-bg-primary", "--color-bg-secondary", "--room", "--room-dark", "--panel"];
    const states = ["--color-success", "--color-error", "--color-warning", "--color-info"];
    expect([
      ...unclear(theme, 4.5, ["--color-text-primary", "--color-text-secondary"], ["--color-bg-tertiary"]),
      ...unclear(theme, 4.5, ["--color-text-primary"], ["--color-bg-hover"]),
      ...unclear(theme, 4.5, ["--color-text-primary", "--color-text-secondary", "--on-room", "--on-room-muted", ...states], surfaces),
      ...unclear(theme, 4.5, ["--color-on-status"], ["--color-success", "--color-error"]),
    ]).toEqual([]);
  });

  it("has clear signs", () => {
    expect([
      ...unclear(theme, 3, ["--ring-warn", "--ring-critical", "--suit-red", "--suit-diamonds", "--suit-clubs"], ["--panel"]),
      ...unclear(theme, 3, ["--color-border-control"], ["--color-bg-primary", "--color-bg-secondary"]),
    ]).toEqual([]);
  });
});

it("everything on the felt is clear", () => {
  const states = ["--color-success", "--color-error", "--color-warning", "--color-info"];
  const texts = ["--color-text-primary", "--color-text-secondary", "--on-felt", "--on-felt-muted", ...states];
  expect([
    ...unclear(felt, 4.5, texts, ["--felt"]),
    ...unclear(felt, 4.5, ["--on-felt"], ["--felt-middle", "--felt-dark"]),
    ...unclear(felt, 3, ["--suit-red", "--suit-diamonds", "--suit-clubs"], ["--felt-middle", "--felt-light", "--felt"]),
    ...unclear(felt, 3, ["--color-border-control"], ["--felt", "--color-bg-primary"]),
    ...unclear(felt, 3, ["--on-felt-muted"], ["--felt", "--felt-dark"]), // the edge of the button "Back"
    ...unclear(felt, 3, ["--card-gold"], ["--card-paper"]),
  ]).toEqual([]);
});

it("the cards of Uno are clear", () => {
  expect([
    ...unclear(fixed, 4.5, ["--uno-ink"], ["--uno-red", "--uno-green", "--uno-blue", "--uno-black"]),
    ...unclear(fixed, 4.5, ["--uno-ink-dark"], ["--uno-yellow"]),
  ]).toEqual([]);
});
