// The Api over the generated Wails bindings (app/services). Loaded by
// getApi() only inside the Wails webview.
import { Events, Window } from "@wailsio/runtime";
import { UpdatesService, Zen } from "../../bindings/github.com/zenmark-org/zenmd/apps/zenmark/index.js";
// The headless service is unexported, so the generated index leaves it out.
import * as HeadlessService from "../../bindings/github.com/zenmark-org/zenmd/apps/zenmark/headlessservice.js";
import { FEATURE_IDS, type LogEntry, type Platform } from "@zenmd/kit";

/** Resolves when Go has shown the main window (app:shown, kit/desktop); listened to from the start so it is not missed. */
const windowShown = new Promise<void>((resolve) => {
  const off = Events.On("app:shown", () => { off(); resolve(); });
});
import type { CatalogItem, CatalogSource } from "@zenmd/kit";
import type { AddonInfo, Alert, Api, BlueprintNode, CheckInfo, FileTree, SearchResult, BuildInfo, BuildOptions, Crumb, ImportCheck, ImportFiles, ThemeForm, ThemeInfo, DialectInfo, LayoutField, LayoutInfo, LintResult, NavNode, Page, PdfOptions, PluginInfo, PluginOption, PluginSnippet, Startup, Workspace } from "./index";
import type { UpdateStatus } from "../shell/updates";

type Raw = Record<string, any> | null | undefined;

function nodes(list: Raw[] | null | undefined): NavNode[] {
  return (list ?? []).map((n) => ({
    title: n?.title ?? "",
    path: n?.path ?? "",
    kind: n?.kind === "group" ? "group" : "page",
    children: nodes(n?.children),
  }));
}

function workspace(w: Raw): Workspace | null {
  if (!w) return null;
  const base = { root: w.root ?? "", name: w.name ?? "", home: w.home ?? "", title: w.title ?? "", logo: w.logo ?? "", tree: nodes(w.tree) };
  // One file opened on its own: the folder is not scanned, the file is the only page.
  return w.single === true ? { ...base, single: true, file: String(w.file ?? "") } : base;
}

const LAYOUT_SOURCES = ["builtin", "folder", "user"] as const;

/** {name, source}; a plain string (an older Go side) is a name; nothing is the article layout. */
function pageLayout(v: unknown): Page["layout"] {
  if (typeof v === "string") return { name: v || "article", source: "" };
  const l = (v ?? {}) as Record<string, unknown>;
  const source = (LAYOUT_SOURCES as readonly unknown[]).includes(l.source) ? (l.source as Page["layout"]["source"]) : "";
  return { name: typeof l.name === "string" && l.name ? l.name : "article", source };
}

function page(p: Raw): Page {
  return {
    path: p?.path ?? "",
    title: p?.title ?? "",
    html: p?.html ?? "",
    frontmatter: p?.frontmatter ?? {},
    breadcrumb: ((p?.breadcrumb ?? []) as Crumb[]).map((c) => ({ title: c.title, path: c.path })),
    assets: { css: p?.assets?.css ?? [], js: p?.assets?.js ?? [] },
    warnings: p?.warnings ?? [],
    layout: pageLayout(p?.layout),
    structure: Array.isArray(p?.structure) ? p.structure : [],
    template: p?.template && typeof p.template.source === "string" ? p.template : { source: "none" },
    outline: Array.isArray(p?.outline) ? p.outline : [],
  };
}

const SOURCES: PluginInfo["source"][] = ["builtin", "folder", "user"];
const STATUSES: PluginInfo["status"][] = ["on", "off", "blocked", "undecided", "invalid"];
const KINDS: PluginInfo["kind"][] = ["program", "page", "script", "builtin"];

const strings = (v: unknown): string[] => (Array.isArray(v) ? v.map(String) : []);

function importFiles(value: unknown): ImportFiles {
  const r = (value as Raw | null) ?? {};
  return {
    id: String(r.id ?? ""),
    kind: r.kind === "text" ? "text" as const : "photos" as const,
    files: ((r.files as Raw[] | null) ?? []).map((f) => ({
      id: Number(f?.id ?? 0), name: String(f?.name ?? ""), kind: f?.kind === "text" ? "text" as const : "photo" as const,
      photo: String(f?.photo ?? ""), preview: String(f?.preview ?? ""), role: String(f?.role ?? ""), step: Number(f?.step ?? 0),
    })),
    templates: ((r.templates as Raw[] | null) ?? []).map((t) => ({ id: String(t?.id ?? ""), name: String(t?.name ?? ""), dish: Boolean(t?.dish), original: Boolean(t?.original) })),
    keepOriginal: Boolean(r.keepOriginal),
  };
}

function importChecks(list: unknown): ImportCheck[] {
  const kinds = ["field", "section", "unsure", "name"];
  return ((Array.isArray(list) ? list : []) as Raw[]).map((c) => ({
    kind: (kinds.includes(String(c?.kind)) ? String(c?.kind) : "other") as ImportCheck["kind"], text: String(c?.text ?? ""),
    field: String(c?.field ?? ""), section: String(c?.section ?? ""), quote: String(c?.quote ?? ""), value: String(c?.value ?? ""),
  }));
}

function catalogItems(list: unknown): CatalogItem[] {
  return ((Array.isArray(list) ? list : []) as Raw[]).map((i) => ({
    id: String(i?.id ?? ""), kind: String(i?.kind ?? ""), name: String(i?.name ?? ""), description: String(i?.description ?? ""),
    installed: String(i?.installed ?? ""), newest: String(i?.newest ?? ""), source: String(i?.source ?? ""), state: String(i?.state ?? ""),
    needs: String(i?.needs ?? ""), changes: String(i?.changes ?? ""),
    layouts: strings(i?.layouts), plugins: strings(i?.plugins), templates: strings(i?.templates),
    unsigned: i?.unsigned === true, outdated: i?.outdated === true, hasNew: i?.hasNew === true, offline: i?.offline === true,
  }));
}

