// @vitest-environment happy-dom
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { createFakeApi, type FakeApi } from "../api/fake";
import type { ImportCheck, ImportFiles, ImportSource } from "../api";
import { openImportPage } from "./importpage";

const agent = { id: "claude", command: "/bin/claude", found: true, default: true, allowed: true, preset: true, kind: "preset" as const };
function source(id: number, name: string, role: string, step = 0, photo = "data:image/jpeg;base64,AAAA", preview = ""): ImportSource {
  return { id, name, kind: photo ? "photo" : "text", photo, preview, role, step };
}
const photos: ImportFiles = {
  id: "import-1", kind: "photos", keepOriginal: false,
  files: [source(1, "a.jpg", "recipe", 0, "data:image/jpeg;base64,AAAA"), source(2, "b.jpg", "recipe", 0, "data:image/jpeg;base64,BBBB")],
  templates: [{ id: "how-to", name: "How-to", dish: false, original: false }, { id: "recipe", name: "Recipe", dish: true, original: true }],
};
const textFile: ImportFiles = { ...photos, kind: "text", files: [source(1, "note.md", "recipe", 0, "", "# Bean soup\n500 g white beans")] };

let api: FakeApi;
afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks(); });
beforeEach(() => {
  document.body.replaceChildren();
  document.head.replaceChildren();
  api = createFakeApi({ agents: [agent] });
});

const settle = async () => { for (let i = 0; i < 10; i++) await new Promise((r) => setTimeout(r, 0)); };

async function open(files: ImportFiles = photos) {
  const onSaved = vi.fn();
  const onClose = vi.fn();
  const onSetUpAgent = vi.fn();
  const d = openImportPage({ api, doc: document, folder: "recipes", files, onSaved, onClose, onSetUpAgent });
  await settle();
  const q = <T extends Element = HTMLElement>(s: string) => d.el.querySelector<T>(s)!;
  const btn = (label: string) => Array.from(d.el.querySelectorAll("button")).find((b) => b.textContent === label && !b.hidden);
  const card = (i: number) => d.el.querySelectorAll<HTMLElement>(".zen-import-source-card")[i];
  const role = (i: number) => card(i).querySelector<HTMLSelectElement>("select.zen-import-role")!;
  const setRole = async (i: number, value: string) => { role(i).value = value; role(i).dispatchEvent(new Event("change")); await settle(); };
  const cuts = () => Array.from(d.el.querySelectorAll<HTMLElement>(".zen-import-picture"));
  return { d, q, btn, card, role, setRole, cuts, onSaved, onClose, onSetUpAgent };
}

const read = async (t: Awaited<ReturnType<typeof open>>) => { t.btn("Read")!.click(); await settle(); };
const finish = async (error = "") => {
  api.emit("agent:output", { id: "import-run-1", text: "# Bean soup", done: false, error: "" });
  api.emit("agent:output", { id: "import-run-1", text: "", done: true, error });
  await settle();
};

test("with no agent set up the dialog says so and offers Set Up an Agent…", async () => {
  api = createFakeApi({ agents: [] });
  const t = await open();
  expect(t.d.el.textContent).toContain("No agent is set up");
  expect(t.btn("Read")).toBeUndefined();
  t.btn("Set Up an Agent…")!.click();
  expect(t.onSetUpAgent).toHaveBeenCalled();
  expect(document.querySelector(".zen-import")).toBeNull();
});

