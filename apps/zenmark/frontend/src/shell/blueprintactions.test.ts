// @vitest-environment happy-dom
// Settings › Blueprints: New Blueprint…, Save This Folder as Blueprint…, the check result in the preview, and
// Add Section… (the sidebar's menu on the home page), through the fake api.
import { beforeEach, expect, test, vi } from "vitest";
import { createFakeApi, type FakeApi } from "../api/fake";
const SETTINGS_RELOAD = "zen-settings-reload"; // kit/ui settings.ts
import { blueprintActions, blueprintCheck, openAddSection, openNewBlueprint, openSaveBlueprint } from "./blueprintactions";
import { createTemplatesSection } from "./templateshelp";

let api: FakeApi;
beforeEach(() => {
  document.body.replaceChildren();
  api = createFakeApi({ startup: { workspace: { root: "/docs", name: "docs", home: "README.md", tree: [] }, page: "README.md", mode: "read" } });
});
const settle = async () => { for (let i = 0; i < 6; i++) await new Promise((r) => setTimeout(r, 0)); };
const q = <T extends Element = HTMLElement>(root: ParentNode, s: string) => root.querySelector<T>(s)!;
const submit = async (d: { el: HTMLElement }) => { q<HTMLFormElement>(d.el, "form").requestSubmit(); await settle(); };

test("New Blueprint… asks for the id and what to start from, in the New Page frame", async () => {
  const onDone = vi.fn();
  const onClose = vi.fn();
  const d = openNewBlueprint({ api, doc: document, onDone, onClose });
  await settle();
  expect(q(d.el, "[role=dialog]").getAttribute("aria-modal")).toBe("true");
  expect(q(d.el, "h2").textContent).toBe("New blueprint");
  const input = q<HTMLInputElement>(d.el, "input.zen-newpage-name");
  expect(document.activeElement).toBe(input);
  const from = q<HTMLSelectElement>(d.el, "select");
  expect(Array.from(from.options).map((o) => o.textContent)).toEqual(["An empty blueprint", "Technical documentation", "Learning path", "Planner"]);
  input.value = "my-docs";
  from.value = "techdocs";
  await submit(d);
  expect(api.callsTo("newBlueprint")).toEqual([["my-docs", "techdocs"]]);
  expect(onDone).toHaveBeenCalledWith("/Users/me/Library/Application Support/zenmark/templates/blueprints/my-docs", "my-docs");
  expect(onClose).toHaveBeenCalled();
  expect(document.querySelector(".zen-newpage-backdrop")).toBeNull();
});

test("New Blueprint… says what is wrong and keeps the dialog", async () => {
  const onDone = vi.fn();
  const d = openNewBlueprint({ api, doc: document, onDone, onClose: () => {} });
  await settle();
  await submit(d);
  expect(q(d.el, ".zen-newpage-error").textContent).not.toBe("");
  expect(api.callsTo("newBlueprint")).toHaveLength(0);
  q<HTMLInputElement>(d.el, "input.zen-newpage-name").value = "planner";
  await submit(d);
  expect(q(d.el, ".zen-newpage-error").textContent).toContain("already exists");
  expect(onDone).not.toHaveBeenCalled();
  expect(document.contains(d.el)).toBe(true);
  // Esc closes
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  expect(document.contains(d.el)).toBe(false);
});

test("Save This Folder as Blueprint… keeps the pages unless told not to", async () => {
  const onDone = vi.fn();
  const d = openSaveBlueprint({ api, doc: document, folder: "docs", onDone, onClose: () => {} });
  expect(q(d.el, "h2").textContent).toBe("Save as blueprint");
  expect(Array.from(d.el.querySelectorAll(".zen-newpage-hint")).map((h) => h.textContent).join(" ")).toContain("docs");
  const box = q<HTMLInputElement>(d.el, "input[type=checkbox]");
  expect(box.checked).toBe(true);
  q<HTMLInputElement>(d.el, "input.zen-newpage-name").value = "mine";
  await submit(d);
  expect(api.callsTo("saveBlueprint")).toEqual([["mine", "all"]]);
  expect(onDone).toHaveBeenCalledWith(expect.objectContaining({ sections: 2, pages: 3 }), "mine");

  const d2 = openSaveBlueprint({ api, doc: document, folder: "docs", onDone, onClose: () => {} });
  q<HTMLInputElement>(d2.el, "input[type=checkbox]").checked = false;
  q<HTMLInputElement>(d2.el, "input.zen-newpage-name").value = "bare";
  await submit(d2);
  expect(api.callsTo("saveBlueprint")[1]).toEqual(["bare", "none"]);
});

