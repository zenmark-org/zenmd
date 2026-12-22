import { expect, test, vi } from "vitest";
import type { KitHost } from "../host";
import type { MenuEntry } from "../nav/menu";
import { canBeTerm, isOneWord, quote, selectionEntries, shortText, type SelectionActions, type SelectionContext, type SelectionInfo } from "./entries";

const FEATURES = ["reader", "nav", "find", "editor", "inspector"];
const host = (o: Partial<KitHost> & { features?: string[] } = {}): KitHost =>
  ({
    build: { features: o.features ?? FEATURES } as KitHost["build"],
    selectionInfo: async () => ({ misspelt: false, term: "", glossaries: [] }),
    addWord: async () => undefined,
    search: async () => ({ pages: [], total: 0, truncated: false, skipped: 0 }),
    ...o,
  }) as unknown as KitHost;

const calls: string[] = [];
const actions = (o: Partial<SelectionActions> = {}): SelectionActions => ({
  folder: true,
  cut: () => calls.push("cut"),
  copy: () => calls.push("copy"),
  copyQuote: () => calls.push("quote"),
  addWord: (g) => calls.push(g ? "add-global" : "add-folder"),
  openTerm: (p) => calls.push(`term:${p}`),
  newTerm: (f) => calls.push(`new:${f}`),
  findOnPage: () => calls.push("find"),
  searchFolder: () => calls.push("search"),
  ...o,
});
const ctx = (text: string, where: SelectionContext["where"] = "reader", o: Partial<SelectionContext> = {}): SelectionContext =>
  ({ text, path: "docs/page.md", title: "The Page", where, ...(where === "editor" ? { range: { start: 0, end: text.length } } : {}), ...o });
const known = (o: Partial<SelectionInfo> = {}): SelectionInfo => ({ misspelt: false, term: "", glossaries: ["g"], ...o });

const labels = (list: MenuEntry[]) => list.map((e) => (e === "separator" ? "-" : e.label));
const item = (list: MenuEntry[], label: string) => list.find((e): e is Exclude<MenuEntry, "separator"> => e !== "separator" && e.label === label);

test("the reader's menu for a misspelt word, in order, with separators between the groups", () => {
  const list = selectionEntries(ctx("Teh"), host(), known({ misspelt: true }), actions());
  expect(labels(list)).toEqual([
    "Copy", "Copy as Quote", "-",
    "Add “Teh” to This Folder's Dictionary", "Add “Teh” to My Dictionary", "New Glossary Term…", "-",
    "Find on This Page", "Search in Folder",
  ]);
});

test("the editor adds Cut, and has no Search in Folder; the reader has no Cut", () => {
  const editor = labels(selectionEntries(ctx("Teh", "editor"), host(), known({ misspelt: true }), actions({ searchFolder: undefined })));
  expect(editor.slice(0, 3)).toEqual(["Cut", "Copy", "Copy as Quote"]);
  expect(editor).not.toContain("Search in Folder");
  const asked = selectionEntries(ctx("Teh", "editor"), host(), known(), actions());
  expect(labels(asked)).not.toContain("Search in Folder");
  expect(labels(selectionEntries(ctx("Teh"), host(), known(), actions()))).not.toContain("Cut");
});

test("there is no Paste: the items are only what can be done without reading the clipboard", () => {
  for (const where of ["reader", "editor"] as const) {
    expect(labels(selectionEntries(ctx("Teh", where), host(), known(), actions()))).not.toContain("Paste");
  }
});

test("Add shows only for one word that spelling marks", () => {
  expect(labels(selectionEntries(ctx("Teh"), host(), known({ misspelt: false }), actions()))).not.toContain("Add “Teh” to My Dictionary");
  expect(labels(selectionEntries(ctx("two words"), host(), known({ misspelt: true }), actions())).join("|")).not.toContain("Add ");
  expect(labels(selectionEntries(ctx("  Teh \n"), host(), known({ misspelt: true }), actions())).join("|")).toContain("Add “Teh” to My Dictionary");
});

