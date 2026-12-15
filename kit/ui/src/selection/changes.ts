// How much an edit of the whole page changes (ui/selection-menu, phase 2e, behaviour 69): a small line diff, written here
// so that no dependency is needed. The count is the lines added plus the lines removed.

const split = (s: string): string[] => s.split(/\r\n|\r|\n/);

/** The largest comparison (lines × lines, after the shared start and end are left out) that is done exactly. */
const EXACT = 16_000_000;

/** The length of the longest common run of lines (not necessarily next to each other), by the usual table with two rows. */
function common(a: string[], b: string[]): number {
  let prev = new Uint32Array(b.length + 1);
  let cur = new Uint32Array(b.length + 1);
  for (let i = 1; i <= a.length; i++) {
    for (let j = 1; j <= b.length; j++) cur[j] = a[i - 1] === b[j - 1] ? prev[j - 1] + 1 : Math.max(prev[j], cur[j - 1]);
    [prev, cur] = [cur, prev];
  }
  return prev[b.length];
}

/** Lines in common counted as a bag, for the pages too different to compare exactly: never more than the true answer's count. */
function bag(a: string[], b: string[]): number {
  const seen = new Map<string, number>();
  for (const l of a) seen.set(l, (seen.get(l) ?? 0) + 1);
  let n = 0;
  for (const l of b) {
    const k = seen.get(l) ?? 0;
    if (k > 0) { seen.set(l, k - 1); n++; }
  }
  return n;
}

/** Lines added plus lines removed going from `before` to `after`; line ends do not count, a trailing newline is a line. */
export function lineChanges(before: string, after: string): number {
  const a = split(before);
  const b = split(after);
  let start = 0;
  while (start < a.length && start < b.length && a[start] === b[start]) start++;
  let endA = a.length;
  let endB = b.length;
  while (endA > start && endB > start && a[endA - 1] === b[endB - 1]) { endA--; endB--; }
  const x = a.slice(start, endA);
  const y = b.slice(start, endB);
  if (x.length === 0 || y.length === 0) return x.length + y.length;
  const same = x.length * y.length <= EXACT ? common(x, y) : bag(x, y);
  return x.length + y.length - 2 * same;
}

/** The label of Replace for a whole page: "Replace Page (12 lines changed)", or "No changes" when the text is the same. */
export function replacePageLabel(before: string, after: string): string {
  if (before === after) return "No changes";
  const n = Math.max(1, lineChanges(before, after)); // only the line ends differ: still a change
  return `Replace Page (${n} ${n === 1 ? "line" : "lines"} changed)`;
}

// ---- the lines that change (phase 2g, behaviour 86)

/** One line of a diff: removed, added or unchanged, with its number in the old text and/or the new one. */
export type DiffRow = { kind: "same" | "del" | "add"; text: string; old?: number; new?: number };
/** What is shown: a row, or a run of unchanged rows folded away. */
export type DiffItem = DiffRow | { kind: "fold"; rows: DiffRow[] };

/** The largest table (cells) of the exact comparison; a bigger change is shown as all removed, then all added. */
const TABLE = 4_000_000;

/**
 * The rows that take `before` to `after`: the lines of the old text numbered from `first`, and the lines of the new one the same
 * way. A removed line comes before the added ones at the same place. A line end both texts end with is not a line.
 */
export function diffRows(before: string, after: string, first = 1): DiffRow[] {
  if (before === "" && after === "") return [];
  const a = split(before);
  const b = split(after);
  if (a.length > 0 && b.length > 0 && a[a.length - 1] === "" && b[b.length - 1] === "") { a.pop(); b.pop(); }
  let lo = 0;
  while (lo < a.length && lo < b.length && a[lo] === b[lo]) lo++;
  let ea = a.length;
  let eb = b.length;
  while (ea > lo && eb > lo && a[ea - 1] === b[eb - 1]) { ea--; eb--; }
  const rows: DiffRow[] = [];
  for (let k = 0; k < lo; k++) rows.push({ kind: "same", text: a[k], old: first + k, new: first + k });
  const x = a.slice(lo, ea);
  const y = b.slice(lo, eb);
  const del = (i: number) => rows.push({ kind: "del", text: a[i], old: first + i });
  const add = (j: number) => rows.push({ kind: "add", text: b[j], new: first + j });
  if (x.length === 0 || y.length === 0 || x.length * y.length > TABLE) {
    for (let i = lo; i < ea; i++) del(i);
    for (let j = lo; j < eb; j++) add(j);
  } else {
    const w = y.length + 1;
    const t = new Uint32Array((x.length + 1) * w);
    for (let i = x.length - 1; i >= 0; i--) {
      for (let j = y.length - 1; j >= 0; j--) t[i * w + j] = x[i] === y[j] ? t[(i + 1) * w + j + 1] + 1 : Math.max(t[(i + 1) * w + j], t[i * w + j + 1]);
    }
    let i = 0;
    let j = 0;
    while (i < x.length || j < y.length) {
      if (i < x.length && j < y.length && x[i] === y[j]) {
        rows.push({ kind: "same", text: x[i], old: first + lo + i, new: first + lo + j });
        i++; j++;
      } else if (j < y.length && (i === x.length || t[i * w + j + 1] > t[(i + 1) * w + j])) {
        add(lo + j++);
      } else {
        del(lo + i++);
      }
    }
  }
  for (let k = 0; ea + k < a.length; k++) rows.push({ kind: "same", text: a[ea + k], old: first + ea + k, new: first + eb + k });
  return rows;
}

/** How many lines the rows remove and add. */
export function diffCounts(rows: readonly DiffRow[]): { removed: number; added: number } {
  let removed = 0;
  let added = 0;
  for (const r of rows) { if (r.kind === "del") removed++; else if (r.kind === "add") added++; }
  return { removed, added };
}

/** The rows with each run of unchanged lines folded, but `context` lines kept beside a change; a run of one line is shown. */
export function foldRows(rows: readonly DiffRow[], context = 2): DiffItem[] {
  const keep = rows.map((r) => r.kind !== "same");
  for (let i = 0; i < rows.length; i++) {
    if (rows[i].kind === "same") continue;
    for (let k = Math.max(0, i - context); k <= Math.min(rows.length - 1, i + context); k++) keep[k] = true;
  }
  const out: DiffItem[] = [];
  for (let i = 0; i < rows.length;) {
    if (keep[i]) { out.push(rows[i++]); continue; }
    let j = i;
    while (j < rows.length && !keep[j]) j++;
    if (j - i >= 2) out.push({ kind: "fold", rows: rows.slice(i, j) });
    else out.push(...rows.slice(i, j));
    i = j;
  }
  return out;
}
