// The built-in ingredients plugin's frontend (builtins/plugins/ingredients/assets/ingredients.js), mounted on
// the markup its Go block hook emits, with the servings kept through the fake storage api.
import { afterEach, beforeEach, expect, test } from "vitest";
import { createFakeApi, type FakeApi } from "../../apps/zenmark/frontend/src/api/fake";
import { installRuntime } from "../src/plugins";

let api: FakeApi;
let rt: ReturnType<typeof installRuntime>;
let mod: any;
let root: HTMLElement;

beforeEach(async () => {
  document.body.replaceChildren();
  api = createFakeApi();
  rt = installRuntime({ importModule: async () => mod, api, navigate: () => {}, page: () => ({ path: "recipes/a.md", title: "A" }) });
  root = document.body.appendChild(document.createElement("article"));
  // @ts-ignore plain browser JavaScript outside src, no types
  mod = await import("../../builtins/plugins/ingredients/assets/ingredients.js");
  await rt.load({ js: ["/_plugins/ingredients/ingredients.js?v=test"], css: [] });
});
afterEach(() => rt.destroy());

const settle = async () => { for (let i = 0; i < 8; i++) await new Promise((r) => setTimeout(r, 0)); };
const FLOUR = `<li><span class="zi-amount" data-amount="200" data-kind="metric">200</span> g flour</li>`;
const EGGS = `<li><span class="zi-amount" data-amount="2" data-to="3">2-3</span> eggs</li><li>salt</li>`;

function render(...lists: string[]): HTMLElement[] {
  root.replaceChildren(...lists.map((l) => {
    const w = document.createElement("div");
    w.setAttribute("data-zen-plugin", "ingredients");
    w.setAttribute("data-zen-name", "ingredients");
    w.setAttribute("data-zen-attrs", "{}");
    w.innerHTML = `<div class="zi-bar zen-block"><span class="zi-label">Servings</span><span class="zi-count">4</span></div><div class="zi-list"><ul>${l}</ul></div>`;
    return w;
  }));
  rt.mountAll(root);
  return Array.from(root.children) as HTMLElement[];
}
const btn = (w: HTMLElement, name: string) => Array.from(w.querySelectorAll("button")).find((b) => (b.getAttribute("aria-label") ?? b.textContent) === name)!;
const count = (w: HTMLElement) => w.querySelector(".zi-count")!.textContent;
const amounts = (w: HTMLElement) => Array.from(w.querySelectorAll(".zi-amount"), (e) => e.textContent);
const writes = () => api.callsTo("pluginStorageSet").map((c) => ({ key: c[1] as string, value: JSON.parse(c[2] as string) }));

test("more and fewer servings scale every amount, and back restores the text as written", async () => {
  const [w] = render(FLOUR + EGGS);
  await settle();
  expect(btn(w, "Back to 4").hidden).toBe(true);
  btn(w, "More servings").click();
  btn(w, "More servings").click();
  expect(count(w)).toBe("6");
  expect(amounts(w)).toEqual(["300", "3–4½"]);
  expect(w.querySelector(".zi-count")!.getAttribute("aria-live")).toBe("polite");
  const back = btn(w, "Back to 4");
  expect(back.hidden).toBe(false);
  back.focus();
  back.click();
  expect(count(w)).toBe("4");
  expect(amounts(w)).toEqual(["200", "2-3"]);
  expect(back.hidden).toBe(true);
  expect(document.activeElement).toBe(btn(w, "More servings"));
});

test("fewer stops at one serving", async () => {
  const [w] = render(FLOUR);
  await settle();
  for (let i = 0; i < 6; i++) btn(w, "Fewer servings").click();
  expect(count(w)).toBe("1");
  expect(amounts(w)).toEqual(["50"]);
  expect(btn(w, "Fewer servings").disabled).toBe(true);
});

test("the choice is stored for the page and read again", async () => {
  let [w] = render(FLOUR);
  await settle();
  btn(w, "More servings").click();
  await settle();
  const last = writes().at(-1)!;
  expect(last.key).toMatch(/^page-[a-z0-9]+$/);
  expect(last.value).toEqual({ version: 1, page: "recipes/a.md", servings: 5 });
  [w] = render(FLOUR);
  await settle();
  expect(count(w)).toBe("5");
  expect(amounts(w)).toEqual(["250"]);
  btn(w, "Back to 4").click();
  await settle();
  expect(writes().at(-1)!.value).toBeNull();
});

test("a stored value that is not servings of this page is ignored", async () => {
  let [w] = render(FLOUR);
  await settle();
  btn(w, "More servings").click();
  await settle();
  const key = writes().at(-1)!.key;
  for (const v of [{ version: 1, page: "recipes/a.md", servings: "9" }, { version: 1, page: "recipes/a.md", servings: 0 }, { version: 1, page: "b.md", servings: 9 }, 7]) {
    await api.pluginStorageSet("ingredients", key, JSON.stringify(v));
    [w] = render(FLOUR);
    await settle();
    expect(count(w)).toBe("4");
  }
});

test("the blocks of a page move together", async () => {
  const [a, b] = render(FLOUR, EGGS);
  await settle();
  btn(a, "More servings").click();
  btn(b, "More servings").click();
  btn(a, "More servings").click();
  btn(a, "More servings").click();
  expect([count(a), count(b)]).toEqual(["8", "8"]);
  expect(amounts(a)).toEqual(["400"]);
  expect(amounts(b)).toEqual(["4–6"]);
});

test("amounts are written for cooks", () => {
  const metric = (n: number, comma = false) => mod.formatAmount(n, true, comma);
  expect([333.333, 100, 66.6667, 12.5, 2.25, 1.125, 0.004].map((n) => metric(n))).toEqual(["333", "100", "66.7", "12.5", "2.25", "1.13", "0.01"]);
  expect(metric(2.25, true)).toBe("2,25");
  const count = (n: number) => mod.formatAmount(n, false, false);
  expect([1, 1.5, 0.3333, 2.6667, 0.75, 1.98, 0.02, 0.125, 11.2, 11.3, 9.97].map(count)).toEqual(["1", "1½", "⅓", "2⅔", "¾", "2", "⅛", "⅛", "11", "11½", "10"]);
});
