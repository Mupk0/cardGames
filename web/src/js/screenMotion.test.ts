import { expect, it } from "vitest";
import { fromOldPlace, insetOf } from "./screenMotion";

const page = { left: 0, top: 0, width: 400, height: 800 };

it("cuts the page down to the poster", () => {
  expect(insetOf(page, { left: 0, top: 260, width: 400, height: 180 })).toBe("inset(260px 0px 360px 0px)");
});

it("does not go beyond the page when the poster is partly out of sight", () => {
  expect(insetOf(page, { left: -10, top: 700, width: 420, height: 180 })).toBe("inset(700px 0px 0px 0px)");
});

it("puts the title of the page where the title of the poster was", () => {
  const box = { left: 0, top: 50, width: 400, height: 100 };
  const now = { left: 100, top: 70, width: 200, height: 80 };
  const old = { left: 20, top: 300, width: 100, height: 40 };
  const [, x, y, scale] = /translate\((.+)px, (.+)px\) scale\((.+)\)/.exec(fromOldPlace(box, now, old))!.map(Number);
  expect(scale).toBe(0.5);
  // The middle of the title: first scaled from the corner of the box, then moved
  expect(box.left + (200 - box.left) * scale + x).toBe(70);
  expect(box.top + (110 - box.top) * scale + y).toBe(320);
});
