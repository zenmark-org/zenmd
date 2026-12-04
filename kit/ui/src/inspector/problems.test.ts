// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { AddonInfo, CheckInfo, Page } from "../host";
import { alert } from "../lint/test-util";
import { INSPECTOR_MARK, type ProblemTarget } from "./events";
import { createInspector, type Inspector } from "./index";
import { offChecksNote, visibleProblems, warningProblems, type Problem } from "./problems";

const VALE: AddonInfo = { id: "vale", name: "Vale linting", summary: "Spelling and style checks." };
const page = (): Page => ({
  path: "a.md", title: "Alpha", html: "", frontmatter: {}, breadcrumb: [], assets: { css: [], js: [] }, warnings: [], layout: { name: "article", source: "" },
});
const HTML = "<h1>A</h1><p><a data-zen-link='broken'>Gone page</a> <a data-zen-link='internal' href='#'>fine</a> <img src='/_ws/ok.png' alt='ok'> <img id='bad' src='/_ws/missing.png' alt='Missing one'></p>";

let made: Inspector[] = [];
const select = vi.fn();
let root: HTMLElement;

function make(addons: readonly AddonInfo[] = [VALE], html = HTML, hostExtra: Record<string, unknown> = {}): Inspector {
  const i = createInspector({ doc: document, host: { addons, ...hostExtra } as never, onSelectIssue: select });
  made.push(i);
  root = document.createElement("article");
  root.innerHTML = html;
  // a loaded image: happy-dom reports every image as finished with no pixels
  for (const img of Array.from(root.querySelectorAll("img"))) {
    Object.defineProperty(img, "complete", { value: true });
    Object.defineProperty(img, "naturalWidth", { value: 10, configurable: true });
  }
  document.body.append(i.el, root);
  i.setPage("a.md", page(), root);
  i.open();
  i.el.querySelector<HTMLButtonElement>('[data-tab="problems"]')!.click();
  return i;
}
const rows = (i: Inspector) => Array.from(i.el.querySelectorAll<HTMLElement>(".zen-problem"));
const kinds = (i: Inspector) => rows(i).map((r) => r.dataset.kind);
const filter = (i: Inspector) => i.el.querySelector<HTMLSelectElement>("select.zen-problems-filter")!;
const choose = (i: Inspector, v: string) => { filter(i).value = v; filter(i).dispatchEvent(new Event("change")); };
const detail = (i: Inspector, f: string) => i.el.querySelector<HTMLElement>(`.zen-problem-details [data-field="${f}"]`)?.textContent;
const failImage = (img: HTMLImageElement) => img.dispatchEvent(new Event("error"));

beforeEach(() => { localStorage.clear(); sessionStorage.clear(); document.body.replaceChildren(); select.mockReset(); });
afterEach(() => { for (const i of made.splice(0)) i.destroy(); vi.restoreAllMocks(); });

test("checks: a link the renderer marked broken is a problem; working links are not", () => {
  const i = make();
  expect(kinds(i)).toEqual(["link"]);
  expect(rows(i)[0].textContent).toContain("Gone page");
  expect(i.el.querySelector('[data-tab="problems"] .zen-panel-count')!.textContent).toBe("1");
});

test("checks: an image that fails to load is a problem when it fails, and one that already failed is found at once", () => {
  const i = make();
  failImage(root.querySelector("#bad")!);
  expect(kinds(i)).toEqual(["link", "image"]);
  expect(rows(i)[1].textContent).toContain("Missing one");
  failImage(root.querySelector("#bad")!); // the same image twice is one problem
  expect(rows(i)).toHaveLength(2);

  const j = createInspector({ doc: document, host: { addons: [] } as never, onSelectIssue: select });
  made.push(j);
  const r = document.createElement("article");
  r.innerHTML = "<img id='x' src='/_ws/nope.png' alt=''>";
  const img = r.querySelector("img")!;
  Object.defineProperty(img, "complete", { value: true });
  Object.defineProperty(img, "naturalWidth", { value: 0 });
  document.body.append(j.el, r);
  j.setPage("a.md", page(), r);
  j.open();
  j.el.querySelector<HTMLButtonElement>('[data-tab="problems"]')!.click();
  expect(kinds(j)).toEqual(["image"]);
});

