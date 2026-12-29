// The ingredients plugin's "I have it" ticks, Add missing and the folder's :::shopping-list, mounted on the
// markup its Go block hook emits, with storage kept by the fake api.
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { createFakeApi, type FakeApi } from "../../../../apps/zenmark/frontend/src/api/fake";
import { installRuntime } from "../../../../runtime/src/plugins";
import cases from "../../../../engine/recipes/testdata/merge.json";

let api: FakeApi;
let rt: ReturnType<typeof installRuntime>;
let mod: any;
let root: HTMLElement;
let page = { path: "recipes/a.md", title: "Soup" };
const navigate = vi.fn();

beforeEach(async () => {
  document.body.replaceChildren();
  page = { path: "recipes/a.md", title: "Soup" };
  api = createFakeApi();
  rt = installRuntime({ importModule: async () => mod, api, navigate, page: () => page });
  root = document.body.appendChild(document.createElement("article"));
  // @ts-ignore plain browser JavaScript, no types
  mod = await import("./ingredients.js");
  await rt.load({ js: ["/_plugins/ingredients/ingredients.js?v=test"], css: [] });
});
afterEach(() => {
  rt.destroy();
  navigate.mockReset();
  vi.restoreAllMocks();
});

const settle = async () => { for (let i = 0; i < 12; i++) await new Promise((r) => setTimeout(r, 0)); };

type Item = { html: string; data: Record<string, unknown> };
const LENTILS: Item = { html: `<span class="zi-amount" data-amount="120" data-kind="metric">120</span> g lentils`, data: { i: "lentil", n: "lentils", u: "g", lo: 120 } };
const ONION: Item = { html: `<span class="zi-amount" data-amount="1">1</span> onion`, data: { i: "onion", n: "onion", lo: 1 } };
const SALT: Item = { html: "salt", data: { i: "salt", n: "salt" } };

function wrapper(name: string, attrs: object, html: string): HTMLElement {
  const w = document.createElement("div");
  w.setAttribute("data-zen-plugin", "ingredients");
  w.setAttribute("data-zen-name", name);
  w.setAttribute("data-zen-attrs", JSON.stringify(attrs));
  w.innerHTML = html;
  return w;
}
function recipe(items: Item[], list = ""): HTMLElement {
  const w = wrapper("ingredients", {}, `<div class="zi-bar zen-block"><span class="zi-label">Servings</span><span class="zi-count">2</span></div><div class="zi-list"><ul>${items.map((i) => `<li>${i.html}</li>`).join("")}</ul></div><div class="zi-data"></div>`);
  const d = w.querySelector<HTMLElement>(".zi-data")!;
  d.dataset.lines = JSON.stringify(items.map((i) => i.data));
  if (list) d.dataset.list = list;
  return w;
}
const listBlock = (attrs: object = {}) => wrapper("shopping-list", attrs, `<div class="zi-shop"><p>The shopping list is kept in the app or the browser.</p></div>`);
async function show(...ws: HTMLElement[]) {
  rt.unmountAll();
  root.replaceChildren(...ws);
  rt.mountAll(root);
  await settle();
  return ws;
}
const btn = (w: Element, name: string) => Array.from(w.querySelectorAll("button")).find((b) => (b.getAttribute("aria-label") ?? b.textContent) === name)!;
const boxes = (w: Element) => Array.from(w.querySelectorAll<HTMLInputElement>(".zi-list input[type=checkbox]"));
const stored = async (key: string) => JSON.parse((await api.pluginStorageGet("ingredients", key)) || "null");
const lines = (w: Element) => Array.from(w.querySelectorAll(".zs-line .zs-text"), (e) => e.textContent);
const froms = (w: Element) => Array.from(w.querySelectorAll(".zs-line .zs-from"), (e) => e.textContent);
const seed = (recipes: object[]) => api.pluginStorageSet("ingredients", "list", JSON.stringify({ version: 1, recipes }));
const TWO = [
  { page: "a.md", title: "Soup", lines: [{ t: "120 g lentils", i: "lentil", n: "lentils", u: "g", lo: 120 }, { t: "salt", i: "salt", n: "salt" }] },
  { page: "b.md", title: "Stew", lines: [{ t: "80 g lentils", i: "lentil", n: "lentils", u: "g", lo: 80 }] },
];

