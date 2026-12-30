// :::bom: the Table | Cards switch over the two views Go rendered, with storage kept by the fake api.
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { createFakeApi, type FakeApi } from "../../../../apps/zenmark/frontend/src/api/fake";
import { installRuntime } from "../../../../runtime/src/plugins";

let api: FakeApi;
let rt: ReturnType<typeof installRuntime>;
let mod: any;
let root: HTMLElement;
let path = "parts.md";

beforeEach(async () => {
  document.body.replaceChildren();
  path = "parts.md";
  api = createFakeApi();
  rt = installRuntime({ importModule: async () => mod, api, navigate: vi.fn(), page: () => ({ path, title: "Parts" }) });
  root = document.body.appendChild(document.createElement("article"));
  // @ts-ignore plain browser JavaScript, no types
  mod = await import("./bom.js");
  await rt.load({ js: ["/_plugins/bom/bom.js?v=test"], css: [] });
});
afterEach(() => { rt.destroy(); vi.restoreAllMocks(); });

const settle = async () => { for (let i = 0; i < 12; i++) await new Promise((r) => setTimeout(r, 0)); };

function block(view = "table", switchable = true): HTMLElement {
  const w = document.createElement("div");
  w.setAttribute("data-zen-plugin", "bom");
  w.setAttribute("data-zen-name", "bom");
  w.setAttribute("data-zen-attrs", "{}");
  const zb = w.appendChild(document.createElement("div"));
  zb.className = `zb zb-view-${view}${switchable ? " zb-switchable" : ""}`;
  zb.appendChild(document.createElement("div")).className = "zb-table";
  if (switchable) zb.appendChild(document.createElement("div")).className = "zb-cards";
  return w;
}
async function show(...blocks: HTMLElement[]) {
  rt.unmountAll();
  root.replaceChildren(...blocks);
  rt.mountAll(root);
  await settle();
  return blocks[0]!;
}
const radios = (w: Element) => Array.from(w.querySelectorAll<HTMLInputElement>("input[type=radio]"));
const view = (w: Element) => (w.querySelector(".zb")!.classList.contains("zb-view-cards") ? "cards" : "table");

test("switch", async () => {
  const w = await show(block());
  const [table, cards] = radios(w);
  expect(w.querySelector(".zen-block > .zen-block-head")).toBeTruthy();
  expect(Array.from(w.querySelectorAll("label.zen-choice"), (l) => l.textContent)).toEqual(["Table", "Cards"]);
  expect(table!.checked).toBe(true);
  expect(table!.name).toBe(cards!.name);
  cards!.click();
  await settle();
  expect(view(w)).toBe("cards");
  // Kept for the page, and applied to a fresh render of it.
  const again = await show(block());
  expect(view(again)).toBe("cards");
  expect(radios(again)[1]!.checked).toBe(true);
  radios(again)[0]!.click();
  await settle();
  expect(view(await show(block("cards")))).toBe("table");
  // Another page has its own.
  path = "other.md";
  expect(view(await show(block("cards")))).toBe("cards");
});

test("two blocks have radio groups of their own", async () => {
  const a = block(), b = block("cards");
  await show(a, b);
  expect(radios(a)[0]!.name).not.toBe(radios(b)[0]!.name);
  expect(radios(a)[0]!.checked).toBe(true);
  expect(radios(b)[1]!.checked).toBe(true);
});

test("switch=false has no switch, and unmount removes it", async () => {
  const w = await show(block("cards", false));
  expect(radios(w)).toHaveLength(0);
  const s = await show(block());
  expect(radios(s)).toHaveLength(2);
  radios(s)[1]!.click();
  rt.unmountAll();
  expect(radios(s)).toHaveLength(0);
  expect(view(s)).toBe("table");
});

test("a failing store leaves the switch working", async () => {
  vi.spyOn(console, "warn").mockImplementation(() => {});
  api.pluginStorageGet = async () => { throw new Error("no"); };
  api.pluginStorageSet = async () => { throw new Error("no"); };
  const w = await show(block());
  radios(w)[1]!.click();
  await settle();
  expect(view(w)).toBe("cards");
});