function catalogSources(list: unknown): CatalogSource[] {
  return ((Array.isArray(list) ? list : []) as Raw[]).map((s) => ({
    name: String(s?.name ?? ""), url: String(s?.url ?? ""), signed: s?.signed === true, off: s?.off === true, official: s?.official === true,
    lastChecked: String(s?.lastChecked ?? ""), cachedOn: String(s?.cachedOn ?? ""), problem: String(s?.problem ?? ""),
  }));
}

function catalogResults(list: unknown) {
  return ((Array.isArray(list) ? list : []) as Raw[]).map((r) => ({
    id: String(r?.id ?? ""), kind: String(r?.kind ?? ""), version: String(r?.version ?? ""), path: String(r?.path ?? ""), status: String(r?.status ?? ""), note: String(r?.note ?? ""),
  }));
}

function snippets(v: unknown): PluginSnippet[] {
  return (Array.isArray(v) ? v : []).filter((x): x is Record<string, any> => Boolean(x) && typeof x === "object")
    .map((x) => ({ title: String(x.title ?? ""), markdown: String(x.markdown ?? "") }));
}

function options(v: unknown): PluginOption[] {
  return (Array.isArray(v) ? v : []).filter((x): x is Record<string, any> => Boolean(x) && typeof x === "object")
    .map((x) => ({ name: String(x.name ?? ""), type: String(x.type ?? ""), default: x.default ?? null, description: String(x.description ?? "") }));
}

/** Unknown values fall to the careful side: an external plugin that is not in use. */
function pluginInfo(p: Record<string, any>): PluginInfo {
  return {
    id: String(p.id ?? ""),
    version: String(p.version ?? ""),
    description: String(p.description ?? ""),
    source: SOURCES.includes(p.source) ? p.source : "folder",
    status: STATUSES.includes(p.status) ? p.status : "invalid",
    runs: Array.isArray(p.runs) ? p.runs.map(String) : [],
    problem: String(p.problem ?? ""),
    kind: KINDS.includes(p.kind) ? p.kind : p.source === "builtin" ? "builtin" : "program",
    category: String(p.category || "other"),
    categoryLabel: String(p.categoryLabel || "Other"),
    help: { summary: String(p.help?.summary ?? ""), snippets: snippets(p.help?.snippets) },
    blocks: strings(p.blocks),
    inlines: strings(p.inlines),
    layouts: strings(p.layouts),
    options: options(p.options),
  };
}

function fields(v: unknown): LayoutField[] {
  return (Array.isArray(v) ? v : []).filter((x): x is Record<string, any> => Boolean(x) && typeof x === "object")
    .map((x) => ({ name: String(x.name ?? ""), type: String(x.type ?? ""), description: String(x.description ?? "") }));
}

function layoutInfo(l: Record<string, any>): LayoutInfo {
  return {
    id: String(l.id ?? ""),
    version: String(l.version ?? ""),
    description: String(l.description ?? ""),
    source: SOURCES.includes(l.source) ? l.source : "folder",
    status: STATUSES.includes(l.status) ? l.status : "invalid",
    kind: "layout",
    hasTemplate: l.hasTemplate === true,
    hasScript: l.hasScript === true,
    problem: String(l.problem ?? ""),
    category: String(l.category || "other"),
    categoryLabel: String(l.categoryLabel || "Other"),
    fields: fields(l.fields),
    options: options(l.options),
    help: { summary: String(l.help?.summary ?? ""), snippets: snippets(l.help?.snippets) },
  };
}

/** The add-ons of the build; entries that are not {id, name, summary} strings are dropped, and a status that is not text. */
function addonInfos(v: unknown): AddonInfo[] {
  const out: AddonInfo[] = [];
  for (const a of Array.isArray(v) ? (v as Raw[]) : []) {
    if (typeof a?.id === "string" && typeof a?.name === "string" && typeof a?.summary === "string") {
      out.push({ id: a.id, name: a.name, summary: a.summary, ...(typeof a.status === "string" && a.status ? { status: a.status } : {}) });
    }
  }
  return out;
}

/** The markdown dialects of the build; entries that are not {id, name, summary} strings are dropped. */
function dialectInfos(v: unknown): DialectInfo[] {
  const out: DialectInfo[] = [];
  for (const d of Array.isArray(v) ? (v as Raw[]) : []) {
    if (typeof d?.id === "string" && typeof d?.name === "string" && typeof d?.summary === "string") out.push({ id: d.id, name: d.name, summary: d.summary, on: d.on === true });
  }
  return out;
}

/** The checks of the build; entries without string id, name and summary are dropped, and a value that is not a boolean is unset. */
function checkInfos(v: unknown): CheckInfo[] {
  const out: CheckInfo[] = [];
  const opt = (x: unknown) => (typeof x === "boolean" ? x : null);
  for (const c of Array.isArray(v) ? (v as Raw[]) : []) {
    if (typeof c?.id === "string" && typeof c?.name === "string" && typeof c?.summary === "string") out.push({ id: c.id, name: c.name, summary: c.summary, global: opt(c.global), folder: opt(c.folder), on: c.on !== false });
  }
  return out;
}

/** A list of ids: only the strings are kept. */
function idList(v: unknown): string[] {
  return (Array.isArray(v) ? v : []).filter((x): x is string => typeof x === "string");
}

/** The assembly of the build; undefined when the app sends none. */
function buildInfo(v: unknown, addons: AddonInfo[]): BuildInfo | undefined {
  const b = v as Raw;
  if (!b || typeof b !== "object" || typeof b.app !== "string") return undefined;
  const own = addonInfos(b.addons);
  return {
    app: b.app, features: Array.isArray(b.features) ? idList(b.features) : [...FEATURE_IDS], addons: own.length ? own : addons,
    plugins: idList(b.plugins), layouts: idList(b.layouts), templates: idList(b.templates), dialects: idList(b.dialects),
    theme: typeof b.theme === "string" ? b.theme : "default",
    ...(Array.isArray(b.pageTemplates) ? { pageTemplates: idList(b.pageTemplates) } : {}),
    ...(typeof b.version === "string" && b.version ? { version: b.version } : {}),
  };
}