test("the dialog: title, template preselected from the folder, one list of sources with a role each", async () => {
  const t = await open();
  expect(t.q("[role=dialog]").getAttribute("aria-modal")).toBe("true");
  expect(t.q("h2").textContent).toBe("New from photo");
  expect(t.q<HTMLSelectElement>(".zen-import-template").value).toBe("recipe");
  expect(t.card(0).textContent).toContain("a.jpg");
  expect(t.card(1).querySelector("img")!.getAttribute("src")).toContain("BBBB");
  expect(t.role(0).getAttribute("aria-label")).toBe("Role of a.jpg");
  expect(Array.from(t.role(0).options).map((o) => o.textContent)).toEqual(["Recipe", "Dish photo", "Step 1", "Step 2", "Step 3", "Step 4", "Step 5", "Step 6", "Not used"]);
  await t.setRole(0, "dish");
  await t.setRole(1, "dish"); // one dish photo
  expect([t.role(0).value, t.role(1).value]).toEqual(["none", "dish"]);
  await t.setRole(0, "recipe");
  expect(api.callsTo("setImportRoles").at(-1)).toEqual(["import-1", [{ id: 1, role: "recipe", step: 0 }, { id: 2, role: "dish", step: 0 }]]);
  await read(t);
  expect(api.callsTo("startImport")[0][1]).toEqual({ agent: "claude", template: "recipe" });
  // the thumbnail opens large
  t.card(0).querySelector<HTMLButtonElement>(".zen-import-thumb")!.click();
  expect(document.querySelector(".zen-zoom img")!.getAttribute("src")).toContain("AAAA");
});

test("a text file is what is read: its first lines, its role fixed, no photo beside it is Recipe", async () => {
  const t = await open({ ...textFile, files: [...textFile.files, source(2, "a.jpg", "dish")] });
  expect(t.q("h2").textContent).toBe("New from file");
  expect(t.card(0).textContent).toContain("500 g white beans");
  expect(t.role(0).disabled).toBe(true);
  expect(Array.from(t.role(1).options).find((o) => o.value === "recipe")!.disabled).toBe(true);
});

test("a template without a source field shows no Keep the original", async () => {
  const t = await open();
  expect(t.q<HTMLElement>(".zen-import-keeprow").hidden).toBe(false);
  const pick = t.q<HTMLSelectElement>(".zen-import-template");
  pick.value = "how-to";
  pick.dispatchEvent(new Event("change"));
  expect(t.q<HTMLElement>(".zen-import-keeprow").hidden).toBe(true);
});

test("an agent not yet allowed is shown what is sent, the Recipe photos only, then reads", async () => {
  api = createFakeApi({ agents: [{ ...agent, allowed: false }] });
  const t = await open();
  await t.setRole(1, "dish");
  await read(t);
  const box = document.querySelector(".zen-confirm")!;
  expect(box.querySelectorAll("img")).toHaveLength(1);
  expect(box.querySelector(".zen-agent-sent")!.textContent).toContain("Template: recipe");
  expect(api.callsTo("importAllow")).toHaveLength(0);
  Array.from(box.querySelectorAll("button")).find((b) => b.textContent === "Allow")!.click();
  await settle();
  expect(api.callsTo("importAllow")).toHaveLength(1);
  expect(api.callsTo("startImport").length).toBe(2);
});

test("reading: Stop cancels, a failed read keeps the files and offers Try Again", async () => {
  const t = await open();
  await read(t);
  expect(t.q("[role=status]").textContent).toBe("Reading a.jpg and b.jpg…");
  t.btn("Stop")!.click();
  expect(api.callsTo("cancelAgent")).toEqual([["import-run-1"]]);
  await finish("This model can't read photos. Choose one that can, or import a text file.");
  expect(t.q("[role=alert]").textContent).toContain("can't read photos");
  expect(t.card(0).querySelector("img")!.src).toContain("AAAA");
  t.btn("Try Again")!.click();
  await settle();
  expect(api.callsTo("startImport")).toHaveLength(2);
  expect(api.callsTo("cancelImport")).toHaveLength(0);
});

test("skeleton while reading", async () => {
  const t = await open();
  const skeleton = () => t.q<HTMLElement>(".zen-import-skeleton");
  expect(skeleton().hidden).toBe(false);
  expect(t.q<HTMLElement>(".zen-import-progress").hidden).toBe(true);
  await read(t);
  expect(skeleton().hidden).toBe(false);
  expect(skeleton().getAttribute("aria-hidden")).toBe("true");
  for (const part of ["picture", "title", "facts", "line"]) expect(skeleton().querySelector(`.zen-import-skeleton-${part}`)).not.toBeNull();
  expect(t.q<HTMLElement>(".zen-import-progress").hidden).toBe(false);
  const stream = t.q<HTMLElement>(".zen-import-stream");
  api.emit("agent:output", { id: "import-run-1", text: "# Bea", done: false, error: "" });
  expect(stream.hidden).toBe(true);
  t.btn("Show what the agent writes")!.click();
  expect(stream.hidden).toBe(false);
  expect(stream.textContent).toContain("# Bea");
  // no checks and no fields of the draft before it
  expect(t.q<HTMLElement>(".zen-import-checks").hidden).toBe(true);
  expect(t.q<HTMLElement>(".zen-import-folder").closest<HTMLElement>(".zen-import-field")!.hidden).toBe(true);
  api.emit("agent:output", { id: "import-run-1", text: "", done: true, error: "" });
  await settle();
  expect(skeleton().hidden).toBe(true);
  expect(stream.hidden).toBe(true);
  expect(t.q<HTMLElement>(".zen-import-checks").hidden).toBe(false);
});

