// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { KitHost } from "../host";
import { SEARCH_OPEN } from "../nav/search";
import { mountSelectionMenu, SELECTION_WAIT, type SelectionMenuOptions } from "./index";
import type { SelectionInfo } from "./entries";

const FEATURES = ["reader", "nav", "find", "editor", "inspector"];
let info: SelectionInfo;
let infoDelay = 0;
let addWord: ReturnType<typeof vi.fn>;
let removeWord: ReturnType<typeof vi.fn>;
let selectionInfo: ReturnType<typeof vi.fn>;
let clip: string[];
let listeners: Record<string, () => void>;

function makeHost(features = FEATURES): KitHost {
  return {
    build: { features } as KitHost["build"],
    selectionInfo,
    addWord,
    removeWord,
    search: async () => ({ pages: [], total: 0, truncated: false, skipped: 0 }),
    openEditor: vi.fn(async () => undefined),
    on: (event: string, fn: () => void) => { listeners[event] = fn; return () => { delete listeners[event]; }; },
  } as unknown as KitHost;
}

beforeEach(() => {
  document.body.replaceChildren();
  info = { misspelt: true, term: "", glossaries: ["g"] };
  infoDelay = 0;
  clip = [];
  listeners = {};
  selectionInfo = vi.fn(() => new Promise((resolve) => (infoDelay ? setTimeout(() => resolve(info), infoDelay) : resolve(info))));
  addWord = vi.fn(async () => undefined);
  removeWord = vi.fn(async () => undefined);
  Object.defineProperty(navigator, "clipboard", { value: { writeText: async (t: string) => { clip.push(t); } }, configurable: true });
  Object.defineProperty(window, "innerWidth", { value: 900, configurable: true });
  Object.defineProperty(window, "innerHeight", { value: 700, configurable: true });
});
afterEach(() => { vi.useRealTimers(); document.getSelection()?.removeAllRanges(); });

const settle = async () => { for (let i = 0; i < 5; i++) await Promise.resolve(); };
const menu = () => document.querySelector<HTMLElement>("[role=menu]");
const items = () => Array.from(document.querySelectorAll<HTMLElement>("[role=menuitem]"));
const labels = () => items().map((i) => i.textContent);
const click = (label: string) => items().find((i) => i.textContent === label)!.click();
const status = () => document.querySelector<HTMLElement>(".zen-sel-status");

type Reader = { article: HTMLElement; p: HTMLElement; text: Text; mount(o?: Partial<SelectionMenuOptions>): { open(): boolean; destroy(): void } };
function reader(html = "<p>Hello Teh world and more</p>"): Reader {
  document.body.innerHTML = `<main><article id="a">${html}</article><button id="before">before</button></main>`;
  const article = document.getElementById("a")!;
  const p = article.querySelector("p")!;
  return {
    article, p, text: p.firstChild as Text,
    mount: (o = {}) => mountSelectionMenu({ doc: document, host: makeHost(), where: "reader", target: article, page: () => ({ path: "docs/page.md", title: "The Page" }), find: vi.fn(), navigate: vi.fn(), newTerm: vi.fn(), ...o }),
  };
}
function select(node: Node, from: number, to: number, endNode: Node = node): void {
  const r = document.createRange();
  r.setStart(node, from);
  r.setEnd(endNode, to);
  const s = document.getSelection()!;
  s.removeAllRanges();
  s.addRange(r);
}
function contextmenu(target: Element, init: MouseEventInit = {}): MouseEvent {
  const e = new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 40, clientY: 50, ...init });
  target.dispatchEvent(e);
  return e;
}

// Behaviour 1
test("right-click on the selected text of a page opens the selection menu at the pointer", async () => {
  const r = reader();
  r.mount();
  select(r.text, 6, 9); // "Teh"
  const e = contextmenu(r.p);
  expect(e.defaultPrevented).toBe(true);
  const m = menu()!;
  expect(m.getAttribute("aria-label")).toBe("Selection");
  expect(m.style.left).toBe("40px");
  expect(m.style.top).toBe("50px");
  expect(labels()).toContain("Copy");
  await settle();
  expect(selectionInfo).toHaveBeenCalledWith("docs/page.md", "Teh");
  expect(labels()).toContain("Add “Teh” to My Dictionary");
});

test("⌃-click is a contextmenu event with ctrlKey: it opens too", () => {
  const r = reader();
  r.mount();
  select(r.text, 6, 9);
  expect(contextmenu(r.p, { ctrlKey: true, button: 0 }).defaultPrevented).toBe(true);
  expect(menu()).not.toBeNull();
});

