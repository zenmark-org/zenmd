// Settings › Blueprints and Settings › Templates (ui/settings-layout): the Settings frame, items on the left
// (the name, with a mark only for what is not built in, is invalid or has an update) and the selected one on the
// right. Blueprints are the ones of File › New from Blueprint… (templates/blueprints on this Mac); Templates are the
// page templates (templates/pages, the open folder's .zen/templates and the built-in ones). All text goes in
// through textContent; the only HTML mounted is what api.preview returned, through the page's own mountPage.
import type { Api, BlueprintNode, BlueprintTree, PageTemplate, SiteTemplate, TemplateUpdate } from "../api";
import { button, el, hasFeature, mountPage, reloadSettings, type SettingsItem } from "@zenmd/kit";
import "./templateshelp.css";
import { blueprintActions, blueprintCheck } from "./blueprintactions";

export type TemplatesSection = {
  items(): Promise<SettingsItem[]>;
  render(item: SettingsItem, right: HTMLElement): () => void;
  empty(): string;
  destroy(): void;
};

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));
const base = (p: string) => p.split("/").pop() || p;

/**
 * The "Update available" row of a blueprint or a page template, with its Update button. An untouched copy is
 * replaced in place; an edited one is left as it is and the new version is written beside it (.new).
 */
function updateRow(right: HTMLElement, api: Api, kind: "blueprint" | "page", id: string, name: string, version: string, status: HTMLElement): void {
  const row = el("div", "zen-plugin-help-head zen-template-update");
  row.append(el("span", "zen-settings-plugin-state", `Update available: ${version}`));
  const go = button("Update", () => {
    status.textContent = "";
    go.disabled = true;
    api.updateTemplate(kind, id).then((r: TemplateUpdate) => {
      const text = r.inPlace
        ? `Updated ${name} to ${version}.`
        : `Your copy of ${name} has edits, so it was left as it is. The new version is in ${base(r.path)}: compare the two, keep what you like, then delete it.`;
      reloadSettings(go, () => { const s = right.querySelector("[role=status]"); if (s) s.textContent = text; });
    }, (err) => {
      go.disabled = false;
      status.textContent = `Could not update ${name}: ${message(err)}`;
    });
  });
  row.append(go);
  right.append(row);
}

/** A link button asks the Settings frame to open a section and one of its items (the frame listens, see settings.ts). */
export const SETTINGS_OPEN = "zen-settings-open";
export type SettingsOpen = { section: string; item: string };
const SECTION_LABEL: Record<string, string> = { blueprints: "Blueprints", templates: "Templates", layouts: "Layouts", plugins: "Plugins" };

/** The quiet link button of the chain: its text is the item, its name says where it goes ("Open how-to in Templates"). */
function settingsLink(section: keyof typeof SECTION_LABEL, item: string): HTMLButtonElement {
  const b = button(`Open ${item} in ${SECTION_LABEL[section]}`, () => {
    b.dispatchEvent(new CustomEvent<SettingsOpen>(SETTINGS_OPEN, { bubbles: true, detail: { section, item } }));
  }, { className: "zen-settings-link", text: item });
  return b;
}

/** Ids as links to a section, separated by commas (text nodes, so the line reads as plain text too). */
function linkList(section: keyof typeof SECTION_LABEL, ids: string[], into: HTMLElement): HTMLElement {
  ids.forEach((id, i) => {
    if (i > 0) into.append(", ");
    into.append(settingsLink(section, id));
  });
  return into;
}

function statusLine(): HTMLElement {
  const status = el("p", "zen-settings-status");
  status.setAttribute("role", "status");
  return status;
}

/** One row of the table: the name, the page template, the layout, then the plugins as a muted note. */
function madeRow(n: BlueprintNode, child: boolean): HTMLElement {
  const row = el("div", `zen-plugin-option zen-plugin-option-line zen-blueprint-row${child ? " zen-blueprint-child" : ""}`);
  row.dataset.role = n.role;
  const name = n.role === "home" ? n.title || "Home" : n.role === "index" ? "index" : n.title || n.file;
  const tpl = el("span", "zen-blueprint-template");
  if (n.template) tpl.append(settingsLink("templates", n.template));
  const layout = el("span", "zen-blueprint-layout");
  if (n.layout) layout.append(settingsLink("layouts", n.layout));
  row.append(el("span", "zen-blueprint-name", name), tpl, layout, el("span", "zen-blueprint-plugins zen-plugin-option-default", n.plugins.join(", ")));
  return row;
}

