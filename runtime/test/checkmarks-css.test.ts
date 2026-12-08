import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test } from "vitest";

// Every check (a task-list box, a [x] in a table cell or in text) is <input class="zen-tick">, drawn by CSS
// alone in black and white. Read without a DOM: happy-dom has no layout or painting.
const here = dirname(fileURLToPath(import.meta.url));
const page = readFileSync(resolve(here, "../src/css/page.css"), "utf8");
const kit = readFileSync(resolve(here, "../src/css/plugin-kit.css"), "utf8");

// the declarations of the rule whose selector list is exactly `selector`
const rule = (css: string, selector: string) => {
  const esc = selector.replace(/[.*+?^${}()|[\]\\>]/g, "\\$&");
  const m = css.match(new RegExp(`(?:^|\\n)\\s*${esc}\\s*\\{([^}]*)\\}`));
  expect(m, selector).not.toBeNull();
  return m![1];
};

const TICK = ".zen-page input.zen-tick:not(.zen-choice > input)";
const CHECKED = ".zen-page input.zen-tick:checked:not(.zen-choice > input)";

test("a tick is drawn by the page: no native look, 1em, the tokens", () => {
  const r = rule(page, TICK);
  expect(r).toMatch(/appearance:\s*none/);
  expect(r).toMatch(/width:\s*1em/);
  expect(r).toMatch(/height:\s*1em/);
  expect(r).toMatch(/border:\s*1\.5px solid var\(--fg\)/);
  expect(r).toMatch(/border-radius:\s*calc\(var\(--radius\) \/ 2\)/);
  expect(r).toMatch(/vertical-align:/);
});

test("checked is a filled box with a tick in the page colour", () => {
  const r = rule(page, CHECKED);
  expect(r).toMatch(/background-color:\s*var\(--fg\)/);
  expect(r).toMatch(/var\(--bg\)/);
});

test("it keeps its look in print", () => {
  expect(rule(page, TICK)).toMatch(/print-color-adjust:\s*exact/);
});

test("it stays visible in forced-colors mode", () => {
  const m = page.match(/@media \(forced-colors: active\)\s*\{([\s\S]*?)\n\}/);
  expect(m).not.toBeNull();
  expect(m![1]).toContain(".zen-tick");
  expect(m![1]).toContain("CanvasText");
});

test("no animation", () => {
  const css = page.split("\n").filter((l) => l.includes(".zen-tick")).join("\n");
  expect(css).not.toMatch(/transition|animation/);
});

test("the plugin kit keeps its choices", () => {
  // every rule of the page that names a tick leaves out what is under .zen-choice ...
  const sel = Array.from(page.matchAll(/([^{}\n]*\.zen-tick[^{}\n]*)\{/g)).map((m) => m[1].trim());
  expect(sel.length).toBeGreaterThan(0);
  for (const s of sel) expect(s, s).toContain(":not(.zen-choice");
  // ... and the kit's own choice rules are still there and do not mention the tick
  expect(kit).toContain(".zen-choice input {");
  expect(kit).not.toContain("zen-tick");
});

test("a task item keeps no bullet", () => {
  expect(page).toMatch(/li:not\(\.zen-choice\):has\(> input\[type="checkbox"\]\)\s*\{[^}]*list-style:\s*none/);
});
