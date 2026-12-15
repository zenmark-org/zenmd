import { expect, test } from "vitest";
import { lineChanges, replacePageLabel } from "./changes";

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
