// @vitest-environment happy-dom
import { beforeEach, expect, test, vi } from "vitest";
import { createFakeApi, type FakeApi, type LayoutSeed } from "../api/fake";
import { openNewPage } from "./newpage";

const seed = (id: string, over: Partial<LayoutSeed> = {}): LayoutSeed => ({ id, version: "1.0.0", description: `${id} layout`, source: "builtin", status: "on", ...over });
const LAYOUTS: LayoutSeed[] = [
  seed("memo", { source: "folder", description: "A memo", help: { summary: "", snippets: [{ title: "A memo", markdown: "---\nlayout: memo\nto: Ann\n---\n# Memo\n\nDear Ann," }] } }),
  seed("slides", { description: "A presentation", help: { summary: "", snippets: [{ title: "A deck", markdown: "---\nlayout: slides\n---\n# Deck\n\n---\n\n# Two" }, { title: "Other", markdown: "x" }] } }),
  seed("article", { description: "The reading view" }),
  seed("mine", { source: "user", description: "Mine" }),
  seed("course", { description: "Steps" }),
  seed("blocked-one", { source: "folder", status: "blocked" }),
  seed("broken-one", { source: "folder", status: "invalid" }),
];

let api: FakeApi;
beforeEach(() => {
  document.body.replaceChildren();
  api = createFakeApi({ layouts: LAYOUTS });
});

const settle = async () => { for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r, 0)); };

function open(folder = "guides/") {
  const onCreated = vi.fn();
  const onClose = vi.fn();
  const d = openNewPage({ api, doc: document, folder, onCreated, onClose });
  const q = <T extends Element = HTMLElement>(s: string) => d.el.querySelector<T>(s)!;
  const cards = () => Array.from(d.el.querySelectorAll<HTMLButtonElement>(".zen-newpage-layout"));
  return { d, q, cards, onCreated, onClose };
}

test("asks for a layout and a name in the current folder; layouts come from api.layouts()", async () => {
  const { q, cards } = open();
  expect(q("[role=dialog]").getAttribute("aria-modal")).toBe("true");
  expect(cards().map((c) => c.querySelector(".zen-newpage-layout-name")!.textContent)).toEqual(["Page"]); // the rest arrive from api.layouts()
  await settle();
  expect(cards().map((c) => c.querySelector(".zen-newpage-layout-name")!.textContent)).toEqual(["Page", "course", "slides", "memo", "mine"]);
  expect(cards()[0].getAttribute("aria-checked")).toBe("true");
  const name = q<HTMLInputElement>(".zen-newpage-name");
  expect(name.value).toBe("guides/untitled");
  expect(document.activeElement).toBe(name);
  expect(name.selectionStart).toBe("guides/".length);
});

test("built-in layouts first, then folder, then user; blocked and invalid are hidden; each card shows its description", async () => {
  const { cards } = open();
  await settle();
  expect(api.callsTo("layouts")).toHaveLength(1);
  expect(cards().map((c) => c.dataset.layout)).toEqual(["article", "course", "slides", "memo", "mine"]);
  const hint = (id: string) => cards().find((c) => c.dataset.layout === id)!.querySelector(".zen-newpage-layout-hint")!.textContent;
  expect(hint("article")).toBe("Plain markdown");
  expect(hint("slides")).toBe("A presentation");
  expect(hint("memo")).toBe("A memo");
  expect(cards()[0].getAttribute("aria-checked")).toBe("true");
});

test("the dialog works when layouts() fails: only the plain page is offered", async () => {
  api.failNext("layouts", new Error("down"));
  const { cards, q } = open();
  await settle();
  expect(cards().map((c) => c.dataset.layout)).toEqual(["article"]);
  q<HTMLFormElement>("form").requestSubmit();
  await settle();
  expect(api.callsTo("createPage")).toEqual([["guides/untitled", ""]]);
});

test("a choice made before the list arrives is kept", async () => {
  const { cards } = open();
  cards()[0].click();
  await settle();
  expect(cards()[0].getAttribute("aria-checked")).toBe("true");
});