test("nothing appears on its own when text is selected", () => {
  const r = reader();
  r.mount();
  select(r.text, 6, 9);
  document.dispatchEvent(new Event("selectionchange"));
  r.article.dispatchEvent(new MouseEvent("mouseup", { bubbles: true }));
  expect(menu()).toBeNull();
  expect(selectionInfo).not.toHaveBeenCalled();
});

// Behaviour 2
test("with no selection, outside the selection or with ⇧ held, the system's menu is left alone", () => {
  const r = reader("<p>Hello Teh world</p><p id=other>Another paragraph</p>");
  r.mount();
  // no selection
  expect(contextmenu(r.p).defaultPrevented).toBe(false);
  // a collapsed caret
  select(r.text, 3, 3);
  expect(contextmenu(r.p).defaultPrevented).toBe(false);
  // white space only
  select(r.text, 5, 6);
  expect(contextmenu(r.p).defaultPrevented).toBe(false);
  // outside the selection
  select(r.text, 6, 9);
  expect(contextmenu(document.getElementById("other")!).defaultPrevented).toBe(false);
  // ⇧ held
  expect(contextmenu(r.p, { shiftKey: true }).defaultPrevented).toBe(false);
  expect(menu()).toBeNull();
});

// Behaviour 8
test("text in controls, the page's chrome and plugin frames does not open the menu; code, tables and blocks do", () => {
  const r = reader(`<p>Text</p><div data-zen-ui><span id=ui>Copy page</span></div><input id=in value="control text"><iframe id=fr></iframe>
    <pre><code id=code>let answer = 42</code></pre><table><tr><td id=cell>cell text</td></tr></table><div class="zen-block" id=blk>block text</div>`);
  r.mount();
  const sel = (id: string) => { const n = document.getElementById(id)!; select(n.firstChild ?? n, 0, 4); return n; };
  // everything is selected, so every target is inside the selection: only the kind of target decides
  select(r.article, 0, r.article.childNodes.length);
  for (const id of ["ui", "in", "fr"]) expect(contextmenu(document.getElementById(id)!).defaultPrevented, id).toBe(false);
  for (const id of ["code", "cell", "blk"]) {
    document.querySelector("[role=menu]")?.remove();
    expect(contextmenu(sel(id)).defaultPrevented, id).toBe(true);
  }
});

test("a selection that starts in one block and ends in another still opens the menu, and Copy gives the whole text", async () => {
  const r = reader("<p id=one>first block</p><p id=two>second block</p>");
  r.mount();
  const one = document.getElementById("one")!.firstChild!;
  const two = document.getElementById("two")!.firstChild!;
  select(one, 6, 6, two); // "block" … "second"
  const e = contextmenu(document.getElementById("two")!);
  expect(e.defaultPrevented).toBe(true);
  click("Copy");
  await settle();
  expect(clip[0]).toContain("block");
  expect(clip[0]).toContain("second");
});

test("a selection that starts in the chrome does not open the menu", () => {
  const r = reader(`<div data-zen-ui><span id=ui>Copy page</span></div><p id=t>Text here</p>`);
  r.mount();
  select(document.getElementById("ui")!.firstChild!, 2, 3, document.getElementById("t")!.firstChild!);
  expect(contextmenu(document.getElementById("t")!).defaultPrevented).toBe(false);
});

// Behaviour 3
test("opening the menu keeps the selection; closing returns the focus and the selection", () => {
  const r = reader();
  r.mount();
  document.getElementById("before")!.focus();
  select(r.text, 6, 9);
  contextmenu(r.p);
  expect(document.activeElement!.getAttribute("role")).toBe("menuitem");
  expect(document.getSelection()!.toString()).toBe("Teh");
  // something moved the selection while the menu was open; Esc puts it back
  document.getSelection()!.removeAllRanges();
  document.activeElement!.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
  expect(menu()).toBeNull();
  expect(document.getSelection()!.toString()).toBe("Teh");
  expect(document.activeElement!.id).toBe("before");
});

test("moving through the items keeps the page's selection: macOS drops it each time the focus moves", async () => {
  const r = reader();
  r.mount();
  select(r.text, 6, 9);
  contextmenu(r.p);
  await settle();
  for (const i of items().slice(1, 3)) {
    document.getSelection()!.removeAllRanges(); // what WebKit does as the focus leaves an item
    i.focus();
    expect(document.getSelection()!.toString()).toBe("Teh");
    expect(document.activeElement).toBe(i);
  }
  // a press on an item (a disabled one too) must not start a selection of its own
  const press = new MouseEvent("mousedown", { bubbles: true, cancelable: true });
  items()[1].dispatchEvent(press);
  expect(press.defaultPrevented).toBe(true);
});

