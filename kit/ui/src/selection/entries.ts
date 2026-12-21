// The items of the selection menu (ui/selection-menu) for the text that is selected. Pure: what the build, the host and
// the engine's answer allow goes in, a list of menu entries comes out, so it is tested without a window. An item that
// the build or the host does not have is left out, as in the sidebar's menu (nav/entries.ts).
import { hasFeature, type AgentInfo, type KitHost, type SelectionInfo } from "../host";
import type { MenuEntry } from "../nav/menu";
import { copyLink } from "../nav/siblings";

export type { SelectionInfo } from "../host";

/** The selected text and where it is: the reader's page, or the editor's source (then with its range). */
export type SelectionContext = {
  text: string;
  path: string;
  title: string;
  where: "reader" | "editor";
  /** The editor's selection, in UTF-16 units of the textarea's value. */
  range?: { start: number; end: number };
};

/** What the items do; one that is missing leaves its item out. */
export type SelectionActions = {
  /** A folder is open: false for one page opened alone (then only My Dictionary, the clipboard group and Find). */
  folder: boolean;
  cut?(): void;
  copy(): void;
  copyQuote(): void;
  /** Adds the word to the dictionary of this folder (global false) or of every folder. */
  addWord?(global: boolean): void;
  openTerm?(path: string): void;
  /** New Glossary Term… in the glossary folder given (the nearest one). */
  newTerm?(folder: string): void;
  findOnPage?(): void;
  searchFolder?(): void;
  /** Ask an agent (phase 2): the three requests, and the way to set an agent up when there is none. */
  explain?(): void;
  fix?(): void;
  /** Edit… (phase 2e): Fix… with the user's own instruction. In the editor only. */
  edit?(): void;
  ask?(): void;
  setUpAgent?(): void;
  /** Share with Agents (phase 3): the selection goes to the agents that read this folder through zenmd mcp. */
  share?(): void;
  /** The agents of config.yml: null until the list comes (the items are there, disabled); an empty list has only Set Up an Agent…. */
  agents?: AgentInfo[] | null;
};

/** The text of an item is cut to this many characters. */
export const MAX_LABEL = 24;
/** The longest text that can be a term. */
export const MAX_TERM = 60;

const NO_GLOSSARY = "This folder has no glossary page";

const segmenter = typeof Intl !== "undefined" && "Segmenter" in Intl ? new Intl.Segmenter(undefined, { granularity: "grapheme" }) : null;
const characters = (s: string): string[] => (segmenter ? Array.from(segmenter.segment(s), (x) => x.segment) : Array.from(s));

/** The text as it is shown in an item: white space collapsed, cut to 24 characters (never inside an emoji or an accent) with …. */
export function shortText(text: string): string {
  const t = text.trim().replace(/\s+/g, " ");
  const chars = characters(t);
  return chars.length > MAX_LABEL ? chars.slice(0, MAX_LABEL).join("") + "…" : t;
}

/** One word: no white space after trimming. */
export function isOneWord(text: string): boolean {
  const t = text.trim();
  return t !== "" && !/\s/.test(t);
}

const LETTER = new RegExp("[\\p{L}\\p{N}]", "u");

/** A term: one line, at most 60 characters, with a letter or a digit. */
export function canBeTerm(text: string): boolean {
  const t = text.trim();
  return t !== "" && !/[\r\n\u2028\u2029]/.test(t) && Array.from(t).length <= MAX_TERM && LETTER.test(t);
}

/** The selection as a markdown quote, then a link to the page it came from: `— [Title](path.md)`. */
export function quote(c: SelectionContext): string {
  const lines = c.text.replace(/\r\n?|\u2028|\u2029/g, "\n").replace(/^\n+/, "").trimEnd().split("\n");
  const quoted = lines.map((l) => (l.trim() === "" ? ">" : `> ${l}`)).join("\n");
  return `${quoted}\n\n— ${copyLink(c.title || c.path, c.path, "")}`;
}

type Item = Exclude<MenuEntry, "separator">;