test("arrow keys and clicks pick the layout", async () => {
  const { q, cards } = open();
  await settle();
  q(".zen-newpage-layouts").dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }));
  expect(cards()[1].getAttribute("aria-checked")).toBe("true");
  expect(document.activeElement).toBe(cards()[1]);
  cards()[2].click();
  expect(cards()[2].getAttribute("aria-checked")).toBe("true");
  expect(cards()[1].getAttribute("aria-checked")).toBe("false");
});

test("Create makes the page with the chosen layout and reports its path", async () => {
  const { q, cards, onCreated, onClose, d } = open();
  await settle();
  cards().find((c) => c.dataset.layout === "slides")!.click();
  q<HTMLInputElement>(".zen-newpage-name").value = "guides/deck";
  q<HTMLFormElement>("form").requestSubmit();
  await settle();
  expect(api.callsTo("createPage")).toEqual([["guides/deck", ""]]);
  expect(onCreated).toHaveBeenCalledWith("guides/deck.md");
  expect(onClose).toHaveBeenCalled();
  expect(d.el.isConnected).toBe(false);
  // pre-filled with the layout's first snippet
  expect(await api.source("guides/deck.md")).toBe("---\nlayout: slides\n---\n# Deck\n\n---\n\n# Two");
});

test("a folder layout pre-fills the page with its first snippet", async () => {
  const { q, cards } = open();
  await settle();
  cards().find((c) => c.dataset.layout === "memo")!.click();
  q<HTMLInputElement>(".zen-newpage-name").value = "guides/note";
  q<HTMLFormElement>("form").requestSubmit();
  await settle();
  expect(await api.source("guides/note.md")).toBe("---\nlayout: memo\nto: Ann\n---\n# Memo\n\nDear Ann,");
  expect(api.callsTo("save")).toEqual([["guides/note.md", "---\nlayout: memo\nto: Ann\n---\n# Memo\n\nDear Ann,"]]);
});

test("a layout without a snippet falls back to layout: <id> and a title", async () => {
  const { q, cards } = open();
  await settle();
  cards().find((c) => c.dataset.layout === "mine")!.click();
  q<HTMLInputElement>(".zen-newpage-name").value = "x";
  q<HTMLFormElement>("form").requestSubmit();
  await settle();
  expect(await api.source("x.md")).toBe("---\nlayout: mine\n---\n# Title");
});

test("the plain page is created without a second write", async () => {
  const { q } = open();
  await settle();
  q<HTMLInputElement>(".zen-newpage-name").value = "plain";
  q<HTMLFormElement>("form").requestSubmit();
  await settle();
  expect(api.callsTo("createPage")).toEqual([["plain", ""]]);
  expect(api.callsTo("save")).toEqual([]);
});

test("if pre-filling fails the page still opens", async () => {
  vi.spyOn(console, "warn").mockImplementation(() => {});
  const { q, cards, onCreated } = open();
  await settle();
  cards().find((c) => c.dataset.layout === "slides")!.click();
  q<HTMLInputElement>(".zen-newpage-name").value = "d";
  api.failNext("save", new Error("disk"));
  q<HTMLFormElement>("form").requestSubmit();
  await settle();
  expect(onCreated).toHaveBeenCalledWith("d.md");
});

test("an error keeps the dialog open and says why", async () => {
  const { q, onCreated } = open("");
  await settle();
  q<HTMLInputElement>(".zen-newpage-name").value = "README";
  q<HTMLFormElement>("form").requestSubmit();
  await settle();
  expect(onCreated).not.toHaveBeenCalled();
  expect(q(".zen-newpage-error").textContent).toBe("a page with that name already exists");
  expect(q<HTMLButtonElement>("button[type=submit]").disabled).toBe(false);
});

test("Esc, Cancel and a click outside close it", () => {
  let o = open();
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  expect(o.onClose).toHaveBeenCalledTimes(1);
  expect(o.d.el.isConnected).toBe(false);
  o = open();
  Array.from(o.d.el.querySelectorAll("button")).find((b) => b.textContent === "Cancel")!.click();
  expect(o.onClose).toHaveBeenCalledTimes(1);
  o = open();
  o.d.el.dispatchEvent(new MouseEvent("mousedown", { bubbles: true }));
  expect(o.onClose).toHaveBeenCalledTimes(1);
});

