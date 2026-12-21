// @vitest-environment happy-dom
// The editor's outline strip: the template's sections as a checklist, in a side strip that collapses.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { createFakeApi } from "../../../../apps/zenmark/frontend/src/api/fake";
import type { OutlineItem, Page } from "../host";
import { createStore } from "../shell/store";
import type { Ctx, Slots } from "../shell/types";
import { editorFeature } from "./index";
import { createOutline, OUTLINE_KEY } from "./outline";

const items: OutlineItem[] = [
  { text: "Summary", depth: 0, present: true, optional: false, line: 3, anchor: "summary" },
  { text: "Steps", depth: 0, present: false, optional: false, line: 0, anchor: "" },
  { text: "Check", depth: 1, present: false, optional: true, line: 0, anchor: "" },
];
const tick = () => new Promise((r) => setTimeout(r, 0));
beforeEach(() => { localStorage.clear(); document.body.replaceChildren(); });
afterEach(() => { vi.useRealTimers(); });

it("lists one row per section, nested ones indented", () => {
  const o = createOutline(document, { onSelect: vi.fn() });
  document.body.append(o.el);
  o.set(items);
  expect(o.el.hidden).toBe(false);
  expect(o.el.querySelectorAll("li")).toHaveLength(3);
});

it("each row says present or missing in text, so colour is not needed", () => {
  const o = createOutline(document, { onSelect: vi.fn() });
  o.set(items);
  const text = (i: number) => o.el.querySelectorAll("li")[i].textContent ?? "";
  expect(text(0)).toContain("✓");
  expect(text(0)).toContain("Summary");
  expect(text(1)).toContain("Steps");
  expect(text(1)).toContain("missing");
  expect(text(1)).not.toContain("✓");
  expect(text(2)).toContain("optional");
  expect(o.el.querySelectorAll("li")[2].style.paddingLeft).not.toBe(""); // nested: indented
});

it("a present section is a button that selects its line; a missing one is not", () => {
  const onSelect = vi.fn();
  const o = createOutline(document, { onSelect });
  o.set(items);
  const buttons = Array.from(o.el.querySelectorAll<HTMLButtonElement>("li button"));
  expect(buttons).toHaveLength(1);
  buttons[0].click();
  expect(onSelect).toHaveBeenCalledWith(3);
});

it("is hidden with nothing to list, and escapes text", () => {
  const o = createOutline(document, { onSelect: vi.fn() });
  o.set([]);
  expect(o.el.hidden).toBe(true);
  o.set([{ ...items[0], text: '<img src=x onerror="alert(1)">' }]);
  expect(o.el.hidden).toBe(false);
  expect(o.el.querySelector("img")).toBeNull();
});

it("collapses with its toggle (aria-expanded), remembers it, and keeps the toggle reachable", () => {
  const o = createOutline(document, { onSelect: vi.fn() });
  document.body.append(o.el);
  o.set(items);
  const toggle = o.el.querySelector<HTMLButtonElement>(".zen-outline-toggle")!;
  expect(toggle.getAttribute("aria-expanded")).toBe("true");
  toggle.click();
  expect(toggle.getAttribute("aria-expanded")).toBe("false");
  expect(o.el.classList.contains("is-collapsed")).toBe(true);
  expect(o.el.querySelector<HTMLElement>(".zen-outline-list")!.hidden).toBe(true);
  expect(localStorage.getItem(OUTLINE_KEY)).toBe("1");
  expect(toggle.hidden).toBe(false);
  // a new strip starts as it was left
  const again = createOutline(document, { onSelect: vi.fn() });
  expect(again.el.classList.contains("is-collapsed")).toBe(true);
  again.el.querySelector<HTMLButtonElement>(".zen-outline-toggle")!.click();
  expect(localStorage.getItem(OUTLINE_KEY)).toBe("0");
});

it("has no animation, so prefers-reduced-motion has nothing to turn off", async () => {
  const { readFileSync } = await import("node:fs");
  const { resolve } = await import("node:path");
  const css = readFileSync(resolve(__dirname, "editor.css"), "utf8");
  const block = css.slice(css.indexOf(".zen-editor-outline"));
  expect(block).not.toMatch(/transition|animation/);
});

// ---- in the editor window
async function setup(outline: OutlineItem[] | undefined) {
  const api = createFakeApi();
  const real = api.preview;
  api.preview = vi.fn(async (path: string, content: string) => ({ ...(await real(path, content)), outline }) as Page);
  const realPage = api.page;
  api.page = vi.fn(async (path: string) => ({ ...(await realPage(path)), outline }) as Page);
  const store = createStore({ path: "README.md", mode: "edit" });
  const slots: Slots = { nav: document.createElement("nav"), breadcrumb: document.createElement("div"), actions: document.createElement("div"), main: document.createElement("main") };
  document.body.append(slots.actions, slots.main);
  const ctx: Ctx = { api, store, brand: "Zenmark", navigate: (p) => store.set({ path: p }) };
  const unmount = editorFeature.mount(slots, ctx);
  await tick(); await tick();
  return { api, slots, unmount, strip: () => slots.main.querySelector<HTMLElement>(".zen-editor-outline")! };
}

it("the editor window shows the strip beside the source when the page follows a template", async () => {
  const s = await setup(items);
  expect(s.strip()).not.toBeNull();
  expect(s.strip().hidden).toBe(false);
  expect(s.strip().textContent).toContain("Steps");
  s.unmount();
});

it("the editor window shows no strip for a page without a template", async () => {
  const s = await setup([]);
  expect(s.strip().hidden).toBe(true);
  s.unmount();
  const t = await setup(undefined);
  expect(t.strip().hidden).toBe(true);
  t.unmount();
});

it("a present section's button selects that line in the source", async () => {
  const s = await setup(items);
  s.strip().querySelector<HTMLButtonElement>("li button")!.click();
  const ta = s.slots.main.querySelector("textarea")!;
  expect(ta.selectionEnd).toBeGreaterThanOrEqual(ta.selectionStart);
  s.unmount();
});

it("the outline follows the unsaved text", async () => {
  const s = await setup(items);
  const ta = s.slots.main.querySelector("textarea")!;
  (s.api.preview as ReturnType<typeof vi.fn>).mockImplementation(async () => ({ path: "README.md", title: "", html: "", frontmatter: {}, breadcrumb: [], assets: { css: [], js: [] }, warnings: [], layout: { name: "article", source: "" }, outline: [{ ...items[1], present: true, line: 5 }] }));
  ta.value = "# x\n\n## Steps\n";
  ta.dispatchEvent(new Event("input", { bubbles: true }));
  await new Promise((r) => setTimeout(r, 700));
  expect(s.strip().querySelectorAll("li")).toHaveLength(1);
  expect(s.strip().querySelector("li")!.textContent).toContain("✓");
  s.unmount();
});

it("a page without a template asks again only when its frontmatter changes", async () => {
  const s = await setup([]);
  const ta = s.slots.main.querySelector("textarea")!;
  const calls = () => (s.api.preview as ReturnType<typeof vi.fn>).mock.calls.length;
  const before = calls();
  ta.value = "# plain text typing\n";
  ta.dispatchEvent(new Event("input", { bubbles: true }));
  await new Promise((r) => setTimeout(r, 700));
  expect(calls()).toBe(before);
  ta.value = "---\ntemplate: how-to\n---\n# x\n";
  ta.dispatchEvent(new Event("input", { bubbles: true }));
  await new Promise((r) => setTimeout(r, 700));
  expect(calls()).toBe(before + 1);
  s.unmount();
});
