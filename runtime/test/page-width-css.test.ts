import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test } from "vitest";

// The reading column is 100% wide up to a 94ch measure, the app's default (about GitHub's column). Its side padding must sit inside that width, or a page
// narrower than the measure (a phone, a narrow window) is wider than its window by the padding and scrolls
// sideways. Read without a DOM: happy-dom has no layout.
const here = dirname(fileURLToPath(import.meta.url));
const page = readFileSync(resolve(here, "../src/css/page.css"), "utf8");
const site = readFileSync(resolve(here, "../src/static/static.css"), "utf8");

const rule = (css: string, selector: string) => {
  const m = css.match(new RegExp(`(?:^|\\n)\\s*${selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}\\s*\\{([^}]*)\\}`));
  expect(m, selector).not.toBeNull();
  return m![1];
};

test("the page counts its padding inside its width", () => {
  const r = rule(page, ".zen-page");
  expect(r).toMatch(/box-sizing:\s*border-box/);
  expect(r).toMatch(/width:\s*100%/);
});

test("the measure is the app's 94ch of text: max-width adds the side padding", () => {
  const r = rule(page, ".zen-page");
  expect(r).toMatch(/--zen-page-pad-x:\s*var\(--space-6\)/);
  expect(r).toMatch(/max-width:\s*calc\(94ch \+ 2 \* var\(--zen-page-pad-x\)\)/);
  expect(r).toMatch(/padding:\s*var\(--space-7\) var\(--zen-page-pad-x\) 96px/);
});

test("a narrow site page narrows the padding through the same variable", () => {
  const narrow = site.slice(site.indexOf("719px"));
  expect(rule(narrow, ".zen-page")).toMatch(/--zen-page-pad-x:\s*var\(--space-4\)/);
  expect(rule(narrow, ".zen-page")).not.toMatch(/padding-(left|right)/);
});

test("the page's warnings line up with its 94ch text", () => {
  expect(rule(page, ".zen-page-warnings")).toMatch(/max-width:\s*94ch/);
});
