import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test } from "vitest";

// A static Lini figure (an image drawn at export) is not a figure waiting for its script: the sanitiser drops
// data-drawn, so every placeholder rule must leave .zen-lini-static alone. Read without a DOM.
const css = readFileSync(resolve(dirname(fileURLToPath(import.meta.url)), "../src/css/page.css"), "utf8");

// The reduced-motion rule only stops the placeholder's animation, so it needs no exclusion.
test("every placeholder selector for .zen-lini (but the animation reset) excludes .zen-lini-static", () => {
  const selectors = css.split("{").flatMap((chunk) => chunk.split("}").pop()!.split(",").map((s) => s.trim())).filter((s) => s.includes("[data-drawn]") && s.includes("zen-lini"));
  expect(selectors.length).toBeGreaterThanOrEqual(10);
  for (const s of selectors.filter((x) => !x.endsWith("::before") || x.includes(":is("))) expect(s, s).toContain(":not(.zen-lini-static)");
});

test("a static figure is a plain block whose image fits the column", () => {
  expect(css).toMatch(/\.zen-lini-static img\s*\{[^}]*max-width:\s*100%/);
});
