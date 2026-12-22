// @vitest-environment happy-dom
// The heading rail (ui/heading-rail): lines at the window's edge while the sidebar is closed.
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { createFakeApi } from "../../../../apps/zenmark/frontend/src/api/fake";
import type { Page, Workspace } from "../host";
import { createStore } from "../shell/store";
import type { AppState, Ctx, Slots } from "../shell/types";
import { navFeature } from "./index";
import type { OutlineItem } from "./outline";
import { RAIL_KEY, SIDEBAR_STATE, lineLength, mountRail, railEnabled, railLayout, setRailEnabled, type RailHandle } from "./rail";

const item = (level: number, id: string, text = id): OutlineItem => ({ level, text, id });
const ITEMS = [item(1, "top", "Top"), item(2, "one", "First part"), item(3, "deep", "Deeper"), item(2, "two", "Second")];
const fire = (el: Element, type: string) => el.dispatchEvent(new Event(type, { bubbles: false }));
const key = (el: Element, k: string, init: KeyboardEventInit = {}) => el.dispatchEvent(new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true, ...init }));

beforeEach(() => { localStorage.clear(); document.body.replaceChildren(); vi.useFakeTimers(); });
afterEach(() => { vi.useRealTimers(); });

test("lineLength: 16px for the highest level, 4px shorter a level, never under 6", () => {
  expect(lineLength(1, 1)).toBe(16);
  expect(lineLength(2, 1)).toBe(12);
  expect(lineLength(3, 1)).toBe(8);
  expect(lineLength(4, 1)).toBe(6);
  expect(lineLength(6, 1)).toBe(6);
  expect(lineLength(2, 2)).toBe(16);
});

test("railLayout fits 10px, 6px, drops levels, scrolls", () => {
  const items = [item(1, "a"), item(2, "b"), item(2, "c"), item(3, "d"), item(3, "e"), item(3, "f")]; // 6 rows
  expect(railLayout(items, 1000)).toEqual({ rowHeight: 10, maxLevel: 3, scrolls: false });
  expect(railLayout(items, 60)).toEqual({ rowHeight: 10, maxLevel: 3, scrolls: false });
  expect(railLayout(items, 40)).toEqual({ rowHeight: 6, maxLevel: 3, scrolls: false }); // 6 x 6 = 36
  expect(railLayout(items, 20)).toEqual({ rowHeight: 6, maxLevel: 2, scrolls: false }); // level 3 left out: 3 x 6 = 18
  expect(railLayout(items, 7)).toEqual({ rowHeight: 6, maxLevel: 1, scrolls: false });
  expect(railLayout(items, 3)).toEqual({ rowHeight: 6, maxLevel: 1, scrolls: true }); // not even level min fits
  expect(railLayout([item(1, "a"), item(1, "b"), item(1, "c")], 12)).toEqual({ rowHeight: 6, maxLevel: 1, scrolls: true });
  expect(railLayout(items, 0)).toEqual({ rowHeight: 10, maxLevel: 3, scrolls: false }); // not measured yet
});

test("railEnabled stored in zen.nav.rail", () => {
  expect(RAIL_KEY).toBe("zen.nav.rail");
  expect(railEnabled()).toBe(true);
  const seen: boolean[] = [];
  const on = (e: Event) => seen.push((e as CustomEvent<boolean>).detail);
  document.addEventListener("zen:rail-enabled", on);
  setRailEnabled(false);
  expect(localStorage.getItem(RAIL_KEY)).toBe("off");
  expect(railEnabled()).toBe(false);
  setRailEnabled(true);
  expect(railEnabled()).toBe(true);
  expect(seen).toEqual([false, true]);
  document.removeEventListener("zen:rail-enabled", on);
});

// ---- mountRail ----