test("in a folder whose rule is release-notes the suggested name comes from api.suggestPageName", async () => {
  api = createFakeApi({ layouts: LAYOUTS, suggestedPageNames: { "releases/": "releases/v0.4.0" } });
  const { q } = open("releases/");
  await settle();
  expect(api.callsTo("suggestPageName")).toEqual([["releases/"]]);
  const name = q<HTMLInputElement>(".zen-newpage-name");
  expect(name.value).toBe("releases/v0.4.0");
  expect(name.selectionStart).toBe("releases/".length);
});

test("without a rule the name stays untitled, and a failing suggestion changes nothing", async () => {
  const a = open("guides/");
  await settle();
  expect(a.q<HTMLInputElement>(".zen-newpage-name").value).toBe("guides/untitled");
  api.failNext("suggestPageName", new Error("down"));
  const b = open("guides/");
  await settle();
  expect(b.q<HTMLInputElement>(".zen-newpage-name").value).toBe("guides/untitled");
});

test("a name the user already typed is not replaced by a late suggestion", async () => {
  api = createFakeApi({ layouts: LAYOUTS, suggestedPageNames: { "releases/": "releases/v0.4.0" } });
  const { q } = open("releases/");
  const name = q<HTMLInputElement>(".zen-newpage-name");
  name.value = "releases/mine";
  name.dispatchEvent(new Event("input"));
  await settle();
  expect(name.value).toBe("releases/mine");
});

test("the hint says that a dot between digits is part of the name", () => {
  const { q } = open();
  expect(q(".zen-newpage-hint").textContent).toContain("v0.2.0");
});

// ---- the Template picker ----

const picker = (d: { el: HTMLElement }) => d.el.querySelector<HTMLSelectElement>(".zen-newpage-template")!;
const optionIds = (d: { el: HTMLElement }) => Array.from(picker(d).options).map((o) => o.value);

test("the Template picker lists None first, then the page templates", async () => {
  const { d } = open();
  await settle();
  expect(api.callsTo("pageTemplates")).toHaveLength(1);
  expect(optionIds(d)).toEqual(["", "how-to", "release-notes", "term"]);
  expect(picker(d).options[0].textContent).toBe("None");
  expect(picker(d).value).toBe("");
  const label = d.el.querySelector<HTMLLabelElement>("label[for]")!;
  expect(label.htmlFor).toBe(picker(d).id);
  expect(label.textContent).toBe("Template");
});

test("templates with an error are not offered, and the picker is left out when the list fails", async () => {
  api = createFakeApi({ layouts: LAYOUTS, pageTemplates: [
    { id: "ok", name: "Fine", description: "d", version: "1.0.0", layout: "docs", category: "docs", categoryLabel: "Docs", source: "folder", edited: false, path: "", fields: [], outline: [], skeleton: "# {{title}}\n", update: "", error: "", rules: [], plugins: [], usedBy: [], layoutRequires: [] },
    { id: "bad", name: "Bad", description: "", version: "", layout: "", category: "docs", categoryLabel: "Docs", source: "folder", edited: false, path: "", fields: [], outline: [], skeleton: "", update: "", error: "yaml", rules: [], plugins: [], usedBy: [], layoutRequires: [] },
  ] });
  const a = open();
  await settle();
  expect(optionIds(a.d)).toEqual(["", "ok"]);
  api.failNext("pageTemplates", new Error("down"));
  const b = open();
  await settle();
  expect(b.d.el.querySelector(".zen-newpage-template")).toBeNull();
  b.q<HTMLFormElement>("form").requestSubmit();
  await settle();
  expect(api.callsTo("createPage")).toEqual([["guides/untitled", ""]]);
});

test("a path rule preselects its template, and the layout follows", async () => {
  api = createFakeApi({ layouts: [...LAYOUTS, seed("docs"), seed("release")], pageRules: { "guides/": "how-to" } });
  const { d, cards } = open("guides/");
  await settle();
  expect(api.callsTo("pageTemplateFor")).toContainEqual(["guides/untitled"]);
  expect(picker(d).value).toBe("how-to");
  expect(cards().find((c) => c.getAttribute("aria-checked") === "true")!.dataset.layout).toBe("docs");
});

