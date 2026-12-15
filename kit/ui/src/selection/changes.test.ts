import { expect, test } from "vitest";
import { diffCounts, diffRows, foldRows, lineChanges, replacePageLabel, type DiffRow } from "./changes";

// Behaviour 69 (phase 2e): "Replace Page (12 lines changed)" is the lines added plus the lines removed, by a line diff.

const lines = (...l: string[]) => l.join("\n");

test("the same text has no changes", () => {
  expect(lineChanges("a\nb\nc", "a\nb\nc")).toBe(0);
  expect(lineChanges("", "")).toBe(0);
  expect(replacePageLabel("a\nb", "a\nb")).toBe("No changes");
});

test("lines added plus lines removed", () => {
  expect(lineChanges(lines("a", "b", "c"), lines("a", "B", "c"))).toBe(2); // one out, one in
  expect(lineChanges(lines("a", "b"), lines("a", "b", "c", "d", "e"))).toBe(3); // three added
  expect(lineChanges(lines("a", "b", "c", "d"), lines("a", "d"))).toBe(2); // two removed
  expect(lineChanges(lines("a", "b", "c"), lines("c", "b", "a"))).toBe(4); // a reorder: the longest common run stays
  expect(lineChanges("", lines("a", "b"))).toBe(3); // "" is one empty line; it goes, two come: 1 + 2
  expect(lineChanges(lines("x", "y"), "")).toBe(3);
});

test("line ends do not count, and a trailing newline is a line of its own", () => {
  expect(lineChanges("a\r\nb\r\n", "a\nb\n")).toBe(0);
  expect(lineChanges("a\nb", "a\nb\n")).toBe(1);
});

test("the label", () => {
  expect(replacePageLabel(lines("a", "b", "c"), lines("a", "B", "c"))).toBe("Replace Page (2 lines changed)");
  expect(replacePageLabel("a\nb", "a\nb\nc")).toBe("Replace Page (1 line changed)");
  expect(replacePageLabel("a", "b")).toBe("Replace Page (2 lines changed)");
  // The text differs only in its line ends: it is still a change, of at least one line.
  expect(replacePageLabel("a\r\nb", "a\nb")).toBe("Replace Page (1 line changed)");
  const big = Array.from({ length: 1234 }, (_, i) => `line ${i}`);
  expect(replacePageLabel(big.join("\n"), big.slice(0, 1222).join("\n"))).toBe("Replace Page (12 lines changed)");
  expect(replacePageLabel("x", "y").startsWith("Replace Page")).toBe(true);
});

test("a page of thousands of lines is compared quickly, with no dependency", () => {
  const a = Array.from({ length: 3000 }, (_, i) => `line ${i}`);
  const b = a.slice();
  b[1500] = "changed";
  b.splice(10, 0, "new");
  const t = Date.now();
  expect(lineChanges(a.join("\n"), b.join("\n"))).toBe(3);
  // Nothing in common over many lines: still an answer, never a hang.
  const x = Array.from({ length: 24000 }, (_, i) => `a${i}`).join("\n");
  const y = Array.from({ length: 24000 }, (_, i) => `b${i}`).join("\n");
  expect(lineChanges(x, y)).toBe(48000);
  expect(Date.now() - t).toBeLessThan(3000);
});

// ---- phase 2g, behaviour 86: the lines that change

const show = (rows: DiffRow[]) => rows.map((r) => `${r.kind === "del" ? "-" : r.kind === "add" ? "+" : " "}${r.kind === "add" ? r.new : r.kind === "del" ? r.old : r.new} ${r.text}`);

test("diffRows: removed lines, added lines and the lines that stay, each with its number", () => {
  const rows = diffRows(lines("a", "b", "c", "d"), lines("a", "B", "B2", "d"), 10);
  expect(show(rows)).toEqual([" 10 a", "-11 b", "-12 c", "+11 B", "+12 B2", " 13 d"]);
  expect(rows[0]).toMatchObject({ kind: "same", old: 10, new: 10 });
  expect(rows[1]).toMatchObject({ kind: "del", old: 11 });
  expect(rows[1].new).toBeUndefined();
  expect(rows[3]).toMatchObject({ kind: "add", new: 11 });
  // lines added before an unchanged one move its number in the new text only
  const moved = diffRows(lines("x", "y"), lines("x", "n1", "n2", "y"), 1);
  expect(moved.map((r) => [r.kind, r.old, r.new])).toEqual([["same", 1, 1], ["add", undefined, 2], ["add", undefined, 3], ["same", 2, 4]]);
  // the same text has nothing but unchanged lines; nothing to nothing has no rows
  expect(diffRows("a\nb", "a\nb").every((r) => r.kind === "same")).toBe(true);
  expect(diffRows("", "")).toEqual([]);
  // a common trailing line end is not a line; a text without one still compares
  expect(show(diffRows("a\nb\n", "a\nc\n"))).toEqual([" 1 a", "-2 b", "+2 c"]);
  expect(show(diffRows("a\nb", "a\nc\n"))).toEqual([" 1 a", "-2 b", "+2 c", "+3 "]);
  // a reorder: the longest common run stays
  expect(diffCounts(diffRows(lines("a", "b", "c"), lines("c", "b", "a")))).toEqual({ removed: 2, added: 2 });
  expect(diffCounts(diffRows(lines("a", "b", "c"), lines("a", "B", "c")))).toEqual({ removed: 1, added: 1 });
  // the counts are those of lineChanges
  expect(diffCounts(diffRows("x", "y\nz"))).toEqual({ removed: 1, added: 2 });
});

test("diffRows stays quick on a big change", () => {
  const a = Array.from({ length: 5000 }, (_, i) => `a${i}`).join("\n");
  const b = Array.from({ length: 5000 }, (_, i) => `b${i}`).join("\n");
  const t = Date.now();
  expect(diffCounts(diffRows(a, b))).toEqual({ removed: 5000, added: 5000 });
  expect(Date.now() - t).toBeLessThan(3000);
});

test("foldRows folds the unchanged lines away from a change, two lines of context around it", () => {
  const before = Array.from({ length: 30 }, (_, i) => `line ${i + 1}`);
  const after = before.slice();
  after[14] = "changed";
  const items = foldRows(diffRows(before.join("\n"), after.join("\n")));
  const kinds = items.map((i) => ("rows" in i ? `fold ${i.rows.length}` : `${i.kind} ${i.text}`));
  expect(kinds).toEqual(["fold 12", "same line 13", "same line 14", "del line 15", "add changed", "same line 16", "same line 17", "fold 13"]);
  // a change at the edge folds one side only
  const two = foldRows(diffRows(lines("a", "b", "c", "d", "e", "f"), lines("a", "b", "c", "d", "e", "F")));
  expect(two.map((i) => ("rows" in i ? `fold ${i.rows.length}` : i.kind))).toEqual(["fold 3", "same", "same", "del", "add"]);
  // one hidden line is shown, not folded
  const near = foldRows(diffRows(lines("a", "b", "c", "d", "e", "f", "g"), lines("a", "b", "c", "D", "e", "f", "g")));
  expect(near.every((i) => !("rows" in i))).toBe(true);
  expect(near).toHaveLength(8);
  expect(foldRows([])).toEqual([]);
  // no change at all: the unchanged lines are one fold
  expect(foldRows(diffRows("a\nb", "a\nb"))).toHaveLength(1);
});
