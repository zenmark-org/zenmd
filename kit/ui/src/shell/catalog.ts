// The template catalog in Settings › Templates (specs/engine/template-catalog, behaviours 15–18): the left column's three
// groups (Installed, Available, Sources), "Check for Updates" at its top with the time of the last check, the details with
// their one primary action, the sources, the update count and the offline text. It reuses the Settings frame and its
// button styles; the app gives the calls (CatalogApi) and its own page templates as the Installed rows. All text goes in
// through textContent.
import "./catalog.css";
import { button, el } from "./dom";
import { reloadSettings, type SettingsItem } from "./settings";

export type CatalogItem = {
  id: string;
  /** "blueprint" or "page". */
  kind: string;
  name: string; description: string;
  installed: string; newest: string; source: string;
  /** up-to-date, update, edited, available, needs or deleted. */
  state: string;
  /** What a version that does not fit needs ("Zenmark 0.9"); "" otherwise. */
  needs: string;
  changes: string;
  layouts: string[]; plugins: string[]; templates: string[];
  unsigned: boolean;
  /** A newer version that fits exists. */
  outdated: boolean;
  /** The new version waits beside an edited copy as <id>.new. */
  hasNew: boolean;
  /** Its source could not be reached at the last check, so it can be neither installed nor updated now. */
  offline: boolean;
};

export type CatalogSource = {
  name: string; url: string; signed: boolean; off: boolean; official: boolean;
  /** RFC 3339 times, "" for none. */
  lastChecked: string; cachedOn: string;
  /** Why the last check failed (or why the source is not used); "" when it did not. */
  problem: string;
};

export type CatalogChange = { path: string; status: string; diff: string };
export type CatalogResult = { id: string; kind: string; version: string; path: string; status: string; note: string };
export type CatalogSourceEdit = { action: string; name: string; url: string; key: string; unsigned: boolean; confirmed: boolean };

export type CatalogApi = {
  catalogItems(): Promise<CatalogItem[]>;
  catalogCheck(): Promise<CatalogItem[]>;
  catalogInstall(id: string): Promise<CatalogResult[]>;
  catalogUpdate(ids: string[]): Promise<CatalogResult[]>;
  catalogUseNew(id: string): Promise<void>;
  catalogKeepMine(id: string): Promise<void>;
  catalogDiff(id: string): Promise<CatalogChange[]>;
  catalogSources(): Promise<CatalogSource[]>;
  catalogSetSource(e: CatalogSourceEdit): Promise<CatalogSource[]>;
};

export type Catalog = {
  /** "Check for Updates", the time of the last check and a line for each source that failed: the top of the left column. */
  top: HTMLElement;
  /** Reads the items and sources from the cache (no network) and redraws the top. */
  load(): Promise<void>;
  /** Asks the sources now; "Checking…" shows meanwhile. */
  check(): Promise<void>;
  items(): CatalogItem[];
  sources(): CatalogSource[];
  updateCount(): number;
  /** The mark for the section's name in the list of sections, or null when there is no update. */
  badge(): { text: string; spoken: string } | null;
  /** The small note of an installed row: "Update", "Edited" or "". */
  note(kind: string, id: string): string;
  /** The rows of the left column: the installed ones (the app's own rows, then installed blueprints with a newer version), the available ones and the sources, each under its group. */
  groups(installed: SettingsItem[]): SettingsItem[];
  /** Fills the right column for a row of the catalog's own (an available template, an installed blueprint, a source); null when the row is not one. */
  render(item: SettingsItem, right: HTMLElement): (() => void) | null;
  /** Adds what the catalog says to the details of an installed template that the app draws itself: the newer version, its changes and the action. */
  installed(kind: string, id: string, right: HTMLElement): void;
  /** Called after the catalog was read or checked. Returns a function that stops it. */
  onChange(fn: () => void): () => void;
  destroy(): void;
};

export const GROUP_INSTALLED = "Installed";
export const GROUP_AVAILABLE = "Available";
export const GROUP_SOURCES = "Sources";

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

