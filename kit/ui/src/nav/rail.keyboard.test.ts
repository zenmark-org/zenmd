// @vitest-environment happy-dom
// The heading rail by keyboard and for screen readers (ui/heading-rail 16-18).
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { OutlineItem } from "./outline";
import { mountRail, type RailHandle } from "./rail";

const item = (level: number, id: string, text = id): OutlineItem => ({ level, text, id });
const ITEMS = [item(1, "top", "Top"), item(2, "one", "Installation"), item(3, "deep", "Deeper"), item(2, "two", "Second")];
const key = (el: Element, k: string, init: KeyboardEventInit = {}) => el.dispatchEvent(new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true, ...init }));

let host: HTMLElement;
let handle: RailHandle;
let jumps: string[];
function mount(side: "left" | "right" = "left", current = "one") {
  host = document.body.appendChild(document.createElement("div"));
  jumps = [];
  handle = mountRail(host, { jump: (id) => jumps.push(id), showSidebar: () => {} });
  handle.update({ items: ITEMS, current, side, page: "a.md" });
  handle.show(true);
}
const lines = () => Array.from(host.querySelectorAll<HTMLButtonElement>(".zen-rail-line"));
const label = () => host.querySelector<HTMLElement>(".zen-rail-label")!;
const outline = () => host.querySelector<HTMLElement>(".zen-rail-outline")!;
beforeEach(() => { document.body.replaceChildren(); vi.useFakeTimers(); });
afterEach(() => vi.useRealTimers());

test("one tab stop: the nav landmark, with focus landing on the current line, which shows its label", () => {
  mount();
  const rail = host.querySelector(".zen-rail")!;
  expect(rail.tagName).toBe("NAV");
  expect(rail.getAttribute("aria-label")).toBe("Page outline");
  expect(lines().map((l) => l.tabIndex)).toEqual([-1, 0, -1, -1]);
  lines()[1].focus();
  expect(label().hidden).toBe(false);
  expect(label().textContent).toBe("Installation");
});

test("the tab stop is the first line when the current one is not drawn", () => {
  mount("left", "missing");
  expect(lines().map((l) => l.tabIndex)).toEqual([0, -1, -1, -1]);
});

test("↑ ↓ Home End move between lines, each showing its label", () => {
  mount();
  lines()[1].focus();
  key(lines()[1], "ArrowDown");
  expect(document.activeElement).toBe(lines()[2]);
  expect(label().textContent).toBe("Deeper");
  expect(lines().map((l) => l.tabIndex)).toEqual([-1, -1, 0, -1]);
  key(document.activeElement!, "End");
  expect(document.activeElement).toBe(lines()[3]);
  key(document.activeElement!, "ArrowDown"); // no wrap
  expect(document.activeElement).toBe(lines()[3]);
  key(document.activeElement!, "Home");
  expect(document.activeElement).toBe(lines()[0]);
  key(document.activeElement!, "ArrowUp");
  expect(document.activeElement).toBe(lines()[0]);
});

test("Enter and Space jump", () => {
  mount();
  lines()[2].focus();
  key(lines()[2], "Enter");
  key(lines()[2], " ");
  expect(jumps).toEqual(["deep", "deep"]);
});

test("→ opens the outline on the line's row; Esc closes back to the rail", () => {
  mount();
  lines()[2].focus();
  key(lines()[2], "ArrowRight");
  expect(outline().hidden).toBe(false);
  expect((document.activeElement as HTMLElement).dataset.id).toBe("deep");
  expect(document.activeElement!.closest(".zen-rail-outline")).toBe(outline());
  key(document.activeElement!, "ArrowDown");
  expect((document.activeElement as HTMLElement).dataset.id).toBe("two");
  key(document.activeElement!, "Home");
  expect((document.activeElement as HTMLElement).dataset.id).toBe("top");
  key(document.activeElement!, "End");
  expect((document.activeElement as HTMLElement).dataset.id).toBe("two");
  key(document.activeElement!, "Escape");
  expect(outline().hidden).toBe(true);
  expect(document.activeElement).toBe(lines()[2]);
});

test("on the right ← opens the outline; ⌥↓ does on either side", () => {
  mount("right");
  lines()[0].focus();
  key(lines()[0], "ArrowRight");
  expect(outline().hidden).toBe(true);
  key(lines()[0], "ArrowLeft");
  expect(outline().hidden).toBe(false);
  key(document.activeElement!, "Escape");
  mount("left");
  lines()[3].focus();
  key(lines()[3], "ArrowDown", { altKey: true });
  expect(host.querySelector<HTMLElement>(".zen-rail-outline")!.hidden).toBe(false);
});

test("Enter on an outline row jumps and closes", () => {
  mount();
  lines()[1].focus();
  key(lines()[1], "ArrowRight");
  (document.activeElement as HTMLElement).click(); // Enter on a button is a click
  expect(jumps).toEqual(["one"]);
  expect(outline().hidden).toBe(true);
});

test("each line is a button labelled with its text and level; the current one has aria-current", () => {
  mount();
  expect(lines().every((l) => l.tagName === "BUTTON" && l.type === "button")).toBe(true);
  expect(lines()[1].getAttribute("aria-label")).toBe("Installation, heading level 2");
  expect(lines()[0].getAttribute("aria-label")).toBe("Top, heading level 1");
  expect(lines().map((l) => l.getAttribute("aria-current"))).toEqual([null, "location", null, null]);
  lines()[0].focus();
  key(lines()[0], "ArrowRight");
  expect(outline().querySelector("ul")!.getAttribute("aria-label")).toBe("Outline");
  expect(outline().querySelector('[aria-current="location"]')!.getAttribute("data-id")).toBe("one");
});
