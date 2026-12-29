// In-memory Api for development in a browser and for tests: a three-page
// sample workspace, emit() to simulate Go events, and a record of every call.
import { FEATURE_IDS, findSpans, type LogEntry } from "@zenmd/kit";
import type { CatalogChange, CatalogItem, CatalogSource } from "@zenmd/kit";
import type { AddonInfo, AgentInfo, AgentOutput, Api, CheckInfo, FileNode, FileTree, ImportFiles, ImportSource, SearchOptions, SearchPage, SearchResult, BuildInfo, BuildProgress, Crumb, DialectInfo, Draft, SiteTemplate, BlueprintTree, PageTemplate, TemplateUpdate, BlueprintCheck, BlueprintSaved, SectionAdded, ThemeInfo, LayoutInfo, LintResult, NavNode, OpenProgress, Page, PdfExported, PdfOptions, PluginInfo, PluginStreamEvent, Startup, Workspace } from "./index";
import type { UpdateStatus } from "../shell/updates";

type Method = "startup" | "appReady" | "pickFolder" | "cancelOpen" | "closeFolder" | "openEnclosingFolder" | "reload"
  | "siteTemplates" | "blueprintTree" | "newBlueprint" | "saveBlueprint" | "checkBlueprint" | "addSection" | "pickSiteFolder" | "createSite" | "revealTemplates" | "templatesDir"
  | "pageTemplates" | "updateTemplate" | "revealPageTemplates" | "copyPageTemplate" | "openPageTemplate" | "catalogItems" | "catalogCheck" | "catalogInstall" | "catalogUpdate" | "catalogUseNew" | "catalogKeepMine" | "catalogDiff" | "catalogSources" | "catalogSetSource"
  | "buildOptions" | "buildWebsite" | "cancelBuild" | "saveBuildDefaults" | "pickBuildFolder" | "openBuiltSite" | "revealBuiltSite" | "themes" | "themeTrust" | "pickThemeFile" | "previewTheme"
  | "printPage" | "printSite" | "printWindow" | "exportPdf" | "revealExport" | "printReady" | "printFailed" | "pdfDefaults" | "savePdfDefaults" | "pickPdfFile" | "runPdfExport" | "previewPdf" | "openExport" | "pdfExportFailed" | "page" | "source" | "preview" | "save" | "openExternal" | "openEditor" | "lint" | "pageInfo" | "revealInFinder" | "openConfig" | "createPage" | "createPageFrom" | "pageTemplateFor" | "suggestPageName" | "newTerm" | "glossaryFolders" | "selectionInfo" | "addWord" | "removeWord" | "agents" | "agentPrompt" | "allowAgent" | "forgetAgent" | "setDefaultAgent" | "askAgent" | "cancelAgent" | "pickImport" | "importTemplateFor" | "importPrompt" | "importAllow" | "startImport" | "importDraft" | "addImportFiles" | "setImportRoles" | "fixImport" | "importName" | "saveImport" | "cancelImport" | "shareSelection" | "assistCheck"
  | "plugins" | "pluginTrust" | "pluginStorageGet" | "pluginStorageSet" | "pluginInvoke" | "pluginStream" | "pluginCancel" | "pluginStorageKeys"
  | "reorderNav" | "setNavHidden" | "fileTree" | "structureErrors" | "search" | "dialects" | "setDialect" | "dialectHint" | "dismissDialectHint" | "checks" | "setCheck"
  | "updateStatus" | "checkForUpdates" | "downloadUpdate" | "restartToUpdate" | "openReleasePage" | "setUpdatePrefs"
  | "logs" | "layouts" | "layoutTrust" | "layoutStorageGet" | "layoutStorageSet" | "layoutStorageKeys";
type Events = { "workspace:changed": Workspace; "page:changed": { path: string; dependent?: boolean }; "workspace:opened": Startup; "page:draft": Draft; "plugin:stream": PluginStreamEvent; "plugins:changed": undefined; "layouts:changed": undefined; "menu:new-page": undefined; "menu:new-from-file": undefined; "menu:settings": undefined; "menu:close-folder": undefined; "workspace:opening": OpenProgress; "menu:new-site": undefined; "menu:build-website": undefined; "build:progress": BuildProgress; "pdf:export": PdfExported; "menu:print-page": undefined; "menu:find": undefined; "menu:find-next": undefined; "menu:find-previous": undefined; "menu:zoom-in": undefined; "menu:zoom-out": undefined; "menu:zoom-reset": undefined; "menu:search-folder": undefined; "menu:selection-actions": undefined; "menu:agent-panel": undefined; "dictionary:changed": undefined; "agents:changed": undefined; "catalog:changed": undefined; "menu:updates": undefined; "updates:changed": UpdateStatus; "agent:output": AgentOutput; "import:files": ImportFiles & { error: string } };

/** A plugin as tests write it: the help and what it adds default to nothing. */
export type PluginSeed = Omit<PluginInfo, "help" | "blocks" | "inlines" | "layouts" | "options" | "category" | "categoryLabel"> & Partial<Pick<PluginInfo, "help" | "blocks" | "inlines" | "layouts" | "options" | "category" | "categoryLabel">>;

const plugin = (p: PluginSeed): PluginInfo => ({
  ...p,
  category: p.category ?? "other", categoryLabel: p.categoryLabel ?? "Other",
  runs: [...p.runs],
  help: { summary: p.help?.summary ?? "", snippets: (p.help?.snippets ?? []).map((x) => ({ ...x })) },
  blocks: [...(p.blocks ?? [])], inlines: [...(p.inlines ?? [])], layouts: [...(p.layouts ?? [])],
  options: (p.options ?? []).map((o) => ({ ...o })),
});

/** A layout as tests write it: everything but who and what it is defaults. */
export type LayoutSeed = Pick<LayoutInfo, "id" | "version" | "description" | "source" | "status"> & Partial<Omit<LayoutInfo, "kind">>;

const layoutInfo = (l: LayoutSeed): LayoutInfo => ({
  hasTemplate: false, hasScript: false, problem: "", category: "other", categoryLabel: "Other",
  ...l,
  kind: "layout",
  fields: (l.fields ?? []).map((f) => ({ ...f })),
  options: (l.options ?? []).map((o) => ({ ...o })),
  help: { summary: l.help?.summary ?? "", snippets: (l.help?.snippets ?? []).map((x) => ({ ...x })) },
});

export type FakeOptions = {
  /** What startup() resolves to. Default: no workspace (welcome screen). */
  startup?: Startup;
  /** What pickFolder() resolves to; null means cancelled. Default: the sample workspace. */
  pick?: Workspace | null;
  /** Markdown sources by path. Default: the sample pages. */
  sources?: Record<string, string>;
  /** The add-ons of the build (api.addons). Default: the Vale add-on, so lint, Problems and the Linting tab work; [] is a build without add-ons. */
  addons?: AddonInfo[];
  /** The assembly of the build (api.build): what is given is laid over the Zenmark default (everything built in, Vale, the default theme); null is a host that sends none. */
  build?: Partial<BuildInfo> | null;
  /** The markdown dialects of the build (api.dialects()). Default: MyST, off; [] is a build without dialects. */
  dialects?: DialectInfo[];
  /** The checks of the build (api.checks()). Default: page structure and links, both on in neither file. */
  checks?: CheckInfo[];
  /** The dialect id dialectHint() answers: the folder looks written for it. Default: none. */
  dialectHint?: string;
  /** The words selectionInfo() calls misspelt, until they are added to the dictionary. Default: none. */
  misspelt?: string[];
  /** The agents agents() lists (a copy). Default: one preset agent, not yet allowed. [] is no agent set up. */
  agents?: AgentInfo[];
  /** What a running agent answers, a word at a time. Default: an echo of the request. */
  agentAnswer?: (action: string, text: string) => string;
  /** What lint() resolves to. Default: Vale unavailable. */
  lint?: LintResult;
  /** Development only: computes lint() from the content instead (api/index.ts). */
  devLint?: (path: string, content: string) => LintResult;
  /** What plugins() lists. Default: none. The help and what a plugin adds may be left out. */
  plugins?: PluginSeed[];
  /** What layouts() lists. Default: none. */
  layouts?: LayoutSeed[];
  /** What siteTemplates() lists. Default: the three built-in presets. */
  templates?: SiteTemplate[];
  /** What blueprintTree(id) answers by blueprint id (an id with none is an error). Default: techdocs, as the built-in blueprint is made. */
  trees?: Record<string, BlueprintTree>;
  /** What suggestPageName(folder) answers by folder ("releases/"); other folders get "". */
  suggestedPageNames?: Record<string, string>;
  /** The folder's path rules for pageTemplateFor(name): a folder prefix ("guides/") and the template id it gives. */
  pageRules?: Record<string, string>;
  /** What pageTemplates() lists. Default: a few of the built-in page templates, as installed on this Mac. */
  pageTemplates?: PageTemplate[];
  /** The template catalog (catalog*()): the items it lists, its sources and what catalogDiff() answers. Default: only the official source, with nothing listed. */
  catalog?: { items?: CatalogItem[]; sources?: CatalogSource[]; diff?: CatalogChange[] };
};