/** A time as people read it: "Dec 1, 2026", with the time of day when `time` is set. Anything that is not a time gives "". */
export function catalogDate(iso: string, time = false): string {
  const d = new Date(iso);
  if (!iso || Number.isNaN(d.getTime())) return "";
  return time ? d.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" }) : d.toLocaleDateString(undefined, { dateStyle: "medium" });
}

/** "Couldn't reach acme; showing what was found on Nov 20, 2026", or without the date when nothing is cached. */
export function unreachableText(s: CatalogSource): string {
  const on = catalogDate(s.cachedOn);
  return on ? `Couldn't reach ${s.name}; showing what was found on ${on}` : `Couldn't reach ${s.name}${s.problem ? `: ${s.problem}` : ""}`;
}

const kindName = (kind: string) => (kind === "blueprint" ? "Blueprint" : "Page template");
const labelOf = (it: CatalogItem) => it.name || it.id;
const ADD = "source:add";

export function createCatalog(api: CatalogApi, opts: { now?: () => Date } = {}): Catalog {
  void opts;
  let items: CatalogItem[] = [];
  let sources: CatalogSource[] = [];
  let checking = false;
  let alive = true;
  const listeners = new Set<() => void>();

  // ---- the top of the left column

  const top = el("div", "zen-catalog-top");
  const checkBtn = button("Check for Updates", () => void check());
  const when = el("p", "zen-catalog-when");
  when.setAttribute("role", "status");
  const problems = el("ul", "zen-catalog-problems");
  top.append(checkBtn, when, problems);

  const lastChecked = () => sources.map((s) => s.lastChecked).filter(Boolean).sort().pop() ?? "";

  function drawTop(): void {
    checkBtn.disabled = checking;
    top.setAttribute("aria-busy", String(checking));
    const last = lastChecked();
    when.textContent = checking ? "Checking…" : last ? `Last checked ${catalogDate(last, true)}` : "Not checked yet";
    problems.replaceChildren(...sources.filter((s) => s.problem && !s.off).map((s) => el("li", "", unreachableText(s))));
  }

  const changed = () => { drawTop(); listeners.forEach((f) => f()); };

  async function load(): Promise<void> {
    const [i, s] = await Promise.all([api.catalogItems(), api.catalogSources()]);
    if (!alive) return;
    items = i ?? [];
    sources = s ?? [];
    changed();
  }

  async function check(): Promise<void> {
    if (checking) return;
    checking = true;
    drawTop();
    try {
      const got = await api.catalogCheck();
      sources = (await api.catalogSources()) ?? sources;
      if (alive) items = got ?? items;
    } catch (err) {
      when.textContent = `Could not check: ${message(err)}`;
    } finally {
      checking = false;
    }
    if (!alive) return;
    changed();
    reloadSettings(top);
  }

  // ---- what to say about an item

  const find = (kind: string, id: string) => items.find((i) => i.kind === kind && i.id === id);
  const sourceOf = (it: CatalogItem) => sources.find((s) => s.name === it.source);
  const outdated = (it: CatalogItem) => it.outdated || it.hasNew;

  function noteOf(it: CatalogItem | undefined): string {
    if (!it) return "";
    if (it.hasNew) return "Edited";
    return it.outdated ? "Update" : "";
  }

  function rowNote(it: CatalogItem, base = ""): string {
    return [base, it.state === "needs" ? `Needs ${it.needs}` : "", it.unsigned ? "Unsigned source" : ""].filter(Boolean).join(" · ");
  }

  function groups(installed: SettingsItem[]): SettingsItem[] {
    const out: SettingsItem[] = installed.map((r) => ({ ...r, group: GROUP_INSTALLED }));
    for (const it of items) {
      if (it.kind === "blueprint" && it.installed && outdated(it)) {
        out.push({ id: `blueprint:${it.id}`, label: labelOf(it), note: [noteOf(it), it.unsigned ? "Unsigned source" : ""].filter(Boolean).join(" · "), group: GROUP_INSTALLED });
      }
    }
    for (const it of items) {
      if (it.installed || (it.state !== "available" && it.state !== "needs" && it.state !== "deleted")) continue;
      out.push({ id: `available:${it.kind}:${it.id}`, label: labelOf(it), note: rowNote(it, kindName(it.kind)), group: GROUP_AVAILABLE });
    }
    for (const s of sources) {
      out.push({ id: `source:${s.name}`, label: s.name, note: [s.off ? "Off" : "", !s.signed ? "Unsigned source" : ""].filter(Boolean).join(" · ") || undefined, group: GROUP_SOURCES });
    }
    out.push({ id: ADD, label: "Add Source…", group: GROUP_SOURCES });
    return out;
  }

  // ---- details

  function statusLine(): HTMLElement {
    const s = el("p", "zen-settings-status");
    s.setAttribute("role", "status");
    return s;
  }

  /** Runs an action; after it the list is read again and `done` is said in the redrawn details. */
  function run(from: HTMLElement, right: HTMLElement, status: HTMLElement, work: () => Promise<unknown>, done: string, fail: string, redraw = true): void {
    status.textContent = "";
    const buttons = Array.from(right.querySelectorAll<HTMLButtonElement>(".zen-catalog-actions button"));
    const was = buttons.map((b) => b.disabled);
    buttons.forEach((b) => { b.disabled = true; });
    work().then(() => {
      if (!redraw) { buttons.forEach((b, i) => { b.disabled = was[i]; }); status.textContent = done; return; }
      reloadSettings(from, () => { const s = right.querySelector("[role=status]"); if (s) s.textContent = done; });
    }, (err) => {
      buttons.forEach((b, i) => { b.disabled = was[i]; });
      status.textContent = `${fail}: ${message(err)}`;
    });
  }

  function head(it: CatalogItem, right: HTMLElement): void {
    const h = el("div", "zen-plugin-help-head");
    const version = it.state === "up-to-date" ? it.installed : it.newest || it.installed;
    if (version) h.append(el("span", "zen-settings-plugin-version", version));
    h.append(el("span", "zen-settings-plugin-kind", kindName(it.kind)));
    if (it.source) h.append(el("span", "zen-settings-plugin-category", it.source));
    if (it.unsigned) h.append(el("span", "zen-settings-plugin-state", "Unsigned source"));
    right.append(h);
  }

  function needsLines(it: CatalogItem, right: HTMLElement): void {
    const lines: string[] = [];
    if (it.layouts.length) lines.push(`Layouts: ${it.layouts.join(", ")}`);
    if (it.plugins.length) lines.push(`Plugins: ${it.plugins.join(", ")}`);
    if (it.templates.length) lines.push(`Brings the page templates: ${it.templates.join(", ")}`);
    for (const l of lines) right.append(el("p", "zen-settings-hint", l));
  }

  /** What the item is and what can be done with it: the text, then the actions. `own` is an installed template the app draws. */
  function body(it: CatalogItem, right: HTMLElement, own: boolean): void {
    const status = statusLine();
    const src = sourceOf(it);
    const offline = it.offline;
    if (!own) {
      head(it, right);
      if (it.description) right.append(el("p", "zen-plugin-help-description", it.description));
      needsLines(it, right);
    } else if (it.unsigned) {
      right.append(el("p", "zen-settings-plugin-state", "Unsigned source"));
    }
    const line = (t: string) => right.append(el("p", "zen-catalog-line", t));
    switch (true) {
      case it.hasNew:
        line(`You edited this template. The new version ${it.newest} is next to yours as ${it.id}.new.`);
        break;
      case it.outdated:
        line(`Version ${it.newest} is available; you have ${it.installed}.${it.state === "edited" ? " You edited this template, so the new version is put next to yours as ." + it.id + ".new instead of replacing it." : ""}`.replace(" as .", " as "));
        break;
      case it.state === "needs":
        line(`Needs ${it.needs} (version ${it.newest}).`);
        break;
      case it.state === "deleted":
        line("You deleted this template. Install brings it back.");
        break;
      case it.state === "up-to-date":
        line(`Up to date${it.installed ? ` (${it.installed})` : ""}.`);
        break;
    }
    if (it.changes && (it.outdated || it.hasNew || !it.installed)) {
      right.append(el("h4", "zen-plugin-section", "What changed"), el("p", "zen-catalog-line", it.changes));
    }
    if (offline && src) right.append(el("p", "zen-settings-hint", unreachableText(src)));

    const actions = el("div", "zen-settings-actions zen-catalog-actions");
    const off = (b: HTMLButtonElement) => { if (offline) { b.disabled = true; b.title = src ? unreachableText(src) : "Its source could not be reached"; } return b; };
    if (it.hasNew) {
      actions.append(
        off(button("Use the New Version", () => run(actions, right, status, () => api.catalogUseNew(it.id), `${labelOf(it)} is now version ${it.newest}; yours is kept as ${it.id}.old.`, "Could not use the new version"), { className: "primary" })),
        button("Keep Mine", () => run(actions, right, status, () => api.catalogKeepMine(it.id), `Kept your ${labelOf(it)}.`, "Could not keep yours"), { className: "ghost" }),
        button("Show the Changes", () => showChanges(it, right, status, actions), { className: "ghost" }),
      );
    } else if (it.outdated) {
      actions.append(off(button("Update", () => run(actions, right, status, () => api.catalogUpdate([it.id]), `Updated ${labelOf(it)}.`, `Could not update ${labelOf(it)}`), { className: "primary" })));
    } else if (!it.installed && (it.state === "available" || it.state === "deleted")) {
      actions.append(off(button("Install", () => run(actions, right, status, () => api.catalogInstall(it.id), `Installed ${labelOf(it)}.`, `Could not install ${labelOf(it)}`), { className: "primary" })));
    }
    if (actions.childElementCount) right.append(actions);
    right.append(status);
  }

  function showChanges(it: CatalogItem, right: HTMLElement, status: HTMLElement, from: HTMLElement): void {
    status.textContent = "";
    api.catalogDiff(it.id).then((changes) => {
      right.querySelector(".zen-catalog-changes")?.remove();
      const list = el("ul", "zen-catalog-changes");
      list.setAttribute("aria-label", `Changes in ${labelOf(it)}`);
      if (changes.length === 0) list.append(el("li", "", "No differences."));
      for (const c of changes) {
        const li = el("li");
        const h = el("div", "zen-catalog-change-head");
        h.append(el("span", "", c.path), el("span", "zen-catalog-change-status", c.status));
        li.append(h);
        if (c.diff) li.append(el("pre", "zen-settings-file-preview", c.diff));
        list.append(li);
      }
      from.after(list);
    }, (err) => { status.textContent = `Could not show the changes: ${message(err)}`; });
  }

  function installedDetail(kind: string, id: string, right: HTMLElement): void {
    const it = find(kind, id);
    if (!it || !it.installed) return;
    body(it, right, true);
  }

  // ---- sources

  const edit = (action: string, name: string, extra: Partial<CatalogSourceEdit> = {}): CatalogSourceEdit => ({ action, name, url: "", key: "", unsigned: false, confirmed: false, ...extra });

  function sourceDetail(s: CatalogSource, right: HTMLElement): void {
    const status = statusLine();
    const rows = el("div", "zen-plugin-help-head");
    rows.append(el("span", "zen-settings-plugin-kind", s.signed ? "Signed" : "Unsigned"), el("span", "zen-settings-plugin-category", s.off ? "Off" : "On"));
    if (!s.signed) rows.append(el("span", "zen-settings-plugin-state", "Unsigned source"));
    right.append(rows, el("p", "zen-catalog-line", s.url));
    if (!s.signed && !s.official) right.append(el("p", "zen-settings-hint", "Its catalog is not checked by a signature. Only use a source you trust."));
    right.append(el("p", "zen-settings-hint", s.lastChecked ? `Last checked ${catalogDate(s.lastChecked, true)}.` : "Not checked yet."));
    if (s.problem && !s.off) right.append(el("p", "zen-settings-plugin-problem", unreachableText(s)));
    const mine = items.filter((i) => i.source === s.name);
    if (mine.length === 0) right.append(el("p", "zen-catalog-line", "No templates in this source"));
    else right.append(el("p", "zen-settings-hint", `${mine.length} template${mine.length === 1 ? "" : "s"}.`));
    const actions = el("div", "zen-settings-actions zen-catalog-actions");
    const set = (e: CatalogSourceEdit, done: string) => () => run(actions, right, status, async () => { sources = (await api.catalogSetSource(e)) ?? sources; changed(); }, done, "Could not change the source");
    actions.append(button(s.off ? "Turn On" : "Turn Off", set(edit(s.off ? "on" : "off", s.name), s.off ? `${s.name} is on.` : `${s.name} is off.`), { className: "ghost" }));
    if (!s.official) actions.append(button("Remove", set(edit("remove", s.name), `Removed ${s.name}.`), { className: "ghost" }));
    right.append(actions, status);
  }

  function addForm(right: HTMLElement): void {
    const status = statusLine();
    const form = el("div", "zen-catalog-form");
    const field = (name: string, label: string, hint = "") => {
      const wrap = el("label", "zen-newsite-field");
      wrap.append(el("span", "", label));
      const input = el("input", "zen-newsite-input");
      input.type = "text";
      input.name = name;
      input.autocomplete = "off";
      input.spellcheck = false;
      wrap.append(input);
      if (hint) wrap.append(el("span", "zen-settings-hint", hint));
      return { wrap, input };
    };
    const name = field("name", "Name", "Lower case letters, digits and -, such as acme.");
    const url = field("url", "Address", "It must start with https://");
    const key = field("key", "Key", "ed25519:… from the source's publisher. Leave it empty only for an unsigned source.");
    const check = (n: string, label: string) => {
      const l = el("label", "zen-catalog-check");
      const i = el("input");
      i.type = "checkbox";
      i.name = n;
      l.append(i, el("span", "", label));
      return { l, i };
    };
    const unsigned = check("unsigned", "This source has no key (unsigned)");
    const confirmed = check("confirmed", "I trust this source. Its catalog is not checked by a signature, and its templates are marked Unsigned source.");
    confirmed.l.hidden = true;
    unsigned.i.addEventListener("change", () => { confirmed.l.hidden = !unsigned.i.checked; if (!unsigned.i.checked) confirmed.i.checked = false; });
    form.append(name.wrap, url.wrap, key.wrap, unsigned.l, confirmed.l);
    const actions = el("div", "zen-settings-actions zen-catalog-actions");
    const add = button("Add Source", () => {
      const e = edit("add", name.input.value.trim(), { url: url.input.value.trim(), key: key.input.value.trim(), unsigned: unsigned.i.checked, confirmed: confirmed.i.checked });
      status.textContent = "";
      if (!e.name || !e.url) { status.textContent = "A source needs a name and an address."; return; }
      if (!e.unsigned && !e.key) { status.textContent = "A source needs a key, or tick that it has none (unsigned)."; return; }
      if (e.unsigned && e.key) { status.textContent = "A source has a key or is unsigned, not both."; return; }
      if (e.unsigned && !e.confirmed) { status.textContent = "Tick that you trust this source: its catalog is not checked by a signature."; return; }
      run(actions, right, status, async () => { sources = (await api.catalogSetSource(e)) ?? sources; changed(); }, `Added ${e.name}.`, "Could not add the source");
    }, { className: "primary" });
    actions.append(add);
    right.append(form, actions, status);
  }

  function render(item: SettingsItem, right: HTMLElement): (() => void) | null {
    const id = item.id;
    if (id === ADD) { addForm(right); return () => {}; }
    if (id.startsWith("source:")) {
      const s = sources.find((x) => x.name === id.slice("source:".length));
      if (s) sourceDetail(s, right);
      return () => {};
    }
    if (id.startsWith("blueprint:")) {
      const it = find("blueprint", id.slice("blueprint:".length));
      if (it) body(it, right, false);
      return () => {};
    }
    if (id.startsWith("available:")) {
      const [, kind, ...rest] = id.split(":");
      const it = find(kind, rest.join(":"));
      if (it) body(it, right, false);
      return () => {};
    }
    return null;
  }

  drawTop();

  return {
    top, load, check,
    items: () => items, sources: () => sources,
    updateCount: () => items.filter(outdated).length,
    badge() {
      const n = items.filter(outdated).length;
      return n > 0 ? { text: String(n), spoken: `${n} update${n === 1 ? "" : "s"}` } : null;
    },
    note: (kind, id) => noteOf(find(kind, id)),
    groups, render, installed: installedDetail,
    onChange(fn) { listeners.add(fn); return () => { listeners.delete(fn); }; },
    destroy() { alive = false; listeners.clear(); },
  };
}