test("checks follow the page: a new page replaces them, and the old page's images are not listened to", () => {
  const i = make();
  const old = root.querySelector<HTMLImageElement>("#bad")!;
  const next = document.createElement("article");
  next.innerHTML = "<p>nothing wrong</p>";
  i.setPage("b.md", page(), next);
  failImage(old);
  expect(rows(i)).toHaveLength(0);
  expect(i.el.querySelector('[data-section="problems"]')!.textContent).toContain("No problems on this page.");
});

test("spelling: the alerts of the vale add-on are problems of kind spelling", () => {
  const i = make();
  i.setIssues([alert({ line: 3, match: "teh" })]);
  expect(kinds(i)).toEqual(["link", "spelling"]);
  expect(i.el.querySelector('[data-tab="problems"] .zen-panel-count')!.textContent).toBe("2");
});

test("the filter is All / Checks / Spelling and narrows the list", () => {
  const i = make();
  i.setIssues([alert({ line: 3, match: "teh" })]);
  expect(Array.from(filter(i).options).map((o) => o.textContent)).toEqual(["All", "Checks", "Spelling"]);
  expect(filter(i).getAttribute("aria-label")).toBeTruthy();
  choose(i, "checks");
  expect(kinds(i)).toEqual(["link"]);
  choose(i, "spelling");
  expect(kinds(i)).toEqual(["spelling"]);
  choose(i, "all");
  expect(kinds(i)).toEqual(["link", "spelling"]);
});

test("the filter lives in the header, only while Problems is the tab", () => {
  const i = make();
  const group = filter(i).closest<HTMLElement>(".zen-panel-tools-group")!;
  expect(group.hidden).toBe(false);
  i.el.querySelector<HTMLButtonElement>('[data-tab="info"]')!.click();
  expect(group.hidden).toBe(true);
  expect(i.el.querySelector(".zen-panel-head")!.contains(group)).toBe(true);
});

test("without the vale add-on there is no Spelling entry and no spelling problems", () => {
  const i = make([]);
  expect(Array.from(filter(i).options).map((o) => o.value)).toEqual(["all", "checks"]);
  i.setIssues([alert({ line: 1, match: "x" })]);
  expect(kinds(i)).toEqual(["link"]);
});

test("two columns: the list on the left, the selected problem's details on the right", () => {
  const i = make();
  i.setIssues([alert({ line: 7, match: "very", severity: "warning", message: "Avoid very", check: "Vale.Weasel" })]);
  const body = i.el.querySelector<HTMLElement>('[data-section="problems"]')!;
  expect(body.querySelector(".zen-panel-col-main .zen-problem")).not.toBeNull();
  expect(body.querySelector(".zen-panel-col-side .zen-problem-details")).not.toBeNull();
  expect(body.querySelector(".zen-problem-details")!.textContent).toContain("Select a problem");
  rows(i)[1].click();
  expect(rows(i)[1].getAttribute("aria-selected")).toBe("true");
  expect(rows(i)[0].getAttribute("aria-selected")).toBe("false");
  expect(detail(i, "message")).toBe("Avoid very");
  expect(detail(i, "where")).toContain("Line 7");
  expect(detail(i, "rule")).toBe("Vale.Weasel");
  rows(i)[0].click();
  expect(detail(i, "message")).toContain("Broken link");
  expect(detail(i, "rule")).toBe("broken-link");
  expect(detail(i, "where")).toContain("Gone page");
});

test("empty state: No problems on this page.", () => {
  const i = make([VALE], "<p>fine</p>");
  i.setIssues([]);
  expect(i.el.querySelector('[data-section="problems"] .zen-panel-empty-title')!.textContent).toBe("No problems on this page.");
  expect(i.el.querySelector<HTMLElement>('[data-tab="problems"] .zen-panel-count')!.hidden).toBe(true);
});

