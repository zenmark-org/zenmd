// What Settings › Blueprints does with your own blueprints (specs/engine/templates-blueprints, "Making your own
// blueprint"): New Blueprint…, Save This Folder as Blueprint… and the check result in a blueprint's preview, and Add
// Section… for the sidebar's menu on the home page. Each is `zenmd blueprint new|save|check|add-section` through the
// api. The dialogs are the New Page frame (the same classes), and all text goes in through textContent.
import type { Api, BlueprintCheck, BlueprintSaved, SectionAdded } from "../api";
import { button, el, reloadSettings } from "@zenmd/kit";

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

type Field = { label: string; control: HTMLElement; hint?: string };
type Form<T> = {
  doc: Document;
  title: string;
  /** The text under the fields, and the label of the button that submits. */
  hint: string;
  submit: string;
  fields: Field[];
  /** The first field to focus. */
  focus: HTMLElement;
  /** Runs on submit; a rejection is shown in the dialog, which stays. */
  run(): Promise<T>;
  done(result: T): void;
  onClose(): void;
};
export type BlueprintDialog = { el: HTMLElement; close(): void };

let seq = 0;

/** The dialog frame of New Page and New Term: a title, labelled fields, a hint, an error line, Cancel and a submit button. */
function openForm<T>(f: Form<T>): BlueprintDialog {
  const { doc } = f;
  const id = ++seq;
  const backdrop = el("div", "zen-newpage-backdrop");
  const form = el("form", "zen-newpage");
  form.setAttribute("role", "dialog");
  form.setAttribute("aria-modal", "true");
  form.noValidate = true;
  const title = el("h2", "zen-newpage-title", f.title);
  title.id = `zen-blueprint-title-${id}`;
  form.setAttribute("aria-labelledby", title.id);
  form.append(title);
  f.fields.forEach((field, i) => {
    const label = el("label", "zen-newpage-label", field.label);
    const control = field.control;
    control.id = `zen-blueprint-${id}-${i}`;
    if (control instanceof HTMLInputElement && control.type === "checkbox") {
      const box = el("label", "zen-settings-check");
      box.append(control, el("span", "", field.label));
      form.append(box);
    } else {
      label.htmlFor = control.id;
      form.append(label, control);
    }
    if (field.hint) form.append(el("p", "zen-newpage-hint", field.hint));
  });
  const hint = el("p", "zen-newpage-hint", f.hint);
  const error = el("p", "zen-newpage-error");
  error.setAttribute("role", "alert");
  const actions = el("div", "zen-newpage-actions");
  const cancel = button("Cancel", () => close());
  const go = el("button", "primary", f.submit);
  go.type = "submit";
  actions.append(cancel, go);
  form.append(hint, error, actions);
  backdrop.append(form);
  doc.body.append(backdrop);
  const before = doc.activeElement as HTMLElement | null;
  f.focus.focus();

  let busy = false;
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    if (busy) return;
    busy = true;
    go.disabled = cancel.disabled = true;
    error.textContent = "";
    try {
      const result = await f.run();
      close();
      f.done(result);
    } catch (err) {
      error.textContent = message(err);
      busy = false;
      go.disabled = cancel.disabled = false;
      f.focus.focus();
    }
  });
  // Esc closes, Tab stays inside, a click outside closes (as in New Page).
  const onKey = (e: KeyboardEvent) => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      if (!busy) close();
    } else if (e.key === "Tab") {
      const items = Array.from(form.querySelectorAll<HTMLElement>("input, select, button:not([disabled])"));
      const first = items[0];
      const last = items[items.length - 1];
      if (e.shiftKey && doc.activeElement === first) { e.preventDefault(); last.focus(); }
      else if (!e.shiftKey && doc.activeElement === last) { e.preventDefault(); first.focus(); }
    }
  };
  doc.addEventListener("keydown", onKey, true);
  backdrop.addEventListener("mousedown", (e) => { if (e.target === backdrop && !busy) close(); });
  let closed = false;
  function close(): void {
    if (closed) return;
    closed = true;
    doc.removeEventListener("keydown", onKey, true);
    backdrop.remove();
    if (before?.isConnected) before.focus();
    f.onClose();
  }
  return { el: backdrop, close };
}