test("the editor draws the selection while the menu has the focus, and gets the focus back unless it is gone", () => {
  const ta = document.createElement("textarea");
  ta.value = "one Teh three";
  document.body.append(ta);
  const paint = vi.fn();
  const m = mountSelectionMenu({ doc: document, host: makeHost(), where: "editor", target: ta, page: () => ({ path: "docs/page.md", title: "The Page" }), paint });
  ta.focus();
  ta.setSelectionRange(4, 7);
  contextmenu(ta);
  expect(paint.mock.calls).toEqual([[{ start: 4, end: 7 }]]);
  document.dispatchEvent(new Event("scroll")); // closes without a choice
  expect(menu()).toBeNull();
  expect(paint).toHaveBeenLastCalledWith(null);
  expect(document.activeElement).toBe(ta);
  expect([ta.selectionStart, ta.selectionEnd]).toEqual([4, 7]);
  contextmenu(ta);
  m.destroy();
  expect(paint).toHaveBeenLastCalledWith(null);
  expect(document.activeElement).not.toBe(ta);
});

test("running an item closes the menu first, with the selection back where it was", async () => {
  const r = reader();
  r.mount();
  select(r.text, 6, 9);
  contextmenu(r.p);
  await settle();
  document.getSelection()!.removeAllRanges();
  click("Copy");
  expect(menu()).toBeNull();
  expect(document.getSelection()!.toString()).toBe("Teh");
});

test("the editor: the selection of the textarea survives the menu and the text is not touched", () => {
  const ta = document.createElement("textarea");
  ta.value = "one Teh three";
  document.body.append(ta);
  const input = vi.fn();
  ta.addEventListener("input", input);
  mountSelectionMenu({ doc: document, host: makeHost(), where: "editor", target: ta, page: () => ({ path: "docs/page.md", title: "The Page" }), find: vi.fn() });
  ta.focus();
  ta.setSelectionRange(4, 7);
  expect(contextmenu(ta).defaultPrevented).toBe(true);
  expect(document.activeElement).not.toBe(ta);
  expect(labels().slice(0, 3)).toEqual(["Cut", "Copy", "Copy as Quote"]);
  document.activeElement!.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
  expect(document.activeElement).toBe(ta);
  expect([ta.selectionStart, ta.selectionEnd]).toEqual([4, 7]);
  expect(ta.value).toBe("one Teh three");
  expect(input).not.toHaveBeenCalled();
  // no selection in the textarea: the system's menu
  ta.setSelectionRange(4, 4);
  expect(contextmenu(ta).defaultPrevented).toBe(false);
});

test("the editor's Cut copies, then removes the range through the owner (one undo step); text that changed is left alone", async () => {
  const ta = document.createElement("textarea");
  ta.value = "one Teh three";
  document.body.append(ta);
  const cut = vi.fn();
  mountSelectionMenu({ doc: document, host: makeHost(), where: "editor", target: ta, page: () => ({ path: "p.md", title: "P" }), cut });
  ta.focus();
  ta.setSelectionRange(4, 7);
  contextmenu(ta);
  click("Cut");
  await settle();
  expect(clip).toEqual(["Teh"]);
  expect(cut).toHaveBeenCalledWith({ start: 4, end: 7 });
  // the text changed under an open menu
  contextmenu(ta);
  ta.value = "one XXX three";
  click("Cut");
  await settle();
  expect(cut).toHaveBeenCalledTimes(1);
  expect(status()!.textContent).toContain("changed");
});

// Keyboard
test("⇧F10, the context-menu key and Edit › Selection Actions… open it under the end of the selection", () => {
  const r = reader();
  r.mount();
  for (const key of [{ key: "F10", shiftKey: true }, { key: "ContextMenu" }]) {
    select(r.text, 6, 9);
    const e = new KeyboardEvent("keydown", { ...key, bubbles: true, cancelable: true });
    r.p.dispatchEvent(e);
    expect(e.defaultPrevented, key.key).toBe(true);
    expect(menu(), key.key).not.toBeNull();
    menu()!.remove();
  }
  select(r.text, 6, 9);
  listeners["menu:selection-actions"]();
  expect(menu()).not.toBeNull();
});

test("the keys do nothing without a selection in this page", () => {
  const r = reader();
  r.mount();
  const e = new KeyboardEvent("keydown", { key: "F10", shiftKey: true, bubbles: true, cancelable: true });
  r.p.dispatchEvent(e);
  expect(e.defaultPrevented).toBe(false);
  listeners["menu:selection-actions"]();
  expect(menu()).toBeNull();
  // a plain F10 is not ours
  select(r.text, 6, 9);
  const f = new KeyboardEvent("keydown", { key: "F10", bubbles: true, cancelable: true });
  r.p.dispatchEvent(f);
  expect(f.defaultPrevented).toBe(false);
});

