import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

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
const page = { ...fixed, ...tokens(styles, "/* The posters") };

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

it("the panels and the signs on them are clear", () => {
  const surfaces = ["--ink", "--ink-raised"];
  const signs = ["--ring-warn", "--ring-critical", "--suit-red", "--suit-diamonds", "--suit-clubs"];
  expect([
    ...unclear(page, 4.5, ["--on-ink", "--on-ink-muted", "--good", "--bad", "--warning", "--signal", "--loss"], surfaces),
    ...unclear(page, 4.5, ["--on-ink"], ["--ink-line", "--poster-red"]),
    ...unclear(page, 3, signs, ["--ink"]),
    ...unclear(page, 3, ["--card-gold"], ["--card-paper"]),
  ]).toEqual([]);
});

/** The colours of a table or a poster, with what lies on it. */
const poster = (kind: string) => ({ ...tokens(styles, "/* The posters"), ...tokens(styles, `[data-kind="${kind}"] {`) });

it.each(["durak", "twenty_one", "uno", "poker"])("the poster and the table of %s are clear", (kind) => {
  expect([
    ...unclear(poster(kind), 4.5, ["--on-poster"], ["--poster", "--table"]),
    ...unclear(poster(kind), 4.5, ["--on-ink", "--on-ink-muted", "--signal"], ["--ink"]),
    ...unclear(poster(kind), 4.5, ["--on-signal"], ["--signal", "--signal-hover", "--signal-spent"]),
  ]).toEqual([]);
});

it.each(["green", "red", "blue", "yellow"])("a %s table is clear", (color) => {
  const table = { "--on-poster": "#ffffff", "--mark": page["--signal"], ...tokens(styles, `[data-table-color="${color}"] {`) };
  if (table["--mark"].startsWith("var")) table["--mark"] = page["--signal"];
  expect([...unclear(table, 4.5, ["--on-poster"], ["--table"]), ...unclear(table, 3, ["--mark"], ["--table"])]).toEqual([]);
});

it.each(["R", "Y", "G", "B"])("the table of Uno is clear in the color %s", (color) => {
  const table = { ...poster("uno"), ...tokens(read("games.css"), `[data-color="${color}"] {`) };
  expect(unclear(table, 4.5, ["--on-poster"], ["--table", "--table-sign"])).toEqual([]);
});

it("the cards of Uno are clear", () => {
  expect([
    ...unclear(fixed, 4.5, ["--uno-ink"], ["--uno-red", "--uno-green", "--uno-blue", "--uno-black"]),
    ...unclear(fixed, 4.5, ["--uno-ink-dark"], ["--uno-yellow"]),
  ]).toEqual([]);
});
