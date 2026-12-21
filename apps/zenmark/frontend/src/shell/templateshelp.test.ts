// @vitest-environment happy-dom
// Settings › Blueprints "Made of" and "Needs", Settings › Templates Layout / Plugins / Used by (specs/engine/blueprint-hierarchy 10–11).
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { BlueprintNode, BlueprintTree, LayoutInfo, PageTemplate, SiteTemplate } from "../api";
import type { PluginSeed } from "../api/fake";
import { createFakeApi } from "../api/fake";
import { createSettingsView, type SettingsView } from "./settings";

beforeEach(() => { localStorage.clear(); document.body.replaceChildren(); });
afterEach(() => vi.unstubAllGlobals());

const node = (n: Partial<BlueprintNode> & Pick<BlueprintNode, "role" | "title" | "file">): BlueprintNode =>
  ({ template: "", layout: "", plugins: [], note: "", children: [], ...n });
const needs = (layouts: string[] = [], plugins: string[] = []) => ({ layouts, plugins });

const TREE: BlueprintTree = {
  nodes: [
    node({ role: "home", title: "Home", file: "index.md", template: "overview", layout: "docs" }),
    node({ role: "section", title: "Getting started", file: "getting-started", template: "tutorial", layout: "docs", plugins: ["codeblock"], children: [
      node({ role: "index", title: "Getting started", file: "getting-started/index.md", template: "section-index", layout: "landing" }),
    ] }),
    node({ role: "section", title: "Lessons <b>{{title}}</b>", file: "lessons", template: "lesson", layout: "course", plugins: ["quiz", "check"], children: [
      node({ role: "index", title: "Lessons", file: "lessons/index.md", template: "glossary-index", layout: "glossary", note: "Use a page template for the index: index: { template: … }" }),
      node({ role: "page", title: "Slides", file: "lessons/slides.md", layout: "slides", note: "Use a page template for the page: template: … (layout: still works)" }),
    ] }),
  ],
  needs: needs(["course", "docs", "glossary", "landing", "slides"], ["check", "codeblock", "quiz"]),
  written: needs(["docs"], ["codeblock"]),
  missing: needs(["course", "glossary", "landing", "slides"], ["check", "quiz"]),
  notes: ["Use a page template for the index: index: { template: … }", "requires: in blueprint.yml lacks plugins check, quiz"],
};

const BLUEPRINTS: SiteTemplate[] = [
  { id: "techdocs", name: "Technical documentation", description: "d", version: "1.1.0", ask: [], builtin: true, update: "", error: "" },
  { id: "plain", name: "Plain", description: "", version: "", ask: [], builtin: false, update: "", error: "" },
  { id: "broken", name: "Broken", description: "", version: "", ask: [], builtin: false, update: "", error: "" },
];

const page = (p: Partial<PageTemplate> & Pick<PageTemplate, "id" | "name">): PageTemplate => ({
  description: "", version: "1.0.0", layout: "docs", plugins: [], usedBy: [], layoutRequires: [], category: "docs", categoryLabel: "Technical documentation",
  source: "builtin", edited: false, path: "", fields: [], outline: [], skeleton: "", update: "", error: "", rules: [], ...p,
});
const PAGES: PageTemplate[] = [
  page({ id: "lesson", name: "Lesson", layout: "course", layoutRequires: ["check"], plugins: ["quiz", "<i>x</i>"], usedBy: ["techdocs", "plain"], rules: ["lessons/**"] }),
  page({ id: "how-to", name: "How-to", layout: "docs" }),
  page({ id: "tutorial", name: "Tutorial", layout: "docs", plugins: ["codeblock"] }),
];

const LAYOUT = (id: string): LayoutInfo => ({ id, version: "1.0.0", description: "", source: "builtin", status: "on", kind: "layout", hasTemplate: false, hasScript: false, category: "pages", categoryLabel: "General", problem: "", fields: [], options: [], help: { summary: "", snippets: [] } });
const PLUGIN = (id: string): PluginSeed => ({ id, version: "1.0.0", description: "", source: "builtin", status: "on", runs: [], problem: "", kind: "builtin" });