const SEVERITIES: Alert["severity"][] = ["error", "warning", "suggestion"];

function lintResult(r: Raw): LintResult {
  const alerts = ((r?.alerts ?? []) as Raw[]).map((a): Alert => ({
    line: Number(a?.line) || 0,
    col: Number(a?.col) || 0,
    endCol: Number(a?.endCol) || 0,
    severity: SEVERITIES.includes(a?.severity) ? a?.severity : "suggestion",
    check: String(a?.check ?? ""),
    message: String(a?.message ?? ""),
    match: String(a?.match ?? ""),
    description: String(a?.description ?? ""),
    link: typeof a?.link === "string" && a.link.startsWith("https://") ? a.link : "",
  }));
  return { available: Boolean(r?.available), alerts };
}

const UPDATE_STATES: UpdateStatus["state"][] = ["idle", "checking", "up-to-date", "available", "downloading", "ready", "error", "cannot-install"];

/** The status of the updates service, with every field checked (the Go side sends them all). */
function updateStatus(r: Raw): UpdateStatus {
  const str = (v: unknown) => (typeof v === "string" ? v : "");
  const pick = <T extends string>(v: unknown, list: T[], d: T): T => ((list as unknown[]).includes(v) ? (v as T) : d);
  const p = (r?.prefs ?? {}) as Record<string, unknown>;
  return {
    current: str(r?.current), latest: str(r?.latest), state: pick(r?.state, UPDATE_STATES, "idle"), notes: str(r?.notes), date: str(r?.date),
    error: str(r?.error), why: str(r?.why), checkedAt: str(r?.checkedAt), progress: typeof r?.progress === "number" ? r.progress : 0,
    note: str(r?.note), updated: str(r?.updated), updatedNotes: str(r?.updatedNotes),
    prefs: {
      check: pick(p.check, ["daily", "weekly", "off"], "daily"), download: pick(p.download, ["auto", "ask"], "auto"), install: pick(p.install, ["on-quit", "ask"], "on-quit"),
    },
  };
}

/** Rejections from the runtime become Errors carrying the Go message. */
async function call<T>(p: PromiseLike<T>): Promise<T> {
  try {
    return await p;
  } catch (err) {
    if (err instanceof Error) throw err;
    const msg = typeof err === "string" ? err : (err as { message?: string })?.message ?? String(err);
    throw new Error(msg);
  }
}

/**
 * This window's name as Go knows it (apps/zenmark/windows.go): "main", or
 * "editor:<path>" for an editor window (shell windowKind reads the same URL).
 */
function ownWindowName(): string {
  const q = new URLSearchParams(typeof location === "undefined" ? "" : location.search);
  const path = q.get("path") ?? "";
  return q.get("window") === "editor" && path ? `editor:${path}` : "main";
}
const ownName = ownWindowName();

/** Single-argument Emit data arrives as is; several arguments as an array. */
const LOG_LEVELS = ["debug", "info", "warn", "error"];
const LOG_SOURCES = ["app", "plugin"];

/** Log entries from the Go side; anything that is not an entry is dropped. */
function logEntries(list: unknown): LogEntry[] {
  if (!Array.isArray(list)) return [];
  return list.filter((e): e is Record<string, any> => Boolean(e) && typeof e === "object" && typeof e.seq === "number").map((e) => ({
    seq: e.seq,
    time: typeof e.time === "number" ? e.time : 0,
    level: LOG_LEVELS.includes(e.level) ? e.level : "info",
    source: LOG_SOURCES.includes(e.source) ? e.source : "app",
    message: String(e.message ?? ""),
  }));
}

function payload(data: unknown): unknown {
  return Array.isArray(data) && data.length === 1 ? data[0] : data;
}

function buildOptions(o: Raw): BuildOptions {
  const out: BuildOptions = { out: String(o?.out ?? ""), portable: o?.portable !== false, drafts: o?.drafts === true, clean: o?.clean === true, print: o?.print !== false, scheme: o?.scheme === "light" || o?.scheme === "dark" ? o.scheme : "auto" };
  if (o?.lini === "auto" || o?.lini === "static" || o?.lini === "browser") out.lini = o.lini; // only where the folder or a build said
  if (o?.theme && typeof o.theme === "object") out.theme = themeForm(o.theme);
  return out;
}

function themeForm(t: Raw): ThemeForm {
  const s = (v: unknown) => (typeof v === "string" ? v : "");
  return { name: s(t?.name), accent: s(t?.accent), text: s(t?.text), background: s(t?.background), fontBody: s(t?.fontBody), fontUI: s(t?.fontUI), logo: s(t?.logo), favicon: s(t?.favicon), footer: s(t?.footer), css: s(t?.css) };
}

function themeInfo(t: Raw): ThemeInfo {
  const status = ["on", "blocked", "undecided", "invalid"].includes(t?.status) ? t!.status : "invalid";
  return { id: String(t?.id ?? ""), description: String(t?.description ?? ""), source: t?.source === "folder" ? "folder" : "builtin", status, problem: String(t?.problem ?? "") };
}

function pdfOptions(o: Raw): PdfOptions {
  return { out: String(o?.out ?? ""), drafts: o?.drafts === true, cover: o?.cover !== false, open: o?.open !== false, pageSize: String(o?.pageSize || "auto"), margins: String(o?.margins || "0.5in"), header: String(o?.header ?? ""), footer: String(o?.footer ?? "") };
}

/** The page setup the Go side takes as text: the form's values, or today's defaults. */
function withSetup<T extends PdfOptions>(o: T) {
  return { ...o, pageSize: o.pageSize || "auto", margins: o.margins ?? "0.5in", header: o.header ?? "", footer: o.footer ?? "" };
}

/** The system the app runs on, as the Wails runtime was told it when the page loaded (no user-agent check). */
export function hostPlatform(env: unknown = (globalThis as { _wails?: { environment?: { OS?: unknown } } })._wails?.environment): Platform {
  const os = (env as { OS?: unknown } | undefined)?.OS;
  return os === "windows" || os === "linux" ? os : "darwin";
}