test("problem text is text, never markup", () => {
  const i = make([VALE], "<p><a data-zen-link='broken'>&lt;img src=x onerror=alert(1)&gt;</a></p>");
  rows(i)[0].click();
  expect(i.el.querySelector(".zen-problem img, .zen-problem-details img")).toBeNull();
  expect(rows(i)[0].textContent).toContain("<img");
});

test("a selected problem that goes away leaves the details empty", () => {
  const i = make();
  i.setIssues([alert({ line: 3, match: "teh" })]);
  rows(i)[1].click();
  i.setIssues([]);
  expect(i.el.querySelector(".zen-problem-details")!.textContent).toContain("Select a problem");
});


let marks: (ProblemTarget | null)[] = [];
const onMark = (e: Event) => marks.push((e as CustomEvent<ProblemTarget | null>).detail);
beforeEach(() => { marks = []; document.addEventListener(INSPECTOR_MARK, onMark); });
afterEach(() => document.removeEventListener(INSPECTOR_MARK, onMark));
const key = (i: Inspector, k: string) => {
  const r = i.el.querySelector<HTMLElement>(".zen-problem:focus") ?? rows(i)[0];
  r.dispatchEvent(new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true }));
};

test("click shows in page: one click selects, shows the details and asks the page to mark it; there is no Show button", () => {
  const i = make();
  expect(i.el.querySelector('[data-action="show"]')).toBeNull();
  marks = [];
  rows(i)[0].click();
  expect(rows(i)[0].getAttribute("aria-selected")).toBe("true");
  expect(detail(i, "rule")).toBe("broken-link");
  expect(marks).toHaveLength(1);
  expect(marks[0]).toMatchObject({ kind: "link", severity: "warning", text: "Gone page" });
  expect(i.el.querySelector('[data-action="show"]')).toBeNull();
  expect(i.el.querySelector(".zen-problem-details button")).toBeNull();
});

test("click shows in page: a missing image sends its src and alt, a spelling problem its word and index", () => {
  const i = make();
  failImage(root.querySelector("#bad")!);
  i.setIssues([alert({ line: 3, match: "teh", severity: "error" })]);
  marks = [];
  rows(i)[1].click();
  expect(marks.at(-1)).toMatchObject({ kind: "image", src: "/_ws/missing.png", text: "Missing one" });
  rows(i)[2].click();
  expect(marks.at(-1)).toMatchObject({ kind: "spelling", severity: "error", text: "teh", offset: 0, length: 3 });
  expect(select).toHaveBeenCalledTimes(1); // the editor's source selection
});

test("click shows in page: choosing a page warning clears the mark, there is nothing to show", () => {
  const i = warned(["unknown layout \"x\""], { html: "<a data-zen-link='broken'>Gone</a>" });
  select1(i, 1);
  select1(i, 0);
  expect(marks.at(-1)).toBeNull();
});

test("click shows in page: Enter and Space are the button's own click; selecting again marks again", () => {
  const i = make();
  const r = rows(i)[0];
  expect(r.tagName).toBe("BUTTON");
  marks = [];
  r.click();
  r.click();
  expect(marks).toHaveLength(2);
});

test("click shows in page: arrow keys move the selection and each move marks that problem", () => {
  const i = make();
  failImage(root.querySelector("#bad")!);
  rows(i)[0].focus();
  rows(i)[0].click();
  key(i, "ArrowDown");
  expect(rows(i)[1].getAttribute("aria-selected")).toBe("true");
  expect(document.activeElement).toBe(rows(i)[1]);
  expect(marks.at(-1)).toMatchObject({ kind: "image" });
  key(i, "ArrowDown"); // the last one stays
  expect(rows(i)[1].getAttribute("aria-selected")).toBe("true");
  key(i, "ArrowUp");
  expect(rows(i)[0].getAttribute("aria-selected")).toBe("true");
  expect(marks.at(-1)).toMatchObject({ kind: "link" });
  expect(document.activeElement).toBe(rows(i)[0]); // focus stays in the list
});