test("the menu event is for the window in front only", () => {
  const r = reader();
  r.mount({ hasFocus: () => false });
  select(r.text, 6, 9);
  listeners["menu:selection-actions"]();
  expect(menu()).toBeNull();
});

// Behaviour 6
test("the menu opens at once; items that need selectionInfo are disabled until it answers", async () => {
  vi.useFakeTimers();
  infoDelay = 100;
  const r = reader();
  r.mount();
  select(r.text, 6, 9);
  contextmenu(r.p);
  const add = () => items().find((i) => i.textContent === "Add “Teh” to My Dictionary")!;
  expect(add().getAttribute("aria-disabled")).toBe("true");
  expect(items().find((i) => i.textContent === "Copy")!.getAttribute("aria-disabled")).toBeNull();
  await vi.advanceTimersByTimeAsync(100);
  expect(add().getAttribute("aria-disabled")).toBeNull();
});

test("after 300 ms without an answer they stay disabled, even when it comes later", async () => {
  vi.useFakeTimers();
  infoDelay = SELECTION_WAIT + 200;
  expect(SELECTION_WAIT).toBe(300);
  const r = reader();
  r.mount();
  select(r.text, 6, 9);
  contextmenu(r.p);
  await vi.advanceTimersByTimeAsync(SELECTION_WAIT + 300);
  const add = items().find((i) => i.textContent === "Add “Teh” to My Dictionary")!;
  expect(add.getAttribute("aria-disabled")).toBe("true");
  add.click();
  expect(addWord).not.toHaveBeenCalled();
});

test("the focus stays on its item when the answer redraws the menu", async () => {
  vi.useFakeTimers();
  infoDelay = 50;
  const r = reader();
  r.mount();
  select(r.text, 6, 9);
  contextmenu(r.p);
  items().find((i) => i.textContent === "Copy as Quote")!.focus();
  await vi.advanceTimersByTimeAsync(60);
  expect(document.activeElement!.textContent).toBe("Copy as Quote");
});

test("a failed selectionInfo leaves the items disabled and shows no error", async () => {
  selectionInfo = vi.fn(async () => { throw new Error("no"); });
  const r = reader();
  r.mount();
  select(r.text, 6, 9);
  contextmenu(r.p);
  await settle();
  expect(items().find((i) => i.textContent === "Add “Teh” to My Dictionary")!.getAttribute("aria-disabled")).toBe("true");
  expect(status()).toBeNull();
});

// Behaviours 7, 13
test("Copy as Quote puts the quote and the link on the clipboard", async () => {
  const r = reader();
  r.mount();
  select(r.text, 0, 11);
  contextmenu(r.p);
  click("Copy as Quote");
  await settle();
  expect(clip).toEqual(["> Hello Teh w\n\n— [The Page](docs/page.md)"]);
});

test("Add to the dictionary calls the host and says so, with Undo", async () => {
  const r = reader();
  r.mount();
  select(r.text, 6, 9);
  contextmenu(r.p);
  await settle();
  click("Add “Teh” to This Folder's Dictionary");
  await settle();
  expect(addWord).toHaveBeenCalledWith("Teh", false);
  const s = status()!;
  expect(s.getAttribute("role")).toBe("status");
  expect(s.textContent).toContain("Added “Teh” to this folder's dictionary");
  const undo = Array.from(s.querySelectorAll("button")).find((b) => b.textContent === "Undo")!;
  undo.click();
  await settle();
  expect(removeWord).toHaveBeenCalledWith("Teh", false);
  expect(status()?.textContent ?? "").not.toContain("Added");
});

test("Add to My Dictionary says so too; a failure is an alert and changes nothing else", async () => {
  const r = reader();
  r.mount();
  select(r.text, 6, 9);
  contextmenu(r.p);
  await settle();
  click("Add “Teh” to My Dictionary");
  await settle();
  expect(addWord).toHaveBeenCalledWith("Teh", true);
  expect(status()!.textContent).toContain("Added “Teh” to my dictionary");

  addWord = vi.fn(async () => { throw new Error("settings.yml is not valid YAML"); });
  r.mount();
  select(r.text, 6, 9);
  contextmenu(r.p);
  await settle();
  click("Add “Teh” to My Dictionary");
  await settle();
  expect(status()!.getAttribute("role")).toBe("alert");
  expect(status()!.textContent).toContain("not valid YAML");
});