let host: HTMLElement;
let jumps: string[];
let sidebarAsked: number;
let handle: RailHandle;
function mount(items = ITEMS, o: { side?: "left" | "right"; current?: string; height?: number } = {}) {
  host = document.body.appendChild(document.createElement("div"));
  jumps = [];
  sidebarAsked = 0;
  handle = mountRail(host, { jump: (id) => jumps.push(id), showSidebar: () => { sidebarAsked++; } });
  if (o.height !== undefined) Object.defineProperty(host.querySelector(".zen-rail")!, "clientHeight", { configurable: true, get: () => o.height });
  handle.update({ items, current: o.current ?? items[0]?.id ?? "", side: o.side ?? "left", page: "a.md" });
  handle.show(true);
  return handle;
}
const rail = () => host.querySelector<HTMLElement>(".zen-rail")!;
const lines = () => Array.from(host.querySelectorAll<HTMLButtonElement>(".zen-rail-line"));
const label = () => host.querySelector<HTMLElement>(".zen-rail-label")!;
const outline = () => host.querySelector<HTMLElement>(".zen-rail-outline")!;
const outlineOpen = () => !!outline() && !outline().hidden;
const bar = (b: HTMLElement) => b.querySelector<HTMLElement>(".zen-rail-bar")!;

test("draws one line per heading, long to short by level, current longer", () => {
  mount();
  expect(rail().tagName).toBe("NAV");
  expect(rail().getAttribute("aria-label")).toBe("Page outline");
  expect(lines().map((l) => l.dataset.id)).toEqual(["top", "one", "deep", "two"]);
  expect(lines().map((l) => bar(l).style.width)).toEqual(["18px", "12px", "8px", "12px"]); // the current one is 2px longer
  expect(lines().map((l) => l.hasAttribute("aria-current"))).toEqual([true, false, false, false]);
  expect(lines()[0].style.height).toBe("10px");
  handle.update({ items: ITEMS, current: "two", side: "left", page: "a.md" });
  expect(lines().map((l) => bar(l).style.width)).toEqual(["16px", "12px", "8px", "14px"]);
  expect(lines()[3].getAttribute("aria-current")).toBe("location");
});

test("the lines start at the window's edge, on either side", () => {
  mount(ITEMS, { side: "left" });
  expect(rail().dataset.side).toBe("left");
  handle.update({ items: ITEMS, current: "top", side: "right", page: "a.md" });
  expect(rail().dataset.side).toBe("right");
});

test("show(false) hides the rail", () => {
  mount();
  expect(rail().hidden).toBe(false);
  handle.show(false);
  expect(rail().hidden).toBe(true);
});

test("caps at 500", () => {
  const many = Array.from({ length: 700 }, (_, i) => item(2, `h${i}`));
  mount(many);
  expect(lines()).toHaveLength(500);
  fire(rail(), "pointerenter");
  vi.advanceTimersByTime(400);
  expect(host.querySelectorAll(".zen-rail-outline .zen-nav-row")).toHaveLength(500);
});

test("marks parent of dropped heading", () => {
  mount(ITEMS, { height: 18, current: "deep" }); // 4 rows x 6 = 24 > 18: level 3 is left out (3 rows = 18)
  expect(lines().map((l) => l.dataset.id)).toEqual(["top", "one", "two"]);
  expect(lines().filter((l) => l.getAttribute("aria-current") === "location").map((l) => l.dataset.id)).toEqual(["one"]);
  expect(lines()[0].style.height).toBe("6px");
});

test("a window shorter than the highest level's rows scrolls", () => {
  mount([item(1, "a"), item(1, "b"), item(1, "c")], { height: 12 });
  expect(lines()).toHaveLength(3);
  expect(rail().dataset.scrolls).toBe("true");
});

test("hover shows label with ellipsis and title", () => {
  const long = "A heading that is far longer than forty characters in total";
  mount([item(1, "a", "Short"), item(2, "b", long), item(2, "c", "<img src=x onerror=alert(1)>")]);
  expect(label().hidden).toBe(true);
  fire(lines()[0], "pointerenter");
  expect(label().hidden).toBe(false);
  expect(label().textContent).toBe("Short");
  fire(lines()[1], "pointerenter"); // follows from line to line, no delay
  expect(label().textContent).toBe(long.slice(0, 39) + "…");
  expect(label().title).toBe(long);
  fire(lines()[2], "pointerenter");
  expect(label().textContent).toBe("<img src=x onerror=alert(1)>");
  expect(label().querySelector("img")).toBeNull();
  expect(lines()[2].classList.contains("is-hover")).toBe(true);
  expect(lines()[1].classList.contains("is-hover")).toBe(false);
});