test("have it: ticks dim a line, are kept for the page, and Clear ticks undoes them", async () => {
  let [w] = await show(recipe([LENTILS, SALT]));
  expect(boxes(w).map((b) => b.getAttribute("aria-label"))).toEqual(["I have it: 120 g lentils", "I have it: salt"]);
  expect(boxes(w)[0].closest("label")!.classList.contains("zen-choice")).toBe(true);
  expect(btn(w, "Clear ticks").hidden).toBe(true);
  boxes(w)[1].click();
  await settle();
  expect(w.querySelectorAll("li")[1].classList.contains("zi-had")).toBe(true);
  const keys = await api.pluginStorageKeys("ingredients", "have-");
  expect(keys).toHaveLength(1);
  expect((await stored(keys[0])).page).toBe("recipes/a.md");
  [w] = await show(recipe([LENTILS, SALT]));
  expect(boxes(w).map((b) => b.checked)).toEqual([false, true]);
  btn(w, "Clear ticks").click();
  await settle();
  expect(boxes(w).map((b) => b.checked)).toEqual([false, false]);
  expect(await stored(keys[0])).toBeNull();
  // Unmounting leaves the list as Go wrote it.
  rt.unmountAll();
  expect(boxes(w)).toHaveLength(0);
});

test("add missing: the unticked lines at the servings shown, replaced and not doubled", async () => {
  let [w] = await show(recipe([LENTILS, ONION, SALT], "/shopping-list.md"));
  boxes(w)[2].click();
  btn(w, "More servings").click();
  btn(w, "More servings").click();
  const add = btn(w, "Add missing to shopping list");
  expect(add.classList.contains("zen-btn-quiet")).toBe(true);
  add.click();
  await settle();
  let list = await stored("list");
  expect(list.recipes).toHaveLength(1);
  expect(list.recipes[0].title).toBe("Soup");
  expect(list.recipes[0].lines.map((l: any) => [l.t, l.lo])).toEqual([["240 g lentils", 240], ["2 onion", 2]]);
  expect(w.textContent).toContain("Added 2");
  btn(w, "Open list").click();
  expect(navigate).toHaveBeenCalledWith("/shopping-list.md", undefined);
  boxes(w)[2].click();
  btn(w, "Add missing to shopping list")?.click();
  await settle();
  list = await stored("list");
  expect(list.recipes).toHaveLength(1);
  expect(list.recipes[0].lines.map((l: any) => l.t)).toEqual(["240 g lentils", "2 onion", "salt"]);
});

test("add missing: no list page, no link; two blocks of a page add together", async () => {
  const [a, b] = await show(recipe([LENTILS]), recipe([SALT]));
  btn(b, "Add missing to shopping list").click();
  await settle();
  expect((await stored("list")).recipes[0].lines.map((l: any) => l.t)).toEqual(["120 g lentils", "salt"]);
  expect(btn(b, "Open list")).toBeUndefined();
  expect(a.textContent).not.toContain("Open list");
});

test("merging matches engine/recipes", async () => {
  for (const c of cases) {
    await seed(c.in.map((s: any, i: number) => ({ page: `${i}.md`, title: s.from, lines: [{ t: s.line, ...s.data }] })));
    const [w] = await show(listBlock());
    expect([c.name, lines(w)]).toEqual([c.name, c.want.map((x: any) => x.text)]);
    expect([c.name, froms(w)]).toEqual([c.name, c.want.map((x: any) => x.from.join(", "))]);
  }
});

