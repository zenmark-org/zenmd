// @vitest-environment happy-dom
// Settings › Templates and the template catalog (specs/engine/template-catalog, behaviours 15–18): the groups, the
// actions, the update count and the offline text.
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { catalogDate, createCatalog, type Catalog, type CatalogApi, type CatalogChange, type CatalogItem, type CatalogSource, type CatalogSourceEdit } from "./catalog";
import { createSettingsFrame, type SettingsItem, type SettingsView } from "./settings";

beforeEach(() => { localStorage.clear(); document.body.replaceChildren(); });
afterEach(() => vi.unstubAllGlobals());

const settle = async () => { for (let i = 0; i < 8; i++) await new Promise((r) => setTimeout(r, 0)); };

const item = (p: Partial<CatalogItem> & Pick<CatalogItem, "id">): CatalogItem => ({
  kind: "page", name: p.id, description: "", installed: "", newest: "1.0.0", source: "official", state: "available", needs: "", changes: "",
  layouts: [], plugins: [], templates: [], unsigned: false, outdated: false, hasNew: false, offline: false, ...p,
});
const source = (p: Partial<CatalogSource> & Pick<CatalogSource, "name">): CatalogSource => ({
  url: `https://${p.name}.example/`, signed: true, off: false, official: false, lastChecked: "", problem: "", cachedOn: "", ...p,
});

const ITEMS: CatalogItem[] = [
  item({ id: "how-to", name: "How-to", installed: "1.0.0", newest: "1.0.0", state: "up-to-date" }),
  item({ id: "lesson", name: "Lesson", installed: "1.0.0", newest: "1.1.0", state: "update", outdated: true, changes: "Adds a recap section." }),
  item({ id: "tutorial", name: "Tutorial", installed: "1.0.0", newest: "1.2.0", state: "edited", outdated: true, hasNew: true, changes: "A new intro." }),
  item({ id: "glossary", name: "Glossary", description: "Terms and definitions.", state: "available", newest: "2.0.0", layouts: ["docs"], plugins: ["codeblock"] }),
  item({ id: "course", kind: "blueprint", name: "Course", description: "A course.", state: "available", newest: "1.0.0", templates: ["lesson"] }),
  item({ id: "future", name: "Future", state: "needs", newest: "3.0.0", needs: "Zenmark 0.9" }),
  item({ id: "techdocs", kind: "blueprint", name: "Technical documentation", installed: "1.0.0", newest: "1.1.0", state: "update", outdated: true }),
  item({ id: "theirs", name: "Theirs", state: "available", newest: "1.0.0", source: "acme", unsigned: true }),
];
const SOURCES: CatalogSource[] = [
  source({ name: "official", official: true, lastChecked: "2026-12-01T09:00:00Z" }),
  source({ name: "acme", signed: false, lastChecked: "2026-12-01T09:00:00Z" }),
  source({ name: "empty", signed: true, off: true }),
];

type Fake = CatalogApi & { calls: [string, ...unknown[]][]; items: CatalogItem[]; sources: CatalogSource[]; gate?: Promise<void>; diff: CatalogChange[]; fail?: string };

function fake(over: Partial<Pick<Fake, "items" | "sources" | "diff">> = {}): Fake {
  const f: Fake = {
    calls: [], items: over.items ?? ITEMS.map((i) => ({ ...i })), sources: over.sources ?? SOURCES.map((s) => ({ ...s })), diff: over.diff ?? [],
    async catalogItems() { f.calls.push(["catalogItems"]); return f.items.map((i) => ({ ...i })); },
    async catalogCheck() { f.calls.push(["catalogCheck"]); await f.gate; return f.items.map((i) => ({ ...i })); },
    async catalogInstall(id) { f.calls.push(["catalogInstall", id]); if (f.fail) throw new Error(f.fail); return [{ id, kind: "page", version: "1", path: "", status: "installed", note: "" }]; },
    async catalogUpdate(ids) { f.calls.push(["catalogUpdate", ids]); return [{ id: ids[0], kind: "page", version: "1", path: "", status: "updated", note: "" }]; },
    async catalogUseNew(id) { f.calls.push(["catalogUseNew", id]); },
    async catalogKeepMine(id) { f.calls.push(["catalogKeepMine", id]); },
    async catalogDiff(id) { f.calls.push(["catalogDiff", id]); return f.diff; },
    async catalogSources() { f.calls.push(["catalogSources"]); return f.sources.map((s) => ({ ...s })); },
    async catalogSetSource(e: CatalogSourceEdit) { f.calls.push(["catalogSetSource", e]); return f.sources.map((s) => ({ ...s })); },
  };
  return f;
}

