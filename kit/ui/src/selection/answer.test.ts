// @vitest-environment happy-dom
import { beforeEach, expect, test, vi } from "vitest";
import type { Page } from "../host";
import { changeHeader, diffBody, insertHeader, renderAnswer, sectionTitle, splitFinished, stripMarkers } from "./answer";
import { diffRows } from "./changes";

// Phase 2g: rendered answers (behaviour 85) and the diff view of an edit (behaviour 86).

const page = (html: string): Page => ({
  path: "docs/guide.md", title: "T", html, frontmatter: {}, breadcrumb: [], assets: { css: [], js: [] }, warnings: [],
  layout: { name: "article", source: "" },
});

beforeEach(() => document.body.replaceChildren());

// ---- behaviour 85

test("renderAnswer renders the markdown through the host, as a snippet of Settings › Plugins is", async () => {
  const preview = vi.fn(async (_p: string, md: string) => page(`<p>Rendered: <strong>${md}</strong></p><script>1</script>`));
  const el = await renderAnswer({ doc: document, host: { preview, openExternal: vi.fn(async () => true) }, path: "docs/guide.md", source: "**bold**" });
  expect(preview).toHaveBeenCalledWith("docs/guide.md", "**bold**");
  expect(el.classList.contains("zen-page")).toBe(true);
  expect(el.classList.contains("zen-agent-rendered")).toBe(true);
  expect(el.querySelector("strong")!.textContent).toBe("**bold**");
});

test("renderAnswer: a failure of the host is a failure; a host without preview too", async () => {
  await expect(renderAnswer({ doc: document, host: { preview: async () => { throw new Error("no"); }, openExternal: vi.fn(async () => true) }, path: "a.md", source: "x" })).rejects.toThrow("no");
  await expect(renderAnswer({ doc: document, host: {}, path: "a.md", source: "x" })).rejects.toThrow();
});

test("links of a rendered answer: a page of the folder opens the page, others go through the external check", async () => {
  const html = '<p><a data-zen-link="internal" data-path="guide/other.md" data-anchor="intro" href="/x">in</a> ' +
    '<a data-zen-link="external" href="https://example.com/a">out</a> <a href="mailto:a@b.c">mail</a> ' +
    '<a href="javascript:alert(1)">js</a> <a data-zen-link="broken" href="nope.md">broken</a> <a href="#local">local</a> <a href="file:///etc/passwd">file</a></p>';
  const host = { preview: async () => page(html), openExternal: vi.fn(async () => true) };
  const openPage = vi.fn();
  const el = await renderAnswer({ doc: document, host, path: "docs/guide.md", source: "x", openPage });
  document.body.append(el);
  const click = (text: string) => {
    const a = Array.from(el.querySelectorAll("a")).find((x) => x.textContent === text)!;
    const ev = new MouseEvent("click", { bubbles: true, cancelable: true });
    a.dispatchEvent(ev);
    return ev;
  };
  expect(click("in").defaultPrevented).toBe(true);
  expect(openPage).toHaveBeenCalledWith("guide/other.md", "intro");
  expect(click("out").defaultPrevented).toBe(true);
  expect(host.openExternal).toHaveBeenCalledWith("https://example.com/a");
  click("mail");
  expect(host.openExternal).toHaveBeenLastCalledWith("mailto:a@b.c");
  for (const t of ["js", "broken", "local", "file"]) expect(click(t).defaultPrevented).toBe(true); // the webview never navigates
  expect(host.openExternal).toHaveBeenCalledTimes(2);
  expect(openPage).toHaveBeenCalledTimes(1);
});

test("stripMarkers removes the lines that hold a marker, as the engine does", () => {
  const m = "ZENMARK-DATA-0123456789abcdef01234567";
  expect(stripMarkers(`a\n${m}\nb\n**${m}**\nc see ${m} d\ne`)).toBe("a\nb\ne");
  expect(stripMarkers("a\n\n\nb\n")).toBe("a\n\n\nb\n");
  expect(stripMarkers("ZENMARK-DATA- and ZENMARK-DATA-zz")).toBe("ZENMARK-DATA- and ZENMARK-DATA-zz");
});