test("click shows in page: the refresh of the same page keeps the selection and does not mark again", () => {
  const i = make();
  rows(i)[0].click();
  marks = [];
  i.setIssues([]);
  expect(rows(i)[0].getAttribute("aria-selected")).toBe("true");
  expect(marks).toEqual([]);
});

test("click shows in page: the mark is cleared when the selection goes away, the page changes or the Inspector closes", () => {
  const i = make();
  i.setIssues([alert({ line: 3, match: "teh" })]);
  rows(i)[1].click();
  marks = [];
  i.setIssues([]);
  expect(marks.at(-1)).toBeNull();
  rows(i)[0].click();
  marks = [];
  i.setPage("b.md", page(), document.createElement("article"));
  expect(marks.at(-1)).toBeNull();
  const j = make();
  rows(j)[0].click();
  marks = [];
  j.close();
  expect(marks.at(-1)).toBeNull();
});

test("hostile href: a problem's href and text are compared as values, never used as a selector", () => {
  const nasty = `"]'),a[x='\\`;
  const i = make([VALE], `<p><a data-zen-link="broken" href='${nasty.replace(/'/g, "&#39;")}'>t</a></p>`);
  marks = [];
  expect(() => rows(i)[0].click()).not.toThrow();
  expect(marks[0]!.href).toBe(nasty);
});


// ---- ui/inspector-polish: the page's render warnings

const DIALECT = "dialect myst is not in this build";
const LAYOUT = 'unknown layout "slides"';
function warned(warnings: string[], opts: { pageWarnings?: boolean; html?: string } = {}): Inspector {
  const i = createInspector({ doc: document, host: { addons: [VALE] } as never, onSelectIssue: select, pageWarnings: opts.pageWarnings ?? true });
  made.push(i);
  const r = document.createElement("article");
  r.innerHTML = opts.html ?? "<p>fine</p>";
  document.body.append(i.el, r);
  i.setPage("a.md", { ...page(), warnings }, r);
  i.open();
  i.el.querySelector<HTMLButtonElement>('[data-tab="problems"]')!.click();
  return i;
}
const select1 = (i: Inspector, n = 0) => rows(i)[n].click();

test("page warnings: each is a warning problem under Checks, counted in the chip and the badge, even when it is the only problem", () => {
  const i = warned([DIALECT, LAYOUT]);
  expect(kinds(i)).toEqual(["warning", "warning"]);
  expect(rows(i)[0].dataset.severity).toBe("warning");
  expect(rows(i)[0].textContent).toContain(DIALECT);
  expect(i.el.querySelector('[data-tab="problems"] .zen-panel-count')!.textContent).toBe("2");
  expect(i.button.querySelector(".zen-inspector-badge")!.textContent).toBe("2");
  expect(i.button.getAttribute("aria-label")).toBe("Inspector, 2 issues");
  choose(i, "checks");
  expect(kinds(i)).toEqual(["warning", "warning"]);
  choose(i, "spelling");
  expect(rows(i)).toHaveLength(0);
});

test("page warnings: they come before and count with the other checks and spelling", () => {
  const i = warned([LAYOUT], { html: "<a data-zen-link='broken'>Gone</a>" });
  i.setIssues([alert({ line: 3, match: "teh" })]);
  expect(i.el.querySelector('[data-tab="problems"] .zen-panel-count')!.textContent).toBe("3");
  expect(kinds(i)).toContain("warning");
  choose(i, "checks");
  expect(kinds(i).sort()).toEqual(["link", "warning"]);
});

test("page warnings: the right column has the message and the Fix help for a dialect and for a layout", () => {
  const i = warned([DIALECT, LAYOUT, "something else"]);
  select1(i, 0);
  expect(detail(i, "message")).toBe(DIALECT);
  expect(detail(i, "fix")).toBe("Settings › Reader, or remove it from .zenmd.yml");
  select1(i, 1);
  expect(detail(i, "fix")).toBe("Settings › Layouts, or change layout: in the front matter");
  select1(i, 2);
  expect(detail(i, "message")).toBe("something else");
  expect(detail(i, "fix")).toBeUndefined();
  expect(i.el.querySelector('.zen-problem-details [data-action="show"]')).toBeNull(); // there is no element to show
});