/** A Settings › Templates of its own: one installed page template of the app's, and the catalog's groups around it. */
function setup(api: Fake, now = () => new Date("2026-12-02T10:00:00Z")) {
  const catalog: Catalog = createCatalog(api, { now });
  const own: SettingsItem[] = [{ id: "how-to", label: "How-to" }, { id: "lesson", label: "Lesson" }, { id: "tutorial", label: "Tutorial" }];
  const view: SettingsView = createSettingsFrame([
    { id: "other", label: "Other", el: document.createElement("div") },
    {
      id: "templates", label: "Templates", top: catalog.top,
      items: async () => { await catalog.load(); return catalog.groups(own.map((o) => ({ ...o, note: catalog.note("page", o.id) || undefined }))); },
      render: (it, right) => {
        const mine = catalog.render(it, right);
        if (mine) return mine;
        right.append(Object.assign(document.createElement("p"), { className: "own", textContent: `own ${it.id}` }));
        catalog.installed("page", it.id, right);
        return undefined;
      },
      empty: () => "No templates.",
    },
  ]);
  catalog.onChange(() => { const b = catalog.badge(); view.setNote("templates", b?.text ?? "", b?.spoken); });
  document.body.append(view.el);
  view.show();
  return { catalog, view };
}
const panel = (v: SettingsView) => v.el.querySelector<HTMLElement>('.zen-settings-panel[data-section="templates"]')!;
const rowOf = (v: SettingsView, id: string) => panel(v).querySelector<HTMLElement>(`[role=option][data-item="${id}"]`)!;
const detail = (v: SettingsView) => panel(v).querySelector<HTMLElement>(".zen-settings-detail")!;
const top = (v: SettingsView) => panel(v).querySelector<HTMLElement>(".zen-settings-top")!;
async function open(v: SettingsView, id: string) {
  v.el.querySelector<HTMLButtonElement>('.zen-settings-section[data-section="templates"]')!.click();
  await settle();
  rowOf(v, id).click();
  await settle();
}
const btn = (root: ParentNode, label: string) => Array.from(root.querySelectorAll<HTMLButtonElement>("button")).find((b) => (b.getAttribute("aria-label") ?? b.textContent) === label) ?? null;
const labels = (root: ParentNode) => Array.from(root.querySelectorAll("button")).map((b) => b.textContent);

test("the left column has three groups, Installed, Available and Sources, and a note on what has an update or edits", async () => {
  const { view } = setup(fake());
  view.el.querySelector<HTMLButtonElement>('.zen-settings-section[data-section="templates"]')!.click();
  await settle();
  const heads = Array.from(panel(view).querySelectorAll(".zen-settings-group-name")).map((h) => h.textContent);
  expect(heads).toEqual(["Installed", "Available", "Sources"]);
  const note = (id: string) => rowOf(view, id).querySelector(".zen-settings-item-note")?.textContent ?? "";
  expect(note("how-to")).toBe("");
  expect(note("lesson")).toBe("Update");
  expect(note("tutorial")).toBe("Edited");
  const ids = (g: string) => Array.from(panel(view).querySelectorAll<HTMLElement>(`[role=option]`)).map((r) => r.dataset.item!).filter((i) => i.startsWith(g));
  expect(ids("available:")).toEqual(["available:page:glossary", "available:blueprint:course", "available:page:future", "available:page:theirs"]);
  expect(ids("source:")).toEqual(["source:official", "source:acme", "source:empty", "source:add"]);
  // An installed blueprint with a newer version is listed with the installed ones; one that is up to date is Settings › Blueprints'.
  expect(rowOf(view, "blueprint:techdocs")).toBeTruthy();
  expect(rowOf(view, "blueprint:techdocs").textContent).toContain("Update");
});