// ---- behaviour 86

test("the header of an edit says the lines, and how many are removed and added", () => {
  const h = (target: "selection" | "section" | "page", from: number, to: number, removed: number, added: number, title = "") =>
    changeHeader({ target, from, to, removed, added, title });
  expect(h("selection", 12, 18, 3, 4)).toEqual({ prefix: "", range: "Lines 12–18", rest: ": 3 removed, 4 added" });
  expect(h("selection", 12, 12, 1, 1)).toEqual({ prefix: "", range: "Line 12", rest: ": 1 removed, 1 added" });
  expect(h("section", 12, 18, 3, 4, "Install")).toEqual({ prefix: "", range: "Section Install, lines 12–18", rest: ": 3 removed, 4 added" });
  expect(h("page", 1, 40, 0, 2)).toEqual({ prefix: "", range: "Whole page", rest: ": 0 removed, 2 added" });
  expect(sectionTitle("## Install it ##\n\nBody")).toBe("Install it");
  expect(sectionTitle("Top of page text")).toBe("");
  expect(insertHeader("one\ntwo\nthree\n", 11)).toEqual({ prefix: "Adds 3 lines at ", range: "line 11", rest: "" });
  expect(insertHeader("one", 2)).toEqual({ prefix: "Adds 1 line at ", range: "line 2", rest: "" });
});

test("the diff: removed and added lines with their numbers and marks, unchanged lines folded", () => {
  const before = Array.from({ length: 30 }, (_, i) => `line ${i + 1}`);
  const after = before.slice();
  after[14] = "changed";
  const el = diffBody(document, diffRows(before.join("\n"), after.join("\n"), 1));
  document.body.append(el);
  const rows = Array.from(el.querySelectorAll(".zen-diff-row"));
  const text = (r: Element) => [r.querySelector(".zen-diff-n")!.textContent, r.querySelector(".zen-diff-mark")!.textContent, r.querySelector(".zen-diff-text")!.textContent].join(" ");
  expect(rows.map(text)).toEqual(["13   line 13", "14   line 14", "15 − line 15", "15 + changed", "16   line 16", "17   line 17"]);
  expect(rows[2].classList.contains("is-removed")).toBe(true);
  expect(rows[3].classList.contains("is-added")).toBe(true);
  // no colour: the marks and the strike-through are the CSS's, never a style of the row
  expect(rows.every((r) => !(r as HTMLElement).style.color && !(r as HTMLElement).style.background)).toBe(true);
  const folds = Array.from(el.querySelectorAll<HTMLButtonElement>("button.zen-diff-fold"));
  expect(folds.map((f) => f.textContent)).toEqual(["… 12 unchanged lines", "… 13 unchanged lines"]);
  expect(folds[0].getAttribute("aria-expanded")).toBe("false");
  // a fold is a button that shows its lines, in place
  folds[0].click();
  expect(el.querySelectorAll("button.zen-diff-fold")).toHaveLength(1);
  const now = Array.from(el.querySelectorAll(".zen-diff-row"));
  expect(now).toHaveLength(6 + 12);
  expect(text(now[0])).toBe("1   line 1");
  expect(text(now[11])).toBe("12   line 12");
});


// ---- behaviour 90: the split at the last finished block

test("splitFinished: the head ends at the last blank line, the tail is the block being written", () => {
  expect(splitFinished("One\n\nTwo\n\nThr")).toEqual({ head: "One\n\nTwo\n\n", tail: "Thr" });
  expect(splitFinished("One\n\nTwo\n\n")).toEqual({ head: "One\n\nTwo\n\n", tail: "" });
  expect(splitFinished("One\n  \nTwo")).toEqual({ head: "One\n  \n", tail: "Two" }); // a line of spaces is blank
});