test("page warnings: the live reload replaces them, and the selection stays on the same warning", () => {
  const i = warned([DIALECT, LAYOUT]);
  select1(i, 1);
  const r = document.createElement("article");
  i.setPage("a.md", { ...page(), warnings: [LAYOUT] }, r);
  expect(kinds(i)).toEqual(["warning"]);
  expect(detail(i, "message")).toBe(LAYOUT);
  i.setPage("a.md", { ...page(), warnings: [] }, r);
  expect(rows(i)).toHaveLength(0);
  expect(i.el.querySelector<HTMLElement>('[data-tab="problems"] .zen-panel-count')!.hidden).toBe(true);
});

test("page warnings: an inspector that is not told to list them (the editor's) does not", () => {
  const i = warned([DIALECT], { pageWarnings: false });
  expect(rows(i)).toHaveLength(0);
});

test("warning text is text", () => {
  const i = warned(['unknown layout "<img src=x onerror=alert(1)>"']);
  expect(i.el.querySelector(".zen-problem img")).toBeNull();
  select1(i);
  expect(i.el.querySelector(".zen-problem-details img")).toBeNull();
  expect(detail(i, "message")).toContain("<img src=x");
});

test("config notice: the folder's old settings file is a warning with a Fix line, like any page warning", () => {
  const NOTICE = "This folder's settings are in .zen.yml; Zenmark now calls the file .zenmd.yml.";
  const i = warned([NOTICE]);
  expect(kinds(i)).toEqual(["warning"]);
  select1(i, 0);
  expect(detail(i, "message")).toBe(NOTICE);
  expect(detail(i, "fix")).toBe("It is renamed the next time a folder setting is saved, or rename it yourself.");
  choose(i, "checks");
  expect(kinds(i)).toEqual(["warning"]);
  // both files: the message only
  const j = warned([".zen.yml is ignored because .zenmd.yml exists."]);
  select1(j, 0);
  expect(detail(j, "fix")).toBeUndefined();
});

test("title note: a title: next to an H1 is a warning, and the same text is a suggestion, both with the Fix", () => {
  const DIFF = 'title: is ignored because the page has an H1 ("The H1")';
  const SAME = "title: is ignored because the page has an H1, and it says the same";
  const i = warned([DIFF, SAME]);
  select1(i, 0);
  expect(detail(i, "message")).toBe(DIFF);
  expect(detail(i, "fix")).toBe("Remove title: from the frontmatter");
  select1(i, 1);
  expect(detail(i, "fix")).toBe("Remove title: from the frontmatter");
  const sev = (m: string) => warningProblems([m])[0].severity;
  expect(sev(DIFF)).toBe("warning");
  expect(sev(SAME)).toBe("suggestion");
});

test("version note: a release version that is not semver is a warning with a Fix line", () => {
  const NOTE = "version must be a semantic version such as 0.2.0";
  const i = warned([NOTE]);
  expect(kinds(i)).toEqual(["warning"]);
  select1(i, 0);
  expect(detail(i, "message")).toBe(NOTE);
  expect(detail(i, "fix")).toBe('Write the version without a v, quoted, such as version: "0.2.0"');
});


// ---- engine/structure-check: Problems › Structure

const ROW = { rule: "section", message: "Missing section 'Steps'", fix: "Add a '## Steps' section after 'Intro'", severity: "warning", line: 5, anchor: "intro", source: "template how-to" } as const;
function structured(rows: readonly (typeof ROW | Record<string, unknown>)[], opts: { pageWarnings?: boolean } = {}): Inspector {
  const i = createInspector({ doc: document, host: { addons: [VALE] } as never, onSelectIssue: select, pageWarnings: opts.pageWarnings ?? true });
  made.push(i);
  const r = document.createElement("article");
  r.innerHTML = "<h1>A</h1><h2 id='intro'>Intro</h2><p>x</p>";
  document.body.append(i.el, r);
  i.setPage("a.md", { ...page(), structure: rows as never }, r);
  i.open();
  i.el.querySelector<HTMLButtonElement>('[data-tab="problems"]')!.click();
  return i;
}