const page = (html: string, css: string[] = []) => ({ path: "x.md", title: "Bean soup", html, assets: { css, js: [] }, layout: { name: "recipe", source: "" } }) as never;

test("no unstyled flash: the draft is shown when its styles and pictures are ready, and kept while the next one gets ready", async () => {
  // Stylesheets and pictures that only say they are loaded when the test does.
  document.head.addEventListener("error", (e) => { if (!(e as Event & { mine?: boolean }).mine) e.stopImmediatePropagation(); }, true);
  const fire = (el: Element, type: string) => el.dispatchEvent(Object.assign(new Event(type), { mine: true }));
  vi.spyOn(HTMLImageElement.prototype, "complete", "get").mockReturnValue(false);
  let n = 0;
  api.preview = async () => page(`<h1>Bean soup ${++n}</h1><img src="data:image/png;base64,AA">`, [`/_layouts/recipe/recipe.css?v=${n}`]);
  const t = await open();
  await read(t);
  vi.useFakeTimers();
  const tick = async (ms = 0) => { await vi.advanceTimersByTimeAsync(ms); };
  api.emit("agent:output", { id: "import-run-1", text: "", done: true, error: "" });
  await tick(10);
  const shown = () => t.q(".zen-import-render").textContent;
  const staging = () => t.q(".zen-import-staging .zen-page");
  expect(shown()).toBe("");
  expect(t.q<HTMLElement>(".zen-import-skeleton").hidden).toBe(false);
  const link = document.head.querySelector("link")!;
  fire(link, "load");
  await tick(10);
  expect(shown()).toBe(""); // the picture is not there yet
  fire(staging().querySelector("img")!, "load");
  await tick(10);
  expect(shown()).toContain("Bean soup 1");
  expect(t.q<HTMLElement>(".zen-import-skeleton").hidden).toBe(true);
  expect(t.q(".zen-import-render .zen-page").classList.contains("zen-import-fade")).toBe(true);
  // an edit: the old render stays until the new one is ready, or 1.5 s
  t.btn("Source")!.click();
  t.btn("Source")!.click();
  await tick(1000);
  expect(shown()).toContain("Bean soup 1");
  expect(t.q<HTMLElement>(".zen-import-render").hidden).toBe(false);
  await tick(600);
  expect(shown()).toContain("Bean soup 2");
  expect(t.d.el.querySelectorAll(".zen-import-staging .zen-page")).toHaveLength(0);
});

test("the preview: To check, category, Source; nothing is written before Save", async () => {
  const t = await open();
  await read(t);
  await finish();
  expect(t.q("[role=status]").textContent).toBe("Ready to check");
  const list = t.q(".zen-import-check");
  expect(list.querySelectorAll("li").length).toBeGreaterThan(0);
  expect(document.activeElement).toBe(list);
  expect(t.q(".zen-import-render").textContent).not.toBe("");
  expect(api.callsTo("saveImport")).toHaveLength(0);
  const folder = t.q<HTMLSelectElement>(".zen-import-folder");
  const save = t.btn("Save") as HTMLButtonElement;
  expect(folder.value).toBe(""); // the fake agent picks none
  expect(save.disabled).toBe(true);
  folder.value = "recipes/soups";
  folder.dispatchEvent(new Event("change"));
  await settle();
  expect(save.disabled).toBe(false);
  t.btn("Source")!.click();
  const src = t.q<HTMLTextAreaElement>(".zen-import-source");
  expect(src.hidden).toBe(false);
  src.value = "# Edited";
  src.dispatchEvent(new Event("input"));
  t.q("form").dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", metaKey: true, bubbles: true }));
  await settle();
  expect(api.callsTo("saveImport")[0][1]).toMatchObject({ folder: "recipes/soups", text: "# Edited", keepOriginal: false });
  expect(t.onSaved).toHaveBeenCalledWith("recipes/soups/bean-soup.md");
  expect(document.querySelector(".zen-import")).toBeNull();
});

