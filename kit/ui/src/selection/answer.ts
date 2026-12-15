// What an agent's answer looks like once it is complete (ui/selection-menu, phase 2g, behaviours 84 to 86): an Ask answer
// rendered as markdown by the engine, as Settings › Plugins renders a snippet; the lines an edit changes, shown as a diff;
// and the words of their headers. Everything that comes from an agent goes in as text; the only HTML mounted is what the host
// rendered (the page sanitiser), through the page's own mountPage.
import type { KitHost } from "../host";
import { mountPage } from "../page";
import { foldRows, type DiffRow } from "./changes";

const MARKER = /ZENMARK-DATA-[0-9a-f]{24}/;

/**
 * The answer without the lines that hold a data marker of its request (behaviour 84). The engine removes them while the answer
 * streams; this is the same rule for what it could not tell (a marker split in a way the stream did not show) and for the text
 * Copy, Replace and Insert use.
 */
export function stripMarkers(text: string): string {
  if (!MARKER.test(text)) return text;
  return text.split(/(?<=\n)/).filter((l) => !MARKER.test(l)).join("");
}

/**
 * The streamed text split at its last finished block (behaviour 90): the head is everything up to and with the last blank
 * line that is outside a code fence (``` or ~~~, closed by a line of as many marks of its kind) and outside a `:::` container
 * (closed by its bare `:::` line); the tail is the block still being written. `head + tail` is always the text. A blank line
 * counts when its line break has arrived, and only after some text; with none, the head is "".
 */