function setup(o: { trees?: Record<string, BlueprintTree>; build?: { layouts?: string[]; plugins?: string[] }; pageTemplates?: PageTemplate[] } = {}) {
  const api = createFakeApi({
    templates: BLUEPRINTS, pageTemplates: o.pageTemplates ?? PAGES, trees: o.trees ?? { techdocs: TREE, plain: { ...TREE, nodes: [], needs: needs(), written: needs(), missing: needs(), notes: [] } },
    layouts: ["course", "docs", "slides"].map(LAYOUT), plugins: ["quiz", "codeblock", "check"].map(PLUGIN),
    ...(o.build ? { build: o.build } : {}),
  });
  const s = createSettingsView({ api, hasWorkspace: () => true, root: () => "/Users/me/site" });
  document.body.append(s.el);
  s.show();
  return { api, s };
}
const settle = async () => { for (let i = 0; i < 8; i++) await new Promise((r) => setTimeout(r, 0)); };
const panel = (s: SettingsView, id: string) => s.el.querySelector<HTMLElement>(`.zen-settings-panel[data-section="${id}"]`)!;
const detail = (s: SettingsView, id: string) => panel(s, id).querySelector<HTMLElement>(".zen-settings-detail")!;
const row = (s: SettingsView, id: string, item: string) => panel(s, id).querySelector<HTMLElement>(`[role=option][data-item="${item}"]`)!;
async function go(s: SettingsView, id: string, item?: string) {
  s.el.querySelector<HTMLButtonElement>(`.zen-settings-section[data-section="${id}"]`)!.click();
  await settle();
  if (item) { row(s, id, item).click(); await settle(); }
}
const link = (root: ParentNode, name: string) => root.querySelector<HTMLButtonElement>(`button.zen-settings-link[aria-label="${name}"]`);
const cells = (r: Element) => Array.from(r.children).map((c) => c.textContent);

test("blueprints: Made of lists the home, each section with its index and page template, in order, with plugins as a muted note", async () => {
  const { s, api } = setup();
  await go(s, "blueprints", "techdocs");
  expect(api.callsTo("blueprintTree").map((c) => c[0])).toContain("techdocs");
  const d = detail(s, "blueprints");
  expect(Array.from(d.querySelectorAll("h4")).map((h) => h.textContent)).toEqual(expect.arrayContaining(["Made of", "Needs"]));
  const rows = Array.from(d.querySelectorAll<HTMLElement>(".zen-blueprint-row"));
  expect(rows.map((r) => r.dataset.role)).toEqual(["home", "section", "index", "section", "index", "page"]);
  expect(rows.map((r) => cells(r))).toEqual([
    ["Home", "overview", "docs", ""],
    ["Getting started", "tutorial", "docs", "codeblock"],
    ["index", "section-index", "landing", ""],
    ["Lessons <b>{{title}}</b>", "lesson", "course", "quiz, check"],
    ["index", "glossary-index", "glossary", ""],
    ["Slides", "", "slides", ""],
  ]);
  expect(rows[2].classList.contains("zen-blueprint-child")).toBe(true);
  expect(rows[1].classList.contains("zen-blueprint-child")).toBe(false);
  expect(rows[1].querySelector(".zen-blueprint-plugins")!.textContent).toBe("codeblock"); // muted note style
  // all of it as text
  expect(d.querySelector("b")).toBeNull();
});

test("blueprints: a page template name opens Settings › Templates on it, a layout name opens Settings › Layouts on it", async () => {
  const { s } = setup();
  await go(s, "blueprints", "techdocs");
  const d = detail(s, "blueprints");
  const t = link(d, "Open tutorial in Templates")!;
  expect(t).not.toBeNull();
  expect(t.textContent).toBe("tutorial");
  t.click();
  await settle();
  expect(s.current()).toBe("templates");
  expect(row(s, "templates", "tutorial").getAttribute("aria-selected")).toBe("true");
  await go(s, "blueprints");
  link(detail(s, "blueprints"), "Open course in Layouts")!.click();
  await settle();
  expect(s.current()).toBe("layouts");
  expect(row(s, "layouts", "course").getAttribute("aria-selected")).toBe("true");
  // a page made from a bare layout has no template to open
  await go(s, "blueprints");
  const slides = detail(s, "blueprints").querySelector<HTMLElement>('.zen-blueprint-row[data-role=page]')!;
  expect(slides.querySelector("button[aria-label$='in Templates']")).toBeNull();
  expect(link(slides, "Open slides in Layouts")).not.toBeNull();
});