test("a failed save keeps the page", async () => {
  const t = await open();
  await read(t);
  await finish();
  const folder = t.q<HTMLSelectElement>(".zen-import-folder");
  folder.value = "recipes/soups";
  folder.dispatchEvent(new Event("change"));
  await settle();
  api.failNext("saveImport", new Error("no space left on device"));
  t.btn("Save")!.click();
  await settle();
  expect(t.q("[role=alert]").textContent).toContain("no space left");
  expect(document.querySelector(".zen-import")).not.toBeNull();
});

test("Esc closes before reading, and asks before throwing away a finished page", async () => {
  const esc = () => document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  let t = await open(textFile);
  esc();
  expect(document.querySelector(".zen-import")).toBeNull();
  expect(api.callsTo("cancelImport")).toEqual([["import-1"]]);
  t = await open(textFile);
  await read(t);
  await finish();
  esc();
  expect(document.querySelector(".zen-import")).not.toBeNull();
  expect(document.querySelector(".zen-confirm")).not.toBeNull();
  Array.from(document.querySelectorAll<HTMLButtonElement>(".zen-confirm button")).find((b) => b.textContent === "Discard")!.click();
  await settle();
  expect(document.querySelector(".zen-import")).toBeNull();
});

test("Add files appends, a drop does too, and a source can be removed", async () => {
  const more = { ...photos, files: [...photos.files, source(3, "c.jpg", "dish")] };
  api.addImportFiles = vi.fn(async () => more);
  const t = await open();
  t.btn("Add files…")!.click();
  await settle();
  expect(api.addImportFiles).toHaveBeenCalledWith("import-1");
  expect(t.card(2).textContent).toContain("c.jpg");
  expect(t.role(2).value).toBe("dish");
  api.emit("import:files", { ...more, files: [...more.files, source(4, "d.jpg", "step", 1)], error: "" });
  await settle();
  expect(t.card(3).textContent).toContain("d.jpg");
  api.emit("import:files", { ...photos, id: "", files: [], error: "At most 6 photos can be pictures." });
  await settle();
  expect(t.q("[role=alert]").textContent).toContain("At most 6");
  t.card(3).querySelector<HTMLButtonElement>('button[aria-label="Remove d.jpg"]')!.click();
  await settle();
  expect(t.d.el.querySelectorAll(".zen-import-source-card")).toHaveLength(3);
  expect(api.callsTo("setImportRoles").at(-1)![1]).toEqual(more.files.map((f) => ({ id: f.id, role: f.role, step: f.step })));
});

test("read again appears", async () => {
  const t = await open({ ...photos, files: [...photos.files, source(3, "c.jpg", "dish")] });
  await read(t);
  await finish();
  expect(t.btn("Read again")).toBeUndefined();
  await t.setRole(2, "step1"); // only a picture role
  expect(t.btn("Read again")).toBeUndefined();
  await t.setRole(1, "none");
  const again = t.btn("Read again") as HTMLButtonElement;
  expect(again.classList.contains("zen-btn-primary")).toBe(true);
  expect(api.callsTo("startImport")).toHaveLength(1); // the draft keeps its edits
  await t.setRole(1, "recipe");
  expect(t.btn("Read again")).toBeUndefined();
  await t.setRole(1, "none");
  await t.setRole(0, "none");
  expect((t.btn("Read again") as HTMLButtonElement).disabled).toBe(true);
  expect(t.d.el.textContent).toContain("Choose a source to read");
  await t.setRole(0, "recipe");
  // a failed second read keeps the page
  t.btn("Read again")!.click();
  await settle();
  api.emit("agent:output", { id: "import-run-2", text: "", done: true, error: "The agent stopped." });
  await settle();
  expect(t.q("[role=alert]").textContent).toContain("The agent stopped");
  expect(t.q<HTMLElement>(".zen-import-render").hidden).toBe(false);
  expect(t.btn("Save")).toBeDefined();
  expect(t.btn("Read again")).toBeDefined();
});

