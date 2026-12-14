// @vitest-environment happy-dom
// The sidebar's search view (ui/folder-search): a third state beside Pages and Files.
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { createFakeApi } from "../../../../apps/zenmark/frontend/src/api/fake";
import type { NavNode, Workspace } from "../host";
import { createStore } from "../shell/store";
import type { Ctx, Slots } from "../shell/types";
import { item } from "./fixtures";
import { navFeature } from "./index";
import { SEARCH_AVAILABLE, SEARCH_OPEN, type SearchResult } from "./search";

const p = (title: string, path: string, children: NavNode[] = []): NavNode => ({ title, path, kind: "page", children });
const ws = (over: Partial<Workspace> = {}): Workspace => ({
  root: "/docs", name: "docs", home: "README.md",
  tree: [p("Home", "README.md", [p("Alpha", "guides/alpha.md"), p("Beta", "guides/beta.md")])],
  ...over,
});

const result = (over: Partial<SearchResult> = {}): SearchResult => ({
  pages: [
    { path: "README.md", title: "Home", matches: [
      { line: 3, col: 5, text: "the needle here", from: 4, to: 10, nth: 0 },
      { line: 9, col: 1, text: "needle again, needle", from: 0, to: 6, nth: 1 },
      { line: 9, col: 15, text: "needle again, needle", from: 14, to: 20, nth: 2 },
    ] },
    { path: "guides/beta.md", title: "Beta", hidden: true, matches: [{ line: 2, col: 1, text: "needle", from: 0, to: 6, nth: 0 }] },
  ],
  total: 4, truncated: false, skipped: 0, ...over,
});

let unmount: (() => void) | undefined;
let nav: HTMLElement;
let store: ReturnType<typeof createStore>;
let search: ReturnType<typeof vi.fn>;
let findOnPage: ReturnType<typeof vi.fn>;
let navigate: ReturnType<typeof vi.fn>;

function mount(o: { workspace?: Workspace; withSearch?: boolean; path?: string } = {}) {
  const api = Object.assign(createFakeApi(), { search });
  if (o.withSearch === false) delete (api as { search?: unknown }).search; // an app without folder search (the fake has one)
  store = createStore({ workspace: o.workspace ?? ws(), path: o.path ?? "README.md" });
  navigate = vi.fn((path: string) => store.set({ path }));
  findOnPage = vi.fn();
  const ctx = { api, store, brand: "Zenmark", navigate, findOnPage } as unknown as Ctx;
  const slot = () => document.body.appendChild(document.createElement("div"));
  const slots: Slots = { nav: slot(), breadcrumb: slot(), actions: slot(), main: slot() };
  unmount = navFeature.mount(slots, ctx);
  nav = slots.nav;
  return nav;
}

const open = () => document.dispatchEvent(new CustomEvent(SEARCH_OPEN));
const field = () => nav.querySelector<HTMLInputElement>(".zen-nav-search-field")!;
const view = () => nav.querySelector<HTMLElement>(".zen-nav-search")!;
const toggles = () => Array.from(nav.querySelectorAll<HTMLButtonElement>(".zen-nav-search-toggles button"));
const results = () => nav.querySelector<HTMLElement>(".zen-nav-search-results")!;
const rows = () => Array.from(results().querySelectorAll<HTMLElement>("[role=treeitem]"));
const matchRows = () => rows().filter((r) => r.dataset.kind === "page");
const count = () => nav.querySelector<HTMLElement>(".zen-nav-search-count")!;
const note = () => nav.querySelector<HTMLElement>(".zen-nav-search-note")!;
const type = (text: string) => { field().value = text; field().dispatchEvent(new Event("input", { bubbles: true })); };
const flush = async () => { await vi.advanceTimersByTimeAsync(0); };
const key = (target: Element, k: string, init: KeyboardEventInit = {}) =>
  target.dispatchEvent(new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true, ...init }));