test("blueprints: Needs lists layouts and plugins, marks what this build lacks, and shows the notes", async () => {
  const { s } = setup({ build: { layouts: ["course", "docs", "landing", "slides"], plugins: ["codeblock", "check"] } });
  await go(s, "blueprints", "techdocs");
  const d = detail(s, "blueprints");
  const needsBox = d.querySelector<HTMLElement>(".zen-blueprint-needs")!;
  expect(needsBox.textContent).toContain("course");
  expect(needsBox.textContent).toContain("codeblock");
  const lacking = Array.from(needsBox.querySelectorAll<HTMLElement>("[data-lacking]")).map((e) => e.textContent);
  expect(lacking).toEqual(["glossary Not in this build", "quiz Not in this build"]);
  const notes = Array.from(d.querySelectorAll(".zen-blueprint-notes li")).map((li) => li.textContent);
  expect(notes).toEqual(TREE.notes);
  // a build that has everything marks nothing
  const all = setup({ build: { layouts: TREE.needs.layouts, plugins: TREE.needs.plugins } });
  await go(all.s, "blueprints", "techdocs");
  expect(detail(all.s, "blueprints").querySelector("[data-lacking]")).toBeNull();
  expect(detail(all.s, "blueprints").textContent).not.toContain("Not in this build");
});

test("blueprints: no sections reads 'Made of: files only'; an error from the tree is its own line; the questions part stays", async () => {
  const { s } = setup();
  await go(s, "blueprints", "plain");
  expect(detail(s, "blueprints").textContent).toContain("Made of: files only");
  expect(detail(s, "blueprints").querySelector(".zen-blueprint-row")).toBeNull();
  const bad = setup({ trees: {} });
  await go(bad.s, "blueprints", "broken");
  expect(detail(bad.s, "blueprints").querySelector(".zen-settings-plugin-problem")!.textContent).toContain("broken");
  expect(detail(bad.s, "blueprints").querySelector("h3")!.textContent).toBe("Broken");
});

test("templates: Layout is a link to Settings › Layouts, followed by the plugins its layout needs", async () => {
  const { s } = setup();
  await go(s, "templates", "lesson");
  const d = detail(s, "templates");
  const line = d.querySelector<HTMLElement>(".zen-template-layout")!;
  expect(line.textContent).toBe("Layout: course and the plugins it needs: check");
  link(line, "Open course in Layouts")!.click();
  await settle();
  expect(s.current()).toBe("layouts");
  expect(row(s, "layouts", "course").getAttribute("aria-selected")).toBe("true");
  // a layout with no requires says no more
  await go(s, "templates", "how-to");
  expect(detail(s, "templates").querySelector(".zen-template-layout")!.textContent).toBe("Layout: docs");
});

test("templates: Plugins and Used by are link buttons to Settings › Plugins and Settings › Blueprints; rules stay under their own heading", async () => {
  const { s } = setup();
  await go(s, "templates", "lesson");
  const d = detail(s, "templates");
  const heads = Array.from(d.querySelectorAll("h4")).map((h) => h.textContent);
  expect(heads).toEqual(expect.arrayContaining(["Plugins", "Used by", "Used by path rules in this folder"]));
  const plugins = Array.from(d.querySelectorAll<HTMLButtonElement>(".zen-template-plugins button.zen-settings-link")).map((b) => b.textContent);
  expect(plugins).toEqual(["quiz", "<i>x</i>"]);
  expect(d.querySelector("i")).toBeNull();
  const used = Array.from(d.querySelectorAll<HTMLButtonElement>(".zen-template-usedby button.zen-settings-link")).map((b) => b.textContent);
  expect(used).toEqual(["techdocs", "plain"]);
  link(d, "Open quiz in Plugins")!.click();
  await settle();
  expect(s.current()).toBe("plugins");
  expect(row(s, "plugins", "quiz").getAttribute("aria-selected")).toBe("true");
  await go(s, "templates", "lesson");
  link(detail(s, "templates"), "Open techdocs in Blueprints")!.click();
  await settle();
  expect(s.current()).toBe("blueprints");
  expect(row(s, "blueprints", "techdocs").getAttribute("aria-selected")).toBe("true");
  // a template with no plugins and no blueprints shows neither heading
  await go(s, "templates", "how-to");
  const h = Array.from(detail(s, "templates").querySelectorAll("h4")).map((x) => x.textContent);
  expect(h).not.toContain("Plugins");
  expect(h).not.toContain("Used by");
});

test("the link buttons are keyboard reachable: real buttons with a name that says where they go", async () => {
  const { s } = setup();
  await go(s, "templates", "lesson");
  for (const b of Array.from(detail(s, "templates").querySelectorAll<HTMLButtonElement>("button.zen-settings-link"))) {
    expect(b.tagName).toBe("BUTTON");
    expect(b.type).toBe("button");
    expect(b.tabIndex).not.toBe(-1);
    expect(b.getAttribute("aria-label")).toMatch(/^Open .+ in (Layouts|Plugins|Blueprints|Templates)$/);
  }
});