const check = (kind: ImportCheck["kind"], text: string, more: Partial<ImportCheck> = {}): ImportCheck => ({ kind, text, field: "", section: "", quote: "", value: "", ...more });

test("checks fix in place", async () => {
  const list = [
    check("field", "Servings: not in the photo, set to 4", { field: "servings", value: "4" }),
    check("section", "Missing section 'Method'", { section: "Method" }),
    check("unsure", "Unsure: 'white beans' is faint", { quote: "white beans" }),
    check("name", "bean-soup.md exists, so the name is bean-soup-2", { value: "bean-soup-2" }),
    check("other", "Something else"),
  ];
  const text = "# Bean soup\n\nwith white beans\n";
  api.importDraft = async () => ({ folder: "recipes/soups", name: "bean-soup-2", text, folders: [{ path: "recipes/soups", title: "Soups" }], check: list.map((c) => c.text), checks: list, pictures: [], steps: 0, stepHeading: "Method" });
  const fixes: unknown[] = [];
  api.fixImport = async (_id, f) => {
    fixes.push(f);
    if (f.field) return { text: `---\n${f.field}: ${f.value}\n---\n${f.text}`, line: 0, checks: list.slice(1) };
    if (f.section) return { text: `${f.text}\n## ${f.section}\n\n`, line: f.text.split("\n").length + 1, checks: list.slice(2) };
    return { text: f.text, line: 0, checks: list.slice(2, 4) };
  };
  const t = await open();
  await read(t);
  await finish();
  const head = () => t.q(".zen-import-checkhead").textContent;
  const items = () => Array.from(t.q(".zen-import-check").querySelectorAll<HTMLElement>("li"));
  const inItem = (i: number, label: string) => Array.from(items()[i].querySelectorAll("button")).find((b) => b.textContent === label)!;
  const src = () => t.q<HTMLTextAreaElement>(".zen-import-source");
  expect(head()).toBe("5 to check");
  const value = items()[0].querySelector("input")!;
  expect(value.value).toBe("4");
  value.value = "6";
  inItem(0, "Apply").click();
  await settle();
  expect(fixes[0]).toMatchObject({ field: "servings", value: "6", text });
  expect(src().value).toContain("servings: 6");
  expect(head()).toBe("4 to check");
  expect(t.q(".zen-import-checked").textContent).toBe("1 checked");

  inItem(0, "Add section").click();
  await settle();
  expect(src().hidden).toBe(false);
  expect(src().value).toContain("## Method");
  expect(src().value.slice(src().selectionStart, src().selectionEnd)).toBe("## Method");
  expect(head()).toBe("3 to check");

  inItem(0, "Show").click();
  await settle();
  expect(src().value.slice(src().selectionStart, src().selectionEnd)).toBe("white beans");
  inItem(0, "OK").click();
  expect(head()).toBe("2 to check");

  inItem(0, "Rename").click();
  expect(document.activeElement).toBe(t.q(".zen-newpage-name"));
  expect(t.q<HTMLInputElement>(".zen-newpage-name").value).toBe("bean-soup-2");

  // an edit in Source works the checks out again; what is gone is checked
  src().value = "# Bean soup\n";
  src().dispatchEvent(new Event("input"));
  src().dispatchEvent(new Event("change"));
  await settle();
  expect(head()).toBe("1 to check");
  inItem(0, "OK").click();
  expect(head()).toBe("Nothing to check");
  expect(t.q(".zen-import-checked").textContent).toBe("5 checked");
  expect((t.btn("Save") as HTMLButtonElement).disabled).toBe(false);
});