test("until selectionInfo answers, the items that depend on it are there and disabled", () => {
  const list = selectionEntries(ctx("Teh"), host(), null, actions());
  expect(labels(list)).toEqual([
    "Copy", "Copy as Quote", "-",
    "Add “Teh” to This Folder's Dictionary", "Add “Teh” to My Dictionary", "New Glossary Term…", "-",
    "Find on This Page", "Search in Folder",
  ]);
  for (const l of ["Add “Teh” to This Folder's Dictionary", "Add “Teh” to My Dictionary", "New Glossary Term…"]) {
    expect(item(list, l)!.disabled, l).toBe(true);
  }
  for (const l of ["Copy", "Copy as Quote", "Find on This Page", "Search in Folder"]) expect(item(list, l)!.disabled, l).toBeFalsy();
});

test("a host without selectionInfo leaves those items out; one without addWord leaves out Add", () => {
  const none = selectionEntries(ctx("Teh"), host({ selectionInfo: undefined }), null, actions());
  expect(labels(none)).toEqual(["Copy", "Copy as Quote", "-", "Find on This Page", "Search in Folder"]);
  const noAdd = selectionEntries(ctx("Teh"), host({ addWord: undefined }), known({ misspelt: true }), actions());
  expect(labels(noAdd).join("|")).not.toContain("Add ");
});

test("a term of a glossary: Open Term replaces New Glossary Term", () => {
  const list = selectionEntries(ctx("Alpha"), host(), known({ term: "g/alpha.md" }), actions());
  expect(labels(list)).toContain("Open Term “Alpha”");
  expect(labels(list)).not.toContain("New Glossary Term…");
  item(list, "Open Term “Alpha”")!.run();
  expect(calls.at(-1)).toBe("term:g/alpha.md");
});

test("New Glossary Term is greyed with a tip when the folder has no glossary page, and runs with the nearest glossary", () => {
  const none = selectionEntries(ctx("Alpha"), host(), known({ glossaries: [] }), actions());
  const grey = item(none, "New Glossary Term…")!;
  expect(grey.disabled).toBe(true);
  expect(grey.tip).toBe("This folder has no glossary page");
  const some = selectionEntries(ctx("Alpha"), host(), known({ glossaries: ["docs/words", "g"] }), actions());
  const on = item(some, "New Glossary Term…")!;
  expect(on.disabled).toBeFalsy();
  on.run();
  expect(calls.at(-1)).toBe("new:docs/words");
  // a glossary at the top of the folder is the folder ""
  item(selectionEntries(ctx("Alpha"), host(), known({ glossaries: [""] }), actions()), "New Glossary Term…")!.run();
  expect(calls.at(-1)).toBe("new:");
});

test("what can be a term: one line, at most 60 characters, with a letter or a digit", () => {
  expect(canBeTerm("Front matter")).toBe(true);
  expect(canBeTerm("R2-D2")).toBe(true);
  expect(canBeTerm("2024")).toBe(true);
  expect(canBeTerm("Éclair")).toBe(true);
  expect(canBeTerm("日本語")).toBe(true);
  expect(canBeTerm("a\nb")).toBe(false);
  expect(canBeTerm("!!! ---")).toBe(false);
  expect(canBeTerm("😀")).toBe(false);
  expect(canBeTerm("x".repeat(60))).toBe(true);
  expect(canBeTerm("x".repeat(61))).toBe(false);
  expect(canBeTerm("   ")).toBe(false);
  const long = "word ".repeat(15);
  expect(labels(selectionEntries(ctx(long), host(), known(), actions()))).not.toContain("New Glossary Term…");
  expect(labels(selectionEntries(ctx("a\nb"), host(), known(), actions()))).not.toContain("New Glossary Term…");
});

