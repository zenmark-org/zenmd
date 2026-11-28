// The sidebar's search view (ui/folder-search): a search field, three toggles and the results, drawn by the same
// renderTree as Pages and Files. Page text only goes in through textContent and DOM nodes, never as HTML.
import type { NavNode } from "../host";
import { el } from "../shell/dom";
import { focusPath, renderTree } from "./tree";

/** The nav feature listens for this on the document: show the search view, or focus its field (the header's button, ⇧⌘F). */
export const SEARCH_OPEN = "zen-search-open";
/** The nav feature says on the document, with a boolean detail, whether search is there (a folder is open and the api searches); the header's button follows. */
export const SEARCH_AVAILABLE = "zen-search-available";

// Declared here until the kit's host.ts has them (Integration: kit/ui/src/host.ts `search?` and its types).
export type SearchOptions = { case: boolean; word: boolean; hidden: boolean };
/** A match on a page: its line and column in the file, the line (cut), the match within it (UTF-16 units) and its occurrence number on the page. */
export type SearchMatch = { line: number; col: number; text: string; from: number; to: number; nth: number };
export type SearchPage = { path: string; title: string; hidden?: boolean; matches: SearchMatch[] };
export type SearchResult = { pages: SearchPage[]; total: number; truncated: boolean; skipped: number };

const DEBOUNCE_MS = 200;
const SEARCHING_MS = 300;
const queryKey = (root: string) => `zen.search.query:${root}`;

export type SearchEnv = {
  search(query: string, o: SearchOptions): Promise<SearchResult>;
  /** Opens a match: the page, then its Find bar at the nth match. query and options are the ones the shown results were searched with. */
  open(path: string, query: string, match: SearchMatch, o: { case: boolean; word: boolean }): void;
  /** A search failed. */
  fail(err: unknown): void;
  /** Esc in the field: the view is to close. */
  close(): void;
};

export type SearchView = {
  el: HTMLElement;
  shown(): boolean;
  /** Shows the view for the folder `root`: the field (focused, its text selected) holds the folder's last query, and its results are fetched. */
  show(root: string): void;
  /** Hides the view; a search in flight is forgotten. */
  hide(): void;
  /** Runs the search again (the folder changed), keeping the selected row when it is still there. */
  refresh(): void;
  destroy(): void;
};

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/** The line with the match in a <mark>, as text nodes. A span that does not fit the text leaves it unmarked. */
export function markedLine(text: string, from: number, to: number): Node[] {
  if (!(from >= 0 && to > from && to <= text.length)) return [document.createTextNode(text)];
  const mark = el("mark", "", text.slice(from, to));
  return [document.createTextNode(text.slice(0, from)), mark, document.createTextNode(text.slice(to))];
}