const SAMPLE_PAGE_TEMPLATES: PageTemplate[] = [
  {
    id: "how-to", name: "How-to guide", description: "Steps that get the reader to one result", version: "1.0.0", layout: "docs", category: "docs", categoryLabel: "Technical documentation", source: "builtin", edited: false, path: "/Users/me/Library/Application Support/zenmark/templates/pages/how-to.yml",
    fields: [{ name: "title", type: "string", required: true, default: "" }],
    outline: [],
    skeleton: "# {{title}}\n\nOne paragraph that names the task.\n\n## Steps\n\n1. The first step\n2. The second step\n",
    update: "", error: "", rules: [], plugins: [], usedBy: [], layoutRequires: [],
  },
  {
    id: "release-notes", name: "Release notes", description: "What changed in one release: Added, Changed, Fixed", version: "1.1.0", layout: "release", category: "project", categoryLabel: "Specs and releases", source: "builtin", edited: true, path: "/Users/me/Library/Application Support/zenmark/templates/pages/release-notes.yml",
    fields: [{ name: "title", type: "string", required: true, default: "" }, { name: "version", type: "string", required: true, default: "" }, { name: "date", type: "date", required: true, default: "{{today}}" }],
    outline: [],
    skeleton: "# {{title}} {{version}}\n\n## Added\n\n- A new thing\n",
    update: "", error: "", rules: [], plugins: [], usedBy: [], layoutRequires: [],
  },
  {
    id: "term", name: "Glossary term", description: "One term and its definition, one file per term", version: "1.0.0", layout: "term", category: "reference", categoryLabel: "Reference and glossary", source: "builtin", edited: false, path: "/Users/me/Library/Application Support/zenmark/templates/pages/term.yml",
    fields: [{ name: "title", type: "string", required: true, default: "" }, { name: "aliases", type: "list", required: false, default: "" }],
    outline: [],
    skeleton: "The definition in one or two sentences.\n\n## Examples\n\nAn example of the term in use.\n",
    update: "", error: "", rules: [], plugins: [], usedBy: [], layoutRequires: [],
  },
];

const node = (n: Partial<BlueprintTree["nodes"][number]> & Pick<BlueprintTree["nodes"][number], "role" | "title" | "file">): BlueprintTree["nodes"][number] =>
  ({ template: "", layout: "", plugins: [], note: "", children: [], ...n });
const SAMPLE_TREES: Record<string, BlueprintTree> = {
  techdocs: {
    nodes: [
      node({ role: "home", title: "", file: "index.md", template: "home", layout: "docs" }),
      node({ role: "section", title: "Getting started", file: "getting-started", template: "how-to", layout: "docs", plugins: ["codeblock"], children: [
        node({ role: "index", title: "Getting started", file: "getting-started/index.md", template: "section-index", layout: "landing" }),
      ] }),
      node({ role: "section", title: "Glossary", file: "glossary", template: "term", layout: "term", children: [
        node({ role: "index", title: "Glossary", file: "glossary/index.md", template: "glossary-index", layout: "glossary" }),
      ] }),
    ],
    needs: { layouts: ["docs", "glossary", "landing", "term"], plugins: ["codeblock"] },
    written: { layouts: [], plugins: [] }, missing: { layouts: [], plugins: [] }, notes: [],
  },
};

const SAMPLE_TEMPLATES: SiteTemplate[] = [
  { id: "techdocs", name: "Technical documentation", description: "Tutorials, how-to guides, reference and explanation", version: "1.0.0", ask: [{ key: "title", label: "Site title", default: "{{folder}}" }, { key: "author", label: "Author", default: "the team" }, { key: "api", label: "Add an API reference (OpenAPI)", default: "false", type: "boolean" }], builtin: true, update: "", error: "" },
  { id: "learning", name: "Learning path", description: "A course with steps, a quiz and exercises", version: "1.0.0", ask: [{ key: "title", label: "Site title", default: "{{folder}}" }], builtin: true, update: "", error: "" },
  { id: "planner", name: "Planner", description: "Roadmap, weekly plans, decisions and meeting notes", version: "1.0.0", ask: [{ key: "title", label: "Site title", default: "{{folder}}" }], builtin: true, update: "", error: "" },
];

/** What Zenmark is built from (apps/zenmark/app-assembly.yml). */
export const ZENMARK_BUILD: BuildInfo = {
  app: "zenmark", features: [...FEATURE_IDS], addons: [],
  plugins: ["codeblock", "diagram", "check", "quiz", "sandbox"],
  layouts: ["article", "docs", "post", "landing", "wide", "handout", "term", "glossary", "release", "slides", "course"],
  templates: ["techdocs", "learning", "planner"],
  dialects: ["myst"],
  theme: "default",
};

/** The MyST dialect as the Go side registers it (builtins/dialects/myst). */
/** The checks every build has, as the Go side reports them for a folder with no check: keys. */
export const CHECKS: CheckInfo[] = [
  { id: "structure", name: "Page structure", summary: "Sections a page's template or layout needs.", global: null, folder: null, on: true },
  { id: "links", name: "Links and images", summary: "Links and images whose target is not in the folder.", global: null, folder: null, on: true },
];

export const MYST_DIALECT: DialectInfo = { id: "myst", name: "MyST", summary: "Directives such as ```{note} and :::{note}, as written for MyST, Jupyter Book and Sphinx.", on: false };

/** The Vale add-on as the Go side registers it (addons/vale). */
export const VALE_ADDON: AddonInfo = { id: "vale", name: "Vale linting", summary: "Spelling and style checks for your pages, by the Vale prose linter." };

type LintAnswer = LintResult | ((path: string, content: string) => LintResult);