test("one word: no white space after trimming", () => {
  expect(isOneWord("widget")).toBe(true);
  expect(isOneWord(" widget\n")).toBe(true);
  expect(isOneWord("don't")).toBe(true);
  expect(isOneWord("widget's")).toBe(true);
  expect(isOneWord("two words")).toBe(false);
  expect(isOneWord("a\u00a0b")).toBe(false);
  expect(isOneWord("   ")).toBe(false);
  expect(isOneWord("")).toBe(false);
});

test("the text in an item is cut to 24 characters with …, without splitting an emoji or an accent", () => {
  expect(shortText("short")).toBe("short");
  expect(shortText("a".repeat(24))).toBe("a".repeat(24));
  expect(shortText("a".repeat(25))).toBe("a".repeat(24) + "…");
  expect(shortText("😀".repeat(30))).toBe("😀".repeat(24) + "…");
  expect(shortText("é".repeat(30))).toBe("é".repeat(24) + "…");
  expect(shortText("  two\n  lines ")).toBe("two lines");
  const word = "supercalifragilisticexpialidocious";
  expect(labels(selectionEntries(ctx(word), host(), known({ misspelt: true }), actions())).join("|")).toContain(`Add “${word.slice(0, 24)}…” to My Dictionary`);
  // right to left text is shown as it is
  expect(shortText("שלום עולם")).toBe("שלום עולם");
});

test("the dictionary items: the folder's only with a folder; a page alone has My Dictionary, Clipboard and Find", () => {
  const alone = selectionEntries(ctx("Teh"), host(), known({ misspelt: true, glossaries: [] }), actions({ folder: false, searchFolder: undefined, newTerm: undefined, openTerm: undefined }));
  expect(labels(alone)).toEqual(["Copy", "Copy as Quote", "-", "Add “Teh” to My Dictionary", "-", "Find on This Page"]);
});

test("an item that the build or host does not have is left out, with no separator left behind", () => {
  const bare = selectionEntries(ctx("Teh"), host({ features: ["reader"], selectionInfo: undefined, search: undefined }), null, actions({ findOnPage: undefined, searchFolder: undefined }));
  expect(labels(bare)).toEqual(["Copy", "Copy as Quote"]);
  // a read-only app (no editor): nothing that writes
  const ro = selectionEntries(ctx("Teh"), host({ features: ["reader", "nav", "find"] }), known({ misspelt: true }), actions());
  expect(labels(ro)).toEqual(["Copy", "Copy as Quote", "-", "Find on This Page", "Search in Folder"]);
  // Find is a feature
  expect(labels(selectionEntries(ctx("Teh"), host({ features: ["reader", "editor"] }), known(), actions())).join("|")).not.toContain("Find on This Page");
});

test("separators are never at an end or twice in a row, whatever is left out", () => {
  const texts = ["Teh", "two words", "a\nb", "   ", "!!"];
  const infos = [null, known(), known({ misspelt: true }), known({ term: "g/x.md" }), known({ glossaries: [] })];
  const feats = [FEATURES, ["reader"], ["reader", "find"], ["reader", "editor"], ["reader", "nav", "editor"]];
  const acts = [actions(), actions({ folder: false, searchFolder: undefined }), actions({ findOnPage: undefined, searchFolder: undefined }), actions({ addWord: undefined, newTerm: undefined, openTerm: undefined })];
  for (const text of texts) for (const info of infos) for (const features of feats) for (const act of acts) for (const where of ["reader", "editor"] as const) {
    const l = labels(selectionEntries(ctx(text, where), host({ features }), info, act));
    expect(l[0], JSON.stringify({ text, features, where })).not.toBe("-");
    expect(l.at(-1)).not.toBe("-");
    expect(l.join(",")).not.toContain("-,-");
  }
});

