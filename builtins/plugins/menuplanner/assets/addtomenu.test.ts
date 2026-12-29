// :::add-to-menu: the button, the box, what it sends and what it says, with the fake api.
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { createFakeApi, type FakeApi } from "../../../../apps/zenmark/frontend/src/api/fake";
import { installRuntime } from "../../../../runtime/src/plugins";

let api: FakeApi;
let rt: ReturnType<typeof installRuntime>;
let mod: any;
let root: HTMLElement;
let answer: (payload: any) => unknown;
const navigate = vi.fn();

const MENUS = [
  { path: "menus/sunday.md", title: "Sunday lunch", week: false, hasCourses: true },
  { path: "menus/bare.md", title: "Bare", week: false, hasCourses: false },
  { path: "menus/week.md", title: "This week", week: true, hasCourses: true },
];

beforeEach(async () => {
  document.body.replaceChildren();
  answer = (p) => (p.op === "menus" ? { menus: MENUS } : { path: "menus/sunday.md", title: "Sunday lunch", already: false });
  api = createFakeApi();
  api.invokeResult = (_: string, payload: unknown) => answer(payload);
  rt = installRuntime({ importModule: async () => mod, api, navigate, page: () => ({ path: "recipes/soups/lentil.md", title: "Lentil soup" }) });
  root = document.body.appendChild(document.createElement("article"));
  // @ts-ignore plain browser JavaScript, no types
  mod = await import("./addtomenu.js");
  await rt.load({ js: ["/_plugins/menu-planner/addtomenu.js?v=test"], css: [] });
});
afterEach(() => {
  rt.destroy();
  navigate.mockReset();
});

const settle = async () => { for (let i = 0; i < 12; i++) await new Promise((r) => setTimeout(r, 0)); };

async function show(course = "Soup", readonly = false) {
  rt.unmountAll();
  const w = document.createElement("div");
  w.setAttribute("data-zen-plugin", "menu-planner");
  w.setAttribute("data-zen-name", "add-to-menu");
  const host = w.appendChild(document.createElement("div"));
  host.className = "zm-add";
  host.dataset.course = course;
  if (readonly) host.dataset.readonly = "true";
  root.replaceChildren(w);
  rt.mountAll(root);
  await settle();
  return w;
}
const btn = (w: Element, name: string) => Array.from(w.querySelectorAll("button")).find((b) => b.textContent === name)!;
const opener = (w: Element) => btn(w, "Add to menu");
const dialog = (w: Element) => w.querySelector<HTMLElement>('[role="dialog"]');
const open = async (w: Element) => { opener(w).click(); await settle(); };
const sel = (w: Element, label: string) => w.querySelector<HTMLSelectElement>(`select[aria-label="${label}"]`);
const shown = (e: Element | null) => !!e && !e.closest("[hidden]");
const change = async (e: HTMLInputElement | HTMLSelectElement, value: string) => {
  e.value = value;
  e.dispatchEvent(new Event("change", { bubbles: true }));
  await settle();
};
const invoked = () => api.callsTo("pluginInvoke").map((c) => JSON.parse(c[2] as string));
const esc = async (e: Element) => { e.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })); await settle(); };

test("hides when read-only", async () => {
  const w = await show("Soup", true);
  expect(w.querySelector("button")).toBeNull();
  expect(invoked()).toEqual([]);
});

test("box lists menus, New menu… last, the course preset", async () => {
  const w = await show("Soup");
  expect(opener(w).getAttribute("aria-expanded")).toBe("false");
  expect(dialog(w)).toBeNull();
  await open(w);
  expect(opener(w).getAttribute("aria-expanded")).toBe("true");
  expect(dialog(w)!.getAttribute("aria-label")).toBe("Add to menu");
  const menu = sel(w, "Menu")!;
  expect(Array.from(menu.options, (o) => [o.textContent, o.disabled])).toEqual([
    ["Sunday lunch", false], ["Bare — No Courses section", true], ["This week", false], ["New menu…", false],
  ]);
  expect(document.activeElement).toBe(menu);
  expect(menu.value).toBe("menus/sunday.md");
  expect(sel(w, "Course")!.value).toBe("Soup");
  expect(shown(sel(w, "Day"))).toBe(false);
  expect(shown(w.querySelector('input[aria-label="Title"]'))).toBe(false);
});