export function splitFinished(text: string): { head: string; tail: string } {
  let fence: { ch: string; n: number } | null = null;
  const containers: number[] = [];
  let seen = false;
  let cut = 0;
  const re = /([^\r\n]*)(\r\n|\r|\n)/g;
  for (let m = re.exec(text); m; m = re.exec(text)) {
    const line = m[1];
    if (fence) {
      const t = line.trim();
      if (t.length >= fence.n && t === fence.ch.repeat(t.length)) fence = null;
      continue;
    }
    const open = /^[ \t]*(`{3,}|~{3,})(.*)$/.exec(line);
    if (open && !(open[1][0] === "`" && open[2].includes("`"))) {
      fence = { ch: open[1][0], n: open[1].length };
      seen = true;
      continue;
    }
    const box = /^[ \t]*(:{3,})[ \t]*(.*?)[ \t]*$/.exec(line);
    if (box) {
      if (box[2]) containers.push(box[1].length);
      else if (containers.length && box[1].length >= containers[containers.length - 1]) containers.pop();
      seen = true;
      continue;
    }
    if (line.trim() === "") {
      if (seen && containers.length === 0) cut = m.index + m[0].length;
    } else seen = true;
  }
  return { head: text.slice(0, cut), tail: text.slice(cut) };
}

export type RenderHost = Partial<Pick<KitHost, "preview" | "openExternal">>;

export type RenderOptions = {
  doc: Document;
  host: RenderHost;
  /** The path the page is rendered at: the open page's, so its relative links and its plugins are the page's own. */
  path: string;
  source: string;
  /** A link to a page of the folder: its path and anchor. Without it such a link does nothing. */
  openPage?(path: string, anchor: string): void;
};

/**
 * The markdown rendered as a page is: a `.zen-page` block with the sanitised HTML the host made and the page's plugins. Rejects
 * when the host cannot render or fails; the caller then keeps the plain text. Links never navigate the web view: a page of the
 * folder opens through `openPage`, http, https and mail links go to the host's external-link check, anything else is ignored.
 */
export async function renderAnswer(o: RenderOptions): Promise<HTMLElement> {
  if (!o.host.preview) throw new Error("This host cannot render the answer.");
  const page = await o.host.preview(o.path || "agent-answer.md", o.source);
  const box = o.doc.createElement("div");
  box.className = "zen-page zen-agent-rendered";
  mountPage(box, page);
  box.addEventListener("click", (ev) => {
    const a = (ev.target as Element | null)?.closest?.("a");
    if (!a) return;
    ev.preventDefault();
    const kind = a.getAttribute("data-zen-link");
    if (kind === "broken") return;
    if (kind === "internal") {
      const path = a.getAttribute("data-path") ?? "";
      if (path) o.openPage?.(path, a.getAttribute("data-anchor") ?? "");
      return;
    }
    const href = a.getAttribute("href") ?? "";
    if (/^(https?|mailto):/i.test(href)) void Promise.resolve(o.host.openExternal?.(href)).catch(() => undefined);
  });
  return box;
}

// ---- the headers

/** A header in three parts, the middle one the button that shows the lines in the editor. */
export type HeaderParts = { prefix: string; range: string; rest: string };

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
const span = (from: number, to: number) => (from === to ? `${from}` : `${from}–${to}`);

/** The heading of a section's first line ("## Install ##" is "Install"); "" when the text does not start with one. */
export function sectionTitle(text: string): string {
  return /^#{1,6}[ \t]+(.+?)[ \t]*#*[ \t]*$/m.exec(text.split(/\r\n|\r|\n/, 1)[0])?.[1].trim() ?? "";
}

/** "Lines 12–18: 3 removed, 4 added", "Section Install, lines 12–18: …" or "Whole page: …". */
export function changeHeader(o: { target: "selection" | "section" | "page"; from: number; to: number; removed: number; added: number; title: string }): HeaderParts {
  const lines = `${o.from === o.to ? "line" : "lines"} ${span(o.from, o.to)}`;
  const range = o.target === "page" ? "Whole page"
    : o.target === "section" ? `Section ${o.title || "Top of page"}, ${lines}`
      : lines.charAt(0).toUpperCase() + lines.slice(1);
  return { prefix: "", range, rest: `: ${o.removed} removed, ${o.added} added` };
}

/** "Adds 6 lines at line 11": the lines of the new text, and the line it goes after. */
export function insertHeader(text: string, line: number): HeaderParts {
  const lines = text.replace(/(\r\n|\r|\n)$/, "").split(/\r\n|\r|\n/).length;
  return { prefix: `Adds ${plural(lines, "line", "lines")} at `, range: `line ${line}`, rest: "" };
}

// ---- the diff

/**
 * The rows of a diff as a block: the number of each line, "−" or "+" (black and white: the removed text is struck through in
 * the quiet colour by the style sheet, nothing is coloured), and the unchanged lines folded away, each fold a button that
 * shows its lines in place.
 */
export function diffBody(doc: Document, rows: readonly DiffRow[], context = 2): HTMLElement {
  const box = doc.createElement("div");
  box.className = "zen-agent-diff";
  box.setAttribute("role", "group");
  box.setAttribute("aria-label", "The lines that change");
  box.tabIndex = -1;
  const rowEl = (r: DiffRow): HTMLElement => {
    const row = doc.createElement("div");
    row.className = `zen-diff-row ${r.kind === "del" ? "is-removed" : r.kind === "add" ? "is-added" : "is-same"}`;
    const n = doc.createElement("span");
    n.className = "zen-diff-n";
    n.textContent = String(r.kind === "del" ? r.old : r.new);
    const mark = doc.createElement("span");
    mark.className = "zen-diff-mark";
    mark.textContent = r.kind === "del" ? "−" : r.kind === "add" ? "+" : " ";
    const text = doc.createElement("span");
    text.className = "zen-diff-text";
    text.textContent = r.text;
    row.append(n, mark, text);
    return row;
  };
  for (const item of foldRows(rows, context)) {
    if (item.kind !== "fold") {
      box.append(rowEl(item));
      continue;
    }
    const b = doc.createElement("button");
    b.type = "button";
    b.className = "zen-diff-fold";
    b.textContent = `… ${plural(item.rows.length, "unchanged line", "unchanged lines")}`;
    b.setAttribute("aria-expanded", "false");
    b.addEventListener("click", () => {
      b.replaceWith(...item.rows.map(rowEl));
      box.focus();
    });
    box.append(b);
  }
  return box;
}