const rowOf = (li: HTMLElement) => li.querySelector<HTMLElement>(":scope > .zen-nav-row")!;

beforeEach(() => {
  localStorage.clear();
  document.body.replaceChildren();
  vi.useFakeTimers();
  search = vi.fn(async () => result());
});
afterEach(() => { unmount?.(); unmount = undefined; vi.useRealTimers(); });

test("opens and closes: the view replaces the tree and the Pages | Files switch", () => {
  mount();
  expect(view().hidden).toBe(true);
  open();
  expect(view().hidden).toBe(false);
  expect(nav.querySelector<HTMLElement>(".zen-nav-tree")!.hidden).toBe(true);
  expect(nav.querySelector<HTMLElement>(".zen-nav-switch")!.hidden).toBe(true);
  expect(document.activeElement).toBe(field());
  expect(field().getAttribute("aria-label")).toBe("Search in folder");
  key(field(), "Escape");
  expect(view().hidden).toBe(true);
  expect(nav.querySelector<HTMLElement>(".zen-nav-tree")!.hidden).toBe(false);
  expect(nav.querySelector<HTMLElement>(".zen-nav-switch")!.hidden).toBe(false);
});

test("the button's event again, with the view open, focuses the field; a second ⇧⌘F does not close it", () => {
  mount();
  open();
  (nav.querySelector(".zen-nav-tree") as HTMLElement).focus();
  open();
  expect(view().hidden).toBe(false);
  expect(document.activeElement).toBe(field());
});

// ui/selection-menu: Search in Folder on selected text opens the view with that text in the field.
test("the event can carry the text to search for: it fills the field and searches", () => {
  mount();
  document.dispatchEvent(new CustomEvent(SEARCH_OPEN, { detail: { query: "needle in a haystack" } }));
  expect(view().hidden).toBe(false);
  expect(field().value).toBe("needle in a haystack");
  vi.advanceTimersByTime(0);
  expect(search).toHaveBeenCalledWith("needle in a haystack", expect.anything());
  // an event with no text leaves the last query as it was; one that is not text is ignored
  key(field(), "Escape");
  document.dispatchEvent(new CustomEvent(SEARCH_OPEN, { detail: { query: 42 } }));
  expect(field().value).toBe("needle in a haystack");
});

test("toggles: Aa, ab and Hidden pages are aria-pressed buttons in the Settings segment style", () => {
  mount();
  open();
  type("needle");
  vi.advanceTimersByTime(200);
  expect(toggles().map((b) => b.textContent)).toEqual(["Aa", "ab", "Hidden pages"]);
  expect(toggles().every((b) => b.classList.contains("zen-settings-segment-option"))).toBe(true);
  expect(toggles()[0].parentElement!.classList.contains("zen-settings-segment")).toBe(true);
  expect(toggles().map((b) => b.getAttribute("aria-pressed"))).toEqual(["false", "false", "false"]);
  expect(toggles().map((b) => b.getAttribute("aria-label"))).toEqual(["Match case", "Whole word", "Hidden pages"]);
  search.mockClear();
  toggles()[0].click();
  expect(toggles()[0].getAttribute("aria-pressed")).toBe("true");
  vi.advanceTimersByTime(200);
  expect(search).toHaveBeenLastCalledWith("needle", { case: true, word: false, hidden: false });
  toggles()[1].click();
  toggles()[2].click();
  vi.advanceTimersByTime(200);
  expect(search).toHaveBeenLastCalledWith("needle", { case: true, word: true, hidden: true });
  toggles()[0].click();
  expect(toggles()[0].getAttribute("aria-pressed")).toBe("false");
});

test("restores the tree: its scroll and its focus come back", () => {
  mount({ path: "guides/alpha.md" });
  const tree = nav.querySelector<HTMLElement>(".zen-nav-tree")!;
  tree.scrollTop = 37;
  const alpha = rowOf(item(tree, "guides/alpha.md"));
  alpha.focus();
  expect(document.activeElement).toBe(alpha);
  open();
  expect(document.activeElement).toBe(field());
  key(field(), "Escape");
  expect(document.activeElement).toBe(rowOf(item(tree, "guides/alpha.md")));
  expect(tree.scrollTop).toBe(37);
});