test("splitFinished: no blank line yet, or only a line break, leaves everything in the tail", () => {
  expect(splitFinished("")).toEqual({ head: "", tail: "" });
  expect(splitFinished("One line")).toEqual({ head: "", tail: "One line" });
  expect(splitFinished("One\nTwo")).toEqual({ head: "", tail: "One\nTwo" });
  expect(splitFinished("One\n")).toEqual({ head: "", tail: "One\n" });
  expect(splitFinished("\n\nOne")).toEqual({ head: "", tail: "\n\nOne" }); // blank lines before any text finish nothing
});

test("splitFinished: a blank line inside an open fence does not finish the block, a closed fence does", () => {
  expect(splitFinished("Intro\n\n```go\nA\n\nB")).toEqual({ head: "Intro\n\n", tail: "```go\nA\n\nB" });
  expect(splitFinished("Intro\n\n```go\nA\n\nB\n```\n\nafter")).toEqual({ head: "Intro\n\n```go\nA\n\nB\n```\n\n", tail: "after" });
  expect(splitFinished("```\nA\n\nB")).toEqual({ head: "", tail: "```\nA\n\nB" }); // an unclosed fence from the start
  expect(splitFinished("Intro\n\n~~~\nA\n\nB")).toEqual({ head: "Intro\n\n", tail: "~~~\nA\n\nB" });
  expect(splitFinished("~~~\nA\n\n~~~\n\nz")).toEqual({ head: "~~~\nA\n\n~~~\n\n", tail: "z" });
});

test("splitFinished: a longer fence closes only with as many marks, of its own kind", () => {
  expect(splitFinished("````md\n```\nx\n```\n\ny")).toEqual({ head: "", tail: "````md\n```\nx\n```\n\ny" }); // the inner fence is text
  expect(splitFinished("````md\n```\nx\n```\n````\n\ny")).toEqual({ head: "````md\n```\nx\n```\n````\n\n", tail: "y" });
  expect(splitFinished("~~~\nx\n```\n\ny")).toEqual({ head: "", tail: "~~~\nx\n```\n\ny" }); // ``` does not close ~~~
  expect(splitFinished("```\nx\n``` not a close\n\ny")).toEqual({ head: "", tail: "```\nx\n``` not a close\n\ny" });
});

test("splitFinished: a fence nested in a list item (indented) counts", () => {
  const t = "- item\n\n  ```sh\n  a\n\n  b";
  expect(splitFinished(t)).toEqual({ head: "- item\n\n", tail: "  ```sh\n  a\n\n  b" });
  expect(splitFinished(`${t}\n  \`\`\`\n\n- next`)).toEqual({ head: `${t}\n  \`\`\`\n\n`, tail: "- next" });
});

test("splitFinished: a ::: container finishes only at its closing line, fences in it too", () => {
  expect(splitFinished("A\n\n::: note\nx\n\ny")).toEqual({ head: "A\n\n", tail: "::: note\nx\n\ny" });
  expect(splitFinished("A\n\n::: note\nx\n\ny\n:::\n\nz")).toEqual({ head: "A\n\n::: note\nx\n\ny\n:::\n\n", tail: "z" });
  expect(splitFinished(":::: outer\n::: inner\nx\n:::\n\ny")).toEqual({ head: "", tail: ":::: outer\n::: inner\nx\n:::\n\ny" }); // the outer one is still open
  expect(splitFinished("::: a\n```\n:::\n\n```\n\nq")).toEqual({ head: "", tail: "::: a\n```\n:::\n\n```\n\nq" }); // ::: inside a fence is text
});

test("splitFinished: CRLF line breaks work as LF, and head + tail is always the whole text", () => {
  const t = "One\r\n\r\nTwo\r\n\r\nThr";
  expect(splitFinished(t)).toEqual({ head: "One\r\n\r\nTwo\r\n\r\n", tail: "Thr" });
  expect(splitFinished("```\r\nA\r\n\r\nB")).toEqual({ head: "", tail: "```\r\nA\r\n\r\nB" });
  for (const x of ["a\n\nb", "```\n\n", "::: x\n\n:::\n\nq", "a\r\n\r\nb"]) {
    const r = splitFinished(x);
    expect(r.head + r.tail).toBe(x);
  }
});