const api: Api = {
  // Read each time: the native side sets the environment as the page loads, maybe after this module ran.
  get platform() { return hostPlatform(); },
  async startup(): Promise<Startup> {
    const s = (await call(Zen.Startup())) as Raw;
    const out: Startup = { workspace: workspace(s?.workspace), page: s?.page ?? "", mode: s?.mode === "edit" ? "edit" : "read" };
    if (typeof s?.error === "string" && s.error) out.error = s.error;
    const addons = addonInfos(s?.addons);
    if (addons.length) out.addons = addons;
    api.addons = addons; // the views gate their add-on UI on it (hasAddon)
    const build = buildInfo(s?.build, addons);
    if (build) out.build = build;
    api.build = build; // Settings › This build and the theme read it
    return out;
  },
  async pickFolder() {
    return workspace((await call(Zen.PickFolder())) as Raw);
  },
  async appReady() {
    await Events.Emit("app:ready", null);
    // Go answers app:shown once the window is on screen; it may already have shown it (its 2 s fallback).
    await Promise.race([windowShown, new Promise((r) => setTimeout(r, 3000))]);
  },
  async cancelOpen() {
    await call(Zen.CancelOpen());
  },
  async reload() {
    return workspace((await call(Zen.Reload())) as Raw);
  },
  async openEnclosingFolder() {
    await call(Zen.OpenEnclosingFolder());
  },
  async closeFolder() {
    const r = (await call(Zen.CloseFolder())) as unknown;
    return Array.isArray(r) ? Boolean(r[0]) : Boolean(r);
  },
  async siteTemplates() {
    const list = ((await call(Zen.SiteTemplates())) ?? []) as Raw[];
    return list.map((t) => ({
      id: String(t?.id ?? ""), name: String(t?.name ?? ""), description: String(t?.description ?? ""), version: String(t?.version ?? ""),
      ask: (Array.isArray(t?.ask) ? t.ask : []).map((a: Raw) => ({ key: String(a?.key ?? ""), label: String(a?.label ?? ""), default: String(a?.default ?? ""), ...(a?.type === "boolean" ? { type: "boolean" } : {}) })),
      builtin: t?.builtin === true, update: String(t?.update ?? ""), error: String(t?.error ?? ""),
    }));
  },
  async blueprintTree(id) {
    const t = ((await call(Zen.BlueprintTree(id))) ?? {}) as Record<string, any>;
    const list = (x: unknown): string[] => (Array.isArray(x) ? x.map(String) : []);
    const needs = (n: Raw) => ({ layouts: list(n?.layouts), plugins: list(n?.plugins) });
    const nodes = (xs: unknown): BlueprintNode[] => (Array.isArray(xs) ? xs : []).filter(Boolean).map((n: Record<string, any>) => ({
      role: (["home", "section", "index"].includes(n.role) ? n.role : "page") as BlueprintNode["role"],
      title: String(n.title ?? ""), file: String(n.file ?? ""), template: String(n.template ?? ""), layout: String(n.layout ?? ""),
      plugins: list(n.plugins), note: String(n.note ?? ""), children: nodes(n.children),
    }));
    return { nodes: nodes(t.nodes), needs: needs(t.needs), written: needs(t.written), missing: needs(t.missing), notes: list(t.notes) };
  },
  async pickSiteFolder() {
    return String((await call(Zen.PickSiteFolder())) ?? "");
  },
  async createSite(id, dir, values) {
    const s = (await call(Zen.CreateSite(id, dir, values))) as Raw;
    return { workspace: workspace(s?.workspace), page: s?.page ?? "", mode: s?.mode === "edit" ? "edit" : "read" };
  },
  async newBlueprint(id, from) {
    return String((await call(Zen.NewBlueprint(id, from))) ?? "");
  },
  async saveBlueprint(id, keepPages) {
    const r = ((await call(Zen.SaveBlueprint(id, keepPages))) as Raw | null) ?? {};
    return { path: String(r.path ?? ""), sections: Number(r.sections ?? 0), pages: Number(r.pages ?? 0), templates: strings(r.templates), notes: strings(r.notes) };
  },
  async checkBlueprint(id) {
    const r = ((await call(Zen.CheckBlueprint(id))) as Raw | null) ?? {};
    return {
      id: String(r.id ?? id), pages: Number(r.pages ?? 0), errors: Number(r.errors ?? 0), warnings: Number(r.warnings ?? 0), notes: strings(r.notes),
      problems: (Array.isArray(r.problems) ? r.problems : []).map((p: Raw) => ({
        page: String(p?.page ?? ""), line: Number(p?.line ?? 0), severity: (p?.severity === "error" ? "error" : "warning") as "error" | "warning",
        rule: String(p?.rule ?? ""), message: String(p?.message ?? ""), fix: String(p?.fix ?? ""),
      })),
    };
  },
  async addSection(title, template, folder) {
    const r = ((await call(Zen.AddSection(title, template, folder))) as Raw | null) ?? {};
    return { folder: String(r.folder ?? ""), files: strings(r.files) };
  },
  async revealTemplates() {
    await call(Zen.RevealTemplates());
  },
  async templatesDir() {
    return String((await call(Zen.TemplatesDir())) ?? "");
  },
  async pageTemplates() {
    const list = ((await call(Zen.PageTemplates())) ?? []) as Raw[];
    return list.map((t) => ({
      id: String(t?.id ?? ""), name: String(t?.name ?? ""), description: String(t?.description ?? ""), version: String(t?.version ?? ""), layout: String(t?.layout ?? ""),
      category: String(t?.category || "other"), categoryLabel: String(t?.categoryLabel || "Other"),
      source: (t?.source === "folder" || t?.source === "custom" ? t.source : "builtin") as "builtin" | "custom" | "folder",
      edited: t?.edited === true,
      path: String(t?.path ?? ""),
      fields: (Array.isArray(t?.fields) ? t.fields : []).map((f: Raw) => ({ name: String(f?.name ?? ""), type: String(f?.type ?? ""), required: f?.required === true, default: String(f?.default ?? "") })),
      outline: (Array.isArray(t?.outline) ? t.outline : []).map((o: Raw) => ({ depth: Number(o?.depth ?? 0), text: String(o?.text ?? "") })),
      skeleton: String(t?.skeleton ?? ""), update: String(t?.update ?? ""), error: String(t?.error ?? ""),
      rules: (Array.isArray(t?.rules) ? t.rules : []).map(String),
      plugins: (Array.isArray(t?.plugins) ? t.plugins : []).map(String),
      usedBy: (Array.isArray(t?.usedBy) ? t.usedBy : []).map(String),
      layoutRequires: (Array.isArray(t?.layoutRequires) ? t.layoutRequires : []).map(String),
    }));
  },
  async updateTemplate(kind, id) {
    const r = (await call(Zen.UpdateTemplate(kind, id))) as Raw;
    return { path: String(r?.path ?? ""), inPlace: r?.inPlace === true };
  },
  async catalogItems() {
    return catalogItems(await call(Zen.CatalogItems()));
  },
  async catalogCheck() {
    return catalogItems(await call(Zen.CatalogCheck()));
  },
  async catalogInstall(id) {
    return catalogResults(await call(Zen.CatalogInstall(id)));
  },
  async catalogUpdate(ids) {
    return catalogResults(await call(Zen.CatalogUpdate(ids)));
  },
  async catalogUseNew(id) {
    await call(Zen.CatalogUseNew(id));
  },
  async catalogKeepMine(id) {
    await call(Zen.CatalogKeepMine(id));
  },
  async catalogDiff(id) {
    const list = ((await call(Zen.CatalogDiff(id))) ?? []) as Raw[];
    return list.map((c) => ({ path: String(c?.path ?? ""), status: String(c?.status ?? ""), diff: String(c?.diff ?? "") }));
  },
  async catalogSources() {
    return catalogSources(await call(Zen.CatalogSources()));
  },
  async catalogSetSource(e) {
    return catalogSources(await call(Zen.CatalogSetSource(e)));
  },
  async revealPageTemplates() {
    await call(Zen.RevealPageTemplates());
  },
  async copyPageTemplate(id) {
    return String((await call(Zen.CopyPageTemplate(id))) ?? "");
  },
  async openPageTemplate(id) {
    await call(Zen.OpenPageTemplate(id));
  },
  async buildOptions() {
    return buildOptions((await call(Zen.BuildOptions())) as Raw);
  },
  async buildWebsite(o) {
    const r = (await call(Zen.BuildWebsite(o))) as Raw;
    return {
      out: String(r?.out ?? ""), pages: Number(r?.pages ?? 0), files: Number(r?.files ?? 0), millis: Number(r?.millis ?? 0), cancelled: r?.cancelled === true,
      warnings: (Array.isArray(r?.warnings) ? r.warnings : []).map((w: Raw) => ({ path: String(w?.path ?? ""), message: String(w?.message ?? "") })),
    };
  },
  async cancelBuild() {
    await call(Zen.CancelBuild());
  },
  async saveBuildDefaults(o, confirm) {
    return String((await call(Zen.SaveBuildDefaults(o, confirm))) ?? "");
  },
  async pickBuildFolder() {
    return String((await call(Zen.PickBuildFolder())) ?? "");
  },
  async themes() {
    const r = (await call(Zen.Themes())) as Raw;
    return (Array.isArray(r) ? r : []).map(themeInfo);
  },
  async themeTrust(id, allow) {
    await call(Zen.ThemeTrust(id, allow));
  },
  async pickThemeFile(kind) {
    return String((await call(Zen.PickThemeFile(kind))) ?? "");
  },
  async previewTheme(o) {
    await call(Zen.PreviewTheme(o as never));
  },
  async openBuiltSite(out) {
    await call(Zen.OpenBuiltSite(out));
  },
  async revealBuiltSite(out) {
    await call(Zen.RevealBuiltSite(out));
  },
  async printPage() {
    await call(Zen.PrintPage());
  },
  async printSite() {
    await call(Zen.PrintSite());
  },
  async printWindow(title, paper) {
    await call(Zen.PrintWindow(title, paper));
  },
  async exportPdf(title, auto) {
    return String((await call(Zen.ExportPDF(title, auto === true))) ?? "");
  },
  async pdfDefaults() {
    return pdfOptions((await call(Zen.PDFDefaults())) as Raw);
  },
  async savePdfDefaults(o, confirm) {
    return String((await call(Zen.SavePDFDefaults(withSetup(o), confirm))) ?? "");
  },
  async pickPdfFile() {
    return String((await call(Zen.PickPDFFile())) ?? "");
  },
  async runPdfExport(o) {
    await call(Zen.RunPDFExport(withSetup(o)));
  },
  async previewPdf(o) {
    await call(Zen.PreviewPDF(withSetup(o)));
  },
  async openExport() {
    await call(Zen.OpenExport());
  },
  async pdfExportFailed(message) {
    await call(Zen.PDFExportFailed(message));
  },
  async revealExport() {
    await call(Zen.RevealExport());
  },
  async printReady(late) {
    await call(HeadlessService.PrintReady(late));
  },
  async printFailed(message) {
    await call(HeadlessService.PrintFailed(message));
  },
  async dialects() {
    return dialectInfos(await call(Zen.Dialects()));
  },
  async setDialect(id, on) {
    await call(Zen.SetDialect(id, on));
  },
  async checks() {
    return checkInfos(await call(Zen.Checks()));
  },
  async setCheck(id, which, on) {
    await call(Zen.SetCheck(id, which, on));
  },
  async dialectHint() {
    const id = await call(Zen.DialectHint());
    return typeof id === "string" ? id : "";
  },
  async dismissDialectHint(id) {
    await call(Zen.DismissDialectHint(id));
  },
  async reorderNav(parent, paths) {
    await call(Zen.ReorderNav(parent, paths));
  },
  async setNavHidden(path, hidden) {
    await call(Zen.SetNavHidden(path, hidden));
  },
  async revealInFinder(path) {
    await call(Zen.RevealInFinder(path));
  },
  async fileTree() {
    const t = (await call(Zen.FileTree())) as FileTree | null;
    return { nodes: t?.nodes ?? [], omitted: t?.omitted ?? 0 };
  },
  async structureErrors() {
    const l = (await call(Zen.StructureErrors())) as string[] | null;
    return Array.isArray(l) ? l.filter((x) => typeof x === "string") : [];
  },
  async search(query, o) {
    const r = (await call(Zen.Search(query, o))) as SearchResult | null;
    return { pages: (r?.pages ?? []).map((p) => ({ ...p, matches: p.matches ?? [] })), total: r?.total ?? 0, truncated: !!r?.truncated, skipped: r?.skipped ?? 0 };
  },
  async page(path) {
    return page((await call(Zen.Page(path))) as Raw);
  },
  async source(path) {
    return (await call(Zen.Source(path))) ?? "";
  },
  async preview(path, content) {
    return page((await call(Zen.Preview(path, content))) as Raw);
  },
  async save(path, content) {
    await call(Zen.Save(path, content));
    // The main window re-renders even when file watching is unavailable.
    void Events.Emit("editor:saved", { path });
  },
  async openExternal(url) {
    return Boolean(await call(Zen.OpenExternal(url)));
  },
  async openConfig(which) {
    await call(Zen.OpenConfig(which));
  },
  async createPage(name, layout) {
    return String((await call(Zen.CreatePage(name, layout))) ?? "");
  },
  async createPageFrom(name, template, title) {
    return String((await call(Zen.CreatePageFrom(name, template, title))) ?? "");
  },
  async pageTemplateFor(name) {
    return String((await call(Zen.PageTemplateFor(name))) ?? "");
  },
  async suggestPageName(folder) {
    return String((await call(Zen.SuggestPageName(folder))) ?? "");
  },
  async glossaryFolders() {
    return strings(await call(Zen.GlossaryFolders()));
  },
  async newTerm(folder, term) {
    const r = ((await call(Zen.NewTerm(folder, term))) as Raw | null) ?? {};
    return { path: String(r.path ?? ""), existed: Boolean(r.existed) };
  },
  async selectionInfo(path, text) {
    const r = ((await call(Zen.SelectionInfo(path, text))) as Raw | null) ?? {};
    return { misspelt: Boolean(r.misspelt), term: String(r.term ?? ""), glossaries: strings(r.glossaries) };
  },
  async addWord(word, global) {
    await call(Zen.AddWord(word, global));
  },
  async removeWord(word, global) {
    await call(Zen.RemoveWord(word, global));
  },
  async agents() {
    const list = ((await call(Zen.Agents())) as Raw[] | null) ?? [];
    return list.map((x) => { const a: Raw = x ?? {}; return { id: String(a.id ?? ""), command: String(a.command ?? ""), found: Boolean(a.found), default: Boolean(a.default), allowed: Boolean(a.allowed), preset: Boolean(a.preset), kind: a.kind === "endpoint" ? "endpoint" as const : a.kind === "preset" || a.preset ? "preset" as const : "run" as const, endpoint: a.endpoint ? String(a.endpoint) : undefined, model: a.model ? String(a.model) : undefined, ...(typeof a.maxTokens === "number" && a.maxTokens > 0 ? { maxTokens: a.maxTokens } : {}) }; });
  },
  async pickImport() {
    return importFiles(await call(Zen.PickImport()));
  },
  async addImportFiles(id) {
    return importFiles(await call(Zen.AddImportFiles(id)));
  },
  async setImportRoles(id, roles) {
    await call(Zen.SetImportRoles(id, roles));
  },
  async fixImport(id, f) {
    const r = ((await call(Zen.FixImport(id, { text: f.text, folder: f.folder, name: f.name, field: f.field ?? "", value: f.value ?? "", section: f.section ?? "" }))) as Raw | null) ?? {};
    return { text: String(r.text ?? ""), line: Number(r.line ?? 0), checks: importChecks(r.checks) };
  },
  async importTemplateFor(folder) {
    return String((await call(Zen.ImportTemplateFor(folder))) ?? "");
  },
  async importPrompt(id, o) {
    return String((await call(Zen.ImportPrompt(id, o))) ?? "");
  },
  async importAllow(id, o) {
    await call(Zen.ImportAllow(id, o));
  },
  async startImport(id, o) {
    return String((await call(Zen.StartImport(id, o))) ?? "");
  },
  async importDraft(id) {
    const r = ((await call(Zen.ImportDraft(id))) as Raw | null) ?? {};
    return {
      folder: String(r.folder ?? ""),
      name: String(r.name ?? ""),
      text: String(r.text ?? ""),
      folders: ((r.folders as Raw[] | null) ?? []).map((f) => ({ path: String(f?.path ?? ""), title: String(f?.title ?? "") })),
      check: strings(r.check),
      checks: importChecks(r.checks),
      pictures: ((r.pictures as Raw[] | null) ?? []).map((p) => ({
        photo: Number(p?.photo ?? 0), box: ((p?.box as unknown[] | null) ?? []).map(Number), role: String(p?.role ?? ""),
        step: Number(p?.step ?? 0), alt: String(p?.alt ?? ""), src: String(p?.src ?? ""), source: Number(p?.source ?? 0),
      })),
      steps: Number(r.steps ?? 0),
      stepHeading: String(r.stepHeading ?? ""),
    };
  },
  async importName(id, folder, name) {
    return String((await call(Zen.ImportName(id, folder, name))) ?? "");
  },
  async saveImport(id, s) {
    return String((await call(Zen.SaveImport(id, s))) ?? "");
  },
  async cancelImport(id) {
    await call(Zen.CancelImport(id));
  },
  async agentPrompt(r) {
    return String((await call(Zen.AgentPrompt(r as never))) ?? "");
  },
  async allowAgent(id) {
    await call(Zen.AllowAgent(id));
  },
  async forgetAgent(id) {
    await call(Zen.ForgetAgent(id));
  },
  async setDefaultAgent(id) {
    await call(Zen.SetDefaultAgent(id));
  },
  async askAgent(agent, r) {
    return String((await call(Zen.AskAgent(agent, r as never))) ?? "");
  },
  async cancelAgent(id) {
    await call(Zen.CancelAgent(id));
  },
  async shareSelection(path, title, text) {
    await call(Zen.ShareSelection(path, title, text));
  },
  async assistCheck(path, before, after) {
    const r = ((await call(Zen.AssistCheck(path, before, after))) ?? {}) as Record<string, any>;
    const list = (Array.isArray(r.New) ? r.New : Array.isArray(r.new) ? r.new : []) as Record<string, any>[];
    return { new: list.map((p) => ({ line: Number(p.Line ?? p.line ?? 0), message: String(p.Message ?? p.message ?? "") })), fixed: Number(r.Fixed ?? r.fixed ?? 0) };
  },
  async openEditor(path) {
    await call(Zen.OpenEditor(path));
  },
  draft(path, content) {
    void Events.Emit("editor:draft", { path, content });
  },
  async lint(path, content) {
    return lintResult((await call(Zen.Lint(path, content))) as Raw);
  },
  async pageInfo(path) {
    const r: Raw = ((await call(Zen.PageInfo(path))) as Raw | null) ?? {};
    return { path: String(r.path ?? path), absPath: String(r.absPath ?? ""), size: Number(r.size) || 0, modTime: Number(r.modTime) || 0, birthTime: Number(r.birthTime) || 0 };
  },
  async plugins() {
    const list = (await call(Zen.Plugins())) as Raw[] | null;
    return (list ?? []).filter((p): p is Record<string, any> => Boolean(p)).map(pluginInfo);
  },
  async layouts() {
    const list = (await call(Zen.Layouts())) as Raw[] | null;
    return (list ?? []).filter((l): l is Record<string, any> => Boolean(l)).map(layoutInfo);
  },
  async layoutTrust(id, allow) {
    await call(Zen.LayoutTrust(id, allow));
  },
  async layoutStorageGet(id, key) {
    return (await call(Zen.LayoutStorageGet(id, key))) || "null";
  },
  async layoutStorageSet(id, key, json) {
    await call(Zen.LayoutStorageSet(id, key, json));
  },
  async layoutStorageKeys(id, prefix) {
    const list = (await call(Zen.LayoutStorageKeys(id, prefix))) as string[] | null;
    return (list ?? []).map(String);
  },
  async updateStatus() {
    return updateStatus(await call(UpdatesService.UpdateStatus()));
  },
  async checkForUpdates() {
    return updateStatus(await call(UpdatesService.CheckForUpdates()));
  },
  async downloadUpdate() {
    await call(UpdatesService.DownloadUpdate());
  },
  async restartToUpdate() {
    await call(UpdatesService.RestartToUpdate());
  },
  async openReleasePage() {
    await call(UpdatesService.OpenReleasePage());
  },
  async setUpdatePrefs(p) {
    return updateStatus(await call(UpdatesService.SetUpdatePrefs(p)));
  },
  async pluginTrust(id, allow) {
    await call(Zen.PluginTrust(id, allow));
  },
  async pluginStorageGet(id, key) {
    return (await call(Zen.PluginStorageGet(id, key))) || "null";
  },
  async pluginStorageSet(id, key, json) {
    await call(Zen.PluginStorageSet(id, key, json));
  },
  async pluginInvoke(id, page, json) {
    return (await call(Zen.PluginInvoke(id, page, json))) ?? "";
  },
  async pluginStorageKeys(id, prefix) {
    const list = (await call(Zen.PluginStorageKeys(id, prefix))) as string[] | null;
    return (list ?? []).map(String);
  },
  async pluginStream(id, page, json) {
    return String((await call(Zen.PluginStream(id, page, json))) ?? "");
  },
  async pluginCancel(callId) {
    await call(Zen.PluginCancel(callId));
  },
  async logs(since) {
    return logEntries((await call(Zen.Logs(since))) as Raw[] | null);
  },
  onLog(fn) {
    // The Go side sends a batch (an array); the runtime hands a one-entry batch over unwrapped.
    return Events.On("log:entry", (e: { data: unknown }) => {
      const d = e.data;
      const list = logEntries(Array.isArray(d) && d.length === 1 && Array.isArray(d[0]) ? d[0] : Array.isArray(d) ? d : d ? [d] : []);
      if (list.length) fn(list);
    });
  },
  on(event: "workspace:changed" | "page:changed" | "workspace:opened" | "page:draft" | "plugin:stream" | "plugins:changed" | "layouts:changed" | "menu:new-page" | "menu:new-from-file" | "menu:settings" | "menu:close-folder" | "workspace:opening" | "menu:new-site" | "menu:build-website" | "build:progress" | "pdf:export" | "menu:print-page" | "menu:find" | "menu:find-next" | "menu:find-previous" | "menu:zoom-in" | "menu:zoom-out" | "menu:zoom-reset" | "menu:search-folder" | "menu:selection-actions" | "menu:agent-panel" | "dictionary:changed" | "agents:changed" | "catalog:changed" | "menu:updates" | "updates:changed" | "agent:output" | "import:files", fn: (p: any) => void): () => void {
    if (event === "agent:output") {
      return Events.On("agent:output", (e: { data: unknown }) => {
        const d = payload(e.data) as { id?: unknown; text?: unknown; done?: unknown; error?: unknown } | null;
        if (typeof d?.id !== "string" || !d.id) return;
        fn({ id: d.id, text: typeof d.text === "string" ? d.text : "", done: d.done === true, error: typeof d.error === "string" ? d.error : "" });
      });
    }
    if (event === "import:files") {
      return Events.On("import:files", (e: { data: unknown }) => {
        const d = payload(e.data) as Raw | null;
        fn({ ...importFiles(d), error: String(d?.error ?? "") });
      });
    }
    if (event === "menu:updates") return Events.On("menu:updates", () => fn(undefined));
    if (event === "updates:changed") return Events.On("updates:changed", (e: { data: unknown }) => fn(updateStatus(payload(e.data) as Raw)));
    if (event === "menu:new-page") return Events.On("menu:new-page", () => fn(undefined));
    if (event === "menu:new-from-file") return Events.On("menu:new-from-file", () => fn(undefined));
    if (event === "menu:settings") return Events.On("menu:settings", () => fn(undefined));
    if (event === "menu:close-folder") return Events.On("menu:close-folder", () => fn(undefined));
    if (event === "menu:new-site") return Events.On("menu:new-site", () => fn(undefined));
    if (event === "menu:build-website") return Events.On("menu:build-website", () => fn(undefined));
    if (event === "menu:print-page") return Events.On("menu:print-page", () => fn(undefined));
    if (event === "menu:find" || event === "menu:find-next" || event === "menu:find-previous") return Events.On(event, () => fn(undefined));
    if (event === "menu:selection-actions" || event === "menu:agent-panel" || event === "dictionary:changed" || event === "agents:changed" || event === "catalog:changed") return Events.On(event, () => fn(undefined));
    if (event === "menu:zoom-in" || event === "menu:zoom-out" || event === "menu:zoom-reset") return Events.On(event, () => fn(undefined));
    if (event === "build:progress") {
      return Events.On("build:progress", (e: { data: unknown }) => {
        const d = payload(e.data) as { done?: unknown; total?: unknown } | null;
        fn({ done: typeof d?.done === "number" ? d.done : 0, total: typeof d?.total === "number" ? d.total : 0 });
      });
    }
    if (event === "pdf:export") {
      return Events.On("pdf:export", (e: { data: unknown }) => {
        const d = payload(e.data) as { path?: unknown; error?: unknown } | null;
        fn({ ...(typeof d?.path === "string" && d.path ? { path: d.path } : {}), ...(typeof d?.error === "string" && d.error ? { error: d.error } : {}) });
      });
    }
    if (event === "layouts:changed") return Events.On("layouts:changed", () => fn(undefined));
    if (event === "plugins:changed") return Events.On("plugins:changed", () => fn(undefined));
    if (event === "plugin:stream") {
      return Events.On("plugin:stream", (e: { data: unknown }) => {
        const d = payload(e.data) as { call?: unknown; chunk?: unknown; done?: unknown; error?: unknown } | null;
        if (typeof d?.call !== "string" || !d.call) return;
        fn({ call: d.call, chunk: typeof d.chunk === "string" ? d.chunk : "", done: d.done === true, error: typeof d.error === "string" ? d.error : "" });
      });
    }
    if (event === "page:draft") {
      return Events.On("editor:draft", (e: { data: unknown; sender?: string }) => {
        if (e.sender === ownName) return;
        const d = payload(e.data) as { path?: unknown; content?: unknown } | null;
        if (typeof d?.path !== "string" || !d.path) return;
        fn({ path: d.path, content: typeof d.content === "string" ? d.content : null });
      });
    }
    if (event === "workspace:opening") {
      const phases = ["reading", "indexing", "done", "failed"];
      return Events.On("workspace:opening", (e: { data: unknown }) => {
        const d = payload(e.data) as { name?: unknown; phase?: unknown; done?: unknown; total?: unknown } | null;
        if (typeof d?.phase !== "string" || !phases.includes(d.phase)) return;
        fn({
          name: typeof d.name === "string" ? d.name : "",
          phase: d.phase,
          done: typeof d.done === "number" ? d.done : 0,
          total: typeof d.total === "number" ? d.total : 0,
        });
      });
    }
    if (event === "page:changed") {
      const deliver = (e: { data: unknown }) => {
        const d = payload(e.data) as { path?: string; dependent?: boolean } | null;
        fn(d?.dependent === true ? { path: d.path ?? "", dependent: true } : { path: d?.path ?? "" });
      };
      const offChanged = Events.On("page:changed", deliver);
      const offSaved = Events.On("editor:saved", (e: { data: unknown; sender?: string }) => {
        if (e.sender !== ownName) deliver(e);
      });
      return () => {
        offChanged();
        offSaved();
      };
    }
    return Events.On(event, (e: { data: unknown }) => {
      const d = payload(e.data);
      if (event === "workspace:opened") {
        const s = d as { workspace?: Raw; page?: string; mode?: string } | null;
        const w = s?.workspace ? workspace(s.workspace) : null;
        if (w) fn({ workspace: w, page: s?.page ?? "", mode: s?.mode === "edit" ? "edit" : "read" });
      } else {
        const w = workspace(d as Raw);
        if (w) fn(w);
      }
    });
  },
};

/**
 * Window close handshake (app/services behaviour 11, per window since
 * ui/editor-window). Go emits app:before-close naming the window; the named
 * window dispatches a cancelable "zen:before-close" DOM event (ui/editor
 * prevents it while dirty and calls detail.close() after Save/Discard or
 * detail.cancel() on Cancel). Nobody objecting closes at once; otherwise Go is
 * told the user is being asked. Wails sets each reply's sender to this window.
 */
Events.On("app:before-close", (e: { data: unknown }) => {
  const target = (payload(e.data) as { window?: string } | null)?.window;
  if (target && target !== ownName) return;
  let answered = false;
  const reply = (name: string) => () => {
    if (answered) return;
    answered = true;
    void Events.Emit(name, null);
  };
  const close = reply("app:close");
  const ev = new CustomEvent("zen:before-close", { cancelable: true, detail: { close, cancel: reply("app:close-cancel") } });
  if (window.dispatchEvent(ev)) close();
  else void Events.Emit("app:close-pending", null);
});

/** Done in an editor window: close it through the handshake above. */
window.addEventListener("zen:close-window", () => void Window.Close());

export default api;