test("the search icon again (the event) while open does not lose the tree to restore", () => {
  mount();
  const alpha = rowOf(item(nav, "README.md"));
  alpha.focus();
  open();
  open();
  key(field(), "Escape");
  expect(document.activeElement).toBe(rowOf(item(nav, "README.md")));
});

test("debounce: the search runs 200 ms after the last key, once", async () => {
  mount();
  open();
  type("n");
  vi.advanceTimersByTime(150);
  type("ne");
  vi.advanceTimersByTime(150);
  type("nee");
  vi.advanceTimersByTime(199);
  expect(search).not.toHaveBeenCalled();
  vi.advanceTimersByTime(1);
  expect(search).toHaveBeenCalledTimes(1);
  expect(search).toHaveBeenCalledWith("nee", { case: false, word: false, hidden: false });
  await flush();
});

test("a newer search wins: an older answer arriving late is dropped", async () => {
  const pending: Array<(r: SearchResult) => void> = [];
  search.mockImplementation(() => new Promise<SearchResult>((res) => pending.push(res)));
  mount();
  open();
  type("a");
  vi.advanceTimersByTime(200);
  type("ab");
  vi.advanceTimersByTime(200);
  expect(pending).toHaveLength(2);
  pending[1](result({ pages: [{ path: "README.md", title: "Home", matches: [{ line: 1, col: 1, text: "ab new", from: 0, to: 2, nth: 0 }] }], total: 1 }));
  await flush();
  pending[0](result());
  await flush();
  expect(matchRows()).toHaveLength(1);
  expect(matchRows()[0].textContent).toBe("ab new");
  expect(count().textContent).toBe("1 match in 1 page");
});

test("the last query is remembered per folder and shown selected", async () => {
  mount();
  open();
  type("needle");
  vi.advanceTimersByTime(200);
  await flush();
  expect(localStorage.getItem("zen.search.query:/docs")).toBe("needle");
  key(field(), "Escape");
  open();
  expect(field().value).toBe("needle");
  expect(field().selectionStart).toBe(0);
  expect(field().selectionEnd).toBe(6);
  unmount?.(); document.body.replaceChildren();
  mount({ workspace: ws({ root: "/other" }) });
  open();
  expect(field().value).toBe("");
});

test("rows and counts: a group per page with its count, a row per match, the line with the match marked", async () => {
  mount();
  open();
  type("needle");
  vi.advanceTimersByTime(200);
  await flush();
  const tree = results().querySelector("[role=tree]")!;
  expect(tree.getAttribute("aria-label")).toBe("Search results");
  const groups = rows().filter((r) => r.dataset.kind === "group");
  expect(groups).toHaveLength(2);
  expect(groups.every((g) => g.getAttribute("aria-expanded") === "true")).toBe(true);
  expect(rowOf(groups[0]).querySelector(".zen-nav-label")!.textContent).toBe("Home");
  expect(rowOf(groups[0]).title).toBe("README.md");
  expect(rowOf(groups[0]).querySelector(".zen-nav-badge")!.textContent).toBe("3");
  const hiddenBadge = rowOf(groups[1]).querySelector(".zen-nav-badge")!.textContent!;
  expect(hiddenBadge).toContain("hidden");
  expect(matchRows()).toHaveLength(4);
  const first = rowOf(matchRows()[0]).querySelector(".zen-nav-label")!;
  expect(first.textContent).toBe("the needle here");
  expect(first.querySelector("mark")!.textContent).toBe("needle");
  const second = rowOf(matchRows()[1]).querySelector(".zen-nav-label")!; // a line with the match at its start
  expect(second.querySelector("mark")!.textContent).toBe("needle");
  expect(second.textContent).toBe("needle again, needle");
  expect(second.querySelector("mark")!.nextSibling!.textContent).toBe(" again, needle");
  const third = rowOf(matchRows()[2]).querySelector(".zen-nav-label")!; // the same line, the second match
  expect(third.querySelector("mark")!.previousSibling!.textContent).toBe("needle again, ");
  expect(count().textContent).toBe("4 matches in 2 pages");
  expect(count().getAttribute("aria-live")).toBe("polite");
});