test("the list: bought, remove, clear bought, clear all", async () => {
  await seed(TWO);
  let [w] = await show(listBlock());
  expect(lines(w)).toEqual(["200 g lentils", "salt"]);
  const status = w.querySelector(".zen-block-status")!;
  expect(status.getAttribute("aria-live")).toBe("polite");
  expect(status.textContent).toBe("2 to buy");
  w.querySelector<HTMLInputElement>(".zs-line input")!.click();
  await settle();
  expect(w.querySelector(".zs-line")!.classList.contains("zs-bought")).toBe(true);
  expect(status.textContent).toBe("1 to buy");
  [w] = await show(listBlock());
  expect(w.querySelector<HTMLInputElement>(".zs-line input")!.checked).toBe(true);
  btn(w, "Clear bought").click();
  await settle();
  expect(lines(w)).toEqual(["salt"]);
  btn(w, "Remove salt").click();
  await settle();
  expect(lines(w)).toEqual([]);
  expect(w.textContent).toContain("Nothing on the list. Use Add missing to shopping list in a recipe.");
  await seed(TWO);
  [w] = await show(listBlock());
  btn(w, "Clear all").click();
  expect(lines(w)).toHaveLength(2);
  btn(w, "Cancel").click();
  btn(w, "Clear all").click();
  btn(w, "Yes, clear").click();
  await settle();
  expect(lines(w)).toEqual([]);
  expect((await stored("list")).recipes).toEqual([]);
});

test("the list: grouped by recipe, and the choice is kept", async () => {
  await seed(TWO);
  let [w] = await show(listBlock());
  const radio = (w: Element, v: string) => w.querySelector<HTMLInputElement>(`input[type=radio][value=${v}]`)!;
  expect(radio(w, "item").checked).toBe(true);
  radio(w, "recipe").click();
  await settle();
  expect(lines(w)).toEqual(["120 g lentils", "salt", "80 g lentils"]);
  expect(Array.from(w.querySelectorAll(".zs-recipe"), (e) => e.textContent)).toEqual(["Soup", "Stew"]);
  [w] = await show(listBlock());
  expect(radio(w, "recipe").checked).toBe(true);
});

test("the list: copy leaves out what is bought; print prints only the list", async () => {
  await seed(TWO);
  const write = vi.fn(async (_: string) => {});
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: write } });
  const print = vi.spyOn(window, "print").mockImplementation(() => {});
  const other = document.createElement("p");
  const [, w] = await show(other, listBlock());
  w.querySelector<HTMLInputElement>(".zs-line input")!.click();
  await settle();
  btn(w, "Copy").click();
  await settle();
  expect(write).toHaveBeenCalledWith("salt");
  btn(w, "Print").click();
  expect(print).toHaveBeenCalled();
  expect(other.classList.contains("zs-noprint")).toBe(true);
  expect(w.classList.contains("zs-noprint")).toBe(false);
  window.dispatchEvent(new Event("afterprint"));
  expect(other.classList.contains("zs-noprint")).toBe(false);
});

test("the list redraws when a recipe on the page adds to it", async () => {
  const [r, w] = await show(recipe([SALT]), listBlock());
  expect(lines(w)).toEqual([]);
  btn(r, "Add missing to shopping list").click();
  await settle();
  expect(lines(w)).toEqual(["salt"]);
});

test("a from=page list is left as Go wrote it", async () => {
  const [w] = await show(listBlock({ from: "page" }));
  expect(w.querySelector("button")).toBeNull();
});

test("text: markup in an item stays text", async () => {
  await seed([{ page: "a.md", title: "<i>x</i>", lines: [{ t: "<img src=x onerror=alert(1)>", i: "x", n: "x" }] }]);
  const [w] = await show(listBlock());
  expect(w.querySelector("img, i")).toBeNull();
  expect(lines(w)).toEqual(["<img src=x onerror=alert(1)>"]);
});

test("cap: at most 1000 lines, the oldest recipe first, with a note", async () => {
  const many = (n: number, p: string) => Array.from({ length: n }, (_, i) => ({ t: `${p}${i}`, i: `${p}${i}`, n: `${p}${i}` }));
  await seed([{ page: "old.md", title: "Old", lines: many(600, "o") }, { page: "new.md", title: "New", lines: many(400, "n") }]);
  const [r, w] = await show(recipe([SALT]), listBlock());
  btn(r, "Add missing to shopping list").click();
  await settle();
  const list = await stored("list");
  expect(list.recipes.map((x: any) => x.title)).toEqual(["New", "Soup"]);
  expect(w.textContent).toContain("Old was taken off");
});
