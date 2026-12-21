// Settings › Export › Website (ui/settings-layout): the form that builds the open folder as a static
// website through the build services, in place in the page (no modal), with progress, Cancel and a
// result. File › Export › Website… (⇧⌘B) opens Settings there (registerBuildSite). All text goes in
// through textContent.
import type { BuildOptions, BuildProgress, BuildResult, LiniMode, Scheme, ThemeForm, ThemeInfo } from "../api";
import { button, el, hasFeature, type BuildInfo } from "@zenmd/kit";
import { WORKSPACE_CONFIG, actionButton, check, createShell, message, nextId, pathField, plural, radioGroup, saveDefaultsFlow, setBar, shownOut, themeField } from "./exportform";

export { shownOut };

export type { BuildOptions, BuildProgress, BuildResult, BuildWarning } from "../api";

/** The services behind the dialog (apps/zenmark/buildui.go); `on` is the event side of the api. */
export interface BuildApi {
  /** The assembly of the build; without the editor feature there is no Save as folder defaults. Absent: everything. */
  build?: BuildInfo;
  buildOptions(): Promise<BuildOptions>;
  buildWebsite(o: BuildOptions): Promise<BuildResult>;
  cancelBuild(): Promise<void>;
  /** Without confirm: the preview text, nothing written. With it: writes .zenmd.yml and returns the same text. */
  saveBuildDefaults(o: BuildOptions, confirm: boolean): Promise<string>;
  /** The native folder panel; "" when cancelled. */
  pickBuildFolder(): Promise<string>;
  openBuiltSite(out: string): Promise<void>;
  revealBuiltSite(out: string): Promise<void>;
  // The Theme part (engine/export-theme). Without themes the picker shows the built-ins; without previewTheme there is no Preview.
  themes?(): Promise<ThemeInfo[]>;
  themeTrust?(id: string, allow: boolean): Promise<void>;
  pickThemeFile?(kind: "logo" | "favicon" | "css"): Promise<string>;
  previewTheme?(o: BuildOptions): Promise<void>;
  on(event: "build:progress", fn: (p: BuildProgress) => void): () => void;
  on(event: "menu:build-website", fn: () => void): () => void;
}

/** What the last build of each folder did, for Settings › Export. */
const lastBuilds = new Map<string, { result: BuildResult; at: number }>();
export function rememberBuild(root: string, result: BuildResult): void {
  lastBuilds.set(root, { result, at: Date.now() });
}
export function lastBuild(root: string): { result: BuildResult; at: number } | undefined {
  return lastBuilds.get(root);
}

/** What the form shows before the folder's options arrive; the defaults of the table in apps/zenmark/export-options.json. */
const DEFAULTS = { portable: true, drafts: false, clean: false, print: true, scheme: "auto" as Scheme, lini: "auto" as LiniMode };

/** The built-in site themes, shown until the service lists them (builtins/themes). */
const BUILTIN_THEMES: ThemeInfo[] = [
  { id: "default", description: "The app's own look, black and white.", source: "builtin", status: "on", problem: "" },
  { id: "paper", description: "A warm off-white page and a serif interface.", source: "builtin", status: "on", problem: "" },
  { id: "docs", description: "A blue accent, sans-serif throughout and a wider measure.", source: "builtin", status: "on", problem: "" },
  { id: "mono", description: "A monospace interface.", source: "builtin", status: "on", problem: "" },
];
const THEME_FIELDS = ["accent", "text", "background", "fontBody", "fontUI", "logo", "favicon", "footer", "css"] as const;
type ThemeFieldName = (typeof THEME_FIELDS)[number];

