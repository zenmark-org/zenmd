// The typed client for the Go services. Types and the Api interface mirror
// docs/wiki/PLAN.md "Service API" exactly; UI features import only from here.
import type { CatalogChange, CatalogItem, CatalogResult, CatalogSource, CatalogSourceEdit, AgentInfo, AgentOutput, AgentRequest, AssistCheck, FileTree, SearchOptions, SearchResult, NewTermResult, AddonInfo, Alert, BuildInfo, CheckInfo, DialectInfo, Draft, KitHost, LayoutSource, LintResult, OpenProgress, Page, PageInfo, PluginStreamEvent, SelectionInfo, Workspace as KitWorkspace } from "@zenmd/kit";
import type { UpdatePrefs, UpdateStatus } from "../shell/updates";
import { createFakeApi, sampleWorkspace, type FakeOptions } from "./fake";
import { inApp, wailsReady } from "./detect";

/** One built-in or external plugin as Settings lists it (core/extplugins). */
export type PluginSnippet = { title: string; markdown: string };
/** One option a plugin reads from the config or a page's frontmatter. */
export type PluginOption = { name: string; type: string; default: unknown; description: string };
export type PluginInfo = {
  id: string; version: string; description: string;
  source: "builtin" | "folder" | "user";
  status: "on" | "off" | "blocked" | "undecided" | "invalid";
  /** What it runs, as lines for people: a backend command line, "scripts in the page". */
  runs: string[];
  /** Why an invalid plugin was rejected, "" otherwise. */
  problem: string;
  /** What it is made of: Go built into zen, a program zen runs, scripts and styles only, or one Tengo file zen runs itself. */
  kind: "program" | "page" | "script" | "builtin";
  /** Its group in Settings › Plugins: an id such as "figures", and the label the engine gives it ("Figures and data"). */
  category: string; categoryLabel: string;
  /** What the plugin says about itself: a summary and snippets to copy into a page (Settings › Plugins). */
  help: { summary: string; snippets: PluginSnippet[] };
  /** What it adds: block, inline and layout names, and its options. */
  blocks: string[]; inlines: string[]; layouts: string[];
  options: PluginOption[];
};
/** A frontmatter field a layout's template reads (core/layouts). */
export type LayoutField = { name: string; type: string; description: string };
/** One built-in or external layout as Settings and New Page list it (core/layouts). */
export type LayoutInfo = {
  id: string; version: string; description: string;
  source: LayoutSource;
  status: "on" | "off" | "blocked" | "undecided" | "invalid";
  kind: "layout";
  /** It has an HTML template / a page script (what it can do decides the trust prompt). */
  hasTemplate: boolean; hasScript: boolean;
  fields: LayoutField[]; options: PluginOption[];
  help: { summary: string; snippets: PluginSnippet[] };
  /** Why an invalid layout was rejected, or a note about a valid one (an unknown category); "" otherwise. */
  problem: string;
  /** The group Settings lists it under: an id of the engine's fixed list ("other" for none) and its label. */
  category: string; categoryLabel: string;
};
/** error: the folder given at launch did not open (workspace is then null). */
export type Startup = { workspace: Workspace | null; page: string; mode: "read" | "edit"; error?: string; addons?: AddonInfo[]; build?: BuildInfo };
/** A site template (core/init): a folder of preset files in the templates folder. */
export type SiteTemplate = {
  id: string; name: string; description: string; version: string;
  ask: { key: string; label: string; default: string; type?: string }[];
  builtin: boolean; update: string; error: string;
  /** What it is made of (Settings › Blueprints › Made of): filled when the tree has been asked for (blueprintTree). */
  tree?: BlueprintTree;
};
/** Layouts and plugins a blueprint needs (specs/engine/blueprint-hierarchy). */
export type BlueprintNeeds = { layouts: string[]; plugins: string[] };
/** One page of a blueprint: the home, a section, a section's index or a page, with its page template, layout and plugins. */
export type BlueprintNode = {
  role: "home" | "section" | "index" | "page";
  /** With {{…}} left as written. */
  title: string; file: string;
  /** The page template id; "" only for a page made from a bare layout. */
  template: string; layout: string; plugins: string[];
  /** "" or the advice for an old key. */
  note: string;
  children: BlueprintNode[];
};
/** What a blueprint is made of, in sidebar order, and what it needs: worked out from its page templates. */
export type BlueprintTree = { nodes: BlueprintNode[]; needs: BlueprintNeeds; written: BlueprintNeeds; missing: BlueprintNeeds; notes: string[] };
/** A page template (Settings › Templates): where it comes from, its fields, structure outline and skeleton. */
/** A chosen file of New from Photo or File… (ui/import-window). Go keeps its path; the frontend names it by id. */
export type ImportSource = {
  id: number;
  name: string;
  kind: "photo" | "text";
  /** A photo is its prepared picture as a data: address; "" for a text file. */
  photo: string;
  /** A text file's first lines; "" for a photo. */
  preview: string;
  /** "recipe" (read by the agent), "dish", "step" or "" (not used). */
  role: string;
  step: number;
};
export type ImportRole = { id: number; role: string; step: number };
/** What was chosen; id is "" when the choosing was cancelled. kind is "text" with a text file. */
export type ImportFiles = {
  id: string;
  kind: "photos" | "text";
  files: ImportSource[];
  templates: { id: string; name: string; dish: boolean; original: boolean }[];
  keepOriginal: boolean;
};
/** agent "" is the default one. */
export type ImportOptions = { agent: string; template: string };
/** A picture found in what was read; source is the id of the file it is in. */
export type ImportPicture = { photo: number; box: number[]; role: string; step: number; alt: string; src?: string; source?: number };
export type ImportCheck = { kind: "field" | "section" | "unsure" | "name" | "other"; text: string; field: string; section: string; quote: string; value: string };
export type ImportDraft = { folder: string; name: string; text: string; folders: { path: string; title: string }[]; check: string[]; checks?: ImportCheck[]; pictures?: ImportPicture[]; steps?: number; stepHeading?: string };
export type ImportSave = { folder: string; name: string; text: string; keepOriginal: boolean; pictures?: Omit<ImportPicture, "src" | "source">[] };
/** A fix in the draft's text: a field's value or a section to add; with neither, the checks are worked out again. */
export type ImportFix = { text: string; folder: string; name: string; field?: string; value?: string; section?: string };
/** line is that of an added section, from 1; 0 for none. */
export type ImportFixed = { text: string; line: number; checks: ImportCheck[] };