function textInput(): HTMLInputElement {
  const input = el("input", "zen-newpage-name");
  input.type = "text";
  input.autocomplete = "off";
  input.spellcheck = false;
  return input;
}

function select(options: { value: string; label: string }[]): HTMLSelectElement {
  const s = el("select", "zen-newpage-glossary");
  for (const o of options) {
    const opt = el("option", "", o.label);
    opt.value = o.value;
    s.append(opt);
  }
  return s;
}

// ---- New Blueprint…

export type NewBlueprintOptions = {
  api: Api;
  doc: Document;
  /** The new blueprint's folder and its id. */
  onDone(path: string, id: string): void;
  onClose(): void;
};

/** New Blueprint…: `zenmd blueprint new <id> [--from <id>]`. */
export function openNewBlueprint(opts: NewBlueprintOptions): BlueprintDialog {
  const { api } = opts;
  const id = textInput();
  const from = select([{ value: "", label: "An empty blueprint" }]);
  api.siteTemplates().then((list) => {
    for (const t of list) {
      if (t.error) continue;
      const o = el("option", "", t.name || t.id);
      o.value = t.id;
      from.append(o);
    }
  }, () => { /* an empty blueprint can still be made */ });
  return openForm({
    doc: opts.doc, title: "New blueprint", submit: "Create", focus: id,
    hint: "Made in the blueprints folder with a blueprint.yml to edit. Lower case letters, digits and - make an id.",
    fields: [{ label: "Id", control: id }, { label: "Start from", control: from }],
    run: async () => {
      const name = id.value.trim();
      if (name === "") throw new Error("Type an id for the blueprint, such as my-docs.");
      return { name, path: await api.newBlueprint(name, from.value) };
    },
    done: (r) => opts.onDone(r.path, r.name),
    onClose: opts.onClose,
  });
}

// ---- Save This Folder as Blueprint…

export type SaveBlueprintOptions = {
  api: Api;
  doc: Document;
  /** The open folder's name, for the hint. */
  folder: string;
  onDone(saved: BlueprintSaved, id: string): void;
  onClose(): void;
};

/** Save This Folder as Blueprint…: `zenmd blueprint save <id> [--pages all|none]`. */
export function openSaveBlueprint(opts: SaveBlueprintOptions): BlueprintDialog {
  const { api } = opts;
  const id = textInput();
  const keep = el("input");
  keep.type = "checkbox";
  keep.checked = true;
  return openForm({
    doc: opts.doc, title: "Save as blueprint", submit: "Save", focus: id,
    hint: `${opts.folder}: its sections come from the links on its home page and its path rules, and its page templates are copied.`,
    fields: [
      { label: "Id", control: id },
      { label: "Keep its pages as starting pages", control: keep, hint: "Each starting page is written again from its page template in a new folder; its text is not copied." },
    ],
    run: async () => {
      const name = id.value.trim();
      if (name === "") throw new Error("Type an id for the blueprint, such as my-docs.");
      return { name, saved: await api.saveBlueprint(name, keep.checked ? "all" : "none") };
    },
    done: (r) => opts.onDone(r.saved, r.name),
    onClose: opts.onClose,
  });
}

// ---- Add Section…

export type AddSectionOptions = {
  api: Api;
  doc: Document;
  onDone(added: SectionAdded): void;
  onClose(): void;
};

/** Add Section…: `zenmd blueprint add-section <folder> --title <text> [--template <id>] [--folder <name>]` on the open folder. */
export function openAddSection(opts: AddSectionOptions): BlueprintDialog {
  const { api } = opts;
  const title = textInput();
  const template = select([{ value: "", label: "No template" }]);
  api.pageTemplates().then((list) => {
    for (const t of list) {
      if (t.error) continue;
      const o = el("option", "", t.name || t.id);
      o.value = t.id;
      template.append(o);
    }
  }, () => { /* a section without a template can still be added */ });
  const folder = textInput();
  folder.placeholder = "from the title";
  return openForm({
    doc: opts.doc, title: "Add section", submit: "Add", focus: title,
    hint: "Makes the section's folder and its index page, adds a link to the home page and the path rule to .zenmd.yml, and changes nothing else.",
    fields: [
      { label: "Title", control: title },
      { label: "Its pages follow", control: template },
      { label: "Folder", control: folder },
    ],
    run: async () => {
      if (title.value.trim() === "") throw new Error("Type the section's title.");
      return api.addSection(title.value.trim(), template.value, folder.value.trim());
    },
    done: opts.onDone,
    onClose: opts.onClose,
  });
}