test("the status line takes the text as text, never as HTML", async () => {
  const r = reader("<p>x <b>y</b></p>");
  r.mount();
  const t = r.p.firstChild as Text;
  info = { misspelt: true, term: "", glossaries: [] };
  t.data = "<img src=x onerror=1> ok";
  select(t, 0, 5);
  contextmenu(r.p);
  await settle();
  expect(document.querySelector("[role=menu] img")).toBeNull();
  click("Add “<img” to My Dictionary");
  await settle();
  expect(document.querySelector(".zen-sel-status img")).toBeNull();
  expect(status()!.textContent).toContain("<img");
});

// Behaviours 16, 18
test("New Glossary Term… asks the shell for its dialog with the selected text and the nearest glossary", async () => {
  const newTerm = vi.fn();
  const r = reader("<p>Hello Alpha beta world</p>");
  r.mount({ newTerm });
  info = { misspelt: false, term: "", glossaries: ["docs/words", "g"] };
  select(r.text, 6, 16); // "Alpha beta"
  contextmenu(r.p);
  await settle();
  click("New Glossary Term…");
  expect(newTerm).toHaveBeenCalledWith("docs/words", "Alpha beta");
});

test("Open Term goes to the term's page in the reader and to its own editor window from the editor", async () => {
  const navigate = vi.fn();
  const r = reader("<p>Hello Alpha world</p>");
  r.mount({ navigate });
  info = { misspelt: false, term: "g/alpha.md", glossaries: ["g"] };
  select(r.text, 6, 11);
  contextmenu(r.p);
  await settle();
  click("Open Term “Alpha”");
  expect(navigate).toHaveBeenCalledWith("g/alpha.md");

  const ta = document.createElement("textarea");
  ta.value = "see Alpha here";
  document.body.append(ta);
  const host = makeHost();
  mountSelectionMenu({ doc: document, host, where: "editor", target: ta, page: () => ({ path: "p.md", title: "P" }) });
  ta.focus();
  ta.setSelectionRange(4, 9);
  contextmenu(ta);
  await settle();
  click("Open Term “Alpha”");
  expect(host.openEditor).toHaveBeenCalledWith("g/alpha.md");
});

// Find and search
test("Find on This Page hands the text to the page's find bar; Search in Folder seeds the sidebar's search", async () => {
  const find = vi.fn();
  const r = reader();
  r.mount({ find });
  select(r.text, 6, 9);
  contextmenu(r.p);
  await settle();
  click("Find on This Page");
  expect(find).toHaveBeenCalledWith("Teh");
  const seen: unknown[] = [];
  document.addEventListener(SEARCH_OPEN, (e) => seen.push((e as CustomEvent).detail), { once: true });
  select(r.text, 6, 9);
  contextmenu(r.p);
  await settle();
  click("Search in Folder");
  expect(seen).toEqual([{ query: "Teh" }]);
});

// The page changing on disk while the menu is open
test("when the page is drawn again under an open menu, the menu still acts on the text it was opened for", async () => {
  const r = reader();
  r.mount();
  select(r.text, 6, 9);
  contextmenu(r.p);
  await settle();
  r.article.innerHTML = "<p>Completely new text</p>";
  click("Copy");
  await settle();
  expect(clip).toEqual(["Teh"]);
  expect(menu()).toBeNull();
});

test("destroy removes the listeners, the menu and the status line", async () => {
  const r = reader();
  const m = r.mount();
  select(r.text, 6, 9);
  contextmenu(r.p);
  await settle();
  click("Add “Teh” to My Dictionary");
  await settle();
  contextmenu(r.p);
  m.destroy();
  expect(menu()).toBeNull();
  expect(status()).toBeNull();
  expect(contextmenu(r.p).defaultPrevented).toBe(false);
  expect(listeners["menu:selection-actions"]).toBeUndefined();
});

test("a page opened alone: My Dictionary, the clipboard group and Find", async () => {
  info = { misspelt: true, term: "", glossaries: [] };
  const r = reader();
  r.mount({ folder: false, newTerm: undefined, navigate: undefined });
  select(r.text, 6, 9);
  contextmenu(r.p);
  await settle();
  expect(labels()).toEqual(["Copy", "Copy as Quote", "Add “Teh” to My Dictionary", "Find on This Page"]);
});

// macOS WebKit selects the word under the pointer on a right-click (or ⌃-click) outside the selection, after the press and
// before contextmenu: the menu is ours only when the press found the selection already there and left it as it was.
function press(target: Element, init: MouseEventInit = {}): void {
  target.dispatchEvent(new MouseEvent("mousedown", { bubbles: true, cancelable: true, button: 2, buttons: 2, clientX: 40, clientY: 50, ...init }));
}
const PRESSES: [string, MouseEventInit][] = [["right-click", {}], ["⌃-click", { button: 0, buttons: 1, ctrlKey: true }]];

