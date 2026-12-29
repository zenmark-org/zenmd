// @vitest-environment happy-dom
import { beforeEach, expect, test, vi } from "vitest";
import { createFakeApi, type FakeApi } from "../api/fake";
import type { ImportFiles } from "../api";
import { openImportPage } from "./importpage";

const agent = { id: "claude", command: "/bin/claude", found: true, default: true, allowed: true, preset: true, kind: "preset" as const };
const photos: ImportFiles = {
  id: "import-1", kind: "photos", keepOriginal: false,
  files: [{ name: "a.jpg", photo: "data:image/jpeg;base64,AAAA" }, { name: "b.jpg", photo: "data:image/jpeg;base64,BBBB" }],
  templates: [{ id: "how-to", name: "How-to", dish: false, original: false }, { id: "recipe", name: "Recipe", dish: true, original: true }],
};
const textFile: ImportFiles = { ...photos, kind: "text", files: [{ name: "note.md", photo: "" }] };

let api: FakeApi;
beforeEach(() => {
  document.body.replaceChildren();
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
  return { d, q, btn, onSaved, onClose, onSetUpAgent };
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

test("the dialog: title, template preselected from the folder, photo roles with at most one dish photo", async () => {
  const t = await open();
  expect(t.q("[role=dialog]").getAttribute("aria-modal")).toBe("true");
  expect(t.q("h2").textContent).toBe("New from photo");
  expect(t.q<HTMLSelectElement>(".zen-import-template").value).toBe("recipe");
  expect(t.q(".zen-import-count").textContent).toBe("1 of 2");
  const radios = () => Array.from(t.d.el.querySelectorAll<HTMLInputElement>(".zen-import-role input"));
  expect(radios().map((r) => [r.parentElement!.textContent, r.checked])).toEqual([["Recipe text", true], ["Dish photo", false]]);
  radios()[1].click();
  t.btn("›")!.click();
  expect(t.q<HTMLImageElement>(".zen-import-photo img").src).toContain("BBBB");
  expect(radios()[0].checked).toBe(true);
  radios()[1].click(); // the second becomes the dish photo, so the first is text again
  t.btn("‹")!.click();
  expect(radios()[0].checked).toBe(true);
  await read(t);
  expect(api.callsTo("startImport")[0][1]).toMatchObject({ template: "recipe", dish: 1 });
});

test("a template without an image field shows no photo roles and no Keep the original", async () => {
  const t = await open();
  const pick = t.q<HTMLSelectElement>(".zen-import-template");
  pick.value = "how-to";
  pick.dispatchEvent(new Event("change"));
  expect(t.q<HTMLElement>(".zen-import-role").hidden).toBe(true);
  expect(t.q<HTMLElement>(".zen-import-keep").hidden).toBe(true);
});

test("an agent not yet allowed shows what is sent, then reads", async () => {
  api = createFakeApi({ agents: [{ ...agent, allowed: false }] });
  const t = await open();
  await read(t);
  const box = document.querySelector(".zen-confirm")!;
  expect(box.querySelectorAll("img")).toHaveLength(2);
  expect(box.querySelector(".zen-agent-sent")!.textContent).toContain("Template: recipe");
  expect(api.callsTo("importAllow")).toHaveLength(0);
  Array.from(box.querySelectorAll("button")).find((b) => b.textContent === "Allow")!.click();
  await settle();
  expect(api.callsTo("importAllow")).toHaveLength(1);
  expect(api.callsTo("startImport").length).toBe(2);
});

test("reading streams, Stop cancels, a failed read keeps the files and offers Try Again", async () => {
  const t = await open();
  await read(t);
  expect(t.q("[role=status]").textContent).toBe("Reading…");
  api.emit("agent:output", { id: "import-run-1", text: "# Bea", done: false, error: "" });
  expect(t.q(".zen-import-stream").textContent).toContain("# Bea");
  t.btn("Stop")!.click();
  expect(api.callsTo("cancelAgent")).toEqual([["import-run-1"]]);
  await finish("This model can't read photos. Choose one that can, or import a text file.");
  expect(t.q("[role=alert]").textContent).toContain("can't read photos");
  expect(t.q<HTMLImageElement>(".zen-import-photo img").src).toContain("AAAA");
  t.btn("Try Again")!.click();
  await settle();
  expect(api.callsTo("startImport")).toHaveLength(2);
  expect(api.callsTo("cancelImport")).toHaveLength(0);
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
  api.failNext("saveImport", new Error("no space left on device"));
  t.btn("Save")!.click();
  await settle();
  expect(t.q("[role=alert]").textContent).toContain("no space left");
  expect(document.querySelector(".zen-import")).not.toBeNull();
});

test("Esc closes before reading, and asks before throwing away a finished page", async () => {
  const esc = () => document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  let t = await open(textFile);
  expect(t.q("h2").textContent).toBe("New from file");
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

const withPictures = () => {
  api.importDraft = async () => ({
    folder: "recipes/soups", name: "bean-soup", text: "# Bean soup", check: [],
    folders: [{ path: "recipes/soups", title: "Soups" }], steps: 2, stepHeading: "Method",
    pictures: [
      { photo: 0, box: [0.1, 0.2, 0.5, 0.25], role: "cover", step: 0, alt: "A bowl of soup" },
      { photo: 1, box: [0, 0, 0.5, 0.5], role: "step", step: 2, alt: "Simmering" },
    ],
  });
  api.preview = async () => ({ path: "x.md", title: "Bean soup", html: "<h1>Bean soup</h1><h2>Method</h2><ol><li>Soak</li><li>Cook</li></ol>", assets: { css: [], js: [] }, layout: { name: "article", source: "" } }) as never;
};

test("pictures: thumbnails, untick, change role", async () => {
  withPictures();
  const t = await open();
  await read(t);
  await finish();
  const cards = () => Array.from(t.d.el.querySelectorAll<HTMLElement>(".zen-import-picture"));
  expect(cards()).toHaveLength(2);
  expect(cards()[0].querySelector("label")!.classList.contains("zen-choice")).toBe(true);
  const thumb = cards()[0].querySelector("img")!;
  expect(thumb.alt).toBe("A bowl of soup");
  expect(thumb.src).toContain("AAAA");
  expect([thumb.style.width, thumb.style.left, thumb.style.top]).toEqual(["200%", "-20%", "-80%"]);
  const role = (i: number) => cards()[i].querySelector<HTMLSelectElement>("select.zen-field")!;
  expect(Array.from(role(0).options).map((o) => o.textContent)).toEqual(["Cover", "Step 1", "Step 2", "Not used"]);
  expect([role(0).value, role(1).value]).toEqual(["cover", "step2"]);
  const inPage = () => Array.from(t.q(".zen-import-render").querySelectorAll("img")).map((i) => i.alt);
  expect(inPage()).toEqual(["A bowl of soup", "Simmering"]);
  expect(t.q(".zen-import-render").querySelectorAll("li")[1].querySelector("img")!.alt).toBe("Simmering");

  // untick the first: not shown, not saved
  cards()[0].querySelector<HTMLInputElement>("input[type=checkbox]")!.click();
  await settle();
  expect(inPage()).toEqual(["Simmering"]);
  // the second becomes the cover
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

test("pictures: with a dish photo there is no other cover", async () => {
  withPictures();
  const t = await open();
  Array.from(t.d.el.querySelectorAll<HTMLInputElement>(".zen-import-role input"))[1].click();
  await read(t);
  await finish();
  const first = t.d.el.querySelector<HTMLSelectElement>(".zen-import-picture select")!;
  expect(Array.from(first.options).find((o) => o.value === "cover")!.disabled).toBe(true);
});

const textWithPhotos: ImportFiles = {
  ...photos, kind: "text",
  files: [{ name: "note.md", photo: "" }, { name: "a.jpg", photo: "data:image/jpeg;base64,AAAA" }, { name: "b.jpg", photo: "data:image/jpeg;base64,BBBB" }],
};
const recipe = (steps: number) => `<h1>Bean soup</h1><h2>Method</h2><ol>${"<li>Cook</li>".repeat(steps)}</ol>`;
const full = [0, 0, 1, 1];

test("attached photos get roles", async () => {
  api = createFakeApi({ agents: [{ ...agent, allowed: false }] });
  api.importDraft = async () => ({
    folder: "recipes/soups", name: "bean-soup", text: "# Bean soup", check: [],
    folders: [{ path: "recipes/soups", title: "Soups" }], steps: 2, stepHeading: "Method",
    pictures: [
      { photo: -1, box: full, role: "cover", step: 0, alt: "", src: "data:image/jpeg;base64,AAAA" },
      { photo: -2, box: full, role: "step", step: 2, alt: "", src: "data:image/jpeg;base64,BBBB" },
    ],
  });
  let steps = 2;
  api.preview = async () => ({ path: "x.md", title: "Bean soup", html: recipe(steps), assets: { css: [], js: [] }, layout: { name: "article", source: "" } }) as never;
  const t = await open(textWithPhotos);
  const cards = () => Array.from(t.d.el.querySelectorAll<HTMLElement>(".zen-import-picture"));
  // before reading: thumbnails under the text, no roles
  expect(t.q(".zen-import-pictures").hidden).toBe(false);
  expect(cards().map((c) => c.querySelector("img")!.getAttribute("src"))).toEqual(textWithPhotos.files.slice(1).map((f) => f.photo));
  expect(t.d.el.querySelector(".zen-import-picture select")).toBeNull();
  await read(t);
  // the permission shows the text only: the photos are not sent
  const box = document.querySelector(".zen-confirm")!;
  expect(box.querySelectorAll("img")).toHaveLength(0);
  Array.from(box.querySelectorAll("button")).find((b) => b.textContent === "Allow")!.click();
  await settle();
  await finish();

  const role = (i: number) => cards()[i].querySelector<HTMLSelectElement>("select.zen-field")!;
  expect(cards()).toHaveLength(2);
  expect(cards()[0].querySelector("input")).toBeNull();
  expect(Array.from(role(0).options).map((o) => o.textContent)).toEqual(["Cover", "Step 1", "Step 2", "Leave out"]);
  expect([role(0).value, role(1).value]).toEqual(["cover", "step2"]);
  expect(role(1).getAttribute("aria-label")).toContain("b.jpg");

  // the draft's steps are edited: the choices follow, and a role that is gone is left out, with a note
  t.btn("Source")!.click();
  const src = t.q<HTMLTextAreaElement>(".zen-import-source");
  src.value = "# Bean soup\n\n## Method\n\n1. Cook\n";
  src.dispatchEvent(new Event("input"));
  steps = 1;
  t.btn("Source")!.click();
  await settle();
  expect(Array.from(role(1).options).map((o) => o.textContent)).toEqual(["Cover", "Step 1", "Leave out"]);
  expect(role(1).value).toBe("none");
  const note = t.q<HTMLElement>(".zen-import-note");
  expect(note.hidden).toBe(false);
  expect(note.textContent).toContain("b.jpg");
  expect(note.classList.contains("zen-newpage-hint")).toBe(true);
  role(1).value = "step1";
  role(1).dispatchEvent(new Event("change"));
  await settle();
  t.btn("Save")!.click();
  await settle();
  expect((api.callsTo("saveImport")[0][1] as unknown as { pictures: unknown[] }).pictures).toEqual([
    { photo: -1, box: full, role: "cover", step: 0, alt: "" },
    { photo: -2, box: full, role: "step", step: 1, alt: "" },
  ]);
});
