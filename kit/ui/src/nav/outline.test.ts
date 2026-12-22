// @vitest-environment happy-dom
// The page's outline and its rows, moved out of shell/single.ts so the one-file sidebar and the heading rail draw the same rows.
import { expect, test, vi } from "vitest";
import { outlineOf, outlineRows } from "./outline";

const HTML = '<h1 id="notes">Notes</h1><p>x</p><h2 id="first">First part</h2><h3 id="deep">Deeper</h3><h2 id="second">Second &amp; last</h2>';

test("the outline is the page's headings, in order, with ids and levels", () => {
  expect(outlineOf(HTML)).toEqual([
    { level: 1, text: "Notes", id: "notes" },
    { level: 2, text: "First part", id: "first" },
    { level: 3, text: "Deeper", id: "deep" },
    { level: 2, text: "Second & last", id: "second" },
  ]);
  expect(outlineOf("")).toEqual([]);
  expect(outlineOf("<p>none</p>")).toEqual([]);
});

test("a heading without an id is left out", () => {
  expect(outlineOf('<h2>No id</h2><h2 id="x">With id</h2>')).toEqual([{ level: 2, text: "With id", id: "x" }]);
});

test("heading with markup and script stays text", () => {
  (window as unknown as { hit?: number }).hit = 0;
  const items = outlineOf('<h2 id="a">Hi <b>there</b><script>window.hit=1</script><img src=x onerror="window.hit=2"></h2>');
  expect(items).toHaveLength(1);
  expect(items[0].text).toContain("there");
  expect((window as unknown as { hit?: number }).hit).toBe(0);
  const ul = outlineRows([{ level: 2, text: "<img src=x onerror=1>", id: "a" }], { onPick: () => {} });
  expect(ul.querySelector("img")).toBeNull();
  expect(ul.querySelector(".zen-nav-label")!.textContent).toBe("<img src=x onerror=1>");
});

test("rows: a list labelled Outline, indented 14px a level from the highest, first row tabbable", () => {
  const items = outlineOf(HTML);
  const ul = outlineRows(items, { onPick: () => {} });
  expect(ul.tagName).toBe("UL");
  expect(ul.getAttribute("aria-label")).toBe("Outline");
  const rows = Array.from(ul.querySelectorAll<HTMLButtonElement>(".zen-nav-row"));
  expect(rows.map((r) => r.dataset.id)).toEqual(["notes", "first", "deep", "second"]);
  expect(rows.map((r) => r.tabIndex)).toEqual([0, -1, -1, -1]);
  expect(rows[2].style.paddingLeft).toContain("28px");
  expect(rows[0].title).toBe("Notes");
});

test("rows: the current one is marked, and a click picks its id", () => {
  const onPick = vi.fn();
  const ul = outlineRows(outlineOf(HTML), { onPick, current: "first", label: "Contents" });
  expect(ul.getAttribute("aria-label")).toBe("Contents");
  const marked = Array.from(ul.querySelectorAll("[aria-current]")).map((n) => (n as HTMLElement).dataset.id);
  expect(marked).toEqual(["first"]);
  ul.querySelector<HTMLElement>('[data-id="deep"] .zen-nav-row')!.click();
  expect(onPick).toHaveBeenCalledWith("deep");
});