// ---- The check, in the blueprint's preview

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/** The result of `zenmd blueprint check`: a folder made from the blueprint, checked, and the notes on how it is made. */
export function blueprintCheck(api: Api, id: string): HTMLElement {
  const box = el("div", "zen-blueprint-check");
  const result = el("div");
  const status = el("p", "zen-settings-hint");
  status.setAttribute("aria-live", "polite"); // not role=status: that is the one line Settings' own results go to
  let seq = 0;
  const run = () => {
    const mine = ++seq;
    status.textContent = "Checking…";
    result.replaceChildren();
    api.checkBlueprint(id).then((r) => {
      if (mine !== seq || !box.isConnected) return;
      show(r);
    }, (err) => {
      if (mine !== seq || !box.isConnected) return;
      status.textContent = `Could not check ${id}: ${message(err)}`;
    });
  };
  const show = (r: BlueprintCheck) => {
    const found = r.errors + r.warnings;
    status.textContent = found === 0
      ? `Checked ${plural(r.pages, "page", "pages")} of a new folder: No problems.`
      : `Checked ${plural(r.pages, "page", "pages")} of a new folder: ${plural(r.errors, "error", "errors")}, ${plural(r.warnings, "warning", "warnings")}.`;
    const list = el("ul", "zen-template-asks");
    for (const p of r.problems) {
      const where = p.line > 0 ? `${p.page}:${p.line}` : p.page;
      list.append(el("li", p.severity === "error" ? "zen-settings-plugin-problem" : "", `${where}: ${p.severity}: ${p.message}`));
    }
    for (const n of r.notes) list.append(el("li", "", `Note: ${n}`));
    if (list.children.length > 0) result.replaceChildren(list);
  };
  box.append(el("h4", "zen-plugin-section", "Check"), status, result, button("Check Again", run));
  run();
  return box;
}

// ---- The actions of Settings › Blueprints

export type BlueprintActionsOptions = {
  api: Api;
  /** The right column the buttons are in: its status line is where the result is told, also after Settings redraws. */
  right: HTMLElement;
  status: HTMLElement;
};

/**
 * New Blueprint… and Save This Folder as Blueprint…, as buttons for the actions row of Settings › Blueprints. Save is
 * off while no folder is open. After a blueprint is made Settings redraws, so it shows in the list.
 */
export function blueprintActions(opts: BlueprintActionsOptions): HTMLElement[] {
  const { api, right, status } = opts;
  const told = (from: Element, text: string) => reloadSettings(from, () => {
    const s = right.querySelector("[role=status]");
    if (s) s.textContent = text;
  });
  const create = button("New Blueprint…", () => {
    status.textContent = "";
    openNewBlueprint({
      api, doc: document, onClose: () => {},
      onDone: (path, id) => told(create, `Made the blueprint ${id} in ${path}. Edit its blueprint.yml there.`),
    });
  });
  const save = button("Save This Folder as Blueprint…", () => {
    status.textContent = "";
    api.startup().then((s) => {
      openSaveBlueprint({
        api, doc: document, folder: s.workspace?.name ?? "this folder", onClose: () => {},
        onDone: (r, id) => told(save, `Saved ${id} in ${r.path}: ${plural(r.sections, "section", "sections")}, ${plural(r.pages, "starting page", "starting pages")}.${r.notes.length ? ` ${r.notes.join(" ")}` : ""}`),
      });
    }, (err) => { status.textContent = `Could not save this folder: ${message(err)}`; });
  });
  save.disabled = true;
  save.title = "Open a folder first";
  api.startup().then((s) => {
    save.disabled = !s.workspace;
    save.title = s.workspace ? "" : "Open a folder first";
  }, () => {});
  return [create, save];
}