export type FakeApi = Api & {
  /** Every call in order. */
  calls: { method: Method; args: unknown[] }[];
  /** Arguments of every call to one method. */
  callsTo(method: Method): unknown[][];
  /** What logs() returns, and a way to push new entries to onLog() listeners (the Developer panel). */
  logList: LogEntry[];
  emitLog(entries: LogEntry[]): void;
  /** Delivers an event to the listeners registered with on(). */
  emit<E extends keyof Events>(event: E, payload: Events[E]): void;
  /** Makes the next call to `method` reject with `error`. */
  failNext(method: Method, error: Error): void;
  /** Result of the next pickFolder(); assignable between calls. */
  pick: Workspace | null;
  /** What exportPdf() resolves to: a path, "" for a cancelled save panel, or a function that answers later. */
  exportPath: string | (() => string | Promise<string>);
  /** What pdfDefaults() resolves to (a copy); assignable between calls. */
  pdfDefaultsValue: PdfOptions;
  /** What themes() lists (copies); themeTrust() updates a folder theme's status. Assignable. */
  themesValue: ThemeInfo[];
  /** What pickThemeFile() resolves to, by kind ("" when missing: cancelled). */
  themeFile: Partial<Record<"logo" | "favicon" | "css", string>>;
  /** What openExternal() resolves to (the user's answer). Default true. */
  confirmExternal: boolean;
  /**
   * Events the real client sends to the other windows: a successful save()
   * broadcasts "editor:saved" (the main window receives it as page:changed).
   */
  broadcasts: ({ event: "editor:saved"; payload: { path: string } } | { event: "editor:draft"; payload: Draft })[];
  /** What lint() resolves to (a copy); assignable between calls. */
  lintResult: LintAnswer;
  /** What plugins() lists (copies); pluginTrust() updates the status. Assignable. */
  pluginList: PluginInfo[];
  /** What layouts() lists (copies); layoutTrust() updates the status. Assignable. */
  layoutList: LayoutInfo[];
  /** What updateTemplate() resolves to. Default: an in-place update. */
  updateResult: TemplateUpdate;
  /** What the catalog calls work on (copies are returned); install, update, use-new, keep-mine and the source calls change it. Assignable. */
  catalogState: { items: CatalogItem[]; sources: CatalogSource[]; diff: CatalogChange[] };
  /** What checkBlueprint() resolves to (a copy): a clean check by default. Assignable. */
  blueprintCheck: BlueprintCheck;
  /** What saveBlueprint() resolves to (path and id aside). Assignable. */
  blueprintSaved: Omit<BlueprintSaved, "path">;
  /** What addSection() resolves to when it has no folder given (a copy). Assignable. */
  sectionAdded: SectionAdded;
  /** The update state updateStatus() gives (a copy); the calls below change it and send "updates:changed". Assignable. */
  updatesState: UpdateStatus;
  /** What checkForUpdates() sets on updatesState (default: up to date). */
  updatesOnCheck: Partial<UpdateStatus>;
  /** What pluginInvoke() answers: a JSON value, or a function of the plugin id and the parsed payload. Default null. */
  invokeResult: unknown | ((id: string, payload: unknown, page: string) => unknown);
  /** Shapes every page() and preview() result, e.g. to add plugin wrappers or a layout. */
  decorate?: (page: Page) => Page;
};

const STORAGE_KEY = /^[A-Za-z0-9._-]{1,64}$/;

const SOURCES: Record<string, string> = {
  "README.md": "# Sample docs\n\nA small workspace served by the fake API.\n\nStart with [Install](guides/install.md), then read [Usage](guides/usage.md).\n",
  "guides/install.md": "# Install\n\nzen is a single application. Open a folder and it turns the markdown inside into a very small site.\n\n```go\nfunc main() {\n\t// say teh hello\n\tfmt.Println(\"hello\", 42)\n}\n```\n\nSee [Usage](usage.md) for the next step.\n",
  "guides/usage.md": "# Usage\n\nPick a page in the sidebar to read it. Press Edit to change it.\n\nBack to the [README](../README.md) or the [zen site](https://example.com).\n",
};

export function sampleWorkspace(): Workspace {
  return {
    root: "/sample-docs",
    name: "sample-docs",
    home: "README.md",
    title: "Sample docs",
    logo: "",
    tree: [
      { title: "Sample docs", path: "README.md", kind: "page", children: [] },
      {
        title: "Guides", path: "guides", kind: "group",
        children: [
          { title: "Install", path: "guides/install.md", kind: "page", children: [] },
          { title: "Usage", path: "guides/usage.md", kind: "page", children: [] },
        ],
      },
    ],
  };
}

/** The sibling list that holds the page at `path`, and the path of the node that owns it ("" at the top). */
function listOf(nodes: NavNode[], path: string, owner = ""): { list: NavNode[]; owner: string } | null {
  if (nodes.some((n) => n.kind === "page" && n.path === path)) return { list: nodes, owner };
  for (const n of nodes) {
    const below = listOf(n.children, path, n.path);
    if (below) return below;
  }
  return null;
}

const copyTree = (nodes: NavNode[]): NavNode[] => nodes.map((n) => ({ ...n, children: copyTree(n.children) }));

const escape = (s: string) =>
  s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

function resolve(from: string, href: string): string {
  const parts = from.split("/").slice(0, -1);
  for (const seg of href.split("/")) {
    if (seg === "..") parts.pop();
    else if (seg !== "." && seg !== "") parts.push(seg);
  }
  return parts.join("/");
}