function absoluteOut(root: string, text: string): string {
  let t = text.trim().replace(/^\.\//, "");
  if (t === "") t = "exports/html";
  if (t === ".") return root;
  return t.startsWith("/") || t.startsWith("~") ? t : `${root}/${t}`;
}
function took(ms: number): string {
  return ms < 1000 ? `${Math.max(0, Math.round(ms))} ms` : `${(ms / 1000).toFixed(1)} s`;
}

export type BuildFormOptions = {
  api: BuildApi;
  doc: Document;
  /** The open folder's path, "" for none. */
  root(): string;
  /** Opens a page in the main window. */
  onOpenPage(path: string): void;
  /** Paths with unsaved changes in editor windows ("zen:config/workspace" is .zenmd.yml); the website uses the saved files. */
  unsaved?(): string[];
};
export type BuildForm = {
  el: HTMLFormElement;
  /** Reads the folder's build options into the form. A build that runs, or a result on show, stays unless the folder changed or force is set (and nothing runs). */
  refresh(force?: boolean): Promise<void>;
  focus(): void;
  /** A build is running. */
  busy(): boolean;
  destroy(): void;
};

export function createBuildForm(opts: BuildFormOptions): BuildForm {
  const { api, doc } = opts;
  const id = nextId();
  // Preview (the Theme part) builds into a temporary folder and opens the home page; only with the service.
  const previewBtn = api.previewTheme ? button("Preview", () => void previewTheme()) : null;
  const shell = createShell({
    progressLabel: "Building the website", progressText: "Building…", primary: "Export",
    secondary: previewBtn ? [previewBtn] : [],
    canSave: hasFeature(api, "editor"), onSave: () => void saveDefaults(), onCancel: () => stop(),
  });
  const { form, options, note, none, last, progress, progressText, cancel, preview, result, error, status, primary: build, saveLink } = shell;

  // ---- the options: where, then the choices
  const field = pathField(id, "Output folder", "exports/html", () => void pick());
  const { input: out, choose } = field;
  const opens = radioGroup(id, "opens", "Opens from", [
    { value: "portable", label: "Disk and web servers", hint: "Opens by double-clicking index.html, and from any web server." },
    { value: "hosted", label: "A web server only", hint: "Scripts load as files, which browsers block from disk." },
  ]);
  const portable = { i: opens.radios[0] };
  const hosted = { i: opens.radios[1] };
  const theme = radioGroup(id, "scheme", "Scheme", [
    { value: "auto", label: "Auto", hint: "Follows the reader's system." },
    { value: "light", label: "Light (white)", hint: "Black on white." },
    { value: "dark", label: "Dark (black)", hint: "White on black." },
  ]);
  // The Lini figures choice is there only in a build with the lini add-on; without it the form sends no lini value.
  const hasLini = api.build?.addons.some((a) => a.id === "lini") ?? false;
  const lini = hasLini
    ? radioGroup(id, "lini", "Lini figures", [
      { value: "auto", label: "Automatic", hint: "Images when the lini tool is there, else drawn in the browser." },
      { value: "static", label: "As images", hint: "Needs the lini tool; works with scripts off and in print." },
      { value: "browser", label: "In the browser", hint: "The reader's browser draws each figure." },
    ])
    : null;
  const drafts = check("drafts", "Include drafts");
  const clean = check("clean", "Start clean (empties the output folder first)");
  const print = check("print", "Also write print.html");

  // ---- the Theme part (engine/export-theme): the website's own look; the app stays black and white.
  const themeBox = el("div", "zen-buildsite-theme");
  let themePick = radioGroup(id, "theme", "Theme", []);
  let themeName = "default";
  let themeList: ThemeInfo[] = BUILTIN_THEMES;
  let allowButtons: HTMLButtonElement[] = [];
  const looks = {
    accent: themeField(id, "accent", "Accent", { placeholder: "#0b5fff", swatch: true }),
    text: themeField(id, "text", "Text", { placeholder: "the theme's", swatch: true }),
    background: themeField(id, "background", "Background", { placeholder: "the theme's", swatch: true }),
    fontBody: themeField(id, "fontBody", "Body font", { placeholder: "Georgia, serif" }),
    fontUI: themeField(id, "fontUI", "Interface font", { placeholder: "Inter, system-ui, sans-serif" }),
    logo: themeField(id, "logo", "Logo", { placeholder: "images/logo.svg", choose: () => void pickFile("logo") }),
    favicon: themeField(id, "favicon", "Favicon", { placeholder: "images/icon.png", choose: () => void pickFile("favicon") }),
    footer: themeField(id, "footer", "Footer", { placeholder: "© 2026 Ada Lovelace · [Source](https://example.com)" }),
    css: themeField(id, "css", "Your stylesheet", { placeholder: "theme/site.css", choose: () => void pickFile("css") }),
  } satisfies Record<ThemeFieldName, ReturnType<typeof themeField>>;
  const themeNote = el("p", "zen-buildsite-theme-note", "The theme changes only the exported website; Zenmark itself stays black and white.");
  let themeFilled = false; // the folder's options had a theme: the form sends one, so an emptied field empties it
  function showThemes(list: ThemeInfo[]): void {
    themeList = list;
    const was = themePick;
    themePick = radioGroup(id, "theme", "Theme", list.map((t) => ({
      value: t.id, label: t.id,
      hint: t.status === "invalid" ? t.problem : t.status === "undecided" ? `${t.description} Not allowed yet.`.trim() : t.status === "blocked" ? "Blocked in this folder." : t.description,
    })));
    allowButtons = [];
    themePick.radios.forEach((r, i) => {
      const t = list[i];
      r.checked = t.id === themeName;
      r.disabled = t.status !== "on";
      r.addEventListener("change", () => { if (r.checked) themeName = t.id; });
      if (t.source === "folder" && (t.status === "undecided" || t.status === "blocked") && api.themeTrust) {
        const allow = button("Allow…", () => void allowTheme(t.id), { className: "zen-buildsite-theme-allow" });
        r.parentElement!.append(allow);
        allowButtons.push(allow);
      }
    });
    was.label.replaceWith(themePick.label);
    was.group.replaceWith(themePick.group);
  }
  themeBox.append(themePick.label, themePick.group);
  for (const f of THEME_FIELDS) themeBox.append(looks[f].label, looks[f].row);
  themeBox.append(themeNote);
  showThemes(BUILTIN_THEMES);
  options.append(field.label, field.row, opens.label, opens.group, theme.label, theme.group, ...(lini ? [lini.label, lini.group] : []), drafts.l, clean.l, print.l, themeBox);

  const inputs = () => [out, portable.i, hosted.i, ...theme.radios, ...(lini?.radios ?? []), drafts.i, clean.i, print.i];
  const themeControls = () => [...THEME_FIELDS.map((f) => looks[f].input), ...THEME_FIELDS.flatMap((f) => (looks[f].choose ? [looks[f].choose!] : [])), ...allowButtons, ...(previewBtn ? [previewBtn] : [])];
  let state: "form" | "building" | "result" = "form";
  let destroyed = false;
  let cancelling = false;
  let lastTotal = 0;
  let filledFor: string | null = null;
  let ready: Promise<void> = Promise.resolve();
  const rootNow = () => opts.root();

  function lock(on: boolean): void {
    for (const i of inputs()) i.disabled = on;
    for (const c of themeControls()) c.disabled = on;
    themePick.radios.forEach((r, i) => { r.disabled = on || themeList[i]?.status !== "on"; });
    choose.disabled = saveLink.disabled = on;
  }
  function readTheme(): ThemeForm | undefined {
    const t = { name: themeName === "default" ? "" : themeName } as ThemeForm;
    for (const f of THEME_FIELDS) t[f] = looks[f].input.value.trim();
    const any = t.name !== "" || THEME_FIELDS.some((f) => t[f] !== "");
    return any || themeFilled ? t : undefined;
  }
  function fillTheme(t: ThemeForm | undefined): void {
    themeFilled = t !== undefined;
    themeName = t?.name || "default";
    for (const r of themePick.radios) r.checked = r.value === themeName;
    for (const f of THEME_FIELDS) {
      looks[f].input.value = t?.[f] ?? "";
      looks[f].update();
    }
  }
  function read(): BuildOptions {
    const scheme = (theme.radios.find((r) => r.checked)?.value ?? DEFAULTS.scheme) as Scheme;
    const o: BuildOptions = { out: absoluteOut(rootNow(), out.value), portable: portable.i.checked, drafts: drafts.i.checked, clean: clean.i.checked, print: print.i.checked, scheme };
    if (lini) o.lini = (lini.radios.find((r) => r.checked)?.value ?? DEFAULTS.lini) as LiniMode;
    const t = readTheme();
    if (t) o.theme = t;
    return o;
  }
  function fill_(o: BuildOptions): void {
    out.value = shownOut(rootNow(), o.out);
    portable.i.checked = o.portable;
    hosted.i.checked = !o.portable;
    drafts.i.checked = o.drafts;
    clean.i.checked = o.clean;
    print.i.checked = o.print;
    for (const r of theme.radios) r.checked = r.value === o.scheme;
    if (lini) for (const r of lini.radios) r.checked = r.value === (o.lini ?? DEFAULTS.lini);
    fillTheme(o.theme);
  }
  function showUnsaved(): void {
    const pages = (opts.unsaved?.() ?? []).filter((p) => p !== WORKSPACE_CONFIG && !p.startsWith("zen:"));
    note.textContent = pages.length > 0 ? `${plural(pages.length, "page has", "pages have")} unsaved changes; the website uses the saved files.` : "";
  }

  function reset(): void {
    state = "form";
    result.hidden = true;
    result.replaceChildren();
    progress.hidden = true;
    shell.showForm(true);
    lock(false);
    build.disabled = false;
    error.textContent = status.textContent = "";
    shell.clearPreview();
  }

  async function refresh(force = false): Promise<void> {
    const root = rootNow();
    showUnsaved();
    none.hidden = root !== "";
    shell.showForm(!(root === "" || state === "result"));
    if (root === "") {
      build.disabled = true;
      filledFor = null;
      last.textContent = "";
      return;
    }
    const l = lastBuild(root);
    last.textContent = state === "form" && l ? `Last build: ${plural(l.result.pages, "page", "pages")} into ${shownOut(root, l.result.out)}, ${new Date(l.at).toLocaleTimeString()}.` : "";
    if (state === "building") return;
    if (state === "result" && root === filledFor && !force) return;
    if (state === "result") reset();
    shell.showForm(true);
    build.disabled = false;
    if (root === filledFor && !force) return;
    filledFor = root;
    fill_({ out: `${root}/exports/html`, ...DEFAULTS });
    ready = api.buildOptions().then(fill_, (err) => { if (!destroyed) error.textContent = message(err); });
    void loadThemes();
    await ready;
  }

  async function loadThemes(): Promise<void> {
    if (!api.themes) return;
    try {
      const list = await api.themes();
      if (!destroyed && list.length > 0) showThemes(list);
    } catch (err) {
      if (!destroyed) error.textContent = message(err);
    }
  }
  async function allowTheme(theme: string): Promise<void> {
    error.textContent = "";
    try {
      await api.themeTrust!(theme, true);
      await loadThemes();
    } catch (err) {
      error.textContent = message(err);
    }
  }
  async function pickFile(kind: "logo" | "favicon" | "css"): Promise<void> {
    if (!api.pickThemeFile) return;
    error.textContent = "";
    try {
      const p = await api.pickThemeFile(kind);
      if (p && !destroyed) looks[kind].input.value = p;
    } catch (err) {
      error.textContent = message(err);
    }
  }
  async function previewTheme(): Promise<void> {
    if (!api.previewTheme || state !== "form" || rootNow() === "") return;
    error.textContent = status.textContent = "";
    await ready;
    previewBtn!.disabled = true;
    status.textContent = "Building a preview…";
    try {
      await api.previewTheme(read());
      if (!destroyed) status.textContent = "";
    } catch (err) {
      if (!destroyed) {
        status.textContent = "";
        error.textContent = message(err);
      }
    } finally {
      if (!destroyed && state === "form") previewBtn!.disabled = false;
    }
  }

  async function pick(): Promise<void> {
    try {
      const dir = await api.pickBuildFolder();
      if (dir && !destroyed) out.value = shownOut(rootNow(), dir);
    } catch (err) {
      error.textContent = message(err);
    }
  }

  // ---- save as folder defaults: preview, then confirm
  async function saveDefaults(): Promise<void> {
    const o = read();
    await saveDefaultsFlow(shell, (confirm) => api.saveBuildDefaults(o, confirm), opts.unsaved?.() ?? []);
  }

  // ---- building
  const offProgress = api.on("build:progress", (p) => {
    if (state !== "building") return;
    lastTotal = p.total;
    progressText.textContent = `Building… ${p.done} / ${p.total} pages`;
    setBar(shell, p.done, p.total);
  });

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    if (state !== "form" || rootNow() === "") return;
    error.textContent = status.textContent = "";
    preview.hidden = true;
    await ready;
    if (destroyed) return;
    const root = rootNow();
    state = "building";
    cancelling = false;
    lastTotal = 0;
    lock(true);
    build.disabled = true;
    last.textContent = "";
    progress.hidden = false;
    progressText.textContent = "Building…";
    setBar(shell, 0, 0);
    try {
      const r = await api.buildWebsite(read());
      rememberBuild(root, r);
      if (destroyed) return;
      showResult(r, root);
    } catch (err) {
      if (destroyed) return;
      state = "form";
      lock(false);
      build.disabled = false;
      progress.hidden = true;
      error.textContent = message(err);
      build.focus();
    }
  });

  function stop(): void {
    if (state !== "building" || cancelling) return;
    cancelling = true;
    progressText.textContent = "Cancelling…";
    void api.cancelBuild().catch((err) => { error.textContent = message(err); });
  }

  function showResult(r: BuildResult, root: string): void {
    state = "result";
    progress.hidden = true;
    shell.showForm(false);
    const summary = el("p", "zen-buildsite-summary");
    summary.setAttribute("role", "status");
    if (r.cancelled) {
      const of = lastTotal > 0 ? ` of ${lastTotal}` : "";
      summary.textContent = `Cancelled after ${r.pages}${of} pages; what was written is kept, and the folder can be built again.`;
    } else {
      const n = r.warnings.length;
      summary.textContent = `Built ${plural(r.pages, "page", "pages")} and ${plural(r.files, "file", "files")} into ${shownOut(root, r.out)}`
        + (n > 0 ? ` (${plural(n, "warning", "warnings")})` : "") + `, in ${took(r.millis)}.`;
    }
    const parts: HTMLElement[] = [summary];
    if (r.warnings.length > 0) {
      const list = el("ul", "zen-buildsite-warnings");
      for (const w of r.warnings) {
        const li = el("li", "zen-buildsite-warning");
        if (w.path) {
          const b = el("button", "zen-buildsite-warning-open");
          b.type = "button";
          b.append(el("span", "zen-buildsite-warning-page", w.path), el("span", "zen-buildsite-warning-text", w.message));
          b.addEventListener("click", () => opts.onOpenPage(w.path));
          li.append(b);
        } else {
          li.append(el("span", "zen-buildsite-warning-text", w.message));
        }
        list.append(li);
      }
      parts.push(list);
    }
    const act = (label: string, fn: () => Promise<void>, cls = "") => actionButton(shell, label, fn, cls);
    const open = act("Open in Browser", () => api.openBuiltSite(r.out), "primary");
    const reveal = act("Show in Finder", () => api.revealBuiltSite(r.out));
    const again = button("Build Again", () => { reset(); build.focus(); });
    const actions = el("div", "zen-buildsite-actions");
    actions.append(open, reveal, again);
    parts.push(actions);
    result.replaceChildren(...parts);
    result.hidden = false;
    if (form.contains(doc.activeElement) || doc.activeElement === doc.body) open.focus();
  }

  // Esc cancels a build that runs; otherwise it is left to Settings (which leaves the page).
  form.addEventListener("keydown", (e) => {
    if (e.key !== "Escape" || state !== "building") return;
    e.preventDefault();
    e.stopPropagation();
    stop();
  });

  return {
    el: form,
    refresh,
    focus() {
      if (state === "building") cancel?.focus();
      else if (state === "result") result.querySelector<HTMLElement>(".primary")?.focus();
      else build.focus();
    },
    busy: () => state === "building",
    destroy() {
      destroyed = true;
      offProgress();
      form.remove();
    },
  };
}

/**
 * Listens for File › Export › Website… (⇧⌘B) and asks the shell to show Settings › Export › Website
 * (`showExport`): not without a folder.
 */
export function registerBuildSite(opts: {
  api: BuildApi;
  doc?: Document;
  root(): string;
  name?(): string;
  onOpenPage?(path: string): void;
  unsaved?(): string[];
  showExport?(): void;
}): { open(): void; destroy(): void } {
  function open(): void {
    if (!opts.root()) return;
    opts.showExport?.();
  }
  const off = opts.api.on("menu:build-website", open);
  return { open, destroy() { off(); } };
}