test("layout: the sources, the page's settings and the buttons on the left, the page on the right, stacked when narrow", async () => {
  const t = await open();
  const columns = t.q(".zen-import-columns");
  expect(Array.from(columns.children).map((c) => c.className)).toEqual(["zen-import-side", "zen-import-result"]);
  expect(Array.from(t.q(".zen-import-side").children).map((c) => c.className)).toEqual(["zen-import-sources", "zen-import-settings", "zen-import-foot"]);
  expect(t.q(".zen-import-settings .zen-import-top .zen-import-template")).not.toBeNull();
  expect(t.q(".zen-import-foot").textContent).toContain("Read");
  expect(t.q(".zen-import-sources h3").textContent).toBe("Sources");
  const css = readFileSync(resolve(__dirname, "importpage.css"), "utf8");
  expect(css).toMatch(/grid-template-columns:\s*320px minmax\(0, 1fr\)/);
  expect(css).toMatch(/\.zen-import-side[^}]*border-right:\s*1px solid var\(--rule\)/);
  expect(css).toMatch(/\.zen-import-foot[^}]*border-top:\s*1px solid var\(--rule\)/);
  expect(css).toMatch(/@media \(max-width: 900px\)[\s\S]*grid-template-columns:\s*minmax\(0, 1fr\)/);
  expect(css).toMatch(/prefers-reduced-motion: reduce[\s\S]*animation:\s*none/);
  expect(css).not.toMatch(/#[0-9a-fA-F]{3,8}\b|rgb\(|hsl\(/);
});

const withPictures = () => {
  api.importDraft = async () => ({
    folder: "recipes/soups", name: "bean-soup", text: "# Bean soup", check: [], checks: [],
    folders: [{ path: "recipes/soups", title: "Soups" }], steps: 2, stepHeading: "Method",
    pictures: [
      { photo: 0, box: [0.1, 0.2, 0.5, 0.25], role: "cover", step: 0, alt: "A bowl of soup", source: 1 },
      { photo: 1, box: [0, 0, 0.5, 0.5], role: "step", step: 2, alt: "Simmering", source: 2 },
    ],
  });
  api.preview = async () => page("<h1>Bean soup</h1><h2>Method</h2><ol><li>Soak</li><li>Cook</li></ol>");
};

test("pictures cut from a Recipe photo are listed under it: untick, change role", async () => {
  withPictures();
  const t = await open();
  await read(t);
  await finish();
  expect(t.cuts()).toHaveLength(2);
  expect(t.card(0).querySelectorAll(".zen-import-picture")).toHaveLength(1);
  expect(t.cuts()[0].querySelector("label")!.classList.contains("zen-choice")).toBe(true);
  const thumb = t.cuts()[0].querySelector("img")!;
  expect(thumb.alt).toBe("A bowl of soup");
  expect(thumb.src).toContain("AAAA");
  expect([thumb.style.width, thumb.style.left, thumb.style.top]).toEqual(["200%", "-20%", "-80%"]);
  const role = (i: number) => t.cuts()[i].querySelector<HTMLSelectElement>("select.zen-field")!;
  expect(Array.from(role(0).options).map((o) => o.textContent)).toEqual(["Cover", "Step 1", "Step 2", "Not used"]);
  expect([role(0).value, role(1).value]).toEqual(["cover", "step2"]);
  const inPage = () => Array.from(t.q(".zen-import-render").querySelectorAll("img")).map((i) => i.alt);
  expect(inPage()).toEqual(["A bowl of soup", "Simmering"]);
  expect(t.q(".zen-import-render").querySelectorAll("li")[1].querySelector("img")!.alt).toBe("Simmering");
  t.cuts()[0].querySelector<HTMLInputElement>("input[type=checkbox]")!.click();
  await settle();
  expect(inPage()).toEqual(["Simmering"]);
  role(1).value = "cover";
  role(1).dispatchEvent(new Event("change"));
  await settle();
  expect(role(0).value).toBe("none"); // one cover
  t.btn("Save")!.click();
  await settle();
  expect((api.callsTo("saveImport")[0][1] as unknown as { pictures: unknown[] }).pictures).toEqual([
    { photo: 1, box: [0, 0, 0.5, 0.5], role: "cover", step: 0, alt: "Simmering" },
  ]);
});