test("Add Section… takes a title, a page template and an optional folder", async () => {
  const onDone = vi.fn();
  const d = openAddSection({ api, doc: document, onDone, onClose: () => {} });
  await settle();
  expect(q(d.el, "h2").textContent).toBe("Add section");
  const [template] = Array.from(d.el.querySelectorAll<HTMLSelectElement>("select"));
  expect(template.options[0].textContent).toBe("No template");
  expect(Array.from(template.options).some((o) => o.value === "how-to")).toBe(true);
  await submit(d);
  expect(q(d.el, ".zen-newpage-error").textContent).not.toBe("");
  expect(api.callsTo("addSection")).toHaveLength(0);
  const [title, folder] = Array.from(d.el.querySelectorAll<HTMLInputElement>("input[type=text]"));
  title.value = "Tutorials";
  template.value = "how-to";
  await submit(d);
  expect(api.callsTo("addSection")).toEqual([["Tutorials", "how-to", ""]]);
  expect(onDone).toHaveBeenCalledWith(expect.objectContaining({ folder: "tutorials" }));
  expect(folder).toBeDefined();
});

test("the check result shows the pages, the problems and the notes", async () => {
  const box = blueprintCheck(api, "techdocs");
  document.body.append(box);
  expect(box.textContent).toContain("Checking");
  await settle();
  expect(box.textContent).toContain("16 pages");
  expect(box.textContent).toContain("No problems");
  api.blueprintCheck = {
    id: "", pages: 4, errors: 1, warnings: 1,
    problems: [{ page: "a.md", line: 3, severity: "error", rule: "r", message: "Missing steps", fix: "" }, { page: "b.md", line: 0, severity: "warning", rule: "r", message: "Long", fix: "" }],
    notes: ["Use a page template for the page: template: …"],
  };
  q<HTMLButtonElement>(box, "button").click();
  await settle();
  expect(box.textContent).toContain("1 error");
  expect(box.textContent).toContain("a.md:3");
  expect(box.textContent).toContain("Missing steps");
  expect(box.textContent).toContain("b.md");
  expect(box.textContent).toContain("Use a page template");
  expect(api.callsTo("checkBlueprint")).toEqual([["techdocs"], ["techdocs"]]);
  // text only: a problem is never HTML
  api.blueprintCheck = { ...api.blueprintCheck, problems: [{ page: "<img src=x>", line: 1, severity: "error", rule: "r", message: "<b>x</b>", fix: "" }] };
  q<HTMLButtonElement>(box, "button").click();
  await settle();
  expect(box.querySelector("img, b")).toBeNull();
});

test("a check that fails says so", async () => {
  api.failNext("checkBlueprint", new Error("section Alpha: the page template is not available"));
  const box = blueprintCheck(api, "techdocs");
  document.body.append(box);
  await settle();
  expect(box.textContent).toContain("Could not check");
  expect(box.textContent).toContain("section Alpha");
});

test("the actions open the dialogs and reload Settings; Save needs an open folder", async () => {
  const right = document.createElement("div");
  const status = document.createElement("p");
  status.setAttribute("role", "status");
  right.append(status);
  document.body.append(right);
  const reloads: unknown[] = [];
  document.addEventListener(SETTINGS_RELOAD, (e) => reloads.push(e), { once: false });
  const buttons = blueprintActions({ api, right, status });
  right.append(...buttons);
  await settle();
  expect(buttons.map((b) => b.textContent)).toEqual(["New Blueprint…", "Save This Folder as Blueprint…"]);
  buttons[0].click();
  await settle();
  q<HTMLInputElement>(document, "input.zen-newpage-name").value = "mine";
  q<HTMLFormElement>(document, "form").requestSubmit();
  await settle();
  expect(api.callsTo("newBlueprint")).toEqual([["mine", ""]]);
  expect(reloads).toHaveLength(1);

  const none = createFakeApi({ startup: { workspace: null, page: "", mode: "read" } });
  const off = blueprintActions({ api: none, right, status });
  await settle();
  expect((off[1] as HTMLButtonElement).disabled).toBe(true);
  expect((buttons[1] as HTMLButtonElement).disabled).toBe(false);
});

test("the blueprints section of Settings has the check and the actions", async () => {
  const section = createTemplatesSection({ api, newsite: true });
  const items = await section.items();
  const right = document.createElement("div");
  document.body.append(right);
  section.render(items[0], right);
  await settle();
  expect(right.textContent).toContain("Check");
  expect(right.textContent).toContain("16 pages");
  const labels = Array.from(right.querySelectorAll("button")).map((b) => b.textContent);
  expect(labels).toEqual(expect.arrayContaining(["Show Blueprints Folder", "New Blueprint…", "Save This Folder as Blueprint…"]));
});
