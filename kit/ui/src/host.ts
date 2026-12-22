// What the kit needs from an app: the data types of a folder session and the
// host interface the shared UI calls. An app's own Api (apps/zenmark/frontend/src/api)
// extends KitHost with its own methods; the kit imports nothing from an app.
import type { PluginStreamEvent, RuntimeHost } from "@zenmd/runtime";
import type { Platform } from "./shell/platform";

export type NavNode = { title: string; path: string; kind: "page" | "group" | "file"; children: NavNode[] }; // "file": an image of the Files view
/** One row of the sidebar's Files view (ui/files-view): a folder (path ends in "/"), a page or an image as it is on disk. */
export type FileNode = { name: string; title: string; path: string; kind: "folder" | "page" | "image"; nav?: "tree" | "other" | "hidden"; version?: string; children?: FileNode[] };
/** Folder search (ui/folder-search): the options, a match (its line and column in the file, the cut line, the match within it in UTF-16 units, its occurrence number on the page), a page's matches, and the whole result. */
export type SearchOptions = { case: boolean; word: boolean; hidden: boolean };
export type SearchMatch = { line: number; col: number; text: string; from: number; to: number; nth: number };
export type SearchPage = { path: string; title: string; hidden?: boolean; matches: SearchMatch[] };
export type SearchResult = { pages: SearchPage[]; total: number; truncated: boolean; skipped: number };
/** The Files view: the listing, and how many files were left out past the cap. */
export type FileTree = { nodes: FileNode[]; omitted: number };
export type Workspace = {
  root: string; name: string; home: string; tree: NavNode[]; // home: "" or "index.md" / "README.md"
  /** The folder's settings file in use: ".zenmd.yml", or the old name while only that file exists. */
  configFile?: string;
  /** Set when one markdown file was opened on its own (app/single-file): the folder is not scanned and `tree` has the one page. */
  single?: boolean;
  /** The file's name when `single`. */
  file?: string;
};
/** What New Term… answers: the term's page, and whether it was there already. */
export type NewTermResult = { path: string; existed: boolean };
/**
 * What the selection menu asks about text selected in a page (ui/selection-menu): whether spelling marks the one word,
 * the page of the term the text names ("" for none) and the glossary folders of the open folder, the nearest to the page
 * first ("" is the top level).
 */
export type SelectionInfo = { misspelt: boolean; term: string; glossaries: string[] };
/**
 * One finished question of the box and its answer. `page` (phase 2g) is the page the turn saw, set only when it is not the page
 * the turn before saw; `nopage` says the turn was asked with the Page chip off. The engine works the diffs out from them.
 */
export type AgentTurn = { question: string; answer: string; page?: string; nopage?: boolean };
/**
 * What is asked of an agent (ui/selection-menu): the action, the page's title, the selected text, and for `ask` the question.
 * `chat` (phase 2d) is a question of the Agent panel's box: `text` is "", `question` is the question, `page` is the open page's
 * markdown source when the Page chip is on (never its path) and `history` the earlier turns of the conversation.
 */
export type AgentRequest = {
  action: "explain" | "fix" | "ask" | "chat" | "edit" | "insert";
  title: string;
  text: string;
  question?: string;
  page?: string;
  history?: AgentTurn[];
  /** Edit (phase 2e): what to change `text` to; the user's own words. */
  instruction?: string;
  /** Edit: `text` is the whole page being edited, not a selection (the limit is 48,000 characters, and it is never cut). */
  whole?: boolean;
  /**
   * Phase 2f. Edit: what `text` is, "selection" (the default), "section" or "page"; a section and a page have the page's limit.
   * Insert: `text` is the section the cursor is in, as context, and `line` the line the new text goes after.
   */
  target?: "selection" | "section" | "page";
  /**
   * The page being edited (edit and insert): its path in the folder and its whole text, and the lines of the target (`from`,
   * `to`; 1-based, inclusive; none is the whole page). Only the app reads them, to find the facts and the plugins' guide in
   * the open folder; the path never reaches the agent.
   */
  path?: string;
  from?: number;
  to?: number;
  line?: number;
  /** The conversation's secret (phase 2g): lower-case hex made when the conversation began; the data markers of every turn come from it. */
  marker?: string;
};
/** What checking an answer found (phase 2f): the problems the page would have that it has not now, and how many it fixes. */
export type AssistCheck = { new: { line: number; message: string }[]; fixed: number };
/**
 * An agent of config.yml: its command as it is shown, whether the program was found, the default, and whether this very command is
 * allowed. `kind` says what it is; a model server on this Mac (`"endpoint"`) has its `endpoint` address and `model` ("" is the one
 * the server was started with), its `command` is the address and model as text, and `found` is whether the server answers.
 */