export type PageTemplate = {
  id: string; name: string; description: string; version: string; layout: string;
  /** The plugins its structure uses, beside its layout. */
  plugins: string[];
  /** The ids of the blueprints that use it. */
  usedBy: string[];
  /** The plugins its layout itself requires. */
  layoutRequires: string[];
  /** The group Settings lists it under: an id of the engine's fixed list ("other" for none) and its label. */
  category: string; categoryLabel: string;
  /** builtin: Zenmark's own (no copy on this Mac, or an installed copy in templates/pages); custom: a file you added to templates/pages; folder: the open folder's .zen/templates. */
  source: "builtin" | "custom" | "folder";
  /** An installed copy of a built-in template that you edited. */
  edited: boolean;
  /** The file, "" for a built-in one. */
  path: string;
  fields: { name: string; type: string; required: boolean; default: string }[];
  /** The structure: of the template, one line each, depth 0 at the top level. */
  outline: { depth: number; text: string }[];
  skeleton: string;
  /** A newer built-in version than the installed copy, "" for none. */
  update: string;
  error: string;
  /** The open folder's path rules (.zenmd.yml templates:) that use it. */
  rules: string[];
};
/** What an update did: path has the new version; inPlace when it replaced an untouched copy, else it is beside an edited one (.new). */
export type TemplateUpdate = { path: string; inPlace: boolean };
/** What Save This Folder as Blueprint… made (zenmd blueprint save). */
export type BlueprintSaved = { path: string; sections: number; pages: number; templates: string[]; notes: string[] };
export type BlueprintProblem = { page: string; line: number; severity: "error" | "warning"; rule: string; message: string; fix: string };
/** The blueprint's preview: zenmd blueprint check, a folder made from the blueprint checked, and the notes on how it is made. */
export type BlueprintCheck = { id: string; pages: number; errors: number; warnings: number; problems: BlueprintProblem[]; notes: string[] };
/** What Add Section… made (the section's folder) and changed, as paths from the open folder. */
export type SectionAdded = { folder: string; files: string[] };
/** Build Website (ui/static-build). */
/** The PDF form's options (apps/zenmark exportpdf.go); out is absolute from the app, and the form may send a path relative to the folder. */
export type PdfOptions = { out: string; drafts: boolean; cover: boolean; open: boolean; pageSize?: string; margins?: string; header?: string; footer?: string };
/** A PDF export or preview of the form: the options, and whether it is only the open page and the pages under it. */
export type PdfRun = PdfOptions & { section: boolean };
/** How an Export PDF of the form ended (the pdf:export event): the file, or the error. */
export type PdfExported = { path?: string; error?: string };
/** The website's colours: auto follows the reader's system, light is black on white, dark is white on black (export.theme.scheme). */
export type Scheme = "auto" | "light" | "dark";
/** How Lini figures are drawn in an export: auto makes images when the add-on and tool are there, static needs them, browser always draws in the browser (export.lini). */
export type LiniMode = "auto" | "static" | "browser";
/** lini is only there in a build with the lini add-on. */
export type BuildOptions = { out: string; portable: boolean; drafts: boolean; clean: boolean; print: boolean; scheme: Scheme; lini?: LiniMode; theme?: ThemeForm };
/** The Theme part of Settings › Export › Website (export.theme): an empty field is not set. css is the folder's own stylesheet. */
export type ThemeForm = { name: string; accent: string; text: string; background: string; fontBody: string; fontUI: string; logo: string; favicon: string; footer: string; css: string };
/** A site theme: a built-in, or the folder's own (.zen/themes/<id>/), which is used only once allowed. */
export type ThemeInfo = { id: string; description: string; source: "builtin" | "folder"; status: "on" | "blocked" | "undecided" | "invalid"; problem: string };
export type BuildWarning = { path: string; message: string };
export type BuildResult = { out: string; pages: number; files: number; warnings: BuildWarning[]; millis: number; cancelled: boolean };
export type BuildProgress = { done: number; total: number };
/** The layout id File › New Page passes: "" is a plain page. */
export type PageLayout = string;