test("dwell opens outline (fake timers)", () => {
  mount();
  fire(rail(), "pointerenter");
  fire(lines()[1], "pointerenter");
  vi.advanceTimersByTime(399);
  expect(outlineOpen()).toBe(false);
  vi.advanceTimersByTime(1);
  expect(outlineOpen()).toBe(true);
  expect(label().hidden).toBe(true);
  const ul = outline().querySelector("ul")!;
  expect(ul.getAttribute("aria-label")).toBe("Outline");
  expect(Array.from(ul.querySelectorAll<HTMLElement>(".zen-nav-row")).map((r) => r.dataset.id)).toEqual(["top", "one", "deep", "two"]);
  expect(ul.querySelector('[aria-current="location"]')!.getAttribute("data-id")).toBe("top");
  expect(ul.querySelector(".is-hover")!.getAttribute("data-id")).toBe("one");
  expect(outline().style.maxWidth).toBe("320px");
});

test("a click on the rail between the lines opens the outline at once", () => {
  mount();
  rail().dispatchEvent(new MouseEvent("click", { bubbles: true }));
  expect(outlineOpen()).toBe(true);
});

test("the outline lists the headings the rail left out", () => {
  mount(ITEMS, { height: 18 });
  fire(rail(), "pointerenter");
  vi.advanceTimersByTime(400);
  expect(outline().querySelectorAll(".zen-nav-row")).toHaveLength(4);
});

test("outline pick jumps and closes; show sidebar", () => {
  mount();
  rail().dispatchEvent(new MouseEvent("click", { bubbles: true }));
  outline().querySelector<HTMLElement>('[data-id="two"] .zen-nav-row')!.click();
  expect(jumps).toEqual(["two"]);
  expect(outlineOpen()).toBe(false);
  rail().dispatchEvent(new MouseEvent("click", { bubbles: true }));
  const foot = outline().querySelector<HTMLButtonElement>(".zen-rail-showsidebar")!;
  expect(foot.textContent).toBe("Show Sidebar ⌘\\");
  foot.click();
  expect(sidebarAsked).toBe(1);
});

test("click jumps via jump, also to the same heading again", () => {
  mount();
  lines()[1].click();
  lines()[1].click();
  expect(jumps).toEqual(["one", "one"]);
  expect(lines()[1].getAttribute("aria-current")).toBe("location"); // current at once
  expect(outlineOpen()).toBe(false); // a click on a line is not a click between lines
});

test("closing rules", () => {
  mount();
  const open = () => { rail().dispatchEvent(new MouseEvent("click", { bubbles: true })); expect(outlineOpen()).toBe(true); };
  // pointer off both for 300ms
  open();
  fire(rail(), "pointerleave");
  vi.advanceTimersByTime(299);
  expect(outlineOpen()).toBe(true);
  fire(outline(), "pointerenter"); // onto the outline: stays
  vi.advanceTimersByTime(1000);
  expect(outlineOpen()).toBe(true);
  fire(outline(), "pointerleave");
  vi.advanceTimersByTime(300);
  expect(outlineOpen()).toBe(false);
  // Esc, focus back on the rail
  open();
  outline().querySelector<HTMLElement>(".zen-nav-row")!.focus();
  key(document.body, "Escape");
  expect(outlineOpen()).toBe(false);
  expect(document.activeElement).toBe(lines()[0]);
  // a click outside
  open();
  document.body.dispatchEvent(new MouseEvent("mousedown", { bubbles: true }));
  expect(outlineOpen()).toBe(false);
  // another page
  open();
  handle.update({ items: [item(1, "x"), item(2, "y")], current: "x", side: "left", page: "b.md" });
  expect(outlineOpen()).toBe(false);
  // the sidebar opens
  open();
  handle.show(false);
  expect(outlineOpen()).toBe(false);
  // the label closes too
  handle.show(true);
  fire(lines()[0], "pointerenter");
  expect(label().hidden).toBe(false);
  fire(rail(), "pointerleave");
  vi.advanceTimersByTime(300);
  expect(label().hidden).toBe(true);
});