test("Check for Updates is at the top of the left column with the last check; it asks for a check and reads the list again", async () => {
  const api = fake();
  const { view } = setup(api);
  view.el.querySelector<HTMLButtonElement>('.zen-settings-section[data-section="templates"]')!.click();
  await settle();
  const t = top(view);
  expect(t).toBeTruthy();
  expect(t.compareDocumentPosition(panel(view).querySelector(".zen-settings-list")!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  const check = btn(t, "Check for Updates")!;
  expect(check).toBeTruthy();
  expect(check.tabIndex).not.toBe(-1);
  expect(t.textContent).toContain(`Last checked ${catalogDate("2026-12-01T09:00:00Z", true)}`);
  let release!: () => void;
  api.gate = new Promise<void>((r) => { release = r; });
  check.click();
  await settle();
  expect(t.textContent).toContain("Checking…");
  expect(t.textContent).not.toContain("Last checked");
  expect(check.disabled).toBe(true);
  // The list stays usable while it checks.
  rowOf(view, "lesson").click();
  expect(rowOf(view, "lesson").getAttribute("aria-selected")).toBe("true");
  api.sources = api.sources.map((s) => (s.name === "official" ? { ...s, lastChecked: "2026-12-02T10:00:00Z" } : s));
  release();
  await settle();
  expect(api.calls.filter((c) => c[0] === "catalogCheck")).toHaveLength(1);
  expect(t.textContent).not.toContain("Checking…");
  expect(t.textContent).toContain(`Last checked ${catalogDate("2026-12-02T10:00:00Z", true)}`);
  expect(check.disabled).toBe(false);
});

test("never checked says so", async () => {
  const { view } = setup(fake({ sources: [source({ name: "official", official: true })] }));
  view.el.querySelector<HTMLButtonElement>('.zen-settings-section[data-section="templates"]')!.click();
  await settle();
  expect(top(view).textContent).toContain("Not checked yet");
});

test("an available template: its details, what it needs, and one primary action, Install", async () => {
  const api = fake();
  const { view } = setup(api);
  await open(view, "available:page:glossary");
  const d = detail(view);
  expect(d.textContent).toContain("Glossary");
  expect(d.textContent).toContain("Terms and definitions.");
  expect(d.textContent).toContain("2.0.0");
  expect(d.textContent).toContain("official");
  expect(d.textContent).toContain("docs");
  expect(d.textContent).toContain("codeblock");
  const primary = d.querySelectorAll("button.primary");
  expect(primary).toHaveLength(1);
  expect(primary[0].textContent).toBe("Install");
  (primary[0] as HTMLButtonElement).click();
  await settle();
  expect(api.calls).toContainEqual(["catalogInstall", "glossary"]);
  // The list is read again after an install.
  expect(api.calls.filter((c) => c[0] === "catalogItems").length).toBeGreaterThan(1);
});

test("a blueprint that brings page templates says so; Install takes the blueprint's id", async () => {
  const api = fake();
  const { view } = setup(api);
  await open(view, "available:blueprint:course");
  expect(detail(view).textContent).toContain("lesson");
  btn(detail(view), "Install")!.click();
  await settle();
  expect(api.calls).toContainEqual(["catalogInstall", "course"]);
});

test("an install that fails says why and keeps the button", async () => {
  const api = fake();
  api.fail = "Couldn't download glossary";
  const { view } = setup(api);
  await open(view, "available:page:glossary");
  btn(detail(view), "Install")!.click();
  await settle();
  expect(detail(view).querySelector("[role=status]")!.textContent).toContain("Couldn't download glossary");
  expect(btn(detail(view), "Install")!.disabled).toBe(false);
});

test("an installed template with a newer version: its changes text and Update as the one primary action", async () => {
  const api = fake();
  const { view } = setup(api);
  await open(view, "lesson");
  const d = detail(view);
  expect(d.querySelector(".own")).toBeTruthy(); // the template's own detail stays
  expect(d.textContent).toContain("1.1.0");
  expect(d.textContent).toContain("Adds a recap section.");
  const primary = d.querySelectorAll("button.primary");
  expect(primary).toHaveLength(1);
  expect(primary[0].textContent).toBe("Update");
  expect(btn(d, "Keep Mine")).toBeNull();
  (primary[0] as HTMLButtonElement).click();
  await settle();
  expect(api.calls).toContainEqual(["catalogUpdate", ["lesson"]]);
});

test("an edited copy with a new version beside it: Use the New Version is primary; Keep Mine and Show the Changes are quiet", async () => {
  const api = fake({ diff: [{ path: "tutorial.yml", status: "changed", diff: "-old line\n+new line\n" }, { path: "extra.md", status: "added", diff: "" }] });
  const { view } = setup(api);
  await open(view, "tutorial");
  const d = detail(view);
  expect(d.textContent).toContain("You edited this template");
  expect(d.textContent).toContain("A new intro.");
  expect(Array.from(d.querySelectorAll("button.primary")).map((b) => b.textContent)).toEqual(["Use the New Version"]);
  const keep = btn(d, "Keep Mine")!;
  const show = btn(d, "Show the Changes")!;
  expect(keep.classList.contains("primary")).toBe(false);
  expect(show.classList.contains("primary")).toBe(false);
  expect(keep.classList.contains("ghost")).toBe(true);
  show.click();
  await settle();
  expect(api.calls).toContainEqual(["catalogDiff", "tutorial"]);
  const list = detail(view).querySelector(".zen-catalog-changes")!;
  expect(list.textContent).toContain("tutorial.yml");
  expect(list.textContent).toContain("changed");
  expect(list.textContent).toContain("+new line");
  expect(list.textContent).toContain("extra.md");
  btn(detail(view), "Keep Mine")!.click();
  await settle();
  expect(api.calls).toContainEqual(["catalogKeepMine", "tutorial"]);
  btn(detail(view), "Use the New Version")!.click();
  await settle();
  expect(api.calls).toContainEqual(["catalogUseNew", "tutorial"]);
});

test("a template that is up to date has no primary action; one that needs a later Zenmark says which", async () => {
  const { view } = setup(fake());
  await open(view, "how-to");
  expect(detail(view).querySelectorAll("button.primary")).toHaveLength(0);
  expect(detail(view).textContent).toContain("Up to date");
  await open(view, "available:page:future");
  expect(detail(view).textContent).toContain("Needs Zenmark 0.9");
  expect(detail(view).querySelectorAll("button.primary")).toHaveLength(0);
});

test("an item of an unsigned source is marked Unsigned source, in the list and the details", async () => {
  const { view } = setup(fake());
  await open(view, "available:page:theirs");
  expect(rowOf(view, "available:page:theirs").textContent).toContain("Unsigned source");
  expect(detail(view).textContent).toContain("Unsigned source");
  expect(rowOf(view, "available:page:glossary").textContent).not.toContain("Unsigned");
});

test("a source shows its address, Signed or Unsigned, On or Off, and Remove (not for the official one)", async () => {
  const api = fake();
  const { view } = setup(api);
  await open(view, "source:official");
  let d = detail(view);
  expect(d.textContent).toContain("https://official.example/");
  expect(d.textContent).toContain("Signed");
  expect(d.textContent).toContain("On");
  expect(btn(d, "Remove")).toBeNull();
  expect(btn(d, "Turn Off")).toBeTruthy();
  await open(view, "source:acme");
  d = detail(view);
  expect(d.textContent).toContain("Unsigned");
  expect(d.textContent).toContain("Unsigned source");
  btn(d, "Turn Off")!.click();
  await settle();
  expect(api.calls).toContainEqual(["catalogSetSource", { action: "off", name: "acme", url: "", key: "", unsigned: false, confirmed: false }]);
  await open(view, "source:acme");
  btn(detail(view), "Remove")!.click();
  await settle();
  expect(api.calls).toContainEqual(["catalogSetSource", { action: "remove", name: "acme", url: "", key: "", unsigned: false, confirmed: false }]);
  await open(view, "source:empty");
  expect(detail(view).textContent).toContain("Off");
  expect(btn(detail(view), "Turn On")).toBeTruthy();
});

test("a source with no templates says so", async () => {
  const { view } = setup(fake());
  await open(view, "source:empty");
  expect(detail(view).textContent).toContain("No templates in this source");
  await open(view, "source:official");
  expect(detail(view).textContent).not.toContain("No templates in this source");
});

test("Add Source: an unsigned source needs the confirmation; a signed one needs a key", async () => {
  const api = fake();
  const { view } = setup(api);
  await open(view, "source:add");
  const d = detail(view);
  const field = (name: string) => d.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
  field("name").value = "mine";
  field("url").value = "https://mine.example/";
  const add = btn(d, "Add Source")!;
  expect(add.classList.contains("primary")).toBe(true);
  add.click(); // no key and not unsigned
  await settle();
  expect(api.calls.filter((c) => c[0] === "catalogSetSource")).toHaveLength(0);
  expect(d.querySelector("[role=status]")!.textContent).not.toBe("");
  field("unsigned").click();
  await settle();
  add.click(); // unsigned but not confirmed
  await settle();
  expect(api.calls.filter((c) => c[0] === "catalogSetSource")).toHaveLength(0);
  expect(d.textContent).toContain("not checked by a signature");
  field("confirmed").click();
  add.click();
  await settle();
  expect(api.calls).toContainEqual(["catalogSetSource", { action: "add", name: "mine", url: "https://mine.example/", key: "", unsigned: true, confirmed: true }]);
});

test("the update count stands beside Templates in the Settings list, and goes when there is none", async () => {
  const api = fake();
  const { view } = setup(api);
  await settle();
  const tab = view.el.querySelector<HTMLButtonElement>('.zen-settings-section[data-section="templates"]')!;
  view.el.querySelector<HTMLButtonElement>('.zen-settings-section[data-section="templates"]')!.click();
  await settle();
  expect(tab.querySelector(".zen-settings-section-note")!.textContent).toBe("3"); // lesson, tutorial, techdocs
  expect(tab.getAttribute("aria-label")).toBe("Templates, 3 updates");
  api.items = api.items.map((i) => ({ ...i, outdated: false, hasNew: false, state: i.state === "update" ? "up-to-date" : i.state }));
  btn(top(view), "Check for Updates")!.click();
  await settle();
  expect(tab.querySelector(".zen-settings-section-note")).toBeNull();
  expect(tab.getAttribute("aria-label")).toBeNull();
  expect(tab.textContent).toBe("Templates");
});

test("offline: a source that cannot be reached says so with the date of what is shown; Install and Update are off for it", async () => {
  const sources = [
    source({ name: "official", official: true, lastChecked: "2026-11-20T09:00:00Z", problem: "503", cachedOn: "2026-11-20T09:00:00Z" }),
    source({ name: "acme", signed: false, problem: "no route", cachedOn: "" }),
  ];
  const items = [
    item({ id: "glossary", name: "Glossary", state: "available", offline: true }),
    item({ id: "lesson", name: "Lesson", installed: "1.0.0", newest: "1.1.0", state: "update", outdated: true, offline: true }),
  ];
  const api = fake({ sources, items });
  const { view } = setup(api);
  view.el.querySelector<HTMLButtonElement>('.zen-settings-section[data-section="templates"]')!.click();
  await settle();
  expect(top(view).textContent).toContain(`Couldn't reach official; showing what was found on ${catalogDate("2026-11-20T09:00:00Z")}`);
  expect(top(view).textContent).toContain("Couldn't reach acme");
  expect(top(view).textContent).not.toContain("showing what was found on Invalid");
  await open(view, "available:page:glossary");
  const install = btn(detail(view), "Install")!;
  expect(install.disabled).toBe(true);
  expect(detail(view).textContent).toContain("Couldn't reach official");
  install.click();
  await settle();
  expect(api.calls.filter((c) => c[0] === "catalogInstall")).toHaveLength(0);
  await open(view, "lesson");
  expect(btn(detail(view), "Update")!.disabled).toBe(true);
});

test("all text goes through textContent: a template named with markup stays text", async () => {
  const items = [item({ id: "x", name: "<img src=x onerror=alert(1)>", description: "<b>bold</b>", state: "available" })];
  const { view } = setup(fake({ items }));
  await open(view, "available:page:x");
  expect(detail(view).querySelector("img")).toBeNull();
  expect(detail(view).querySelector("b")).toBeNull();
  expect(detail(view).textContent).toContain("<b>bold</b>");
});

test("nothing catalogued: only what is installed, and the sources", async () => {
  const { view } = setup(fake({ items: [], sources: [source({ name: "official", official: true })] }));
  view.el.querySelector<HTMLButtonElement>('.zen-settings-section[data-section="templates"]')!.click();
  await settle();
  const heads = Array.from(panel(view).querySelectorAll(".zen-settings-group-name")).map((h) => h.textContent);
  expect(heads).toEqual(["Installed", "Sources"]);
  expect(labels(top(view))).toEqual(["Check for Updates"]);
});