/**
 * The menu for `c`. `info` is selectionInfo's answer: null until it comes (or when it never does, or fails): the items that
 * need it are there and disabled. A host without selectionInfo has no such items at all.
 */
export function selectionEntries(c: SelectionContext, host: KitHost, info: SelectionInfo | null, act: SelectionActions): MenuEntry[] {
  const editor = c.where === "editor";
  const canEdit = hasFeature(host, "editor");
  const known = !!host.selectionInfo;
  const label = shortText(c.text);
  const groups: Item[][] = [];
  const add = (...items: (Item | false | undefined)[]) => {
    const g = items.filter((x): x is Item => !!x);
    if (g.length) groups.push(g);
  };

  // Clipboard. There is no Paste: reading the clipboard from a page makes the web view ask for it with its own button,
  // and ⌘V and the system's menu (⇧ held) have it.
  add(
    editor && !!act.cut && { label: "Cut", run: () => act.cut!() },
    { label: "Copy", run: () => act.copy() },
    { label: "Copy as Quote", run: () => act.copyQuote() },
  );

  // Words: the dictionary, and the glossary.
  const word = canEdit && known && !!host.addWord && !!act.addWord && isOneWord(c.text);
  const pending = info === null;
  const dictionary = (global: boolean, text: string): Item | false =>
    word && (pending || info.misspelt) && { label: text, run: () => act.addWord!(global), disabled: pending };
  const term = known && act.folder && canBeTerm(c.text);
  add(
    act.folder && dictionary(false, `Add “${label}” to This Folder's Dictionary`),
    dictionary(true, `Add “${label}” to My Dictionary`),
    known && act.folder && !!act.openTerm && !!info?.term && { label: `Open Term “${label}”`, run: () => act.openTerm!(info.term) },
    canEdit && term && !!act.newTerm && !info?.term && newTermItem(info, act),
  );

  // Find.
  add(
    hasFeature(host, "find") && !!act.findOnPage && { label: "Find on This Page", run: () => act.findOnPage!() },
    !editor && act.folder && !!act.searchFolder && !!host.search && hasFeature(host, "nav") && { label: "Search in Folder", run: () => act.searchFolder!() },
  );

  // Agent: a build without the feature, or a host that cannot ask, has no such items. Share with Agents (phase 3) needs
  // no agent of config.yml, only the feature and the host's shareSelection.
  if (hasFeature(host, "agents")) {
    const items: (Item | false | undefined)[] = [];
    if (!!host.askAgent && (hasAgentActions(act) || !!act.setUpAgent)) {
      if (act.agents === null) {
        items.push(
          { label: "Explain", run: () => {}, disabled: true },
          { label: "Fix…", run: () => {}, disabled: true },
          editor && !!act.edit && { label: "Edit…", run: () => {}, disabled: true },
          { label: "Ask…", run: () => {}, disabled: true },
        );
      } else if (act.agents && act.agents.length === 0) {
        items.push(!!act.setUpAgent && { label: "Set Up an Agent…", run: () => act.setUpAgent!() });
      } else if (act.agents) {
        items.push(
          !!act.explain && { label: "Explain", run: () => act.explain!() },
          !!act.fix && { label: "Fix…", run: () => act.fix!() },
          editor && !!act.edit && { label: "Edit…", run: () => act.edit!() },
          !!act.ask && { label: "Ask…", run: () => act.ask!() },
        );
      }
    }
    items.push(!!host.shareSelection && !!act.share && { label: "Share with Agents", run: () => act.share!() });
    add(...items);
  }

  return groups.flatMap((g, i) => (i ? ["separator" as const, ...g] : g));
}

const hasAgentActions = (a: SelectionActions): boolean => !!(a.explain || a.fix || a.edit || a.ask);

function newTermItem(info: SelectionInfo | null, act: SelectionActions): Item {
  const text = "New Glossary Term…";
  if (info === null) return { label: text, run: () => {}, disabled: true };
  const nearest = info.glossaries[0];
  if (nearest === undefined) return { label: text, run: () => {}, disabled: true, tip: NO_GLOSSARY };
  return { label: text, run: () => act.newTerm!(nearest) };
}