/** The "Needs" part: the layouts and plugins worked out, with what this build lacks, then the notes. */
function needsPart(tree: BlueprintTree, api: Api): HTMLElement[] {
  const { layouts, plugins } = tree.needs;
  if (layouts.length + plugins.length === 0 && tree.notes.length === 0) return [];
  const out: HTMLElement[] = [];
  if (layouts.length + plugins.length > 0) {
    const box = el("div", "zen-blueprint-needs");
    const line = (label: string, section: "layouts" | "plugins", ids: string[], have: string[] | undefined) => {
      if (ids.length === 0) return;
      const p = el("p", "zen-settings-hint zen-blueprint-need");
      p.append(`${label}: `);
      ids.forEach((id, i) => {
        if (i > 0) p.append(", ");
        if (have && !have.includes(id)) {
          const lack = el("span", "", `${id} `);
          lack.dataset.lacking = "";
          lack.append(el("span", "zen-plugin-option-default", "Not in this build"));
          p.append(lack);
        } else p.append(settingsLink(section, id));
      });
      box.append(p);
    };
    line("Layouts", "layouts", layouts, api.build?.layouts);
    line("Plugins", "plugins", plugins, api.build?.plugins);
    out.push(el("h4", "zen-plugin-section", "Needs"), box);
  }
  const notes = tree.notes.filter((n, i) => tree.notes.indexOf(n) === i);
  if (notes.length > 0) {
    const list = el("ul", "zen-template-asks zen-blueprint-notes");
    for (const n of notes) list.append(el("li", "", n));
    out.push(list);
  }
  return out;
}

function madeOfTree(tree: BlueprintTree, api: Api): HTMLElement[] {
  if (tree.nodes.length === 0) return [el("h4", "zen-plugin-section", "Made of"), el("p", "zen-settings-hint", "Made of: files only"), ...needsPart(tree, api)];
  const table = el("div", "zen-plugin-options zen-template-fields zen-blueprint-table");
  const add = (n: BlueprintNode, child: boolean) => {
    table.append(madeRow(n, child));
    for (const c of n.children) add(c, true);
  };
  for (const n of tree.nodes) add(n, false);
  return [el("h4", "zen-plugin-section", "Made of"), table, ...needsPart(tree, api)];
}

export function createTemplatesSection(opts: { api: Api; newsite?: boolean }): TemplatesSection {
  const { api } = opts;
  const inBuild = opts.newsite ?? true;
  let templates: SiteTemplate[] = [];
  let failure = "";

  async function items(): Promise<SettingsItem[]> {
    // Without New Site the build has no templates; the service would refuse, so it is not asked.
    if (!inBuild) return [];
    try {
      templates = await api.siteTemplates();
      failure = "";
    } catch (err) {
      templates = [];
      failure = `Could not list blueprints: ${message(err)}`;
      return [];
    }
    return templates.map((t): SettingsItem => ({
      id: t.id, label: t.name || t.id,
      note: [t.error ? "Invalid" : "", t.builtin ? "" : "Your blueprints", t.update ? "Update available" : ""].filter(Boolean).join(" · ") || undefined,
    }));
  }

  let seq = 0; // a tree that arrives for an older pane is dropped

  /** "Made of" and "Needs": what the blueprint is built from, filled when its tree arrives (it is local and fast: no spinner). */
  function madeOf(t: SiteTemplate, mySeq: number): HTMLElement {
    const box = el("div", "zen-blueprint-made");
    api.blueprintTree(t.id).then((tree) => {
      if (mySeq !== seq || !box.isConnected) return;
      t.tree = tree;
      box.replaceChildren(...madeOfTree(tree, api));
    }, (err) => {
      if (mySeq !== seq || !box.isConnected) return;
      box.replaceChildren(el("p", "zen-settings-plugin-problem", `Could not show what ${t.name || t.id} is made of: ${message(err)}`));
    });
    return box;
  }

  function render(item: SettingsItem, right: HTMLElement): () => void {
    const t = templates.find((x) => x.id === item.id);
    if (!t) return () => {};
    const made = ++seq;
    const status = statusLine();
    const head = el("div", "zen-plugin-help-head");
    if (t.version) head.append(el("span", "zen-settings-plugin-version", t.version));
    head.append(el("span", "zen-settings-plugin-kind", t.builtin ? "Built in" : "Your blueprints"));
    right.append(head);
    if (t.description) right.append(el("p", "zen-plugin-help-description", t.description));
    if (t.error) right.append(el("p", "zen-settings-plugin-problem", t.error));
    if (t.update) updateRow(right, api, "blueprint", t.id, t.name || t.id, t.update, status);
    if (t.ask.length > 0) {
      right.append(el("h4", "zen-plugin-section", "Asks when a site is made"));
      const list = el("ul", "zen-template-asks");
      for (const a of t.ask) list.append(el("li", "", a.default ? `${a.label} (default ${a.default})` : a.label));
      right.append(list);
    }
    if (!t.error) right.append(madeOf(t, made));
    const folder = button("Show Blueprints Folder", () => {
      status.textContent = "";
      api.revealTemplates().catch((err) => { status.textContent = `Could not show the blueprints folder: ${message(err)}`; });
    });
    const actions = el("div", "zen-settings-actions");
    actions.append(folder, ...blueprintActions({ api, right, status }));
    if (!t.error) right.append(blueprintCheck(api, t.id));
    right.append(actions, status);
    return () => { seq++; };
  }

  return { items, render, empty: () => failure || (inBuild ? "No blueprints." : "No blueprints in this build."), destroy() {} };
}