test("redraws on page change", () => {
  mount();
  handle.update({ items: [item(1, "p"), item(2, "q")], current: "q", side: "left", page: "b.md" });
  expect(lines().map((l) => l.dataset.id)).toEqual(["p", "q"]);
  expect(lines()[1].getAttribute("aria-current")).toBe("location");
});

test("the nav side can change while the outline is open", () => {
  mount();
  rail().dispatchEvent(new MouseEvent("click", { bubbles: true }));
  handle.update({ items: ITEMS, current: "top", side: "right", page: "a.md" });
  expect(outline().dataset.side).toBe("right");
  expect(outlineOpen()).toBe(true);
});

// ---- the nav feature drives the rail ----

const HTML = '<h1 id="notes">Notes</h1><p>x</p><h2 id="first">First part</h2><h3 id="deep">Deeper</h3><h2 id="second">Second</h2>';
const folder = (): Workspace => ({ root: "/docs", name: "docs", home: "README.md", tree: [{ title: "Home", path: "README.md", kind: "page", children: [] }] });
const single = (): Workspace => ({ root: "/dl", name: "n.md", home: "n.md", single: true, file: "n.md", tree: [{ title: "Notes", path: "n.md", kind: "page", children: [] }] });
const pageOf = (path: string, html = HTML): Page => ({ path, title: "T", html, frontmatter: {}, breadcrumb: [], assets: { css: [], js: [] }, warnings: [], layout: { name: "article", source: "" } });

let unmount: (() => void) | undefined;
afterEach(() => { unmount?.(); unmount = undefined; });

function mountNav(init: Partial<AppState> = {}, build?: { features: string[] }) {
  const frame = document.body.appendChild(document.createElement("div"));
  frame.className = "zen-frame";
  frame.dataset.navSide = "left";
  const sidebar = frame.appendChild(document.createElement("nav"));
  sidebar.className = "zen-sidebar";
  const navBody = sidebar.appendChild(document.createElement("div"));
  const content = frame.appendChild(document.createElement("div"));
  content.className = "zen-content";
  const header = content.appendChild(document.createElement("header"));
  const main = content.appendChild(document.createElement("main"));
  main.className = "zen-main";
  main.innerHTML = HTML;
  const slots: Slots = { nav: navBody, breadcrumb: header.appendChild(document.createElement("div")), actions: header.appendChild(document.createElement("div")), main };
  const store = createStore({ workspace: folder(), path: "README.md", anchor: "", page: pageOf("README.md"), ...init });
  const navigated: [string, string][] = [];
  const ctx: Ctx = { api: createFakeApi(build ? { build } : {}), store, brand: "Zenmark", navigate: (p, a = "") => { navigated.push([p, a]); store.set({ path: p, anchor: a }); } };
  unmount = navFeature.mount(slots, ctx);
  const setSidebar = (visible: boolean) => { sidebar.hidden = !visible; document.dispatchEvent(new CustomEvent(SIDEBAR_STATE, { detail: { visible } })); };
  return { frame, sidebar, main, store, navigated, setSidebar, slots };
}
const railShown = () => { const r = document.querySelector<HTMLElement>(".zen-rail"); return !!r && !r.hidden; };
const tick = async () => { await vi.advanceTimersByTimeAsync(0); };

test("shows when sidebar hidden and two headings", () => {
  const { setSidebar } = mountNav();
  expect(railShown()).toBe(false); // the sidebar is open
  setSidebar(false);
  expect(railShown()).toBe(true);
  expect(document.querySelectorAll(".zen-rail-line")).toHaveLength(4);
  setSidebar(true);
  expect(railShown()).toBe(false);
});

test("not with fewer than two headings", () => {
  const { setSidebar, store } = mountNav({ page: pageOf("README.md", '<h1 id="a">Only</h1><p>x</p>') });
  setSidebar(false);
  expect(railShown()).toBe(false);
  store.set({ page: pageOf("README.md", '<h1 id="a">One</h1><h2 id="b">Two</h2>') });
  expect(railShown()).toBe(true);
});