test("structure: each row of Page.structure is a problem of kind structure, under Checks, with the lint colour of its severity", () => {
  const i = structured([ROW, { ...ROW, rule: "fields", message: "date is required by the post layout", severity: "error", source: "layout post", line: 1, anchor: "" }, { ...ROW, severity: "suggestion", message: "Page has 900 words and no H2 sections" }]);
  expect(kinds(i)).toEqual(["structure", "structure", "structure"]);
  expect(rows(i).map((r) => r.dataset.severity)).toEqual(["warning", "error", "suggestion"]);
  expect(rows(i)[0].textContent).toContain("Missing section 'Steps'");
  expect(rows(i)[0].querySelector(".zen-problem-kind")!.textContent).toBe("Structure");
  expect(rows(i)[0].textContent).toContain("template how-to");
  expect(i.el.querySelector('[data-tab="problems"] .zen-panel-count')!.textContent).toBe("3");
  choose(i, "checks");
  expect(rows(i)).toHaveLength(3);
  choose(i, "spelling");
  expect(rows(i)).toHaveLength(0);
});

test("structure: the right column has the message, the Fix line, where it comes from and the severity", () => {
  const i = structured([ROW]);
  rows(i)[0].click();
  expect(detail(i, "message")).toBe("Missing section 'Steps'");
  expect(detail(i, "fix")).toBe("Add a '## Steps' section after 'Intro'");
  expect(detail(i, "source")).toBe("template how-to");
  expect(detail(i, "severity")).toBe("warning");
  expect(detail(i, "where")).toContain("Line 5");
  expect(detail(i, "rule")).toBe("section");
});

test("structure: clicking a row asks the page to mark the heading before the gap (its line, text and heading id)", () => {
  const i = structured([ROW, { ...ROW, anchor: "", line: 1, message: "date is required by the post layout" }]);
  marks = [];
  rows(i)[0].click();
  expect(marks.at(-1)).toMatchObject({ kind: "structure", severity: "warning", line: 5, heading: "intro" });
  rows(i)[1].click();
  expect(marks.at(-1)).toMatchObject({ kind: "structure", line: 1, heading: "" }); // the top of the page
});

test("structure: the editor's inspector does not list them, and a page without the field has none", () => {
  expect(rows(structured([ROW], { pageWarnings: false }))).toHaveLength(0);
  const i = make();
  expect(kinds(i)).toEqual(["link"]);
});

test("structure: text is text, never markup, and a refresh keeps the selection", () => {
  const i = structured([{ ...ROW, message: "Missing <img src=x onerror=alert(1)>", fix: "<b>x</b>" }]);
  rows(i)[0].click();
  expect(i.el.querySelector(".zen-problem img, .zen-problem-details img, .zen-problem-details b")).toBeNull();
  marks = [];
  i.setPage("a.md", { ...page(), structure: [{ ...ROW, message: "Missing <img src=x onerror=alert(1)>", fix: "<b>x</b>" }] as never }, document.createElement("article"));
  expect(rows(i)[0].getAttribute("aria-selected")).toBe("true");
});

test("structure: a malformed row from the Go side is dropped, not shown", () => {
  const i = structured([{ rule: 3 }, null as never, ROW]);
  expect(rows(i)).toHaveLength(1);
});

// ---- ui/check-settings: a check that is off is not listed, and Problems says so

const row = (kind: Problem["kind"]): Problem => ({ kind, severity: "warning", label: kind, message: kind, where: "", rule: kind });
const ALL_ROWS = (["link", "image", "spelling", "warning", "structure"] as const).map(row);