test("pictures: a chosen dish or step photo wins over one the agent found", async () => {
  withPictures();
  const t = await open({ ...photos, files: [...photos.files, source(3, "c.jpg", "dish"), source(4, "d.jpg", "step", 2)] });
  await read(t);
  await finish();
  const role = (i: number) => t.cuts()[i].querySelector<HTMLSelectElement>("select.zen-field")!;
  expect(Array.from(role(0).options).find((o) => o.value === "cover")!.disabled).toBe(true);
  expect([role(0).value, role(1).value]).toEqual(["none", "none"]);
  expect(t.q(".zen-import-note").textContent).toContain("step 2");
  const inPage = Array.from(t.q(".zen-import-render").querySelectorAll("img")).map((i) => i.alt);
  expect(inPage).toEqual(["c.jpg", "d.jpg"]);
  t.btn("Save")!.click();
  await settle();
  expect((api.callsTo("saveImport")[0][1] as unknown as { pictures: unknown[] }).pictures).toEqual([]);
});

const textWithPhotos: ImportFiles = {
  ...photos, kind: "text",
  files: [...textFile.files, source(2, "a.jpg", "dish"), source(3, "b.jpg", "step", 1, "data:image/jpeg;base64,BBBB"), source(4, "c.jpg", "step", 2)],
};
const recipe = (steps: number) => `<h1>Bean soup</h1><h2>Method</h2><ol>${"<li>Cook</li>".repeat(steps)}</ol>`;

test("attached photos get roles", async () => {
  api = createFakeApi({ agents: [{ ...agent, allowed: false }] });
  api.importDraft = async () => ({ folder: "recipes/soups", name: "bean-soup", text: "# Bean soup", check: [], checks: [], folders: [{ path: "recipes/soups", title: "Soups" }], steps: 1, stepHeading: "Method", pictures: [] });
  let steps = 1;
  api.preview = async () => page(recipe(steps));
  const t = await open(textWithPhotos);
  expect([t.role(1).value, t.role(2).value, t.role(3).value]).toEqual(["dish", "step1", "step2"]);
  await read(t);
  // the permission shows the text only: the photos are not sent
  const box = document.querySelector(".zen-confirm")!;
  expect(box.querySelectorAll("img")).toHaveLength(0);
  Array.from(box.querySelectorAll("button")).find((b) => b.textContent === "Allow")!.click();
  await settle();
  await finish();
  // a step the page does not have: the photo is left out, with a note
  expect(Array.from(t.role(2).options).map((o) => o.textContent)).toEqual(["Recipe", "Dish photo", "Step 1", "Not used"]);
  expect(t.role(3).value).toBe("none");
  const note = t.q<HTMLElement>(".zen-import-note");
  expect(note.hidden).toBe(false);
  expect(note.textContent).toContain("c.jpg is left out: the page has no step 2.");
  expect(note.classList.contains("zen-newpage-hint")).toBe(true);
  expect(api.callsTo("setImportRoles").at(-1)![1]).toContainEqual({ id: 4, role: "", step: 0 });
  // the draft's steps are edited: the choices follow
  t.btn("Source")!.click();
  const src = t.q<HTMLTextAreaElement>(".zen-import-source");
  src.value = "# Bean soup\n";
  src.dispatchEvent(new Event("input"));
  steps = 0;
  t.btn("Source")!.click();
  await settle();
  expect(t.role(2).value).toBe("none");
  expect(note.textContent).toContain("b.jpg");
});

test("the guide says what to do next until there is a page", async () => {
  const t = await open();
  const guide = t.q(".zen-import-guide");
  expect(guide.hidden).toBe(false);
  const pick = t.q(".zen-import-template") as HTMLSelectElement;
  pick.value = "";
  pick.dispatchEvent(new Event("change"));
  expect(t.q(".zen-import-guide-head").textContent).toBe("Choose a template");
  pick.value = pick.options[1].value;
  pick.dispatchEvent(new Event("change"));
  expect(t.q(".zen-import-guide-head").textContent).toBe("Ready to read");
  const css = readFileSync(resolve(__dirname, "importpage.css"), "utf8");
  expect(css).toMatch(/prefers-reduced-motion: reduce[\s\S]*zen-import-skeleton-busy \.zen-import-bone/);
});