for (const [name, init] of PRESSES) {
  test(`reader, ${name}: nothing selected before, the press selected a word: the system's menu`, () => {
    const r = reader();
    r.mount();
    press(r.p, init);
    select(r.text, 6, 9); // what the web view does
    expect(contextmenu(r.p, init).defaultPrevented).toBe(false);
    expect(menu()).toBeNull();
  });

  test(`reader, ${name}: other text was selected and the press changed it: the system's menu`, () => {
    const r = reader();
    r.mount();
    select(r.text, 0, 5);
    press(r.p, init);
    select(r.text, 6, 9);
    expect(contextmenu(r.p, init).defaultPrevented).toBe(false);
    expect(menu()).toBeNull();
  });

  test(`reader, ${name}: the selection is as it was before the press: our menu`, () => {
    const r = reader();
    r.mount();
    select(r.text, 6, 9);
    press(r.p, init);
    expect(contextmenu(r.p, init).defaultPrevented).toBe(true);
    expect(menu()).not.toBeNull();
  });

  test(`editor, ${name}: the press selected a word, or changed the range: the system's menu; unchanged: our menu`, () => {
    const ta = document.createElement("textarea");
    ta.value = "one Teh three";
    document.body.append(ta);
    mountSelectionMenu({ doc: document, host: makeHost(), where: "editor", target: ta, page: () => ({ path: "p.md", title: "P" }) });
    ta.focus();
    ta.setSelectionRange(0, 0);
    press(ta, init);
    ta.setSelectionRange(4, 7);
    expect(contextmenu(ta, init).defaultPrevented).toBe(false);
    ta.setSelectionRange(0, 3);
    press(ta, init);
    ta.setSelectionRange(4, 7);
    expect(contextmenu(ta, init).defaultPrevented).toBe(false);
    expect(menu()).toBeNull();
    ta.setSelectionRange(4, 7);
    press(ta, init);
    expect(contextmenu(ta, init).defaultPrevented).toBe(true);
    expect(menu()).not.toBeNull();
  });
}

test("a press decides one contextmenu only; one without a press (the keyboard) is as before", () => {
  const r = reader();
  r.mount();
  press(r.p);
  select(r.text, 6, 9);
  expect(contextmenu(r.p).defaultPrevented).toBe(false); // used up
  expect(contextmenu(r.p).defaultPrevented).toBe(true); // no press before it: as before
  expect(menu()).not.toBeNull();
});

test("an ordinary click clears an old press", () => {
  const r = reader();
  r.mount();
  press(r.p); // the right-click went elsewhere, its contextmenu never came here
  press(r.p, { button: 0, buttons: 1 });
  select(r.text, 6, 9);
  expect(contextmenu(r.p).defaultPrevented).toBe(true);
});

// ---- Share with Agents (phase 3, behaviour 35)

test("Share with Agents shares the selected text, says so, and Stop Sharing stops it", async () => {
  const shareSelection = vi.fn(async () => undefined);
  const r = reader();
  r.mount({ host: { ...makeHost([...FEATURES, "agents"]), shareSelection } as KitHost });
  select(r.text, 6, 9);
  contextmenu(r.p);
  await settle();
  expect(labels()).toContain("Share with Agents");
  click("Share with Agents");
  await settle();
  expect(shareSelection).toHaveBeenCalledWith("docs/page.md", "The Page", "Teh");
  const s = status()!;
  expect(s.getAttribute("role")).toBe("status");
  expect(s.textContent).toContain("Shared with agents");
  Array.from(s.querySelectorAll("button")).find((b) => b.textContent === "Stop Sharing")!.click();
  await settle();
  expect(shareSelection).toHaveBeenLastCalledWith("docs/page.md", "", "");
  expect(status()?.textContent ?? "").not.toContain("Shared with agents");
});

test("a failed share is an alert", async () => {
  const shareSelection = vi.fn(async () => { throw new Error("The selection is too long to share."); });
  const r = reader();
  r.mount({ host: { ...makeHost([...FEATURES, "agents"]), shareSelection } as KitHost });
  select(r.text, 6, 9);
  contextmenu(r.p);
  await settle();
  click("Share with Agents");
  await settle();
  expect(status()!.getAttribute("role")).toBe("alert");
  expect(status()!.textContent).toContain("too long");
});