export function createSearchView(env: SearchEnv): SearchView {
  const root = el("div", "zen-nav-search");
  root.hidden = true;
  const field = el("input", "zen-nav-search-field");
  field.type = "text";
  field.placeholder = "Search";
  field.setAttribute("aria-label", "Search in folder");
  field.autocomplete = "off";
  field.spellcheck = false;

  const toggleDefs = [
    { key: "case", text: "Aa", label: "Match case" },
    { key: "word", text: "ab", label: "Whole word" },
    { key: "hidden", text: "Hidden pages", label: "Hidden pages" },
  ] as const;
  const opts: SearchOptions = { case: false, word: false, hidden: false };
  const group = el("div", "zen-settings-segment zen-nav-search-toggles");
  group.setAttribute("role", "group");
  group.setAttribute("aria-label", "Search options");
  for (const d of toggleDefs) {
    const b = el("button", "zen-settings-segment-option", d.text);
    b.type = "button";
    b.setAttribute("aria-label", d.label);
    b.title = d.label;
    b.setAttribute("aria-pressed", "false");
    b.addEventListener("click", () => {
      opts[d.key] = !opts[d.key];
      b.setAttribute("aria-pressed", String(opts[d.key]));
      run();
    });
    group.append(b);
  }
  const countLine = el("p", "zen-nav-search-count");
  countLine.setAttribute("aria-live", "polite");
  const results = el("div", "zen-nav-search-results");
  const note = el("p", "zen-nav-search-note zen-nav-empty");
  root.append(field, group, countLine, results, note);

  let folder = "";
  let seq = 0;
  let debounce: ReturnType<typeof setTimeout> | undefined;
  let searching: ReturnType<typeof setTimeout> | undefined;
  // What the rows on screen were searched with, and what each synthetic row path stands for.
  let shownQuery = "";
  let shownOpts = { case: false, word: false };
  let rowMatch = new Map<string, { page: string; match: SearchMatch }>();
  let expanded = new Set<string>();
  let data: SearchResult | null = null;

  const saveQuery = () => { try { localStorage.setItem(queryKey(folder), field.value); } catch { /* storage unavailable */ } };
  const loadQuery = (): string => { try { return localStorage.getItem(queryKey(folder)) ?? ""; } catch { return ""; } };

  const setNote = (text: string) => { note.textContent = text; note.hidden = !text; };

  function draw(keepExpanded: boolean): void {
    rowMatch = new Map();
    if (!data || !data.pages.length) {
      results.replaceChildren();
      countLine.textContent = "";
      setNote(data ? "No matches" : field.value.trim() ? "" : "Search the pages of this folder");
      return;
    }
    const tree: NavNode[] = data.pages.map((page) => ({
      title: page.title || page.path,
      path: page.path,
      kind: "group",
      children: page.matches.map((m, i) => {
        const path = `${page.path}\u0000${i}`;
        rowMatch.set(path, { page: page.path, match: m });
        return { title: m.text, path, kind: "page" as const, children: [] };
      }),
    }));
    if (!keepExpanded) expanded = new Set(data.pages.map((p) => p.path));
    const badges: Record<string, string> = {};
    for (const p of data.pages) badges[p.path] = p.hidden ? `${p.matches.length} hidden` : String(p.matches.length);
    renderTree(results, tree, {
      current: "",
      expanded,
      badges,
      onOpen: (path) => {
        const hit = rowMatch.get(path);
        if (!hit) return;
        env.open(hit.page, shownQuery, hit.match, shownOpts);
        if (!results.contains(document.activeElement)) focusPath(results, path); // the focus stays in the results
      },
      onToggle: (path, open) => {
        if (open) expanded.add(path); else expanded.delete(path);
        draw(true);
        focusPath(results, path);
      },
    });
    results.querySelector("[role=tree]")?.setAttribute("aria-label", "Search results");
    for (const li of Array.from(results.querySelectorAll<HTMLElement>("[role=treeitem]"))) {
      const path = li.dataset.path ?? "";
      const row = li.querySelector<HTMLElement>(":scope > .zen-nav-row");
      const hit = rowMatch.get(path);
      if (hit && row) {
        const label = row.querySelector<HTMLElement>(".zen-nav-label");
        label?.replaceChildren(...markedLine(hit.match.text, hit.match.from, hit.match.to));
        row.title = `Line ${hit.match.line}`;
      } else if (row) {
        row.title = path; // a page's group: its path
        if (data.pages.find((p) => p.path === path)?.hidden) {
          const badge = row.querySelector<HTMLElement>(".zen-nav-badge");
          if (badge) badge.title = "Hidden from the Pages view";
        }
      }
    }
    countLine.textContent = `${plural(data.total, "match", "matches")} in ${plural(data.pages.length, "page", "pages")}`;
    setNote(data.truncated ? "More matches not shown: refine the search" : "");
  }

  function run(keepExpanded = false): void {
    clearTimeout(debounce);
    clearTimeout(searching);
    const id = ++seq;
    const query = field.value;
    if (!query.trim()) {
      data = null;
      draw(false);
      return;
    }
    searching = setTimeout(() => { if (id === seq) setNote("Searching…"); }, SEARCHING_MS);
    env.search(query, { ...opts }).then(
      (res) => {
        if (id !== seq) return; // a newer search is on its way
        clearTimeout(searching);
        shownQuery = query;
        shownOpts = { case: opts.case, word: opts.word };
        data = res;
        draw(keepExpanded);
      },
      (err) => {
        if (id !== seq) return;
        clearTimeout(searching);
        setNote("");
        env.fail(err);
      },
    );
  }

  field.addEventListener("input", () => {
    saveQuery();
    clearTimeout(debounce);
    debounce = setTimeout(() => run(), DEBOUNCE_MS);
  });
  root.addEventListener("keydown", (e) => {
    const target = e.target as Element;
    if (e.key === "Escape" && !e.metaKey && !e.ctrlKey && !e.altKey) {
      e.preventDefault();
      e.stopPropagation();
      if (target === field) env.close();
      else field.focus(); // in the results or the toggles: back to the field
      return;
    }
    if (e.key === "ArrowDown" && target === field) {
      const first = results.querySelector<HTMLElement>("[role=treeitem]");
      if (first && focusPath(results, first.dataset.path ?? "")) e.preventDefault();
    }
  });

  return {
    el: root,
    shown: () => !root.hidden,
    show(r) {
      const was = !root.hidden;
      root.hidden = false;
      if (!was || r !== folder) {
        folder = r;
        field.value = loadQuery();
        data = null;
        draw(false);
        if (field.value.trim()) run();
      }
      field.focus();
      field.select();
    },
    hide() {
      root.hidden = true;
      seq++;
      clearTimeout(debounce);
      clearTimeout(searching);
    },
    refresh() {
      if (!root.hidden && field.value.trim()) run(true);
    },
    destroy() {
      seq++;
      clearTimeout(debounce);
      clearTimeout(searching);
      root.remove();
    },
  };
}