test("Copy and Copy as Quote run the actions", () => {
  const list = selectionEntries(ctx("Teh"), host(), known(), actions());
  item(list, "Copy")!.run();
  item(list, "Copy as Quote")!.run();
  item(list, "Find on This Page")!.run();
  item(list, "Search in Folder")!.run();
  expect(calls.slice(-4)).toEqual(["copy", "quote", "find", "search"]);
  const w = selectionEntries(ctx("Teh"), host(), known({ misspelt: true }), actions());
  item(w, "Add “Teh” to This Folder's Dictionary")!.run();
  item(w, "Add “Teh” to My Dictionary")!.run();
  expect(calls.slice(-2)).toEqual(["add-folder", "add-global"]);
  vi.clearAllMocks();
});

test("Copy as Quote: a > before each line, then a link to the page", () => {
  const c = ctx("first line\nsecond line", "reader", { title: "The Page", path: "docs/page.md" });
  expect(quote(c)).toBe("> first line\n> second line\n\n— [The Page](docs/page.md)");
  // blank lines stay quoted; windows line ends and trailing white space go
  expect(quote(ctx("a\r\n\r\nb\n"))).toBe("> a\n>\n> b\n\n— [The Page](docs/page.md)");
  // brackets in the title and what breaks a link in the path are escaped
  expect(quote(ctx("x", "reader", { title: "Array [of] things", path: "my docs/a (b).md" }))).toBe("> x\n\n— [Array \\[of\\] things](my%20docs/a%20%28b%29.md)");
  // a selection that starts in one block and ends in another is just lines
  expect(quote(ctx("end of one\n\nstart of two"))).toContain("> end of one\n>\n> start of two");
});

// ---- Share with Agents (phase 3, behaviour 35)

const shareHost = (o: Partial<KitHost> & { features?: string[] } = {}): KitHost =>
  host({ features: [...FEATURES, "agents"], shareSelection: async () => undefined, askAgent: async () => "", agents: async () => [], ...o });

test("Share with Agents ends the Agent group, in the reader and the editor", () => {
  for (const where of ["reader", "editor"] as const) {
    const list = selectionEntries(ctx("Teh", where), shareHost(), null, actions({ share: () => calls.push("share"), explain: () => {}, fix: () => {}, ask: () => {}, agents: [{ id: "claude" } as never] }));
    const labels = labelsOf(list);
    expect(labels.slice(labels.indexOf("Explain"))).toEqual(["Explain", "Fix…", "Ask…", "Share with Agents"]);
    expect(labels[labels.indexOf("Explain") - 1]).toBe("-");
  }
});

test("Share with Agents does not need an agent: it is there with none set up, and with no way to ask", () => {
  const none = labelsOf(selectionEntries(ctx("Teh"), shareHost(), null, actions({ share: () => {}, setUpAgent: () => {}, agents: [] })));
  expect(none.slice(-2)).toEqual(["Set Up an Agent…", "Share with Agents"]);
  const askless = labelsOf(selectionEntries(ctx("Teh"), shareHost({ askAgent: undefined }), null, actions({ share: () => {} })));
  expect(askless.slice(-2)).toEqual(["-", "Share with Agents"]);
});

test("Share with Agents is enabled while the agents list is still coming, and runs its action", () => {
  calls.length = 0;
  const list = selectionEntries(ctx("Teh"), shareHost(), null, actions({ share: () => calls.push("share"), explain: () => {}, agents: null }));
  const it = item(list, "Share with Agents")!;
  expect(it.disabled).toBeFalsy();
  it.run();
  expect(calls).toEqual(["share"]);
});

test("a build without the agents feature, a host without shareSelection, or no action has no Share with Agents", () => {
  const act = actions({ share: () => {} });
  expect(labelsOf(selectionEntries(ctx("Teh"), shareHost({ features: FEATURES }), null, act))).not.toContain("Share with Agents");
  expect(labelsOf(selectionEntries(ctx("Teh"), shareHost({ shareSelection: undefined }), null, act))).not.toContain("Share with Agents");
  expect(labelsOf(selectionEntries(ctx("Teh"), shareHost(), null, actions()))).not.toContain("Share with Agents");
});

function labelsOf(list: MenuEntry[]): string[] {
  return labels(list);
}
