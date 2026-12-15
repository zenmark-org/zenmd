// @vitest-environment happy-dom
import { beforeEach, expect, test, vi } from "vitest";
import type { Page } from "../host";
import { changeHeader, diffBody, insertHeader, renderAnswer, sectionTitle, stripMarkers } from "./answer";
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