test("add to a meal menu: the payload, Added to with Open", async () => {
  const w = await show();
  await open(w);
  btn(w, "Add").click();
  await settle();
  expect(invoked()[1]).toEqual({ op: "add", menu: "menus/sunday.md", course: "Soup", day: "" });
  expect(dialog(w)!.textContent).toContain("Added to Sunday lunch");
  const link = dialog(w)!.querySelector("a")!;
  expect(link.textContent).toBe("Open");
  link.click();
  expect(navigate).toHaveBeenCalledWith("menus/sunday.md", undefined);
  expect(shown(btn(w, "Add"))).toBe(false);
});

test("a week menu asks for Day and Meal; already there", async () => {
  answer = (p) => (p.op === "menus" ? { menus: MENUS } : { path: "menus/week.md", title: "This week", already: true });
  const w = await show("Breakfast");
  await open(w);
  await change(sel(w, "Menu")!, "menus/week.md");
  expect(shown(sel(w, "Course"))).toBe(false);
  expect(sel(w, "Meal")!.value).toBe("Breakfast");
  await change(sel(w, "Day")!, "Friday");
  btn(w, "Add").click();
  await settle();
  expect(invoked()[1]).toEqual({ op: "add", menu: "menus/week.md", course: "Breakfast", day: "Friday" });
  expect(dialog(w)!.textContent).toContain("Already in This week");
});

test("no menu: New menu… with a title and Meal or Week", async () => {
  answer = (p) => (p.op === "menus" ? { menus: [] } : { path: "menus/x.md", title: "X", already: false });
  const w = await show("Main");
  await open(w);
  expect(sel(w, "Menu")!.selectedOptions[0].textContent).toBe("New menu…");
  const title = w.querySelector<HTMLInputElement>('input[aria-label="Title"]')!;
  expect(shown(title)).toBe(true);
  expect(title.placeholder).toMatch(/^Menu for \d{4}-\d{2}-\d{2}$/);
  w.querySelector<HTMLInputElement>('input[type=radio][value="week"]')!.click();
  await settle();
  expect(shown(sel(w, "Day"))).toBe(true);
  title.value = "Feast";
  btn(w, "Add").click();
  await settle();
  expect(invoked()[1]).toEqual({ op: "add", new: { title: "Feast", week: true }, course: "Dinner", day: "Monday" });
});

test("Esc and Cancel close the box and give the focus back", async () => {
  const w = await show();
  await open(w);
  await esc(sel(w, "Menu")!);
  expect(dialog(w)).toBeNull();
  expect(document.activeElement).toBe(opener(w));
  await open(w);
  btn(w, "Cancel").click();
  expect(dialog(w)).toBeNull();
  expect(opener(w).getAttribute("aria-expanded")).toBe("false");
});

test("loading, then an error that keeps the box open", async () => {
  let release!: (v: unknown) => void;
  answer = () => new Promise((r) => { release = r; });
  const w = await show();
  opener(w).click();
  await settle();
  expect(dialog(w)!.textContent).toContain("Loading menus…");
  release({ menus: MENUS });
  await settle();
  expect(dialog(w)!.textContent).not.toContain("Loading menus…");
  answer = () => { throw new Error("menus/sunday.md has no ## Courses section"); };
  btn(w, "Add").click();
  await settle();
  expect(w.querySelector('[role="alert"]')!.textContent).toBe("Could not add: menus/sunday.md has no ## Courses section");
  expect(btn(w, "Add").disabled).toBe(false);
});

test("a website has no app: the button goes", async () => {
  answer = () => { throw new Error("runs in the zen app only"); };
  const w = await show();
  await open(w);
  expect(w.querySelector("button")).toBeNull();
});

test("unmounting takes the button and the box away", async () => {
  const w = await show();
  await open(w);
  rt.unmountAll();
  expect(w.querySelector("button")).toBeNull();
});