// ---- Settings › Templates: the page templates

const SOURCE_LABEL: Record<PageTemplate["source"], string> = { builtin: "Built-in", custom: "Custom", folder: "This folder" };
/** Built-in · Edited for an installed copy you changed; the other sources are one label. */
const sourceNote = (t: PageTemplate) => (t.edited ? `${SOURCE_LABEL[t.source]} · Edited` : SOURCE_LABEL[t.source]);
const SKELETON_PATH = "zen-template-skeleton.md";

export function createPageTemplatesSection(opts: { api: Api; hasWorkspace(): boolean }): TemplatesSection {
  const { api } = opts;
  let templates: PageTemplate[] = [];
  let failure = "";
  let seq = 0; // a preview that arrives for an older pane is dropped

  async function items(): Promise<SettingsItem[]> {
    try {
      templates = await api.pageTemplates();
      failure = "";
    } catch (err) {
      templates = [];
      failure = `Could not list page templates: ${message(err)}`;
      return [];
    }
    return templates.map((t): SettingsItem => ({
      id: t.id, label: t.name || t.id, group: t.categoryLabel || undefined,
      note: [t.error ? "Invalid" : "", sourceNote(t), t.update ? "Update available" : ""].filter(Boolean).join(" · "),
    }));
  }

  /** Plugins (its own, beside its layout) and Used by (the blueprints that use it): link buttons to their Settings sections. */
  function chain(t: PageTemplate): HTMLElement[] {
    const out: HTMLElement[] = [];
    if (t.plugins.length > 0) out.push(el("h4", "zen-plugin-section", "Plugins"), linkList("plugins", t.plugins, el("p", "zen-template-links zen-template-plugins")));
    if (t.usedBy.length > 0) out.push(el("h4", "zen-plugin-section", "Used by"), linkList("blueprints", t.usedBy, el("p", "zen-template-links zen-template-usedby")));
    return out;
  }

  function fieldsTable(t: PageTemplate): HTMLElement[] {
    if (t.fields.length === 0) return [];
    const table = el("div", "zen-plugin-options zen-template-fields");
    for (const f of t.fields) {
      const row = el("div", "zen-plugin-option zen-template-field");
      const line = el("div", "zen-plugin-option-line");
      line.append(el("code", "zen-plugin-option-name", f.name), el("span", "zen-plugin-option-type", f.type));
      if (f.required) line.append(el("span", "zen-plugin-option-default", "required"));
      if (f.default) line.append(el("span", "zen-plugin-option-default", `default ${f.default}`));
      row.append(line);
      table.append(row);
    }
    return [el("h4", "zen-plugin-section", "Fields"), table];
  }

  /** The structure: as nested lists, one line per element. */
  function outline(t: PageTemplate): HTMLElement[] {
    if (t.outline.length === 0) return [];
    const root = el("ul", "zen-template-outline");
    const stack: HTMLElement[] = [root];
    let last: HTMLElement | null = null;
    let depth = 0;
    for (const o of t.outline) {
      const d = Math.max(0, Math.min(o.depth, depth + (last ? 1 : 0)));
      while (depth > d) { stack.pop(); depth--; }
      if (d > depth && last) {
        const sub = el("ul");
        last.append(sub);
        stack.push(sub);
        depth = d;
      }
      last = el("li", "", o.text);
      stack[stack.length - 1].append(last);
    }
    return [el("h4", "zen-plugin-section", "Structure"), root];
  }

  function skeleton(t: PageTemplate, mySeq: number): HTMLElement[] {
    if (!t.skeleton.trim()) return [];
    const box = el("div", "zen-template-skeleton-box");
    const fallback = () => {
      if (mySeq !== seq || !box.isConnected) return;
      const pre = el("pre", "zen-settings-file-preview zen-template-skeleton");
      pre.textContent = t.skeleton;
      box.replaceChildren(pre);
    };
    // The skeleton is markdown: its preview is the page's own rendering, with the title filled in.
    api.preview(SKELETON_PATH, t.skeleton.replaceAll("{{title}}", "Page title")).then((page) => {
      if (mySeq !== seq || !box.isConnected) return;
      const shown = el("div", "zen-page zen-plugin-snippet-preview zen-template-skeleton");
      shown.setAttribute("aria-label", `Skeleton of ${t.name || t.id}`);
      mountPage(shown, page);
      box.replaceChildren(shown);
    }).catch(fallback);
    return [el("h4", "zen-plugin-section", "Skeleton"), box];
  }

  function render(item: SettingsItem, right: HTMLElement): () => void {
    const t = templates.find((x) => x.id === item.id);
    if (!t) return () => {};
    const mySeq = ++seq;
    const name = t.name || t.id;
    const status = statusLine();
    const head = el("div", "zen-plugin-help-head");
    if (t.version) head.append(el("span", "zen-settings-plugin-version", t.version));
    head.append(el("span", "zen-settings-plugin-kind", sourceNote(t)));
    if (t.categoryLabel) head.append(el("span", "zen-settings-plugin-category", t.categoryLabel));
    right.append(head);
    if (t.description) right.append(el("p", "zen-plugin-help-description", t.description));
    if (t.error) right.append(el("p", "zen-settings-plugin-problem", t.error));
    if (t.layout) {
      const line = el("p", "zen-settings-hint zen-template-layout");
      line.append("Layout: ", settingsLink("layouts", t.layout));
      if (t.layoutRequires.length > 0) {
        line.append(" and the plugins it needs: ");
        linkList("plugins", t.layoutRequires, line);
      }
      right.append(line);
    }
    if (t.update) updateRow(right, api, "page", t.id, name, t.update, status);
    right.append(...chain(t));
    right.append(...fieldsTable(t), ...outline(t), ...skeleton(t, mySeq));
    if (t.rules.length > 0) {
      const list = el("ul", "zen-template-asks");
      for (const r of t.rules) list.append(el("li", "", r));
      right.append(el("h4", "zen-plugin-section", "Used by path rules in this folder"), list);
    }

    const run = (what: () => Promise<unknown>, done: (r: unknown) => string, fail: string, reload = false): void => {
      status.textContent = "";
      what().then((r) => {
        if (!reload) { status.textContent = done(r); return; }
        reloadSettings(status, () => { const s = right.querySelector("[role=status]"); if (s) s.textContent = done(r); });
      }, (err) => { status.textContent = `${fail}: ${message(err)}`; });
    };
    const editor = hasFeature(api, "editor");
    const actions = el("div", "zen-settings-actions");
    actions.append(button("Show in Finder", () => run(() => api.revealPageTemplates(), () => "", "Could not show the page templates folder")));
    if (editor && t.path) actions.append(button("Open in Editor", () => run(() => api.openPageTemplate(t.id), () => `${name} opened.`, `Could not open ${name}`)));
    if (editor && opts.hasWorkspace() && t.source !== "folder") {
      actions.append(button("Copy to This Folder", () => run(() => api.copyPageTemplate(t.id), (p) => `Copied to ${String(p)} in this folder. Edit it there.`, `Could not copy ${name}`, true)));
    }
    right.append(actions, status);
    return () => { seq++; };
  }

  return { items, render, empty: () => failure || "No page templates.", destroy() {} };
}