export type AgentInfo = { id: string; command: string; found: boolean; default: boolean; allowed: boolean; preset: boolean; kind: "preset" | "run" | "endpoint"; endpoint?: string; model?: string; maxTokens?: number };
/** A piece of an answer (`text`), or the end (`done`, with the message of a failure in `error`). */
export type AgentOutput = { id: string; text: string; done: boolean; error: string };
/** What asking an agent that was not allowed answers with: the error's message holds it (engine/agents.NotAllowed). */
export const AGENT_NOT_ALLOWED = "agent not allowed";
export type Crumb = { title: string; path: string };
export type LayoutSource = "builtin" | "folder" | "user";
export type PageLayoutRef = { name: string; source: LayoutSource | "" };
/** One thing a page lacks against its page template or its layout's structure (engine/structure): Problems › Structure. */
export type StructureProblem = {
  rule: string; message: string; fix: string; severity: "error" | "warning" | "suggestion";
  /** 1-based line in the page file. */
  line: number;
  /** The id of the heading to mark (the one before a gap); "" for the top of the page. */
  anchor: string;
  /** Where it comes from: "template how-to" or "layout post". */
  source: string;
};
/** Why a page follows a page template (engine/session.TemplateWhy). "layout": no template, only its layout's structure; "opt-out": template: false. */
export type TemplateWhy = { source: "frontmatter" | "rule" | "option" | "layout" | "opt-out" | "none"; id?: string; rule?: string; layout?: string };
/** One named section of the page's template and whether the page has it. depth 0 is the top level; line is 1-based, 0 when missing. */
export type OutlineItem = { text: string; depth: number; present: boolean; optional: boolean; line: number; anchor: string };
export type Page = {
  path: string; title: string; html: string;
  frontmatter: Record<string, unknown>; breadcrumb: Crumb[];
  assets: { css: string[]; js: string[] }; warnings: string[];
  /** The layout the page is shown with (core/layouts): "article" when it has none; source "" for article. */
  layout: PageLayoutRef;
  /** Structure problems of the page; a Go side that has none sends nothing. */
  structure?: StructureProblem[];
  /** The page template the page follows and why (Page Info); absent from an older Go side. */
  template?: TemplateWhy;
  /** The template's named sections with what the page has (the editor's outline strip); [] when it follows none. */
  outline?: OutlineItem[];
};
/** workspace:opening — progress while a folder opens; the last one has phase "done" or "failed". */
export type OpenProgress = { name: string; phase: "reading" | "indexing" | "done" | "failed"; done: number; total: number };
/** One Vale finding (ui/lint). line is 1-based; col and endCol are 1-based rune columns, endCol inclusive. */
export type Alert = {
  line: number; col: number; endCol: number;
  severity: "error" | "warning" | "suggestion";
  check: string; message: string; match: string;
  /** Why the check flagged it ("" when Vale gives none) and an https link to read more (or ""). */
  description: string; link: string;
};
/** available is false when Vale is missing or linting is switched off: show nothing. */
export type LintResult = { available: boolean; alerts: Alert[] };
/** What the system knows about a page's file (the Inspector's File section). Times are Unix milliseconds, 0 when unknown. */
export type PageInfo = { path: string; absPath: string; size: number; modTime: number; birthTime: number };
/** An editor's unsaved text shared with other windows; content null = draft gone. */
export type Draft = { path: string; content: string | null };
export type { PluginStreamEvent };

/** One page check as the app reports it (Settings › Checks): what each config file says and what applies to the open folder. */
export type CheckInfo = { id: string; name: string; summary: string; global: boolean | null; folder: boolean | null; on: boolean };

/** An add-on the app was built with (kit/addons): shown in Settings › Add-ons; the UI of an add-on is gated on its id. */
export type AddonInfo = {
  id: string;
  name: string;
  summary: string;
  /** One line about the add-on as it is now (kit/addons Addon.Status), such as which tool it will run; shown muted under the summary. */
  status?: string;
};

/** What an app is built from (kit/assembly): shown in Settings › This build; `theme` becomes `data-app-theme` on the root element. */
export type BuildInfo = { app: string; features: string[]; addons: AddonInfo[]; plugins: string[]; layouts: string[]; templates: string[]; pageTemplates?: string[]; dialects: string[]; theme: string;
  /** The app's version ("dev" when unstamped), shown in Zenmark › About. */
  version?: string };

/** A markdown dialect of the build (engine/dialects) and whether the open folder uses it: Settings › Reader lists these. */
export type DialectInfo = { id: string; name: string; summary: string; on: boolean };

/** Whether the app was built with the add-on (`hasAddon(host, "vale")`): false when the host lists none. */
export function hasAddon(host: Pick<KitHost, "addons">, id: string): boolean {
  return host.addons?.some((a) => a.id === id) ?? false;
}