test("choosing a template sets its layout; the description shows under the picker", async () => {
  api = createFakeApi({ layouts: [...LAYOUTS, seed("release")] });
  const { d, cards } = open();
  await settle();
  picker(d).value = "release-notes";
  picker(d).dispatchEvent(new Event("change"));
  expect(cards().find((c) => c.getAttribute("aria-checked") === "true")!.dataset.layout).toBe("release");
  expect(d.el.querySelector(".zen-newpage-templatehint")!.textContent).toBe("What changed in one release: Added, Changed, Fixed");
});

test("Create with a template calls createPageFrom and not createPage", async () => {
  const { d, q, onCreated } = open("guides/");
  await settle();
  picker(d).value = "how-to";
  picker(d).dispatchEvent(new Event("change"));
  q<HTMLInputElement>(".zen-newpage-name").value = "guides/deploy";
  q<HTMLFormElement>("form").requestSubmit();
  await settle();
  expect(api.callsTo("createPageFrom")).toEqual([["guides/deploy", "how-to", ""]]);
  expect(api.callsTo("createPage")).toEqual([]);
  expect(onCreated).toHaveBeenCalledWith("guides/deploy.md");
  expect(await api.source("guides/deploy.md")).toContain("# Deploy");
  expect(await api.source("guides/deploy.md")).toContain("layout: docs");
});

test("None in a folder with a rule makes a plain page (createPageFrom with none)", async () => {
  api = createFakeApi({ layouts: LAYOUTS, pageRules: { "guides/": "how-to" } });
  const { d, q } = open("guides/");
  await settle();
  expect(picker(d).value).toBe("how-to");
  picker(d).value = "";
  picker(d).dispatchEvent(new Event("change"));
  q<HTMLFormElement>("form").requestSubmit();
  await settle();
  expect(api.callsTo("createPageFrom")).toEqual([["guides/untitled", "none", ""]]);
});

test("choosing a layout card by hand goes back to None", async () => {
  const { d, cards } = open();
  await settle();
  picker(d).value = "how-to";
  picker(d).dispatchEvent(new Event("change"));
  cards().find((c) => c.dataset.layout === "slides")!.click();
  expect(picker(d).value).toBe("");
});

test("a template chosen by hand is kept when the name changes; a rule only preselects while the user has not chosen", async () => {
  api = createFakeApi({ layouts: LAYOUTS, pageRules: { "guides/": "how-to", "releases/": "release-notes" } });
  const { d, q } = open("");
  await settle();
  expect(picker(d).value).toBe("");
  const name = q<HTMLInputElement>(".zen-newpage-name");
  name.value = "releases/v0.2.0";
  name.dispatchEvent(new Event("change"));
  await settle();
  expect(picker(d).value).toBe("release-notes");
  picker(d).value = "term";
  picker(d).dispatchEvent(new Event("change"));
  name.value = "guides/x";
  name.dispatchEvent(new Event("change"));
  await settle();
  expect(picker(d).value).toBe("term");
});

test("the picker is keyboard reachable: it is inside the Tab loop and has a label", async () => {
  const { d } = open();
  await settle();
  expect(picker(d).tabIndex).toBeGreaterThanOrEqual(0);
  expect(picker(d).disabled).toBe(false);
  const els = Array.from(d.el.querySelectorAll<HTMLElement>("input, select, button:not([disabled])")).filter((x) => x.tabIndex >= 0);
  expect(els).toContain(picker(d));
});

test("an error from createPageFrom keeps the dialog open", async () => {
  const { d, q, onCreated } = open("");
  await settle();
  picker(d).value = "how-to";
  picker(d).dispatchEvent(new Event("change"));
  q<HTMLInputElement>(".zen-newpage-name").value = "README";
  q<HTMLFormElement>("form").requestSubmit();
  await settle();
  expect(onCreated).not.toHaveBeenCalled();
  expect(q(".zen-newpage-error").textContent).toBe("a page with that name already exists");
});
