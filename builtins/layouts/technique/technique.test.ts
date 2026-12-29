// @vitest-environment happy-dom
// Tests for technique.js: the bold lead of a common mistake is its box's title.
import { afterEach, describe, expect, test } from "vitest";
// @ts-ignore plain JS module
import technique from "./technique.js";

const ctx = { kind: "layout", id: "technique", attrs: {}, page: { path: "techniques/p.md", title: "x" } };

function page(items: string): HTMLElement {
  const w = document.createElement("div");
  w.setAttribute("data-zen-layout", "technique");
  w.innerHTML = `<article class="zl-technique"><div class="zl-technique-mistakes"><h2>Common mistakes</h2><ul>\n${items}\n</ul></div></article>`;
  document.body.replaceChildren(w);
  return w;
}
const titles = (w: HTMLElement) => Array.from(w.querySelectorAll(".zl-technique-title"), (e) => e.textContent);

afterEach(() => document.body.replaceChildren());

describe("mistake titles", () => {
  test("a bold lead is the title, in a tight and a loose list", () => {
    const w = page(`<li><strong>Old beans.</strong> x</li><li>\n<p><strong>Cold water.</strong> y</p>\n</li>`);
    technique.mount(w, ctx);
    expect(titles(w)).toEqual(["Old beans.", "Cold water."]);
  });
  test("bold words after other text, or in a sub-list, are not a title", () => {
    const w = page(`<li>Use <strong>not</strong> y</li><li><em>a</em> <strong>b</strong></li><li>c<ul><li><strong>d</strong></li></ul></li>`);
    technique.mount(w, ctx);
    expect(titles(w)).toEqual([]);
  });
  test("unmount takes the classes back, and a plugin mount does nothing", () => {
    const w = page(`<li><strong>a</strong> b</li>`);
    const off = technique.mount(w, ctx);
    off?.();
    expect(titles(w)).toEqual([]);
    technique.mount(w, { ...ctx, kind: "plugin" });
    expect(titles(w)).toEqual([]);
  });
});