test("the match is marked, never HTML", async () => {
  const evil = `<img src=x onerror="alert(1)"> <b>needle</b>`;
  const from = evil.indexOf("needle");
  search.mockResolvedValue(result({
    pages: [{ path: "README.md", title: `<i>Home</i>`, matches: [{ line: 1, col: 1, text: evil, from, to: from + 6, nth: 0 }] }], total: 1,
  }));
  mount();
  open();
  type("needle");
  vi.advanceTimersByTime(200);
  await flush();
  expect(results().querySelector("img, b, i")).toBeNull();
  const label = rowOf(matchRows()[0]).querySelector(".zen-nav-label")!;
  expect(label.textContent).toBe(evil);
  expect(label.querySelector("mark")!.textContent).toBe("needle");
  expect(rowOf(rows()[0]).textContent).toContain("<i>Home</i>");
});

test("a span that does not fit the text marks nothing and breaks nothing", async () => {
  search.mockResolvedValue(result({ pages: [{ path: "README.md", title: "Home", matches: [{ line: 1, col: 1, text: "short", from: 40, to: 50, nth: 0 }] }], total: 1 }));
  mount();
  open();
  type("x");
  vi.advanceTimersByTime(200);
  await flush();
  expect(rowOf(matchRows()[0]).textContent).toBe("short");
});

test("keys: ↓ from the field to the first result, the tree's keys, ← folds a page, Esc goes back to the field", async () => {
  mount();
  open();
  type("needle");
  vi.advanceTimersByTime(200);
  await flush();
  key(field(), "ArrowDown");
  expect(document.activeElement).toBe(rowOf(rows()[0]));
  key(document.activeElement!, "ArrowDown");
  expect(document.activeElement).toBe(rowOf(rows()[1]));
  key(document.activeElement!, "End");
  expect(document.activeElement).toBe(rowOf(rows()[rows().length - 1]));
  key(document.activeElement!, "Home");
  expect(document.activeElement).toBe(rowOf(rows()[0]));
  key(document.activeElement!, "ArrowLeft");
  expect(rows()[0].getAttribute("aria-expanded")).toBe("false");
  key(document.activeElement!, "ArrowRight");
  expect(rows()[0].getAttribute("aria-expanded")).toBe("true");
  key(document.activeElement!, "Escape");
  expect(document.activeElement).toBe(field());
  expect(view().hidden).toBe(false); // Esc in the results does not close the view
});

test("opens a match: the page, then its Find bar with the query and the match's number; the focus stays in the results", async () => {
  mount({ path: "guides/alpha.md" });
  open();
  type("needle");
  vi.advanceTimersByTime(200);
  await flush();
  toggles()[0].click();
  vi.advanceTimersByTime(200);
  await flush();
  const third = matchRows()[2];
  rowOf(third).focus();
  key(rowOf(third), "Enter");
  expect(navigate).toHaveBeenCalledWith("README.md");
  expect(findOnPage).toHaveBeenCalledWith("needle", 2, { case: true, word: false });
  expect(results().contains(document.activeElement)).toBe(true);
  expect(document.activeElement).toBe(rowOf(matchRows()[2]));
  // a click does the same, on a page that is already open the page stays
  navigate.mockClear();
  findOnPage.mockClear();
  rowOf(matchRows()[1]).click();
  expect(navigate).not.toHaveBeenCalled();
  expect(findOnPage).toHaveBeenCalledWith("needle", 1, { case: true, word: false });
});