test("kinds that are off are not listed", () => {
  expect(visibleProblems(ALL_ROWS, undefined).map((p) => p.kind)).toEqual(["link", "image", "spelling", "warning", "structure"]);
  const on = [{ id: "spelling", on: true }, { id: "links", on: true }];
  expect(visibleProblems(ALL_ROWS, on)).toHaveLength(5);
  expect(visibleProblems(ALL_ROWS, [{ id: "spelling", on: false }]).map((p) => p.kind)).toEqual(["link", "image", "warning", "structure"]);
  expect(visibleProblems(ALL_ROWS, [{ id: "structure", on: false }, { id: "links", on: false }]).map((p) => p.kind)).toEqual(["spelling", "warning"]);
  // lini's warnings are page warnings: the engine does not send them when it is off, so they are not filtered here
  expect(visibleProblems(ALL_ROWS, [{ id: "lini", on: false }])).toHaveLength(5);
});

test("says which checks are off", () => {
  expect(offChecksNote(undefined)).toBe("");
  expect(offChecksNote([{ id: "spelling", on: true }])).toBe("");
  expect(offChecksNote([{ id: "spelling", on: false }])).toBe("Spelling is off (Settings › Checks)");
  expect(offChecksNote([{ id: "spelling", on: false }, { id: "structure", on: false }, { id: "links", on: true }])).toBe("Spelling and Page structure are off (Settings › Checks)");
  expect(offChecksNote([{ id: "spelling", on: false }, { id: "structure", on: false }, { id: "links", on: false }])).toBe("Spelling, Page structure and Links and images are off (Settings › Checks)");
  expect(offChecksNote([{ id: "nope", on: false }])).toBe("");
});

// ---- the Inspector follows the checks the host reports (ui/check-settings)

const info = (id: string, on: boolean): CheckInfo => ({ id, name: id, summary: "", global: null, folder: on ? null : false, on });
const settle = async () => { for (let i = 0; i < 4; i++) await Promise.resolve(); };
const emptyText = (i: Inspector) => i.el.querySelector(".zen-problem-list-empty, .zen-panel-empty")?.textContent ?? "";

test("an off links check hides the broken link in the page, drops its count and says so under the empty text", async () => {
  const i = make([VALE], HTML, { checks: async () => [info("spelling", true), info("links", false)] });
  failImage(root.querySelector("#bad")!);
  await settle();
  expect(rows(i)).toHaveLength(0);
  expect(i.el.querySelector('[data-tab="problems"] .zen-panel-count')?.textContent ?? "").not.toBe("2");
  expect(i.button.getAttribute("aria-label")).not.toMatch(/[12] problem/);
  expect(emptyText(i)).toContain("No problems on this page.");
  expect(emptyText(i)).toContain("Links and images is off (Settings › Checks)");
});

test("a host without checks lists everything as before, with no note", async () => {
  const i = make();
  failImage(root.querySelector("#bad")!);
  await settle();
  expect(kinds(i)).toEqual(["link", "image"]);
  expect(i.el.querySelector('[data-tab="problems"] .zen-panel-count')!.textContent).toBe("2");
  expect(i.el.textContent).not.toContain("Settings › Checks");
});

test("a check turned off in Settings applies when the page is set again", async () => {
  let states = [info("links", true)];
  const i = make([VALE], HTML, { checks: async () => states });
  await settle();
  expect(kinds(i)).toEqual(["link"]);
  states = [info("links", false), info("structure", false)];
  i.setPage("a.md", page(), root); // the page-changed event renders the page again
  await settle();
  expect(rows(i)).toHaveLength(0);
  expect(emptyText(i)).toContain("Links and images and Page structure are off (Settings › Checks)");
  states = [info("links", true), info("structure", true)];
  i.setPage("a.md", page(), root);
  await settle();
  expect(kinds(i)).toEqual(["link"]);
  expect(i.el.textContent).not.toContain("Settings › Checks");
});

test("a failing checks call leaves everything listed", async () => {
  const i = make([VALE], HTML, { checks: async () => { throw new Error("down"); } });
  await settle();
  expect(kinds(i)).toEqual(["link"]);
});