test("follows nav side; frame gets zen-frame-rail", async () => {
  const { frame, setSidebar } = mountNav();
  expect(frame.classList.contains("zen-frame-rail")).toBe(false);
  setSidebar(false);
  expect(frame.classList.contains("zen-frame-rail")).toBe(true);
  expect(document.querySelector<HTMLElement>(".zen-rail")!.dataset.side).toBe("left");
  frame.dataset.navSide = "right";
  await tick();
  expect(document.querySelector<HTMLElement>(".zen-rail")!.dataset.side).toBe("right");
  setSidebar(true);
  expect(frame.classList.contains("zen-frame-rail")).toBe(false);
});

test("the rail is in the content area, below the top bar", () => {
  const { setSidebar, slots } = mountNav();
  setSidebar(false);
  expect(document.querySelector(".zen-rail")!.closest(".zen-content")).toBe(slots.main.parentElement);
});

test("hidden states", async () => {
  // welcome screen: no workspace
  let t = mountNav({ workspace: null, page: undefined, path: "" });
  t.setSidebar(false);
  expect(railShown()).toBe(false);
  unmount?.(); document.body.replaceChildren();
  // loading: the page shown is not the path's
  t = mountNav({ page: pageOf("other.md") });
  t.setSidebar(false);
  expect(railShown()).toBe(false);
  t.store.set({ page: pageOf("README.md") });
  expect(railShown()).toBe(true);
  // Settings, Export: the main pane is hidden
  t.main.hidden = true;
  await tick();
  expect(railShown()).toBe(false);
  t.main.hidden = false;
  await tick();
  expect(railShown()).toBe(true);
  // the editor window
  t.store.set({ mode: "edit" });
  expect(railShown()).toBe(false);
  t.store.set({ mode: "read" });
  expect(railShown()).toBe(true);
  // switched off
  setRailEnabled(false);
  expect(railShown()).toBe(false);
  setRailEnabled(true);
  expect(railShown()).toBe(true);
  unmount?.(); document.body.replaceChildren();
  // a build without the reader
  t = mountNav({}, { features: ["nav"] });
  t.setSidebar(false);
  expect(railShown()).toBe(false);
});

test("single-file window shows rail", () => {
  const { setSidebar } = mountNav({ workspace: single(), path: "n.md", page: pageOf("n.md") });
  setSidebar(false);
  expect(railShown()).toBe(true);
});

test("redraws on page change", () => {
  const { setSidebar, store } = mountNav();
  setSidebar(false);
  store.set({ path: "b.md", page: pageOf("b.md", '<h1 id="x">X</h1><h2 id="y">Y</h2>') });
  expect(Array.from(document.querySelectorAll<HTMLElement>(".zen-rail-line")).map((l) => l.dataset.id)).toEqual(["x", "y"]);
});

test("click jumps via navigate and scrollIntoView", () => {
  const { setSidebar, main, navigated } = mountNav();
  const scroll = vi.fn();
  main.querySelector<HTMLElement>("#second")!.scrollIntoView = scroll;
  setSidebar(false);
  const line = () => document.querySelector<HTMLElement>('.zen-rail-line[data-id="second"]')!;
  line().click();
  expect(navigated).toEqual([["README.md", "second"]]);
  expect(scroll).toHaveBeenCalledTimes(1);
  expect(scroll.mock.calls[0][0]).toMatchObject({ block: "start" });
  line().click(); // the same heading again still scrolls
  expect(scroll).toHaveBeenCalledTimes(2);
});

test("does not navigate on scroll", () => {
  const { setSidebar, main, navigated } = mountNav();
  setSidebar(false);
  main.dispatchEvent(new Event("scroll"));
  vi.advanceTimersByTime(100);
  expect(navigated).toEqual([]);
});

test("the current line follows the anchor", () => {
  const { setSidebar, store } = mountNav();
  setSidebar(false);
  store.set({ anchor: "first" });
  expect(document.querySelector('.zen-rail-line[aria-current="location"]')!.getAttribute("data-id")).toBe("first");
});