test("Enter on a page row folds it; it does not open", async () => {
  mount();
  open();
  type("needle");
  vi.advanceTimersByTime(200);
  await flush();
  rowOf(rows()[0]).focus();
  key(rowOf(rows()[0]), "Enter");
  expect(navigate).not.toHaveBeenCalled();
  expect(rows()[0].getAttribute("aria-expanded")).toBe("false");
});

test("states: empty, searching after 300 ms, none, cut short, error", async () => {
  let release: (r: SearchResult) => void = () => {};
  search.mockImplementation(() => new Promise<SearchResult>((res) => { release = res; }));
  mount();
  open();
  expect(note().textContent).toBe("Search the pages of this folder");
  expect(note().classList.contains("zen-nav-empty")).toBe(true);
  type("zzz");
  vi.advanceTimersByTime(200);
  vi.advanceTimersByTime(299);
  expect(note().textContent).not.toBe("Searching…");
  vi.advanceTimersByTime(1);
  expect(note().textContent).toBe("Searching…");
  release({ pages: [], total: 0, truncated: false, skipped: 0 });
  await flush();
  expect(note().textContent).toBe("No matches");
  expect(count().textContent).toBe("");

  search.mockResolvedValue(result({ truncated: true }));
  type("needle");
  vi.advanceTimersByTime(200);
  await flush();
  expect(note().textContent).toBe("More matches not shown: refine the search");
  expect(matchRows().length).toBeGreaterThan(0);

  type("");
  vi.advanceTimersByTime(200);
  await flush();
  expect(note().textContent).toBe("Search the pages of this folder");
  expect(rows()).toHaveLength(0);
  expect(search).toHaveBeenCalledTimes(2); // an empty field searches nothing

  search.mockRejectedValue(new Error("the folder is gone"));
  type("x");
  vi.advanceTimersByTime(200);
  await flush();
  const status = nav.querySelector<HTMLElement>(".zen-nav-status")!;
  expect(status.getAttribute("role")).toBe("alert");
  expect(status.textContent).toBe("the folder is gone");
  expect(note().textContent).not.toBe("Searching…");
});

test("stays current: a changed workspace runs the search again and keeps the selected row", async () => {
  mount();
  open();
  type("needle");
  vi.advanceTimersByTime(200);
  await flush();
  rowOf(matchRows()[1]).focus();
  search.mockClear();
  store.set({ workspace: ws() });
  await flush();
  expect(search).toHaveBeenCalledTimes(1);
  await flush();
  expect(document.activeElement).toBe(rowOf(matchRows()[1]));
  // a closed view does not search
  key(field(), "Escape");
  search.mockClear();
  store.set({ workspace: ws() });
  await flush();
  expect(search).not.toHaveBeenCalled();
});

test("another folder closes the view", async () => {
  mount();
  open();
  store.set({ workspace: ws({ root: "/other" }) });
  expect(view().hidden).toBe(true);
});

test("no search in one-file mode, nor without the api's search", () => {
  mount({ workspace: ws({ single: true, file: "a.md" }) });
  open();
  expect(view().hidden).toBe(true);
  unmount?.(); document.body.replaceChildren();
  mount({ withSearch: false });
  open();
  expect(view().hidden).toBe(true);
});

test("the nav tells the header whether search is there: a folder and the api's search", () => {
  const seen: boolean[] = [];
  const on = (e: Event) => seen.push((e as CustomEvent<boolean>).detail);
  document.addEventListener(SEARCH_AVAILABLE, on);
  mount();
  expect(seen[seen.length - 1]).toBe(true);
  store.set({ workspace: ws({ single: true, file: "a.md" }) });
  expect(seen[seen.length - 1]).toBe(false);
  store.set({ workspace: null });
  expect(seen[seen.length - 1]).toBe(false);
  document.removeEventListener(SEARCH_AVAILABLE, on);
});