/** The data types the kit declares (kit/ui/src/host.ts); the app's api speaks them. */
export type { AddonInfo, AgentInfo, AgentOutput, AgentRequest, Alert, BuildInfo, CheckInfo, Crumb, DialectInfo, Draft, FileNode, FileTree, SearchMatch, SearchOptions, SearchPage, SearchResult, LayoutSource, LintResult, NavNode, OpenProgress, Page, PageInfo, PageLayoutRef, PluginStreamEvent, SelectionInfo } from "@zenmd/kit";
/** The open folder; `title` and `logo` are what the sidebar header shows (ui/nav-panel). */
export type Workspace = KitWorkspace & {
  /** The home page's first heading, else the folder's name. */
  title?: string;
  /** "/_ws/<path>" of the folder's logo; "" for Zenmark's mark. */
  logo?: string;
};

/** The page, source, preview, save, lint, draft and openEditor calls are KitHost (the kit's side); the storage, invoke, stream, cancel and openExternal calls are RuntimeHost, the runtime's side. */
export interface Api extends KitHost {
  /** The add-ons of this build (kit/addons): set by startup(), which the shell calls before any view is shown. */
  addons?: readonly AddonInfo[];
  /** The assembly of this build (kit/assembly): set by startup() together with the add-ons. */
  build?: BuildInfo;
  /** The markdown dialects of the build with the open folder's choice (engine/dialects). */
  dialects(): Promise<DialectInfo[]>;
  setDialect(id: string, on: boolean): Promise<void>;
  /** The dialect the open folder looks written for and has not turned on or dismissed; "" for none. */
  dialectHint(): Promise<string>;
  dismissDialectHint(id: string): Promise<void>;
  /** The checks of the build with their values in config.yml and .zenmd.yml (ui/check-settings). */
  checks(): Promise<CheckInfo[]>;
  setCheck(id: string, which: "global" | "workspace", on: boolean): Promise<void>;
  startup(): Promise<Startup>;
  pickFolder(): Promise<Workspace | null>; // native folder dialog; null also when the opening was cancelled
  /** Stops the folder that is opening; the one open before stays. */
  cancelOpen(): Promise<void>;
  /** The main window's first screen is drawn (and its fonts, logo and background have loaded or failed): Go shows the hidden window. Resolves once it is on screen. */
  appReady(): Promise<void>;
  /** File › Close Folder: editor windows close first (each asks about unsaved changes); false when one kept its changes. */
  closeFolder(): Promise<boolean>;
  /** The sidebar's Open Enclosing Folder (⇧⌘O) of a file opened alone: Go opens its project folder at the page and sends workspace:opened. */
  openEnclosingFolder(): Promise<void>;
  // Site templates (core/init)
  siteTemplates(): Promise<SiteTemplate[]>;
  /** What blueprint id is made of and needs (Settings › Blueprints). */
  blueprintTree(id: string): Promise<BlueprintTree>;
  /** The native folder panel with New Folder enabled; "" when cancelled. */
  pickSiteFolder(): Promise<string>;
  /** Creates the site in dir (nothing is overwritten) and opens it. */
  createSite(id: string, dir: string, values: Record<string, string>): Promise<Startup>;
  /** Starts a blueprint in the blueprints folder (zenmd blueprint new), from the blueprint `from` when given; returns its folder. */
  newBlueprint(id: string, from: string): Promise<string>;
  /** Makes a blueprint of the open folder (zenmd blueprint save); keepPages is "all", "none" or a comma list of pages. */
  saveBlueprint(id: string, keepPages: string): Promise<BlueprintSaved>;
  /** Builds the blueprint into a temporary folder and checks it (zenmd blueprint check). */
  checkBlueprint(id: string): Promise<BlueprintCheck>;
  /** Adds a section to the open folder (zenmd blueprint add-section); template and folder may be "". */
  addSection(title: string, template: string, folder: string): Promise<SectionAdded>;
  /** Shows templates/blueprints in Finder. */
  revealTemplates(): Promise<void>;
  /** The templates folder (it holds blueprints/ and pages/), "" when there is none. */
  templatesDir(): Promise<string>;
  // Page templates (Settings › Templates)
  pageTemplates(): Promise<PageTemplate[]>;
  /** Brings a newer built-in blueprint or page template to the user's copy: in place when it has no edits, else as <id>.new beside it. */
  updateTemplate(kind: "blueprint" | "page", id: string): Promise<TemplateUpdate>;
  // The template catalog (Settings › Templates, New from Blueprint…; specs/engine/template-catalog)
  /** What is installed and what the catalogs last checked list, from the cache (no network). */
  catalogItems(): Promise<CatalogItem[]>;
  /** Asks the sources now (index and signature only) and lists the result; a source that fails is reported by catalogSources. */
  catalogCheck(): Promise<CatalogItem[]>;
  /** Downloads, checks and installs template id (with the page templates a blueprint needs). */
  catalogInstall(id: string): Promise<CatalogResult[]>;
  /** Installs the newer version of each id: in place when it has no edits, else as <id>.new beside it. */
  catalogUpdate(ids: string[]): Promise<CatalogResult[]>;
  /** The new version beside an edited copy becomes the template; yours is kept as <id>.old. */
  catalogUseNew(id: string): Promise<void>;
  /** Deletes the new version beside an edited copy; this version is not offered again. */
  catalogKeepMine(id: string): Promise<void>;
  /** The files that differ between your copy and the new version beside it. */
  catalogDiff(id: string): Promise<CatalogChange[]>;
  catalogSources(): Promise<CatalogSource[]>;
  /** Adds, removes, turns on or off a source (config.yml). An unsigned source needs confirmed. */
  catalogSetSource(e: CatalogSourceEdit): Promise<CatalogSource[]>;
  /** Shows templates/pages in Finder. */
  revealPageTemplates(): Promise<void>;
  /** Writes the template to the open folder's .zen/templates/<id>.yml and returns that path. */
  copyPageTemplate(id: string): Promise<string>;
  /** Opens the template's file (in templates/pages or the folder's own) in the editor. */
  openPageTemplate(id: string): Promise<void>;
  // Build Website (ui/static-build)
  buildOptions(): Promise<BuildOptions>;
  buildWebsite(o: BuildOptions): Promise<BuildResult>;
  cancelBuild(): Promise<void>;
  /** Without confirm: the preview text, nothing written. With it: writes .zenmd.yml. */
  saveBuildDefaults(o: BuildOptions, confirm: boolean): Promise<string>;
  pickBuildFolder(): Promise<string>;
  /** The site themes (engine/export-theme). */
  themes(): Promise<ThemeInfo[]>;
  /** Allows (after the native question) or blocks a folder theme. */
  themeTrust(id: string, allow: boolean): Promise<void>;
  /** The file panel in the folder for a logo, favicon or stylesheet; the path relative to the folder, "" when cancelled. */
  pickThemeFile(kind: "logo" | "favicon" | "css"): Promise<string>;
  /** Builds into a temporary folder and opens its home page in the browser. */
  previewTheme(o: BuildOptions): Promise<void>;
  openBuiltSite(out: string): Promise<void>;
  revealBuiltSite(out: string): Promise<void>;
  // Print (ui/print)
  printPage(): Promise<void>;
  printSite(): Promise<void>;
  /** Opens the print panel for the calling window (window.print() does nothing in the macOS web view). paper: a4, letter…, "" for the system's default. */
  printWindow(title: string, paper: string): Promise<void>;
  // Export PDF (app/export)
  /** Shows the save panel and writes the preview's document there; the path, "" when cancelled. title only names the job. With auto: the file the form chose, no panel (the preview of Export PDF in the form). */
  exportPdf(title: string, auto?: boolean): Promise<string>;
  /** The folder's PDF defaults (export.pdf), for the form and the preview. */
  pdfDefaults(): Promise<PdfOptions>;
  /** Without confirm: the preview text, nothing written. With it: writes export.pdf in .zenmd.yml. */
  savePdfDefaults(o: PdfOptions, confirm: boolean): Promise<string>;
  /** The native save panel for Choose…; "" when cancelled. */
  pickPdfFile(): Promise<string>;
  /** Export PDF of the form: returns once the work has begun; the pdf:export event says how it ended. */
  runPdfExport(o: PdfRun): Promise<void>;
  /** Preview… of the form: the print preview with these options. */
  previewPdf(o: PdfRun): Promise<void>;
  /** Opens the file the last export wrote. */
  openExport(): Promise<void>;
  /** Export PDF of the form: the preview could not prepare the document. */
  pdfExportFailed(message: string): Promise<void>;
  /** Shows the file the last export wrote in Finder. */
  revealExport(): Promise<void>;
  /** Export mode of the preview: the document is laid out (late: blocks not ready in time). */
  printReady(late: string[]): Promise<void>;
  /** Export mode of the preview: the document could not be prepared. */
  printFailed(message: string): Promise<void>;
  // Sidebar menu and reordering (ui/sidebar-menu)
  /** Saves the order of the page siblings under `parent` ("" for the top level) in their frontmatter (nav.order); the new tree arrives as workspace:changed. */
  reorderNav(parent: string, paths: string[]): Promise<void>;
  /** Writes nav.hidden: true (or removes it) in the page's frontmatter. */
  setNavHidden(path: string, hidden: boolean): Promise<void>;
  /** Shows a page or folder of the open folder in Finder. */
  revealInFinder(path: string): Promise<void>;
  /** The open folder as it is on disk, with each page's place in the Pages tree (ui/files-view). */
  fileTree(): Promise<FileTree>;
  /** The pages with structure errors, for the sidebar's error mark. */
  structureErrors(): Promise<string[]>;
  /** Finds text in every page of the open folder (ui/folder-search). */
  search(query: string, o: SearchOptions): Promise<SearchResult>;
  page(path: string): Promise<Page>;
  source(path: string): Promise<string>;
  preview(path: string, content: string): Promise<Page>; // render unsaved text
  save(path: string, content: string): Promise<void>;
  /** Opens the page in its own editor window, or focuses the one already open (ui/editor-window). */
  openEditor(path: string): Promise<void>;
  /** Vale alerts for path: the unsaved content, or the file on disk when content is "" (ui/lint). */
  lint(path: string, content: string): Promise<LintResult>;
  /** Size, times and full path of the page's file (ui/inspector). */
  pageInfo(path: string): Promise<PageInfo>;
  /** Shows the page's file in Finder (ui/inspector). */
  revealInFinder(path: string): Promise<void>;
  /**
   * Shares an editor's unsaved text with the other windows so the reader
   * follows it live; null when the draft is gone (saved, discarded, closed).
   */
  draft(path: string, content: string | null): void;
  /**
   * Opens the global config.yml or the folder's .zenmd.yml in zen's editor
   * window (as page zen:config/global or zen:config/workspace), creating it
   * from a commented template if missing.
   */
  openConfig(which: "global" | "workspace"): Promise<void>;
  /**
   * File › New Page: creates name (".md" added when missing; folders inside
   * the workspace are created) from the layout's template and resolves to its
   * path. Rejects when the file exists or the name is not allowed.
   */
  createPage(name: string, layout: PageLayout): Promise<string>;
  /**
   * New Page with a template: creates name from the page template (its layout, required fields and skeleton; the
   * title is the file name's when ""), and resolves to its path. "" lets the folder's path rule decide, "none"
   * makes a plain page whatever the rules say. Rejects when the file exists or the template does not.
   */
  createPageFrom(name: string, template: string, title: string): Promise<string>;
  /** The page template a path rule of the open folder gives the page name ("" for none; never for index.md or README.md). */
  pageTemplateFor(name: string): Promise<string>;
  /** The name New Page offers in folder ("releases/"): v<next version> where the folder's path rule is release-notes, "" elsewhere. */
  suggestPageName(folder: string): Promise<string>;
  /** The folders that have a glossary index, for New Term… in the sidebar menu. */
  glossaryFolders(): Promise<string[]>;
  /** New Term…: <folder>/<slug>.md from the term template ("" is the top level); an existing term is not touched. */
  newTerm(folder: string, term: string): Promise<NewTermResult>;
  /** The selection menu (ui/selection-menu): what the engine knows about the text selected in `path`. */
  selectionInfo(path: string, text: string): Promise<SelectionInfo>;
  /** Adds a word to the dictionary of the open folder, or of every folder (global). Rejects without the editor feature. */
  addWord(word: string, global: boolean): Promise<void>;
  /** Takes the word out again (Undo of the status line). */
  removeWord(word: string, global: boolean): Promise<void>;
  /** The agents of config.yml with whether each program was found and whether this very command is allowed (ui/selection-menu, phase 2). */
  agents(): Promise<AgentInfo[]>;
  /** The exact text that asking sends to the agent, built in Go: the first-use dialog shows it. */
  agentPrompt(r: AgentRequest): Promise<string>;
  /** Remembers that the agent, as its command is now, may receive text. */
  allowAgent(id: string): Promise<void>;
  /** Takes the permission back (Settings › Agents › Forget Permission). */
  forgetAgent(id: string): Promise<void>;
  /** Writes agents.default in config.yml. */
  setDefaultAgent(id: string): Promise<void>;
  /** Starts the agent ("" is the default) and answers with the request's id; the answer follows as agent:output events. Rejects with a message holding AGENT_NOT_ALLOWED when it was not allowed. */
  askAgent(agent: string, r: AgentRequest): Promise<string>;
  /** Stops the request and the programs the agent started. */
  cancelAgent(id: string): Promise<void>;
  /** Share with Agents: the text, its page and title go to `zenmd mcp` for this folder; "" stops sharing. */
  shareSelection(path: string, title: string, text: string): Promise<void>;
  /** Checks an answer before it is accepted (phase 2f): the problems the page would have with it, against the ones it has now. */
  assistCheck(path: string, before: string, after: string): Promise<AssistCheck>;
  /** Every built-in and external plugin, for Settings › Plugins (ui/plugins). */
  plugins(): Promise<PluginInfo[]>;
  /** Every built-in and external layout, for Settings › Layouts and File › New Page (core/layouts). */
  layouts(): Promise<LayoutInfo[]>;
  /** Records the user's Allow (true) or Block (false) for an external layout and reloads. */
  layoutTrust(id: string, allow: boolean): Promise<void>;
  /** Records the user's Allow (true) or Block (false) for an external plugin and reloads. */
  pluginTrust(id: string, allow: boolean): Promise<void>;
  /** Zenmark updates itself (feature "updates", app/updates): where the update is. A note and "updated to" are given once. */
  updateStatus(): Promise<UpdateStatus>;
  /** Checks at once, whatever the Check setting says. */
  checkForUpdates(): Promise<UpdateStatus>;
  /** Downloads and checks the update found (Download: ask). */
  downloadUpdate(): Promise<void>;
  /** Quits the normal way and installs the ready update (a folder that cannot be written opens the checked disk image). */
  restartToUpdate(): Promise<void>;
  /** Opens the releases page, for a build that cannot install the update itself. */
  openReleasePage(): Promise<void>;
  /** Saves updates.check, updates.download and updates.install in config.yml. */
  setUpdatePrefs(p: UpdatePrefs): Promise<UpdateStatus>;
  /** A catalog check or install finished: Settings › Templates and its update count read the catalog again. */
  on(event: "catalog:changed", fn: () => void): () => void;
  on(event: "workspace:changed", fn: (w: Workspace) => void): () => void;
  /** Also delivered when another window saved the page ("editor:saved"). */
  on(event: "page:changed", fn: (e: { path: string; dependent?: boolean }) => void): () => void;
  /** The app opened another folder (Finder "Open With", File > Open Folder). */
  on(event: "workspace:opened", fn: (s: Startup) => void): () => void;
  /** Chunks and the end of plugin streams, of every window (call ids are random; see plugins/runtime.ts). */
  /** The external plugin set or a trust decision changed (or a folder was opened): reload plugin scripts and styles. */
  on(event: "plugins:changed", fn: () => void): () => void;
  /** The layout set or a layout trust decision changed: render the page again (core/layouts). */
  on(event: "layouts:changed", fn: () => void): () => void;
  on(event: "plugin:stream", fn: (e: PluginStreamEvent) => void): () => void;
  /** Another window's unsaved text for a page (see draft); content null = draft gone. */
  on(event: "page:draft", fn: (d: Draft) => void): () => void;
  /** File › New Page… (⌘N) in the app menu: show the New Page dialog. */
  on(event: "menu:new-page", fn: () => void): () => void;
  /** Zen › Settings… (⌘,): show Settings in the main window. */
  on(event: "menu:settings", fn: () => void): () => void;
  /** Every change of the update state (checking, downloading, ready, …), of every window. */
  on(event: "updates:changed", fn: (s: UpdateStatus) => void): () => void;
  /** Zenmark › Check for Updates…: show Settings › Updates. */
  on(event: "menu:updates", fn: () => void): () => void;
  /** File › Close Folder (⇧⌘W) in the app menu: close the folder, back to the home screen. */
  on(event: "menu:close-folder", fn: () => void): () => void;
  on(event: "workspace:opening", fn: (p: OpenProgress) => void): () => void;
  on(event: "menu:new-site", fn: () => void): () => void;
  on(event: "menu:build-website", fn: () => void): () => void;
  on(event: "build:progress", fn: (p: BuildProgress) => void): () => void;
  on(event: "pdf:export", fn: (r: PdfExported) => void): () => void;
  on(event: "menu:print-page", fn: () => void): () => void;
  /** Edit › Find… (⌘F), Find Next (⌘G), Find Previous (⇧⌘G): sent to every window, the one in front acts (ui/find). */
  on(event: "menu:find" | "menu:find-next" | "menu:find-previous", fn: () => void): () => void;
  /** View › Actual Size, Zoom In, Zoom Out (⌘0, ⌘+, ⌘−): sent to every window, the one in front steps the zoom (ui/accessibility). */
  on(event: "menu:zoom-in" | "menu:zoom-out" | "menu:zoom-reset" | "menu:search-folder", fn: () => void): () => void;
  /** Edit › Selection Actions… (⇧⌘A) and a word added to or removed from the dictionary, in any window (ui/selection-menu). */
  on(event: "menu:selection-actions" | "menu:agent-panel" | "dictionary:changed" | "agents:changed", fn: () => void): () => void;
  /** New from Photo or File…: the file chooser, then the files kept under an id (engine/page-import). */
  pickImport(): Promise<ImportFiles>;
  /** The chooser again: what is picked is appended. id is "" when it was cancelled. */
  addImportFiles(id: string): Promise<ImportFiles>;
  /** Each file's role; a file that is not named is removed. */
  setImportRoles(id: string, roles: ImportRole[]): Promise<void>;
  /** A fix in the draft, and the checks of the new text. Nothing is written. */
  fixImport(id: string, fix: ImportFix): Promise<ImportFixed>;
  /** Files dropped on the window were added to the open import, or error says why not. */
  on(event: "import:files", fn: (e: ImportFiles & { error: string }) => void): () => void;
  /** The template the path rules give a page of folder; "" when you choose. */
  importTemplateFor(folder: string): Promise<string>;
  /** The exact text startImport sends. */
  importPrompt(id: string, options: ImportOptions): Promise<string>;
  /** Allows the agent what this import sends: photos have their own permission. */
  importAllow(id: string, options: ImportOptions): Promise<void>;
  /** Reads the files: the request's id at once, the answer as agent:output events. */
  startImport(id: string, options: ImportOptions): Promise<string>;
  importDraft(id: string): Promise<ImportDraft>;
  /** name, or name-2 and so on when it is taken in folder. */
  importName(id: string, folder: string, name: string): Promise<string>;
  /** Writes the page and its pictures, or nothing; the page's path. */
  saveImport(id: string, save: ImportSave): Promise<string>;
  cancelImport(id: string): Promise<void>;
  on(event: "menu:new-from-file", fn: () => void): () => void;
  /** What a running agent printed, a piece at a time, then its end (ui/selection-menu, phase 2). */
  on(event: "agent:output", fn: (e: AgentOutput) => void): () => void;
}