test("a failed Stop Sharing is an alert too, and a host without shareSelection has no item", async () => {
  const shareSelection = vi.fn(async (_p: string, _t: string, text: string) => { if (!text) throw new Error("could not stop"); });
  const r = reader();
  r.mount({ host: { ...makeHost([...FEATURES, "agents"]), shareSelection } as KitHost });
  select(r.text, 6, 9);
  contextmenu(r.p);
  await settle();
  click("Share with Agents");
  await settle();
  Array.from(status()!.querySelectorAll("button")).find((b) => b.textContent === "Stop Sharing")!.click();
  await settle();
  expect(status()!.getAttribute("role")).toBe("alert");

  const r2 = reader();
  r2.mount({ host: makeHost([...FEATURES, "agents"]) });
  select(r2.text, 6, 9);
  contextmenu(r2.p);
  await settle();
  expect(labels()).not.toContain("Share with Agents");
});

// ---- A word spelling marks: the menu opens for it without selecting it first

const MARKED = '<p id="m">Hello <mark class="zen-lint zen-lint-error" data-zen-word="Teh">Teh</mark> world, <mark class="zen-lint zen-lint-warning">very</mark> much</p>';
const spelt = (r: Reader) => r.article.querySelector<HTMLElement>("mark[data-zen-word]")!;

test("reader: right-click on a misspelt word with no selection selects it and opens the menu for it", async () => {
  const r = reader(MARKED);
  r.mount();
  const e = contextmenu(spelt(r));
  expect(e.defaultPrevented).toBe(true);
  expect(document.getSelection()!.toString()).toBe("Teh");
  expect(menu()!.style.left).toBe("40px");
  expect(menu()!.style.top).toBe("50px");
  await settle();
  expect(labels()).toContain("Add “Teh” to This Folder's Dictionary");
  click("Add “Teh” to My Dictionary");
  await settle();
  expect(addWord).toHaveBeenCalledWith("Teh", true);
});

for (const [name, init] of PRESSES) {
  test(`reader, ${name}: the press selected the word, or part of it: our menu for the whole misspelt word`, () => {
    const r = reader(MARKED);
    r.mount();
    press(spelt(r), init);
    select(spelt(r).firstChild!, 0, 2); // what the web view does
    expect(contextmenu(spelt(r), init).defaultPrevented).toBe(true);
    expect(document.getSelection()!.toString()).toBe("Teh");
    expect(menu()).not.toBeNull();
  });
}

test("reader: a selection the user made under the pointer wins over the marked word", async () => {
  const r = reader(MARKED);
  r.mount();
  select(r.p, 0, r.p.childNodes.length);
  press(spelt(r));
  expect(contextmenu(spelt(r)).defaultPrevented).toBe(true);
  expect(document.getSelection()!.toString()).toContain("Hello Teh world");
  await settle();
  expect(selectionInfo).toHaveBeenCalledWith("docs/page.md", expect.stringContaining("Hello"));
});

test("reader: Esc leaves the misspelt word selected and returns the focus", () => {
  const r = reader(MARKED);
  r.mount();
  document.getElementById("before")!.focus();
  contextmenu(spelt(r));
  document.activeElement!.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
  expect(menu()).toBeNull();
  expect(document.getSelection()!.toString()).toBe("Teh");
  expect(document.activeElement!.id).toBe("before");
});

test("reader: the system's menu for another check's mark, ⇧, chrome, and a stale or split mark", () => {
  const r = reader(MARKED + '<div data-zen-ui><mark class="zen-lint" data-zen-word="ui">ui</mark></div>'
    + '<p><mark class="zen-lint" data-zen-word="teh">te</mark><b><mark class="zen-lint" data-zen-word="teh">h</mark></b></p>');
  r.mount();
  const marks = Array.from(r.article.querySelectorAll<HTMLElement>("mark"));
  const [spelling, other, chrome, half, rest] = marks;
  expect(contextmenu(other).defaultPrevented).toBe(false);
  expect(contextmenu(spelling, { shiftKey: true }).defaultPrevented).toBe(false);
  expect(contextmenu(chrome).defaultPrevented).toBe(false);
  expect(contextmenu(half).defaultPrevented).toBe(false);
  expect(contextmenu(rest).defaultPrevented).toBe(false);
  spelling.textContent = "The"; // edited since it was marked
  expect(contextmenu(spelling).defaultPrevented).toBe(false);
  expect(menu()).toBeNull();
  expect(document.getSelection()!.toString()).toBe("");
});

