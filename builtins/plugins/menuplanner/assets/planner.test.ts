// :::menu-planner: filter, picking, courses, order, what is kept, Save and Copy, mounted on the markup
// its Go block hook emits, with storage kept by the fake api.
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { createFakeApi, type FakeApi } from "../../../../apps/zenmark/frontend/src/api/fake";
import { installRuntime } from "../../../../runtime/src/plugins";
import cases from "../testdata/menu.json";

let api: FakeApi;
let rt: ReturnType<typeof installRuntime>;
let mod: any;
let root: HTMLElement;
let answer: (payload: any) => unknown;
const navigate = vi.fn();

beforeEach(async () => {
  document.body.replaceChildren();
  answer = () => ({ path: "menus/sunday-lunch.md" });
  api = createFakeApi();
  api.invokeResult = (_: string, payload: unknown) => answer(payload);
  rt = installRuntime({ importModule: async () => mod, api, navigate, page: () => ({ path: "menus/index.md", title: "Menus" }) });
  root = document.body.appendChild(document.createElement("article"));
  // @ts-ignore plain browser JavaScript, no types
  mod = await import("./planner.js");
  await rt.load({ js: ["/_plugins/menu-planner/planner.js?v=test"], css: [] });
});
afterEach(() => {
  rt.destroy();
  navigate.mockReset();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

const settle = async () => { for (let i = 0; i < 12; i++) await new Promise((r) => setTimeout(r, 0)); };

type Card = { path: string; title: string; category: string; course: string; search: string };
const card = (path: string, title: string, course: string, extra = ""): Card => ({
  path, title, course, category: path.split("/")[1], search: `${title} ${extra}`.toLowerCase().trim(),
});
const SOUP = card("recipes/soups/lentil-tomato-soup.md", "Lentil and tomato soup", "Soup", "vegan");
const CHICKEN = card("recipes/mains/chicken-asparagus-bulgur.md", "Chicken with asparagus and bulgur", "Main", "sous-vide");
const COD = card("recipes/mains/cod.md", "Cod", "Main");

function block(cards: Card[], readonly = false, servings = "2"): HTMLElement {
  const w = document.createElement("div");
  w.setAttribute("data-zen-plugin", "menu-planner");
  w.setAttribute("data-zen-name", "menu-planner");
  w.setAttribute("data-zen-attrs", "{}");
  const planner = document.createElement("div");
  planner.className = "zm-planner";
  planner.dataset.servings = servings;
  if (readonly) planner.dataset.readonly = "true";
  const picker = planner.appendChild(document.createElement("div"));
  picker.className = "zm-picker";
  for (const category of [...new Set(cards.map((c) => c.category))]) {
    const group = picker.appendChild(document.createElement("div"));
    group.className = "zm-group";
    group.innerHTML = `<div class="zm-cat">${category}</div><div class="zm-cards"></div>`;
    for (const c of cards.filter((x) => x.category === category)) {
      const e = group.lastElementChild!.appendChild(document.createElement("div"));
      e.className = "zm-card";
      Object.assign(e.dataset, c);
      e.innerHTML = `<div class="zm-text"><span class="zm-title"></span></div>`;
      e.querySelector(".zm-title")!.textContent = c.title;
    }
  }
  w.append(planner);
  return w;
}
async function show(cards = [SOUP, CHICKEN, COD], readonly = false, servings = "2") {
  rt.unmountAll();
  const w = block(cards, readonly, servings);
  root.replaceChildren(w);
  rt.mountAll(root);
  await settle();
  return w;
}
const btn = (w: Element, name: string) => Array.from(w.querySelectorAll("button")).find((b) => (b.getAttribute("aria-label") ?? b.textContent) === name)!;
const tick = async (w: Element, c: Card) => { w.querySelector<HTMLInputElement>(`.zm-card[data-path="${c.path}"] input`)!.click(); await settle(); };
const picked = (w: Element) => Array.from(w.querySelectorAll(".zm-pick-title"), (e) => e.textContent);
const selects = (w: Element, label: string) => Array.from(w.querySelectorAll<HTMLSelectElement>("select")).filter((s) => s.getAttribute("aria-label")!.startsWith(label));
const change = async (e: HTMLInputElement | HTMLSelectElement, value: string, event = "change") => {
  e.value = value;
  e.dispatchEvent(new Event(event, { bubbles: true }));
  await settle();
};
const field = (w: Element, label: string) => w.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`)!;
const week = async (w: Element) => { w.querySelector<HTMLInputElement>("input[type=radio][value=week]")!.click(); await settle(); };
const invoked = () => api.callsTo("pluginInvoke").map((c) => JSON.parse(c[2] as string));

test("filter: by title, tag or diet; empty groups go", async () => {
  const w = await show();
  const shown = () => Array.from(w.querySelectorAll<HTMLElement>(".zm-card")).filter((c) => !c.hidden).map((c) => c.dataset.title);
  const filter = field(w, "Filter recipes");
  expect(filter.classList.contains("zen-field")).toBe(true);
  await change(filter, "VEGAN", "input");
  expect(shown()).toEqual([SOUP.title]);
  expect(Array.from(w.querySelectorAll<HTMLElement>(".zm-group"), (g) => g.hidden)).toEqual([false, true]);
  await change(filter, "bulgur sous", "input");
  expect(shown()).toEqual([CHICKEN.title]);
  await change(filter, "zzz", "input");
  expect(w.textContent).toContain("No recipes match.");
  await change(filter, "", "input");
  expect(shown()).toHaveLength(3);
});

test("pick: courses, order, servings, the count; kept for the page; clear", async () => {
  let w = await show();
  expect(w.textContent).toContain("Tick recipes to start a menu.");
  expect(btn(w, "Save as menu page").disabled).toBe(true);
  expect(btn(w, "Save as menu page").classList.contains("zen-btn-primary")).toBe(true);
  expect(w.querySelectorAll(".zen-btn-primary")).toHaveLength(1);
  expect(field(w, "Servings").value).toBe("2");
  await tick(w, CHICKEN);
  await tick(w, SOUP);
  expect(picked(w)).toEqual([CHICKEN.title, SOUP.title]);
  expect(w.querySelector(".zen-block-status")!.textContent).toBe("2 recipes");
  expect(selects(w, "Course").map((s) => s.value)).toEqual(["Main", "Soup"]);
  await change(selects(w, "Course")[0], "Side");
  btn(w, `Move up ${SOUP.title}`).click();
  await settle();
  expect(picked(w)).toEqual([SOUP.title, CHICKEN.title]);
  expect(btn(w, `Move up ${SOUP.title}`).disabled).toBe(true);
  await change(field(w, "Servings"), "5");

  w = await show();
  expect(picked(w)).toEqual([SOUP.title, CHICKEN.title]);
  expect(selects(w, "Course").map((s) => s.value)).toEqual(["Soup", "Side"]);
  expect(field(w, "Servings").value).toBe("5");
  expect(w.querySelector<HTMLInputElement>(`.zm-card[data-path="${SOUP.path}"] input`)!.checked).toBe(true);
  await tick(w, SOUP); // untick takes it out
  expect(picked(w)).toEqual([CHICKEN.title]);
  btn(w, `Remove ${CHICKEN.title}`).click();
  await settle();
  expect(picked(w)).toEqual([]);
  await tick(w, COD);
  btn(w, "Clear").click();
  await settle();
  expect(picked(w)).toEqual([]);
  expect(field(w, "Servings").value).toBe("2");
  expect(await api.pluginStorageKeys("menu-planner", "")).toHaveLength(1);
  expect(await api.pluginStorageGet("menu-planner", (await api.pluginStorageKeys("menu-planner", ""))[0])).toBe("null");
  // Unmounting leaves the list as Go wrote it.
  rt.unmountAll();
  expect(w.querySelectorAll("input, button, select")).toHaveLength(0);
});

test("week: a day and a meal each, the next free day", async () => {
  let w = await show();
  await tick(w, CHICKEN);
  await week(w);
  await tick(w, COD);
  expect(selects(w, "Day").map((s) => s.value)).toEqual(["Monday", "Tuesday"]);
  expect(selects(w, "Meal").map((s) => s.value)).toEqual(["Dinner", "Dinner"]);
  await change(selects(w, "Meal")[1], "Lunch");
  w = await show();
  expect(selects(w, "Meal").map((s) => s.value)).toEqual(["Dinner", "Lunch"]);
  btn(w, "Save as menu page").click();
  await settle();
  expect(invoked()[0].week).toBe(true);
  expect(invoked()[0].picks).toEqual([{ path: CHICKEN.path, course: "Monday Dinner" }, { path: COD.path, course: "Tuesday Lunch" }]);
});

test("save: once per click, then opens the page", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(2026, 11, 29, 12));
  const w = await show();
  await tick(w, SOUP);
  expect(field(w, "Title").placeholder).toBe("Menu for 2026-12-29");
  await change(field(w, "Title"), "Sunday lunch", "input");
  btn(w, "Save as menu page").click();
  btn(w, "Save as menu page").click();
  await settle();
  expect(invoked()).toEqual([{ op: "save", title: "Sunday lunch", servings: 2, week: false, picks: [{ path: SOUP.path, course: "Soup" }] }]);
  expect(navigate).toHaveBeenCalledWith("menus/sunday-lunch.md", undefined);
  const link = w.querySelector<HTMLAnchorElement>("a[data-zen-link=internal]")!;
  expect(link.dataset.path).toBe("menus/sunday-lunch.md");
  answer = () => { throw new Error("the folder is read only"); };
  btn(w, "Save as menu page").click();
  await settle();
  expect(w.querySelector("[role=alert]")!.textContent).toContain("the folder is read only");
  expect(btn(w, "Save as menu page").disabled).toBe(false);
});

test("read only: no Save, Copy as markdown gives the page", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(2026, 11, 29, 12));
  const write = vi.fn(async (_: string) => {});
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: write } });
  for (const c of cases) {
    const cards = c.picks.map((p) => card(p.path, p.title, p.course.split(" ")[0]));
    const w = await show(cards, true, c.servings ? String(c.servings) : "0");
    expect(btn(w, "Save as menu page").hidden).toBe(true);
    for (const x of cards) await tick(w, x);
    if (c.week) {
      await week(w);
      for (const [i, p] of c.picks.entries()) {
        const [day, meal] = p.course.split(" ");
        await change(selects(w, "Day")[i], day);
        await change(selects(w, "Meal")[i], meal);
      }
    }
    await change(field(w, "Title"), c.title, "input");
    btn(w, "Copy as markdown").click();
    await settle();
    // (A title field drops line breaks, as Go collapses them.)
    expect(write).toHaveBeenLastCalledWith(c.markdown);
    btn(w, "Clear").click();
    await settle();
  }
  expect(invoked()).toEqual([]);
});

test("gone: a recipe no longer in the folder is dropped with a line saying so", async () => {
  let w = await show();
  await tick(w, COD);
  await tick(w, SOUP);
  w = await show([SOUP, CHICKEN]);
  expect(picked(w)).toEqual([SOUP.title]);
  expect(w.textContent).toContain("Cod is no longer in the folder and was taken off.");
  // And when it goes between the render and Save.
  await tick(w, CHICKEN);
  answer = () => ({ gone: [CHICKEN.path] });
  btn(w, "Save as menu page").click();
  await settle();
  expect(picked(w)).toEqual([SOUP.title]);
  expect(w.textContent).toContain(`${CHICKEN.title} is no longer in the folder`);
  expect(navigate).not.toHaveBeenCalled();
});

test("stored values are not trusted and titles are text", async () => {
  const odd = card("recipes/mains/x.md", "<img src=x onerror=alert(1)>", "Main");
  let w = await show([odd]);
  await tick(w, odd);
  const [key] = await api.pluginStorageKeys("menu-planner", "pick-");
  expect(w.querySelector("img")).toBeNull();
  await api.pluginStorageSet("menu-planner", key, JSON.stringify({ version: 1, page: "menus/index.md", picks: [{ path: odd.path, course: "<b>", day: "x" }, { path: 7 }, null], servings: -1, title: 9 }));
  w = await show([odd]);
  expect(selects(w, "Course").map((s) => s.value)).toEqual(["Main"]);
  expect(field(w, "Servings").value).toBe("2");
});
