import { expect, test } from "vitest";
import { headings, insertionAfter, lineCount, lineOf, lineStart, sectionAt, TOP_OF_PAGE } from "./section";

// Phase 2f (behaviour 73): the section the cursor is in, from its heading line to the line before the next heading of the same
// or a higher level; the text before the first heading is "Top of page"; headings inside code fences do not count.

const PAGE = "---\ntitle: T\n# not a heading\n---\nIntro text.\n\n# Install\n\nFirst.\n\n```sh\n# a comment, not a heading\n```\n\n## Usage\n\nSecond.\n\n### Deep\n\nDeeper.\n\n## Last\n\nThird.\n";
const lines = PAGE.split("\n");
const at = (prefix: string): number => lines.findIndex((l) => l.startsWith(prefix)) + 1;
/** The cursor at the start of the line that begins with prefix. */
const cursor = (prefix: string): number => lineStart(PAGE, at(prefix));
const text = (s: { start: number; end: number }) => PAGE.slice(s.start, s.end);

test("lines and offsets", () => {
  expect(lineCount("a\nb\n")).toBe(2);
  expect(lineCount("a\nb")).toBe(2);
  expect(lineCount("")).toBe(1);
  expect(lineOf("a\nbb\nc", 0)).toBe(1);
  expect(lineOf("a\nbb\nc", 2)).toBe(2);
  expect(lineOf("a\nbb\nc", 4)).toBe(2); // before the line break
  expect(lineOf("a\nbb\nc", 5)).toBe(3);
  expect(lineOf("a\nbb\nc", 99)).toBe(3);
  expect(lineStart("a\nbb\nc", 3)).toBe(5);
});

test("headings are the page's own: not the frontmatter's, not a code fence's", () => {
  expect(headings(PAGE).map((h) => [h.level, h.title, h.line])).toEqual([
    [1, "Install", at("# Install")], [2, "Usage", at("## Usage")], [3, "Deep", at("### Deep")], [2, "Last", at("## Last")],
  ]);
  expect(headings("# A #\n#NoSpace\n####### seven\n   ## Indented ##  \n")).toEqual([
    { line: 1, level: 1, title: "A" }, { line: 4, level: 2, title: "Indented" },
  ]);
  expect(headings("~~~\n# in a tilde fence\n~~~\n````\n```\n# still inside\n````\n# out\n").map((h) => h.title)).toEqual(["out"]);
});

test("a level 2 section holds its level 3 sections and ends before the next level 2", () => {
  const s = sectionAt(PAGE, cursor("Second."));
  expect(s.title).toBe("Usage");
  expect([s.from, s.to]).toEqual([at("## Usage"), at("## Last") - 2]); // without the blank line before the next heading
  expect(text(s)).toContain("Deeper.");
  expect(text(s)).not.toContain("Third.");
  expect(text(s).endsWith("Deeper.")).toBe(true);
  expect(text(s).startsWith("## Usage")).toBe(true);
});

test("the cursor on a heading line is in its section; a level 3 section ends at a higher level", () => {
  const s = sectionAt(PAGE, cursor("### Deep"));
  expect(s.title).toBe("Deep");
  expect(text(s)).toBe("### Deep\n\nDeeper.");
  const h = sectionAt(PAGE, cursor("## Usage") + 3); // inside the heading's text
  expect(h.title).toBe("Usage");
});

test("a level 1 section runs to the end; a comment in a code fence is not a heading", () => {
  const s = sectionAt(PAGE, cursor("# a comment"));
  expect(s.title).toBe("Install");
  expect(s.from).toBe(at("# Install"));
  expect(s.to).toBe(lines.length - 1); // the last line with text: "Third."
  expect(text(s).endsWith("Third.")).toBe(true);
});

test("the last section has no blank lines at its end", () => {
  const s = sectionAt(PAGE, cursor("Third."));
  expect(s.title).toBe("Last");
  expect(text(s)).toBe("## Last\n\nThird.");
});

test("the text before the first heading is the top of the page, the frontmatter with it", () => {
  const s = sectionAt(PAGE, cursor("Intro"));
  expect(s.title).toBe(TOP_OF_PAGE);
  expect(s.from).toBe(1);
  expect(text(s)).toBe("---\ntitle: T\n# not a heading\n---\nIntro text.");
  expect(sectionAt(PAGE, 0).title).toBe(TOP_OF_PAGE);
});

test("a page without a heading, or with nothing before the first one, has no section: the whole page", () => {
  const plain = "Just text.\n\nMore.\n";
  const s = sectionAt(plain, 3);
  expect(s.title).toBe("");
  expect([s.start, s.end]).toEqual([0, plain.length - 1]); // to the end of its last line
  const startsWithHeading = "# H\n\nBody.\n";
  expect(sectionAt(startsWithHeading, 0).title).toBe("H");
  expect(sectionAt("\n\n# H\n\nBody.\n", 0).title).toBe(""); // blank lines are not text
});

test("a section's offsets cut its text from the source", () => {
  const src = "# A\n\nOne.\n\n## B\n\nTwo.\n\n## C\n\nThree.\n";
  const b = sectionAt(src, src.indexOf("Two."));
  expect(src.slice(b.start, b.end)).toBe("## B\n\nTwo.");
  expect([b.from, b.to]).toEqual([5, 7]);
});

test("the text for an insert goes after the line, on lines of its own, as one insertion at the end of the line", () => {
  const page = "# A\n\nOne.\n\n## B\n\nTwo.\n";
  const put = (line: number, answer: string): string => {
    const i = insertionAfter(page, line, answer);
    return page.slice(0, i.at) + i.text + page.slice(i.at);
  };
  expect(put(3, "New.\n")).toBe("# A\n\nOne.\n\nNew.\n\n## B\n\nTwo.\n"); // after text: a blank line before; the blank line after is there
  expect(put(4, "New.")).toBe("# A\n\nOne.\n\nNew.\n\n## B\n\nTwo.\n"); // after a blank line: one before is there; one after is added
  expect(put(7, "End.")).toBe("# A\n\nOne.\n\n## B\n\nTwo.\n\nEnd.\n");
  expect(put(1, "Under.")).toBe("# A\n\nUnder.\n\nOne.\n\n## B\n\nTwo.\n");
  const empty = insertionAfter("", 1, "Hi.\n");
  expect(empty).toEqual({ at: 0, text: "Hi.\n" });
  expect(insertionAfter("No end", 1, "x").text).toBe("\n\nx");
});