/**
 * What `api/wails.ts` (owned by app/services) may export; the first one found
 * is used: a default export, `wailsApi`, `api`, or a `createWailsApi()` factory.
 */
type WailsModule = { default?: Api; wailsApi?: Api; api?: Api; createWailsApi?: () => Api };

// A glob instead of an import so the build works while wails.ts does not exist,
// and lazy so the generated bindings are only loaded inside the Wails webview.
const wailsModules = import.meta.glob<WailsModule>("./wails.ts");

/**
 * The Wails implementation inside the app, the in-memory fake in a browser.
 * Inside the app it waits for Wails to be ready and never falls back to the
 * fake (zenmark-org/zenmd#1): it fails instead, and main.ts says so.
 */
export async function getApi(): Promise<Api> {
  const load = wailsModules["./wails.ts"];
  if (inApp()) {
    if (!(await wailsReady())) console.warn("zen: Wails was not ready after 5 s; trying anyway");
    if (!load) throw new Error("this build has no Wails backend (api/wails.ts)");
    const m = await load();
    const api = m.default ?? m.wailsApi ?? m.api ?? m.createWailsApi?.();
    if (!api) throw new Error("api/wails.ts exports no api");
    return api;
  }
  return createFakeApi(devOptions());
}

/**
 * Browser development (vite, no Go): an editor window starts in the sample
 * workspace, and a tiny stand-in for Vale flags a few misspellings so the
 * lint marks and console can be seen. Tests build their own fakes.
 */
