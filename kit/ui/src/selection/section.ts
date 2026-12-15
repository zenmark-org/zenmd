// The section at the cursor, and where an insert goes (ui/selection-menu, phase 2f, behaviours 73 and 74). The same rules as
// engine/agents/facts.go (SectionAt, InsertAfterLine), which `zenmd ask` uses, so the panel and the command line agree.
// Pure text functions: lines are 1-based, offsets are UTF-16 units of the source, which has "\n" line ends (a textarea's value).

/** The title of the text before the first heading. */
export const TOP_OF_PAGE = "Top of page";

export type Heading = { line: number; level: number; title: string };

/** A section: its lines (from, to; the heading's line to the last line with text) and the same as offsets (start, end). */
export type Section = { from: number; to: number; start: number; end: number; /** "" when the page has no section for the cursor: it is the whole page. */ title: string };

const split = (text: string): string[] => {
  const ls = text.replace(/\r\n/g, "\n").split("\n");
  if (ls.length > 1 && ls[ls.length - 1] === "") ls.pop(); // a final line break does not start another line
  return ls;
};

/** The number of lines of text; "" is one empty line. */
export const lineCount = (text: string): number => split(text).length;

/** The line (1-based) that holds the offset; the offset of a line break is still in its line. */
export function lineOf(text: string, offset: number): number {
  const end = Math.max(0, Math.min(offset, text.length));
  let n = 1;
  for (let i = 0; i < end; i++) if (text.charCodeAt(i) === 10) n++;
  return Math.min(n, lineCount(text));
}

/** The offset where a line starts. */
export function lineStart(text: string, line: number): number {
  let at = 0;
  for (let n = 1; n < line; n++) {
    const next = text.indexOf("\n", at);
    if (next < 0) return text.length;
    at = next + 1;
  }
  return at;
}

/** The offset where a line's text ends (before its line break). */
export function lineEnd(text: string, line: number): number {
  const next = text.indexOf("\n", lineStart(text, line));
  return next < 0 ? text.length : next;
}

const ATX = /^ {0,3}(#{1,6})[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$/;

/** The page's ATX headings. The frontmatter and code fences hold none. */
export function headings(text: string): Heading[] {
  const ls = split(text);
  const out: Heading[] = [];
  let i = 0;
  if (ls[0]?.trimEnd() === "---") {
    for (let j = 1; j < ls.length; j++) {
      const t = ls[j].trimEnd();
      if (t === "---" || t === "...") { i = j + 1; break; }
    }
  }
  let fence = "";
  let flen = 0;
  for (; i < ls.length; i++) {
    const m = /^ {0,3}(`{3,}|~{3,})(.*)$/.exec(ls[i]);
    if (m) {
      const ch = m[1][0];
      if (!fence && !(ch === "`" && m[2].includes("`"))) { fence = ch; flen = m[1].length; continue; }
      if (fence === ch && m[1].length >= flen && m[2].trim() === "") { fence = ""; continue; }
    }
    if (fence) continue;
    const h = ATX.exec(ls[i]);
    if (h) out.push({ line: i + 1, level: h[1].length, title: h[2].trim() });
  }
  return out;
}

/**
 * The section the cursor (an offset) is in: from its heading to the line before the next heading of the same or a higher level,
 * without the blank lines at its end. The text before the first heading is "Top of page". When that has no text, or the page
 * has no heading, the section is the whole page and its title is "".
 */
export function sectionAt(text: string, offset: number): Section {
  const ls = split(text);
  const hs = headings(text);
  const line = lineOf(text, offset);
  const n = ls.length;
  const make = (from: number, to: number, title: string): Section => ({ from, to, title, start: lineStart(text, from), end: lineEnd(text, to) });
  /** The last line before `next` that has text, but not before `from`. */
  const last = (from: number, next: number): number => {
    let e = next - 1;
    while (e > from && ls[e - 1].trim() === "") e--;
    return e;
  };
  let cur = -1;
  hs.forEach((h, i) => { if (h.line <= line) cur = i; });
  if (cur < 0) {
    if (hs.length === 0) return make(1, n, "");
    const to = last(1, hs[0].line);
    return ls.slice(0, to).join("").trim() === "" ? make(1, n, "") : make(1, to, TOP_OF_PAGE);
  }
  const h = hs[cur];
  const next = hs.slice(cur + 1).find((o) => o.level <= h.level)?.line ?? n + 1;
  return make(h.line, last(h.line, next), h.title);
}

/**
 * What to put into the source to insert `answer` after `line`, on lines of its own: a blank line before it unless the line is
 * blank, and after it unless the next line is blank or there is none. `at` is the end of the line's text; the insertion is the
 * one change, so it is one undo step. An empty page is the answer.
 */
export function insertionAfter(text: string, line: number, answer: string): { at: number; text: string } {
  const block = answer.replace(/\r\n/g, "\n").replace(/\n+$/, "");
  if (text.trim() === "") return { at: 0, text: block + "\n" };
  const ls = split(text);
  const n = Math.max(1, Math.min(line, ls.length));
  const before = ls[n - 1].trim() !== "" ? "\n\n" : "\n";
  const after = n < ls.length && ls[n].trim() !== "" ? "\n" : "";
  return { at: lineEnd(text, n), text: before + block + after };
}
