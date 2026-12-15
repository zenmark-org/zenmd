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