function devOptions(): FakeOptions {
  const q = new URLSearchParams(typeof location === "undefined" ? "" : location.search);
  const typos: Record<string, string> = { teh: "the", sentnce: "sentence", speling: "spelling", applicaton: "application" };
  const lint = (_path: string, content: string): LintResult => {
    const alerts: Alert[] = [];
    content.split("\n").forEach((line, i) => {
      for (const m of Array.from(line.matchAll(/[A-Za-z]+/g))) {
        const fix = typos[m[0].toLowerCase()];
        if (!fix) continue;
        const col = Array.from(line.slice(0, m.index)).length + 1;
        alerts.push({
          line: i + 1, col, endCol: col + m[0].length - 1, severity: "error", check: "Vale.Spelling",
          message: `Did you really mean '${m[0]}'?`, match: m[0],
          description: `Probably a typo for "${fix}". (Development stand-in for Vale.)`, link: "https://vale.sh/docs/checks/spelling",
        });
      }
      if (/\bvery\b/i.test(line)) {
        const at = line.toLowerCase().indexOf("very");
        alerts.push({ line: i + 1, col: at + 1, endCol: at + 4, severity: "warning", check: "Dev.Weasel", message: "Avoid 'very'.", match: line.slice(at, at + 4), description: "", link: "" });
      }
    });
    return { available: true, alerts };
  };
  const layout = (id: string, source: "builtin" | "folder" | "user", status: LayoutInfo["status"], description: string, more: Partial<LayoutInfo> = {}): LayoutInfo => ({
    id, version: "1.0.0", description, source, status, kind: "layout", hasTemplate: false, hasScript: false, problem: "", category: "other", categoryLabel: "Other", fields: [], options: [],
    help: { summary: "", snippets: [] }, ...more,
  });
  const frontmatter = (id: string, extra = "") => `---\nlayout: ${id}\n${extra}---\n# Title\n\nText.`;
  const layouts: LayoutInfo[] = [
    layout("article", "builtin", "on", "The reading view: a single column.", { category: "pages", categoryLabel: "General pages", help: { summary: "The default look: a reading column.", snippets: [{ title: "A plain page", markdown: frontmatter("article") }] } }),
    layout("post", "builtin", "on", "A blog post with cover, date and author.", { category: "pages", categoryLabel: "General pages",
      hasTemplate: true,
      fields: [{ name: "date", type: "date", description: "Publication date" }, { name: "author", type: "string", description: "" }, { name: "cover", type: "image", description: "Workspace image shown on top" }, { name: "tags", type: "list", description: "" }],
      options: [{ name: "toc", type: "bool", default: true, description: "Show an on-page contents list." }],
      help: { summary: "Cover, title, byline and tags above the text.", snippets: [{ title: "A post", markdown: frontmatter("post", "date: 2026-11-17\nauthor: Ada\n") }] },
    }),
    layout("docs", "builtin", "on", "Documentation: contents rail, Prev / Next.", { category: "docs", categoryLabel: "Technical documentation", hasTemplate: true, help: { summary: "A docs page with an on-page contents rail.", snippets: [{ title: "A docs page", markdown: frontmatter("docs") }] } }),
    layout("slides", "builtin", "on", "A presentation: --- starts the next slide.", { category: "present", categoryLabel: "Presentations and courses", hasScript: true, help: { summary: "Turns a page into slides.", snippets: [{ title: "A deck", markdown: frontmatter("slides") }] } }),
    layout("memo", "folder", "undecided", "A memo with to, from and date.", {
      hasTemplate: true, fields: [{ name: "to", type: "string", description: "Recipient" }, { name: "from", type: "string", description: "" }, { name: "date", type: "date", description: "" }],
      help: { summary: "A short memo.", snippets: [{ title: "A memo", markdown: frontmatter("memo", "to: Ann\nfrom: Bo\n") }] },
    }),
    layout("zine", "folder", "on", "Two columns and a big title.", { hasTemplate: true, hasScript: true }),
  ];
  const noHelp = { help: { summary: "", snippets: [] }, blocks: [], inlines: [], layouts: [], options: [] };
  return {
    layouts,
    plugins: [
      {
        id: "codeblock", version: "0.1.0", description: "Code blocks: syntax colours and Copy and Wrap buttons.", source: "builtin", status: "on", runs: [], problem: "", kind: "builtin", category: "code", categoryLabel: "Code",
        help: { summary: "Colours fenced code blocks by language and gives each a Copy and a Wrap button.", snippets: [{ title: "A coloured block", markdown: "```go\nfmt.Println(1)\n```" }, { title: "Line numbers", markdown: "---\nplugins:\n  codeblock: { lineNumbers: true }\n---\n# A page" }] },
        blocks: [], inlines: [], layouts: [],
        options: [{ name: "lineNumbers", type: "bool", default: false, description: "Show a line-number gutter." }, { name: "style", type: "string", default: "zen", description: "Highlight style." }],
      },
      {
        id: "diagram", version: "0.1.0", description: "Mermaid diagrams", source: "builtin", status: "on", runs: [], problem: "", kind: "builtin", category: "figures", categoryLabel: "Figures and data",
        help: { summary: "Draws mermaid diagrams.", snippets: [{ title: "A flowchart", markdown: "```mermaid\ngraph LR\n  A --> B\n```" }] },
        blocks: ["mermaid", "diagram"], inlines: [], layouts: [], options: [{ name: "theme", type: "string", default: "neutral", description: "mermaid theme: neutral, dark or default" }],
      },
      {
        id: "note", version: "0.1.0", description: "Callout boxes", source: "folder", status: "undecided", runs: ["./note.sh"], problem: "", kind: "program", category: "text", categoryLabel: "Text and notes",
        help: { summary: "Callout boxes.", snippets: [{ title: "A note", markdown: ":::note{title=\"Remember\"}\nHello.\n:::" }] },
        blocks: ["note", "warning"], inlines: [], layouts: [], options: [],
      },
      { id: "calc", version: "0.1.0", description: "", source: "folder", status: "on", runs: ["bc -l"], problem: "", kind: "program", category: "other", categoryLabel: "Other", ...noHelp },
    ],
    lint: { available: true, alerts: [] },
    devLint: lint,
    misspelt: Object.keys(typos).flatMap((w) => [w, w[0].toUpperCase() + w.slice(1)]),
    ...(q.get("window") === "editor" ? { startup: { workspace: sampleWorkspace(), page: q.get("path") ?? "", mode: "edit" as const } } : {}),
  };
}