/** Just enough markdown for the samples: `# ` headings, paragraphs and links. */
function renderFake(path: string, source: string, known: (p: string) => boolean): { title: string; html: string } {
  let title = "";
  const blocks = source.split(/\n{2,}/).map((b) => b.trim()).filter(Boolean);
  const html = blocks.map((block) => {
    const h = block.match(/^(#{1,6})\s+(.*)$/);
    if (h) {
      if (!title && h[1].length === 1) title = h[2];
      return `<h${h[1].length}>${escape(h[2])}</h${h[1].length}>`;
    }
    const text = escape(block).replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (_m, label: string, href: string) => {
      if (/^[a-z][a-z0-9+.-]*:/i.test(href)) return `<a data-zen-link="external" href="${href}">${label}</a>`;
      const [file, anchor = ""] = href.split("#");
      const target = resolve(path, file);
      if (!known(target)) return `<a data-zen-link="broken">${label}</a>`;
      return `<a data-zen-link="internal" data-path="${target}" data-anchor="${anchor}" href="#">${label}</a>`;
    });
    return `<p>${text}</p>`;
  }).join("\n");
  return { title: title || path.split("/").pop()!.replace(/\.md$/, ""), html };
}

function crumbs(tree: NavNode[], path: string, trail: Crumb[] = []): Crumb[] | null {
  for (const n of tree) {
    const here = [...trail, { title: n.title, path: n.path }];
    if (n.path === path) return here;
    const below = crumbs(n.children, path, here);
    if (below) return below;
  }
  return null;
}

export function createFakeApi(options: FakeOptions = {}): FakeApi {
  const sources: Record<string, string> = { ...(options.sources ?? SOURCES) };
  const startup: Startup = options.startup ?? { workspace: null, page: "", mode: "read" };
  const listeners: { [E in keyof Events]: Set<(p: Events[E]) => void> } = {
    "workspace:changed": new Set(),
    "page:changed": new Set(),
    "workspace:opened": new Set(),
    "page:draft": new Set(),
    "plugin:stream": new Set(),
    "plugins:changed": new Set(),
    "layouts:changed": new Set(),
    "menu:new-page": new Set(),
    "menu:settings": new Set(),
    "menu:close-folder": new Set(),
    "workspace:opening": new Set(),
    "menu:new-site": new Set(),
    "menu:build-website": new Set(),
    "build:progress": new Set(),
    "pdf:export": new Set(),
    "menu:print-page": new Set(),
    "menu:find": new Set(),
    "menu:find-next": new Set(),
    "menu:find-previous": new Set(),
    "menu:zoom-in": new Set(),
    "menu:zoom-out": new Set(),
    "menu:zoom-reset": new Set(),
    "menu:search-folder": new Set(),
    "menu:selection-actions": new Set(),
    "menu:agent-panel": new Set(),
    "dictionary:changed": new Set(),
    "agents:changed": new Set(),
    "catalog:changed": new Set(),
    "menu:updates": new Set(),
    "updates:changed": new Set(),
    "agent:output": new Set(),
    "import:files": new Set(),
    "menu:new-from-file": new Set(),
  };
  const logListeners = new Set<(e: LogEntry[]) => void>();
  const t0 = Date.now() - 60_000;
  let streamCount = 0;
  const failures = new Map<Method, Error>();
  let base: Workspace = startup.workspace ?? sampleWorkspace();
  let tree: NavNode[] = copyTree(base.tree); // reorderNav and setNavHidden change this copy

  /** Sends the tree as the Go side does after a write: a new workspace object, so the sidebar draws it again. */
  const changed = () => {
    api.emit("workspace:changed", { ...base, tree: copyTree(tree) });
  };

  /** The words addWord() added (the fake does not tell the two files apart). */
  const dictionary = new Set<string>();
  const agentList: AgentInfo[] = (options.agents ?? [{ id: "claude", command: "/usr/local/bin/claude -p --restricted --tools", found: true, default: true, allowed: false, preset: true, kind: "preset" }]).map((a) => ({ ...a }));
  const agentTimers = new Map<string, ReturnType<typeof setTimeout>>();
  let agentSeq = 0;
  // New from Photo or File…: the browser preview reads by itself; a test that opens the dialog sends the events.
  let importSeq = 0;
  let importPicked = false;
  let importSources: ImportSource[] = [];
  const importFiles = (): ImportFiles => ({
    id: "import-1", kind: importSources.some((f) => f.kind === "text") ? "text" : "photos", keepOriginal: false,
    files: importSources.map((f) => ({ ...f })), templates: [{ id: "recipe", name: "Recipe", dish: true, original: true }],
  });
  const importAgent = (id: string) => {
    const a = id ? agentList.find((x) => x.id === id) : agentList.find((x) => x.default) ?? agentList[0];
    if (!a) throw new Error("No agents are set up. Add one under agents: in config.yml.");
    return a;
  };
  const pixel = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==";
  /** Plugin storage: plugin id -> key -> JSON text. */
  const storage = new Map<string, Map<string, string>>();
  /** Layout storage: layout id -> key -> JSON text (apart from the plugins'). */
  const layoutStorage = new Map<string, Map<string, string>>();

  const render = (path: string, content: string): Page => {
    const { title, html } = renderFake(path, content, (p) => p in sources);
    const page: Page = {
      path, title, html, frontmatter: {},
      breadcrumb: crumbs(tree, path) ?? [{ title, path }],
      assets: { css: [], js: [] }, warnings: [], structure: [], layout: { name: "article", source: "" },
    };
    return api.decorate ? api.decorate(page) : page;
  };
  const need = (path: string): string => {
    if (!(path in sources)) throw new Error(`page not found: ${path}`);
    return sources[path];
  };
  /** Records the call, then runs it asynchronously so rejections are promises. */
  const call = <T>(method: Method, args: unknown[], run: () => T): Promise<T> => {
    api.calls.push({ method, args });
    const failure = failures.get(method);
    if (failure) {
      failures.delete(method);
      return Promise.reject(failure);
    }
    return new Promise((res) => res(run()));
  };

  /** The blueprints made through the api, which the list shows after the built-in ones. */
  const made: SiteTemplate[] = [];
  const makeBlueprint = (id: string, description: string): string => {
    if (!/^[a-z][a-z0-9-]*$/.test(id)) throw new Error(`the id "${id}" must use lower case letters, digits and -, and start with a letter`);
    if ([...(options.templates ?? SAMPLE_TEMPLATES), ...made].some((t) => t.id === id)) throw new Error(`${id} already exists in the blueprints folder`);
    made.push({ id, name: id.charAt(0).toUpperCase() + id.slice(1).replaceAll("-", " "), description, version: "1.0.0", ask: [], builtin: false, update: "", error: "" });
    return `/Users/me/Library/Application Support/zenmark/templates/blueprints/${id}`;
  };

  let dialectList = (options.dialects ?? [MYST_DIALECT]).map((d) => ({ ...d }));
  let hint = options.dialectHint ?? "";
  const checkList = (options.checks ?? CHECKS).map((c) => ({ ...c }));
  let lastPage = "";
  const addons = (options.addons ?? [VALE_ADDON]).map((a) => ({ ...a }));
  const api: FakeApi = {
    calls: [],
    pick: options.pick === undefined ? sampleWorkspace() : options.pick,
    confirmExternal: true,
    blueprintCheck: { id: "", pages: 16, errors: 0, warnings: 0, problems: [], notes: [] },
    blueprintSaved: { sections: 2, pages: 3, templates: ["how-to"], notes: [] },
    sectionAdded: { folder: "tutorials", files: ["tutorials/index.md", "README.md", ".zenmd.yml"] },
    catalogState: {
      items: (options.catalog?.items ?? []).map((i) => ({ ...i })),
      sources: (options.catalog?.sources ?? [{ name: "official", url: "https://templates.zenmark.example/", signed: true, off: false, official: true, lastChecked: "", cachedOn: "", problem: "" }]).map((x) => ({ ...x })),
      diff: (options.catalog?.diff ?? []).map((c) => ({ ...c })),
    },
    updateResult: { path: "/Users/me/Library/Application Support/zenmark/templates/pages/how-to.yml", inPlace: true },
    exportPath: "/Users/me/Documents/sample-docs.pdf",
    pdfDefaultsValue: { out: "/Users/me/sample-docs/exports/pdf/sample-docs.pdf", drafts: false, cover: true, open: true, pageSize: "auto", margins: "0.5in", header: "", footer: "" },
    themesValue: [
      { id: "default", description: "The app's own look, black and white, with its fonts.", source: "builtin", status: "on", problem: "" },
      { id: "paper", description: "A warm off-white page and a serif interface.", source: "builtin", status: "on", problem: "" },
      { id: "docs", description: "A blue accent, sans-serif throughout and a wider measure.", source: "builtin", status: "on", problem: "" },
      { id: "mono", description: "A monospace interface.", source: "builtin", status: "on", problem: "" },
    ],
    themeFile: {},
    broadcasts: [],
    addons,
    build: options.build === null ? undefined : { ...ZENMARK_BUILD, addons: addons.map((a) => ({ ...a })), ...options.build },
    lintResult: options.devLint ?? options.lint ?? { available: false, alerts: [] },
    pluginList: (options.plugins ?? []).map(plugin),
    layoutList: (options.layouts ?? []).map(layoutInfo),
    invokeResult: null,
    updatesState: {
      current: "0.9.0", latest: "", state: "idle", notes: "", date: "", error: "", why: "", checkedAt: "", progress: 0, note: "", updated: "", updatedNotes: "",
      prefs: { check: "daily", download: "auto", install: "on-quit" },
    },
    updatesOnCheck: { state: "up-to-date" },
    logList: [
      { seq: 1, time: t0, level: "info", source: "app", message: "opened folder=docs" },
      { seq: 2, time: t0 + 1200, level: "debug", source: "app", message: "watching 12 pages" },
      { seq: 3, time: t0 + 5400, level: "warn", source: "plugin", message: "plugin calc: exit code 2: division by zero" },
      { seq: 4, time: t0 + 9000, level: "error", source: "plugin", message: "plugin progress: stream failed: timed out after 30s" },
    ],
    emitLog(entries) {
      for (const fn of Array.from(logListeners)) fn(entries);
    },
    callsTo: (method) => api.calls.filter((c) => c.method === method).map((c) => c.args),
    emit(event, payload) {
      for (const fn of Array.from(listeners[event])) fn(payload);
    },
    failNext(method, error) {
      failures.set(method, error);
    },

    startup: () => call("startup", [], () => startup),
    pickFolder: () => call("pickFolder", [], () => {
      if (api.pick) { base = api.pick; tree = copyTree(base.tree); }
      return api.pick;
    }),
    appReady: () => call("appReady", [], () => undefined),
    cancelOpen: () => call("cancelOpen", [], () => undefined),
    reload: () => call("reload", [], () => (startup.workspace ? { ...base, tree: copyTree(tree) } : null)),
    closeFolder: () => call("closeFolder", [], () => { startup.workspace = null; startup.page = ""; return true; }),
    openEnclosingFolder: () => call("openEnclosingFolder", [], () => undefined),
    siteTemplates: () => call("siteTemplates", [], () => [...(options.templates ?? SAMPLE_TEMPLATES), ...made].map((t) => ({ ...t, ask: t.ask.map((a) => ({ ...a })) }))),
    // A blueprint made here is listed from then on, as the Go side lists the folder; an id in use is refused.
    newBlueprint: (id, from) => call("newBlueprint", [id, from], () => makeBlueprint(id, from ? `Copy of ${from}` : "")),
    saveBlueprint: (id, keepPages) => call("saveBlueprint", [id, keepPages], () => {
      const path = makeBlueprint(id, "Saved from this folder");
      return { path, ...api.blueprintSaved, pages: keepPages === "none" ? 0 : api.blueprintSaved.pages };
    }),
    checkBlueprint: (id) => call("checkBlueprint", [id], () => {
      if (![...(options.templates ?? SAMPLE_TEMPLATES), ...made].some((t) => t.id === id)) throw new Error(`there is no blueprint "${id}"`);
      return { ...api.blueprintCheck, id, problems: api.blueprintCheck.problems.map((p) => ({ ...p })), notes: [...api.blueprintCheck.notes] };
    }),
    addSection: (title, template, folder) => call("addSection", [title, template, folder], () => {
      if (title.trim() === "") throw new Error("the section needs a title");
      return { ...api.sectionAdded, ...(folder ? { folder } : {}), files: [...api.sectionAdded.files] };
    }),
    pickSiteFolder: () => call("pickSiteFolder", [], () => "/Users/me/new-site"),
    createSite: (id, dir, values) => call("createSite", [id, dir, values], () => {
      const ws = sampleWorkspace();
      base = ws;
      tree = copyTree(ws.tree);
      return { workspace: ws, page: ws.home, mode: "read" as const };
    }),
    revealTemplates: () => call("revealTemplates", [], () => undefined),
    templatesDir: () => call("templatesDir", [], () => "/Users/me/Library/Application Support/zenmark/templates"),
    pageTemplates: () => call("pageTemplates", [], () => (options.pageTemplates ?? SAMPLE_PAGE_TEMPLATES).map((t) => ({ ...t, fields: t.fields.map((f) => ({ ...f })), outline: t.outline.map((o) => ({ ...o })), rules: [...t.rules], plugins: [...t.plugins], usedBy: [...t.usedBy], layoutRequires: [...t.layoutRequires] }))),
    blueprintTree: (id) => call("blueprintTree", [id], () => {
      const tree = (options.trees ?? SAMPLE_TREES)[id];
      if (!tree) throw new Error(`there is no blueprint "${id}"`);
      return structuredClone(tree);
    }),
    updateTemplate: (kind, id) => call("updateTemplate", [kind, id], () => ({ ...api.updateResult })),
    catalogItems: () => call("catalogItems", [], () => api.catalogState.items.map((i) => ({ ...i }))),
    catalogCheck: () => call("catalogCheck", [], () => {
      const at = new Date().toISOString();
      api.catalogState.sources = api.catalogState.sources.map((s) => (s.off ? s : { ...s, lastChecked: at, problem: "", cachedOn: "" }));
      api.emit("catalog:changed", undefined);
      return api.catalogState.items.map((i) => ({ ...i }));
    }),
    catalogInstall: (id) => call("catalogInstall", [id], () => {
      const it = api.catalogState.items.find((i) => i.id === id && !i.installed);
      if (!it) throw new Error(`there is no template "${id}" to install`);
      it.installed = it.newest;
      it.state = "up-to-date";
      api.emit("catalog:changed", undefined);
      return [{ id, kind: it.kind, version: it.installed, path: "", status: "installed", note: "" }];
    }),
    catalogUpdate: (ids) => call("catalogUpdate", [ids], () => {
      const out: { id: string; kind: string; version: string; path: string; status: string; note: string }[] = [];
      for (const id of ids) {
        const it = api.catalogState.items.find((i) => i.id === id && i.installed);
        if (!it) throw new Error(`${id} is not installed`);
        if (!it.outdated) continue;
        if (it.state === "edited") { it.hasNew = true; out.push({ id, kind: it.kind, version: it.newest, path: `${id}.new`, status: "new-copy", note: "" }); continue; }
        it.installed = it.newest;
        it.outdated = false;
        it.state = "up-to-date";
        out.push({ id, kind: it.kind, version: it.installed, path: "", status: "updated", note: "" });
      }
      api.emit("catalog:changed", undefined);
      return out;
    }),
    catalogUseNew: (id) => call("catalogUseNew", [id], () => {
      const it = api.catalogState.items.find((i) => i.id === id && i.hasNew);
      if (!it) throw new Error(`nothing is waiting beside ${id}`);
      Object.assign(it, { installed: it.newest, hasNew: false, outdated: false, state: "up-to-date" });
      api.emit("catalog:changed", undefined);
    }),
    catalogKeepMine: (id) => call("catalogKeepMine", [id], () => {
      const it = api.catalogState.items.find((i) => i.id === id && i.hasNew);
      if (!it) throw new Error(`nothing is waiting beside ${id}`);
      Object.assign(it, { hasNew: false, outdated: false });
      api.emit("catalog:changed", undefined);
    }),
    catalogDiff: (id) => call("catalogDiff", [id], () => {
      if (!api.catalogState.items.some((i) => i.id === id)) throw new Error(`there is no template "${id}"`);
      return api.catalogState.diff.map((c) => ({ ...c }));
    }),
    catalogSources: () => call("catalogSources", [], () => api.catalogState.sources.map((s) => ({ ...s }))),
    catalogSetSource: (e) => call("catalogSetSource", [e], () => {
      const list = api.catalogState.sources;
      const at = list.findIndex((s) => s.name === e.name);
      switch (e.action) {
        case "add":
          if (at >= 0) throw new Error(`there is already a source called ${e.name}`);
          if (e.unsigned && !e.confirmed) throw new Error("Confirm that you trust this source: it has no key, so its catalog cannot be checked by a signature.");
          if (!e.unsigned && !e.key) throw new Error("a source needs a key, or is unsigned");
          list.push({ name: e.name, url: e.url, signed: !e.unsigned, off: false, official: false, lastChecked: "", cachedOn: "", problem: "" });
          break;
        case "remove":
          if (at < 0) throw new Error(`there is no source called ${e.name}`);
          if (list[at].official) throw new Error("the official source cannot be removed");
          list.splice(at, 1);
          break;
        case "on":
        case "off":
          if (at < 0) throw new Error(`there is no source called ${e.name}`);
          list[at] = { ...list[at], off: e.action === "off" };
          break;
        default:
          throw new Error("the action must be add, remove, on or off");
      }
      api.emit("catalog:changed", undefined);
      return list.map((s) => ({ ...s }));
    }),
    revealPageTemplates: () => call("revealPageTemplates", [], () => undefined),
    copyPageTemplate: (id) => call("copyPageTemplate", [id], () => `.zen/templates/${id}.yml`),
    openPageTemplate: (id) => call("openPageTemplate", [id], () => undefined),
    buildOptions: () => call("buildOptions", [], () => ({ out: "/Users/me/sample-docs/exports/html", portable: true, drafts: false, clean: false, print: true, scheme: "auto" })),
    buildWebsite: (o) => call("buildWebsite", [o], () => ({ out: o.out, pages: 3, files: 2, warnings: [], millis: 42, cancelled: false })),
    cancelBuild: () => call("cancelBuild", [], () => undefined),
    saveBuildDefaults: (o, confirm) => call("saveBuildDefaults", [o, confirm], () => "Nothing to change"),
    pickBuildFolder: () => call("pickBuildFolder", [], () => ""),
    themes: () => call("themes", [], () => api.themesValue.map((t) => ({ ...t }))),
    themeTrust: (id, allow) => call("themeTrust", [id, allow], () => {
      const t = api.themesValue.find((x) => x.id === id && x.source === "folder");
      if (t) t.status = allow ? "on" : "blocked";
    }),
    pickThemeFile: (kind) => call("pickThemeFile", [kind], () => api.themeFile[kind] ?? ""),
    previewTheme: (o) => call("previewTheme", [o], () => undefined),
    openBuiltSite: (out) => call("openBuiltSite", [out], () => undefined),
    revealBuiltSite: (out) => call("revealBuiltSite", [out], () => undefined),
    printPage: () => call("printPage", [], () => undefined),
    printSite: () => call("printSite", [], () => undefined),
    printWindow: (title, paper) => call("printWindow", [title, paper], () => { (globalThis as { print?: () => void }).print?.(); }),
    exportPdf: (title, auto) => call("exportPdf", auto ? [title, true] : [title], () => (typeof api.exportPath === "function" ? api.exportPath() : api.exportPath)).then((p) => p),
    pdfDefaults: () => call("pdfDefaults", [], () => ({ ...api.pdfDefaultsValue })),
    savePdfDefaults: (o, confirm) => call("savePdfDefaults", [o, confirm], () => "Nothing to change"),
    pickPdfFile: () => call("pickPdfFile", [], () => ""),
    runPdfExport: (o) => call("runPdfExport", [o], () => undefined),
    previewPdf: (o) => call("previewPdf", [o], () => undefined),
    openExport: () => call("openExport", [], () => undefined),
    pdfExportFailed: (message) => call("pdfExportFailed", [message], () => undefined),
    revealExport: () => call("revealExport", [], () => undefined),
    printReady: (late) => call("printReady", [late], () => undefined),
    printFailed: (message) => call("printFailed", [message], () => undefined),
    dialects: () => call("dialects", [], () => dialectList.map((d) => ({ ...d }))),
    checks: () => call("checks", [], () => checkList.map((c) => ({ ...c }))),
    setCheck: (id, which, on) => call("setCheck", [id, which, on], () => {
      if (api.build && !api.build.features.includes("editor")) throw new Error("this app is read-only");
      const c = checkList.find((x) => x.id === id);
      if (!c) throw new Error(`check ${id} is not in this build`);
      if (which === "global") c.global = on;
      else c.folder = on;
      c.on = c.folder ?? c.global ?? true;
      if (lastPage) api.emit("page:changed", { path: lastPage }); // the Go side checks the open pages again
    }),
    setDialect: (id, on) => call("setDialect", [id, on], () => {
      if (api.build && !api.build.features.includes("editor")) throw new Error("this app is read-only");
      const d = dialectList.find((x) => x.id === id);
      if (!d) throw new Error(`dialect ${id} is not in this build`);
      d.on = on;
      if (on && hint === id) hint = "";
      if (lastPage) api.emit("page:changed", { path: lastPage }); // the Go side renders the open pages again
    }),
    dialectHint: () => call("dialectHint", [], () => {
      if (api.build && !api.build.features.includes("editor")) return "";
      const d = dialectList.find((x) => x.id === hint);
      return d && !d.on ? hint : "";
    }),
    dismissDialectHint: (id) => call("dismissDialectHint", [id], () => {
      if (hint === id) hint = "";
    }),
    page: (path) => call("page", [path], () => { lastPage = path; return render(path, need(path)); }),
    source: (path) => call("source", [path], () => need(path)),
    preview: (path, content) => call("preview", [path, content], () => render(path, content)),
    save: (path, content) => call("save", [path, content], () => {
      need(path);
      sources[path] = content;
      api.broadcasts.push({ event: "editor:saved", payload: { path } });
    }),
    openExternal: (url) => call("openExternal", [url], () => api.confirmExternal),
    openEditor: (path) => call("openEditor", [path], () => undefined),
    openConfig: (which) => call("openConfig", [which], () => undefined),
    createPage: (name, layout) => call("createPage", [name, layout], () => {
      let path = name.trim().replace(/^\/+/, "");
      if (!path || path.endsWith("/")) throw new Error("give the page a name");
      if (!/\.(md|markdown)$/i.test(path)) path += ".md";
      if (path.split("/").some((p) => p === ".." || p.startsWith("."))) throw new Error("the page must be inside the open folder");
      if (path in sources) throw new Error("a page with that name already exists");
      const title = path.split("/").pop()!.replace(/\.[^.]+$/, "").replace(/[-_]/g, " ");
      sources[path] = `---\ntitle: ${title}\n${layout ? `layout: ${layout}\n` : ""}---\n# ${title}\n`;
      return path;
    }),
    pageTemplateFor: (name) => call("pageTemplateFor", [name], () => {
      if (/(^|\/)(index|readme)(\.md)?$/i.test(name.trim())) return "";
      return Object.entries(options.pageRules ?? {}).find(([prefix]) => name.trim().startsWith(prefix))?.[1] ?? "";
    }),
    createPageFrom: (name, template, title) => call("createPageFrom", [name, template, title], () => {
      let path = name.trim().replace(/^\/+/, "");
      if (!path || path.endsWith("/")) throw new Error("give the page a name");
      if (!/\.(md|markdown)$/i.test(path)) path += ".md";
      if (path.split("/").some((p) => p === ".." || p.startsWith("."))) throw new Error("the page must be inside the open folder");
      if (path in sources) throw new Error("a page with that name already exists");
      const stem = path.split("/").pop()!.replace(/\.md$|\.markdown$/i, "");
      const heading = title.trim() || stem.replace(/[-_]/g, " ").replace(/^./, (c) => c.toUpperCase());
      const id = template || Object.entries(options.pageRules ?? {}).find(([prefix]) => path.startsWith(prefix))?.[1] || "";
      const tpl = id && id !== "none" ? (options.pageTemplates ?? SAMPLE_PAGE_TEMPLATES).find((t) => t.id === id) : undefined;
      if (id && id !== "none" && !tpl) throw new Error(`there is no page template "${id}"`);
      if (!tpl) {
        sources[path] = `# ${heading}\n`;
        return path;
      }
      const front = tpl.layout && tpl.layout !== "article" ? `---\nlayout: ${tpl.layout}\n---\n` : "";
      sources[path] = front + tpl.skeleton.replace(/\{\{title\}\}/g, heading);
      return path;
    }),
    suggestPageName: (folder) => call("suggestPageName", [folder], () => options.suggestedPageNames?.[folder] ?? ""),
    glossaryFolders: () => call("glossaryFolders", [], () => {
      const out = new Set<string>();
      for (const [p, src] of Object.entries(sources)) {
        if (/^(index|readme)\.md$/i.test(p.split("/").pop()!) && /^---\n(?:[^]*?\n)?layout: glossary\s*\n/.test(src)) out.add(p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "");
      }
      return Array.from(out).sort();
    }),
    selectionInfo: (path, text) => call("selectionInfo", [path, text], () => {
      const word = text.trim();
      const folders = Array.from(new Set(Object.keys(sources).filter((p) => /^(index|readme)\.md$/i.test(p.split("/").pop()!) && /^---\n(?:[^]*?\n)?layout: glossary\s*\n/.test(sources[p])).map((p) => (p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "")))).sort();
      const term = Object.keys(sources).find((p) => new RegExp(`^# ${word.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}\\s*$`, "im").test(sources[p]) && /layout: term/.test(sources[p])) ?? "";
      return { misspelt: !!word && !/\s/.test(word) && !dictionary.has(word) && options.misspelt?.includes(word) === true, term, glossaries: folders };
    }),
    addWord: (word, global) => call("addWord", [word, global], () => {
      dictionary.add(word);
      api.emit("dictionary:changed", undefined);
    }),
    removeWord: (word, global) => call("removeWord", [word, global], () => {
      dictionary.delete(word);
      api.emit("dictionary:changed", undefined);
    }),
    agents: () => call("agents", [], () => agentList.map((a) => ({ ...a }))),
    pickImport: () => call("pickImport", [], () => {
      importPicked = true;
      importSources = [
        { id: 1, name: "recipe.md", kind: "text", photo: "", preview: "Bean soup\n500 g white beans", role: "recipe", step: 0 },
        { id: 2, name: "soup.jpg", kind: "photo", photo: pixel, preview: "", role: "dish", step: 0 },
      ];
      return importFiles();
    }),
    addImportFiles: (id) => call("addImportFiles", [id], () => {
      const n = importSources.length + 1;
      importSources.push({ id: n, name: `photo-${n}.jpg`, kind: "photo", photo: pixel, preview: "", role: "", step: 0 });
      return importFiles();
    }),
    setImportRoles: (id, roles) => call("setImportRoles", [id, roles], () => {
      importSources = roles.flatMap((r) => importSources.filter((f) => f.id === r.id).map((f) => ({ ...f, role: r.role, step: r.step })));
    }),
    fixImport: (id, f) => call("fixImport", [id, f], () => {
      let text = f.text;
      if (f.field) text = text.startsWith("---\n") ? `---\n${f.field}: ${f.value}\n${text.slice(4)}` : `---\n${f.field}: ${f.value}\n---\n${text}`;
      if (f.section) text = `${text.replace(/\n+$/, "")}\n\n## ${f.section}\n\n`;
      return { text, line: f.section ? text.split("\n").length - 2 : 0, checks: [] };
    }),
    importTemplateFor: (folder) => call("importTemplateFor", [folder], () => (folder.startsWith("recipes") ? "recipe" : "")),
    importPrompt: (id, o) => call("importPrompt", [id, o], () => `Request: import\nTemplate: ${o.template}`),
    importAllow: (id, o) => call("importAllow", [id, o], () => {
      importAgent(o.agent).allowed = true;
    }),
    startImport: (id, o) => call("startImport", [id, o], () => {
      const a = importAgent(o.agent);
      if (!a.allowed) throw new Error(`agent not allowed: ${a.id}`);
      const run = `import-run-${++importSeq}`;
      if (importPicked) {
        setTimeout(() => {
          api.emit("agent:output", { id: run, text: "# Bean soup\n", done: false, error: "" });
          api.emit("agent:output", { id: run, text: "", done: true, error: "" });
        }, 300);
      }
      return run;
    }),
    importDraft: (id) => call("importDraft", [id], () => ({
      folder: "", name: "bean-soup", text: "---\nservings: 4\n---\n# Bean soup\n\nA sample page.\n",
      folders: [{ path: "recipes/mains", title: "Mains" }, { path: "recipes/soups", title: "Soups" }],
      check: ["Servings: not in the photo, set to 4", "Choose a category."],
      checks: [
        { kind: "field" as const, text: "Servings: not in the photo, set to 4", field: "servings", section: "", quote: "", value: "4" },
        { kind: "other" as const, text: "Choose a category.", field: "", section: "", quote: "", value: "" },
      ],
      pictures: [], steps: 0, stepHeading: "Method",
    })),
    importName: (id, folder, name) => call("importName", [id, folder, name], () => name),
    saveImport: (id, s) => call("saveImport", [id, s], () => {
      const path = `${s.folder}/${s.name}.md`;
      sources[path] = s.text;
      return path;
    }),
    cancelImport: (id) => call("cancelImport", [id], () => {}),
    agentPrompt: (r) => call("agentPrompt", [r], () => `Request: ${r.action}\nPage: ${r.title}\n\n${r.history?.length ? `Conversation so far: ${r.history.length} earlier turns\n\n` : ""}${r.question ? `Question: ${r.question}\n\n` : ""}${r.instruction ? `Instruction: ${r.instruction}\n\n` : ""}${r.text}${r.action === "chat" && r.page ? `\n${r.page}` : ""}`),
    allowAgent: (id) => call("allowAgent", [id], () => {
      const a = agentList.find((x) => x.id === id);
      if (!a) throw new Error("This agent is not in config.yml.");
      a.allowed = true;
      api.emit("agents:changed", undefined);
    }),
    forgetAgent: (id) => call("forgetAgent", [id], () => {
      const a = agentList.find((x) => x.id === id);
      if (a) a.allowed = false;
      api.emit("agents:changed", undefined);
    }),
    setDefaultAgent: (id) => call("setDefaultAgent", [id], () => {
      if (!agentList.some((x) => x.id === id)) throw new Error("This agent is not in config.yml.");
      for (const x of agentList) x.default = x.id === id;
      api.emit("agents:changed", undefined);
    }),
    askAgent: (agent, r) => call("askAgent", [agent, r], () => {
      const a = agent ? agentList.find((x) => x.id === agent) : agentList.find((x) => x.default) ?? agentList[0];
      if (!a) throw new Error("No agents are set up. Add one under agents: in config.yml.");
      if (!a.allowed) throw new Error(`agent not allowed: ${a.id}`);
      const id = `fake-${++agentSeq}`;
      const words = (options.agentAnswer ? options.agentAnswer(r.action, r.text) : r.action === "fix" ? r.text : r.action === "insert" ? `A new paragraph, added after line ${r.line ?? 1}.\n` : r.action === "edit" ? `<think>The instruction is “${(r.instruction ?? "").slice(0, 60)}”. I keep the markdown and change only what it asks.</think>\n${r.text.replace(/\s+$/, "")}${r.target === "page" || r.whole ? "\n\nEdited as asked." : " (edited)"}\n` : r.action === "chat" ? `About “${(r.question ?? "").slice(0, 40)}”${r.page ? ` and the page “${r.title}”` : ""}: a sample answer.` : `About “${r.text.slice(0, 40)}”: a sample answer.`).split(/(?<=\s)/);
      const step = () => {
        const w = words.shift();
        if (w === undefined) { agentTimers.delete(id); return api.emit("agent:output", { id, text: "", done: true, error: "" }); }
        api.emit("agent:output", { id, text: w, done: false, error: "" });
        agentTimers.set(id, setTimeout(step, 60));
      };
      agentTimers.set(id, setTimeout(step, 60));
      return id;
    }),
    assistCheck: (path, before, after) => call("assistCheck", [path, before, after], () => ({ new: [], fixed: 0 })),
    shareSelection: (path, title, text) => call("shareSelection", [path, title, text], () => {
      if (text.length > 1 << 20) throw new Error("The selection is too long to share.");
    }),
    cancelAgent: (id) => call("cancelAgent", [id], () => {
      const t = agentTimers.get(id);
      if (t !== undefined) clearTimeout(t);
      agentTimers.delete(id);
    }),
    newTerm: (folder, term) => call("newTerm", [folder, term], () => {
      const name = term.replace(/\s+/g, " ").trim();
      // The same slug as the engine: lower case, accents folded, other runs of characters one "-".
      const slug = name.normalize("NFD").replace(/[\u0300-\u036f]+/g, "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "");
      if (!name) throw new Error("give the term a name");
      if (!slug) throw new Error("the term needs a letter or a digit to name its file");
      const dir = folder.replace(/^\/+|\/+$/g, "");
      const path = dir ? `${dir}/${slug}.md` : `${slug}.md`;
      if (path in sources) return { path, existed: true };
      sources[path] = `---\nlayout: term\n---\n# ${name}\n\nThe definition in one or two sentences (at most 60 words). Say what the term means, not how it is used.\n`;
      return { path, existed: false };
    }),
    reorderNav: (parent, paths) => call("reorderNav", [parent, paths], () => {
      const found = paths.length ? listOf(tree, paths[0]) : null;
      if (!found) throw new Error(`${paths[0] ?? ""}: not a page in the sidebar`);
      if (found.owner !== parent) throw new Error(`${paths[0]}: not under "${parent}"`);
      const pages = found.list.filter((n) => n.kind === "page");
      for (const p of paths) {
        if (!pages.some((n) => n.path === p)) throw new Error(`${p}: not a page next to ${paths[0]}`);
      }
      if (new Set(paths).size !== paths.length || paths.length !== pages.length) throw new Error("give every page of the group, in the new order");
      // Like the engine: the numbered pages come first, folders after them.
      const ordered = paths.map((p) => pages.find((n) => n.path === p)!);
      found.list.splice(0, found.list.length, ...ordered, ...found.list.filter((n) => n.kind !== "page"));
      changed();
    }),
    setNavHidden: (path, hidden) => call("setNavHidden", [path, hidden], () => {
      const found = listOf(tree, path);
      if (!found) throw new Error(`${path}: not a page in the sidebar`);
      if (hidden) found.list.splice(found.list.findIndex((n) => n.path === path), 1);
      changed();
    }),
    revealInFinder: (path) => call("revealInFinder", [path], () => undefined),
    fileTree: () => call("fileTree", [], () => fakeFileTree(Object.keys(sources), tree)),
    structureErrors: () => call("structureErrors", [], () => [] as string[]),
    search: (query, o) => call("search", [query, o], () => fakeSearch(sources, query, o)),
    draft(path, content) {
      api.broadcasts.push({ event: "editor:draft", payload: { path, content } });
    },
    lint: (path, content) => call("lint", [path, content], () => {
      const r = typeof api.lintResult === "function" ? api.lintResult(path, content || (sources[path] ?? "")) : api.lintResult;
      return { available: r.available, alerts: r.alerts.filter((a) => !dictionary.has(a.match)).map((a) => ({ ...a })) };
    }),
    pageInfo: (path) => call("pageInfo", [path], () => ({
      path, absPath: `${(startup.workspace ?? sampleWorkspace()).root}/${path}`, size: new TextEncoder().encode(need(path)).length,
      modTime: Date.UTC(2026, 10, 18, 9, 30), birthTime: Date.UTC(2026, 10, 1, 8, 0),
    })),
    plugins: () => call("plugins", [], () => api.pluginList.map(plugin)),
    updateStatus: () => call("updateStatus", [], () => ({ ...api.updatesState, prefs: { ...api.updatesState.prefs } })),
    checkForUpdates: () => call("checkForUpdates", [], () => {
      api.updatesState = { ...api.updatesState, ...api.updatesOnCheck, checkedAt: new Date().toISOString() };
      api.emit("updates:changed", { ...api.updatesState });
      return { ...api.updatesState };
    }),
    downloadUpdate: () => call("downloadUpdate", [], () => {
      api.updatesState = { ...api.updatesState, state: "ready", progress: 100 };
      api.emit("updates:changed", { ...api.updatesState });
    }),
    restartToUpdate: () => call("restartToUpdate", [], () => undefined),
    openReleasePage: () => call("openReleasePage", [], () => undefined),
    setUpdatePrefs: (p) => call("setUpdatePrefs", [p], () => {
      api.updatesState = { ...api.updatesState, prefs: { ...p } };
      return { ...api.updatesState };
    }),
    pluginTrust: (id, allow) => call("pluginTrust", [id, allow], () => {
      const p = api.pluginList.find((x) => x.id === id);
      if (!p || p.source === "builtin") throw new Error(`plugin "${id}" is not an external plugin`);
      if (p.status !== "invalid") p.status = allow ? "on" : "blocked";
    }),
    layouts: () => call("layouts", [], () => api.layoutList.map(layoutInfo)),
    layoutTrust: (id, allow) => call("layoutTrust", [id, allow], () => {
      const l = api.layoutList.find((x) => x.id === id);
      if (!l || l.source === "builtin") throw new Error(`layout "${id}" is not an external layout`);
      if (l.status !== "invalid") l.status = allow ? "on" : "blocked";
    }),
    layoutStorageGet: (id, key) => call("layoutStorageGet", [id, key], () => layoutStorage.get(id)?.get(key) ?? "null"),
    layoutStorageSet: (id, key, json) => call("layoutStorageSet", [id, key, json], () => {
      if (!STORAGE_KEY.test(key)) throw new Error(`invalid storage key "${key}"`);
      try {
        JSON.parse(json);
      } catch {
        throw new Error("value is not JSON");
      }
      if (!layoutStorage.has(id)) layoutStorage.set(id, new Map());
      layoutStorage.get(id)!.set(key, json);
    }),
    layoutStorageKeys: (id, prefix) => call("layoutStorageKeys", [id, prefix], () =>
      Array.from(layoutStorage.get(id)?.keys() ?? []).filter((k) => k.startsWith(prefix)).sort()),
    pluginStorageGet: (id, key) => call("pluginStorageGet", [id, key], () => storage.get(id)?.get(key) ?? "null"),
    pluginStorageSet: (id, key, json) => call("pluginStorageSet", [id, key, json], () => {
      if (!STORAGE_KEY.test(key)) throw new Error(`invalid storage key "${key}"`);
      try {
        JSON.parse(json);
      } catch {
        throw new Error("value is not JSON");
      }
      if (!storage.has(id)) storage.set(id, new Map());
      storage.get(id)!.set(key, json);
    }),
    pluginInvoke: (id, page, json) => call("pluginInvoke", [id, page, json], () => {
      const r = typeof api.invokeResult === "function" ? (api.invokeResult as (id: string, payload: unknown, page: string) => unknown)(id, JSON.parse(json), page) : api.invokeResult;
      return JSON.stringify(r ?? null);
    }),
    pluginStorageKeys: (id, prefix) => call("pluginStorageKeys", [id, prefix], () =>
      Array.from(storage.get(id)?.keys() ?? []).filter((k) => k.startsWith(prefix)).sort()),
    pluginStream: (id, page, json) => call("pluginStream", [id, page, json], () => `call-${++streamCount}`),
    pluginCancel: (callId) => call("pluginCancel", [callId], () => undefined),
    logs: (since) => call("logs", [since], () => api.logList.filter((e) => e.seq > since)),
    onLog(fn) {
      logListeners.add(fn);
      return () => void logListeners.delete(fn);
    },
    on(event: keyof Events, fn: (p: never) => void) {
      const set = listeners[event] as Set<(p: never) => void>;
      set.add(fn);
      return () => void set.delete(fn);
    },
  };
  return api;
}

/** The Files view of the fake folder (ui/files-view): the sample pages where they are, plus one image, each page
 *  marked by where the tree puts it ("hidden" when the tree has no row for it). */
function fakeFileTree(pages: string[], tree: NavNode[]): FileTree {
  const marks = new Map<string, { title: string; nav: "tree" | "other" }>();
  const walk = (ns: NavNode[], other: boolean) => {
    for (const n of ns) {
      if (n.kind === "page") marks.set(n.path, { title: n.title, nav: other ? "other" : "tree" });
      walk(n.children, other || (n.kind === "group" && n.title === "Other pages"));
    }
  };
  walk(tree, false);
  const root: FileNode[] = [];
  const add = (path: string, kind: "page" | "image") => {
    const parts = path.split("/");
    let level = root;
    for (let i = 0; i < parts.length - 1; i++) {
      const dir = parts.slice(0, i + 1).join("/") + "/";
      let f = level.find((n) => n.path === dir);
      if (!f) { f = { name: parts[i], title: parts[i], path: dir, kind: "folder", children: [] }; level.push(f); }
      level = f.children!;
    }
    const name = parts[parts.length - 1];
    const m = marks.get(path);
    level.push(kind === "image" ? { name, title: name, path, kind, version: "fake1" } : { name, title: m?.title ?? name, path, kind, nav: m?.nav ?? "hidden" });
  };
  for (const p of pages) add(p, "page");
  add("images/screenshot.png", "image");
  const order = (l: FileNode[]): FileNode[] => {
    l.sort((a, b) => (a.kind === "folder") !== (b.kind === "folder") ? (a.kind === "folder" ? -1 : 1) : a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: "base" }));
    for (const n of l) if (n.children) order(n.children);
    return l;
  };
  return { nodes: order(root), omitted: 0 };
}

/** Folder search over the fake folder's sources (ui/folder-search): the same folding as Find, per line. */
function fakeSearch(sources: Record<string, string>, query: string, o: SearchOptions): SearchResult {
  const pages: SearchPage[] = [];
  let total = 0;
  if (!query.trim()) return { pages, total, truncated: false, skipped: 0 };
  for (const path of Object.keys(sources).sort()) {
    const matches: SearchPage["matches"] = [];
    let nth = 0;
    sources[path].split("\n").forEach((line, i) => {
      for (const [from, to] of findSpans(line, query, o.case)) {
        matches.push({ line: i + 1, col: from + 1, text: line, from, to, nth: nth++ });
      }
    });
    if (matches.length) {
      const h1 = /^# (.+)$/m.exec(sources[path]);
      pages.push({ path, title: h1 ? h1[1] : path, matches });
      total += matches.length;
    }
  }
  return { pages, total, truncated: false, skipped: 0 };
}