test("reader: the system's menu when the word cannot be added", () => {
  const without: KitHost[] = [
    makeHost(["reader", "nav", "find"]),
    { ...makeHost(), addWord: undefined } as KitHost,
    { ...makeHost(), selectionInfo: undefined } as KitHost,
  ];
  for (const host of without) {
    const r = reader(MARKED);
    r.mount({ host });
    expect(contextmenu(spelt(r)).defaultPrevented).toBe(false);
    expect(document.getSelection()!.toString()).toBe("");
  }
});

function editorWith(o: Partial<SelectionMenuOptions> = {}) {
  const ta = document.createElement("textarea");
  ta.value = "one Teh three";
  document.body.append(ta);
  const wordAt = vi.fn((x: number, _y: number) => (x === 40 ? { start: 4, end: 7 } : null));
  const wordAtCaret = vi.fn((caret: number) => (caret >= 4 && caret <= 7 ? { start: 4, end: 7, x: 70, y: 90 } : null));
  mountSelectionMenu({ doc: document, host: makeHost(), where: "editor", target: ta, page: () => ({ path: "p.md", title: "P" }), wordAt, wordAtCaret, ...o });
  ta.focus();
  ta.setSelectionRange(0, 0);
  return { ta, wordAt };
}
const range = (ta: HTMLTextAreaElement) => [ta.selectionStart, ta.selectionEnd];

test("editor: right-click on a misspelt word selects it and opens the menu; Esc keeps it selected", async () => {
  const { ta, wordAt } = editorWith();
  expect(contextmenu(ta).defaultPrevented).toBe(true);
  expect(wordAt).toHaveBeenCalledWith(40, 50);
  expect(range(ta)).toEqual([4, 7]);
  await settle();
  expect(labels()).toContain("Add “Teh” to My Dictionary");
  document.activeElement!.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
  expect(document.activeElement).toBe(ta);
  expect(range(ta)).toEqual([4, 7]);
});

for (const [name, init] of PRESSES) {
  test(`editor, ${name}: the press selected a word on a mark: our menu for the misspelt word`, () => {
    const { ta } = editorWith();
    press(ta, init);
    ta.setSelectionRange(4, 6);
    expect(contextmenu(ta, init).defaultPrevented).toBe(true);
    expect(range(ta)).toEqual([4, 7]);
  });
}

test("editor: a selection the user made wins; off a mark, with ⇧ or without the dictionary: the system's menu", async () => {
  const one = editorWith();
  one.ta.setSelectionRange(0, 3);
  press(one.ta);
  contextmenu(one.ta, { clientX: 5 });
  expect(range(one.ta)).toEqual([0, 3]);
  await settle();
  expect(labels()).toContain("Add “one” to My Dictionary");
  menu()!.remove();

  const two = editorWith();
  expect(contextmenu(two.ta, { clientX: 5 }).defaultPrevented).toBe(false);
  expect(contextmenu(two.ta, { shiftKey: true }).defaultPrevented).toBe(false);
  const three = editorWith({ host: { ...makeHost(), addWord: undefined } as KitHost });
  expect(contextmenu(three.ta).defaultPrevented).toBe(false);
  expect(range(three.ta)).toEqual([0, 0]);
});

test("editor: a selection left somewhere else gives way to the misspelt word under the pointer; one that has the word does not", () => {
  // Windows: the press does not select the word, so the old selection is still there.
  const { ta } = editorWith();
  ta.setSelectionRange(0, 3);
  press(ta);
  contextmenu(ta);
  expect(range(ta)).toEqual([4, 7]);
  const two = editorWith();
  two.ta.setSelectionRange(0, 9);
  press(two.ta);
  contextmenu(two.ta);
  expect(range(two.ta)).toEqual([0, 9]);
});

test("editor: the keys and Selection Actions… open the menu for the misspelt word at the caret, at that word", () => {
  const { ta } = editorWith();
  for (const open of [
    () => ta.dispatchEvent(new KeyboardEvent("keydown", { key: "F10", shiftKey: true, bubbles: true, cancelable: true })),
    () => ta.dispatchEvent(new KeyboardEvent("keydown", { key: "ContextMenu", bubbles: true, cancelable: true })),
    () => listeners["menu:selection-actions"](),
  ]) {
    ta.focus();
    ta.setSelectionRange(7, 7); // at the word's edge
    open();
    expect(range(ta)).toEqual([4, 7]);
    expect(menu()!.style.left).toBe("70px");
    expect(menu()!.style.top).toBe("90px");
    menu()!.remove();
  }
  ta.focus();
  ta.setSelectionRange(1, 1);
  const e = new KeyboardEvent("keydown", { key: "F10", shiftKey: true, bubbles: true, cancelable: true });
  ta.dispatchEvent(e);
  expect(e.defaultPrevented).toBe(false);
  expect(menu()).toBeNull();
});