/** Whether the app has the feature (`hasFeature(host, "editor")`): true when the host does not say (no build info), so the default is everything. */
export function hasFeature(host: Pick<KitHost, "build">, id: string): boolean {
  return host.build ? host.build.features.includes(id) : true;
}

export type LogLevel = "debug" | "info" | "warn" | "error";
/**
 * One line of the Developer panel (ui/developer-tab). "app" and "plugin" come from the Go side
 * (seq counts there, time is Unix ms); "console" is the window's own console, counted in the window.
 */
export type LogEntry = { seq: number; time: number; level: LogLevel; source: "app" | "plugin" | "console"; message: string };

/** The storage, invoke, stream, cancel and openExternal calls (and the plugin events of `on`) are RuntimeHost, the runtime's side of this API. */
export interface KitHost extends RuntimeHost {
  /** The system the app runs on (packaging/windows): shortcut labels and the menu follow it (shell/platform.ts). Without it, macOS. */
  platform?: Platform;
  /** The add-ons of this build, in a fixed order; known once the app's startup has answered. Without the list there are none. */
  addons?: readonly AddonInfo[];
  /** The assembly of this build (add-ons, plugins, layouts, templates, theme); known once startup has answered. Hosts without one omit it. */
  build?: BuildInfo;
  /** The checks of this build with their state for the open folder (Settings › Checks). Without it every check counts as on, and the Inspector lists everything. */
  checks?(): Promise<CheckInfo[]>;
  /** The markdown dialects of this build with the open folder's choice (Settings › Reader); an app without them omits it. */
  dialects?(): Promise<DialectInfo[]>;
  /** Turns a dialect on or off for the open folder (writes its .zenmd.yml); refused in a read-only app. */
  setDialect?(id: string, on: boolean): Promise<void>;
  /** The id of a dialect the open folder looks written for and has not turned on or dismissed, "" for none (the hint above the page). */
  dialectHint?(): Promise<string>;
  /** "Not now" on the hint: remembered by the app for this folder, not written into the folder. */
  dismissDialectHint?(id: string): Promise<void>;
  page(path: string): Promise<Page>;
  source(path: string): Promise<string>;
  preview(path: string, content: string): Promise<Page>; // render unsaved text
  save(path: string, content: string): Promise<void>;
  /** Opens the page in its own editor window, or focuses the one already open (ui/editor-window). */
  openEditor(path: string): Promise<void>;
  /** Vale alerts for path: the unsaved content, or the file on disk when content is "" (ui/lint). Called only when the build has the "vale" add-on. */
  lint(path: string, content: string): Promise<LintResult>;
  /**
   * Shares an editor's unsaved text with the other windows so the reader
   * follows it live; null when the draft is gone (saved, discarded, closed).
   */
  draft(path: string, content: string | null): void;
  /** Size, times and full path of the page's file; hosts that cannot say omit it and the Inspector shows the path only. */
  pageInfo?(path: string): Promise<PageInfo>;
  /** Shows the page's file in Finder (or the system's file manager); omit when the host cannot. */
  revealInFinder?(path: string): Promise<void>;
  /** Opens the print panel for the calling window (window.print() does nothing in the macOS web view). paper: a4, letter…, "" for the system's default. */
  printWindow?(title: string, paper: string): Promise<void>;
  /** Export PDF… (app/export): the save panel, then the preview's document written as a PDF. The path, "" when cancelled; title only names the job. */
  exportPdf?(title: string, auto?: boolean): Promise<string>;
  /** The folder's PDF defaults (export.pdf): the preview starts from them. */
  pdfDefaults?(): Promise<{ out: string; drafts: boolean; cover: boolean; open: boolean }>;
  /** Auto export (Settings › Export › PDF › Export PDF): the preview could not prepare the document. */
  pdfExportFailed?(message: string): Promise<void>;
  /** Shows the file the last export wrote in Finder. It takes no path. */
  revealExport?(): Promise<void>;
  /** Export mode of the preview (`zenmd export pdf`): the document is laid out; late names the blocks that were not ready in time. */
  printReady?(late: string[]): Promise<void>;
  /** Export mode: the document could not be prepared; message is one short plain line. */
  printFailed?(message: string): Promise<void>;
  /**
   * The sidebar's context menu and drag reordering (ui/sidebar-menu); an app that leaves one out does not
   * get its menu item. reorderNav puts the page siblings under `parent` (the parent node's path, "" for the
   * top level and for "Other pages") in the order of `paths` and saves it in their frontmatter; the new
   * tree arrives as workspace:changed. setNavHidden writes nav.hidden. revealInFinder shows a page or folder.
   */
  reorderNav?(parent: string, paths: string[]): Promise<void>;
  setNavHidden?(path: string, hidden: boolean): Promise<void>;
  /** The open folder as it is on disk, with the Pages tree's mark on each page (ui/files-view); without it there is no Files view. */
  fileTree?(): Promise<FileTree>;
  /** The pages of the open folder with structure errors (not warnings or suggestions): the sidebar's error mark. */
  structureErrors?(): Promise<string[]>;
  /** Finds text in every page of the open folder (ui/folder-search); without it there is no search view. */
  search?(query: string, o: SearchOptions): Promise<SearchResult>;
  revealInFinder?(path: string): Promise<void>;
  /**
   * Glossaries (the glossary layout): the folders that have a glossary index ("" is the top level), and
   * New Term…, which writes <folder>/<slug>.md from the term template. A term that exists is not touched:
   * the answer has existed set, with its path. Only an app with the editor has newTerm.
   */
  glossaryFolders?(): Promise<string[]>;
  newTerm?(folder: string, term: string): Promise<NewTermResult>;
  /**
   * The selection menu (ui/selection-menu); an app that leaves one out does not get its item. selectionInfo answers in one
   * call what the items that depend on the engine need; addWord and removeWord write the dictionary: key of the open
   * folder's .zenmd.yml, or of config.yml with global, and the marks follow at once (dictionary:changed).
   */
  selectionInfo?(path: string, text: string): Promise<SelectionInfo>;
  addWord?(word: string, global: boolean): Promise<void>;
  removeWord?(word: string, global: boolean): Promise<void>;
  /**
   * The agents of the build (the `agents` feature, ui/selection-menu): the ones of config.yml, the exact text that asking
   * will send (agentPrompt, from the Go side), allowing one, asking it and cancelling. askAgent answers with the id of the
   * request at once; the answer follows as agent:output events. An agent that is not allowed is refused with an error
   * whose message holds AGENT_NOT_ALLOWED.
   */
  agents?(): Promise<AgentInfo[]>;
  agentPrompt?(r: AgentRequest): Promise<string>;
  /** Checks an answer before it is accepted (phase 2f): the page's problems with the answer in place against the page as it is. Rejects when it cannot say. */
  assistCheck?(path: string, before: string, after: string): Promise<AssistCheck>;
  allowAgent?(id: string): Promise<void>;
  askAgent?(agent: string, r: AgentRequest): Promise<string>;
  cancelAgent?(id: string): Promise<void>;
  /**
   * Share with Agents (phase 3): shares the selected text of a page, with its path and title, with the agents that read this folder
   * through `zenmd mcp`, for an hour or until the app quits. An empty text stops sharing. Sharing again replaces what was shared.
   */
  shareSelection?(path: string, title: string, text: string): Promise<void>;
  /** Reload (the sidebar button): the folder is scanned again, so files the watcher missed show up; the fresh workspace, null with no folder open. */
  reload?(): Promise<Workspace | null>;
  /** Also delivered when another window saved the page ("editor:saved"). */
  on(event: "page:changed", fn: (e: { path: string; dependent?: boolean }) => void): () => void;
  /** Another window's unsaved text for a page (see draft); content null = draft gone. */
  on(event: "page:draft", fn: (d: Draft) => void): () => void;
  /** The external plugin set or a trust decision changed (or a folder was opened): reload plugin scripts and styles. */
  on(event: "plugins:changed", fn: () => void): () => void;
  /** The layout set or a layout trust decision changed: render the page again (core/layouts). */
  on(event: "layouts:changed", fn: () => void): () => void;
  on(event: "plugin:stream", fn: (e: PluginStreamEvent) => void): () => void;
  /** The Developer panel's log from the Go side: the entries after sequence number `since`, oldest first. An app without it shows only the console. */
  logs?(since: number): Promise<LogEntry[]>;
  /** New Go-side log entries, in batches (ui/developer-tab). */
  onLog?(fn: (entries: LogEntry[]) => void): () => void;
  /** Zen › Print Page… in the app menu. */
  on(event: "menu:print-page", fn: () => void): () => void;
  /** A word was added to or removed from the dictionary, in any window: check the page again (ui/selection-menu). */
  on(event: "dictionary:changed", fn: () => void): () => void;
  /** The agents or the default changed in Settings › Agents (Use as Default, Allow, Forget), in any window: read the list again (ui/selection-menu). */
  on(event: "agents:changed", fn: () => void): () => void;
  /** What an agent printed, a piece at a time, then its end (ui/selection-menu). Every window gets every request's events; the id says whose. */
  on(event: "agent:output", fn: (e: AgentOutput) => void): () => void;
  /** Edit › Selection Actions… (⇧⌘A, ui/selection-menu); sent to every window, the one in front acts. */
  on(event: "menu:selection-actions", fn: () => void): () => void;
  /** Edit › Find…, Find Next, Find Previous (ui/find); sent to every window, the one in front acts. */
  on(event: "menu:find" | "menu:find-next" | "menu:find-previous", fn: () => void): () => void;
}
