// @vitest-environment happy-dom
// The section being read: the last heading whose top is above a line 25% down the reading area.
import { afterEach, expect, test, vi } from "vitest";
import { currentSection, trackSections } from "./sections";

const tops = [{ id: "a", top: 0 }, { id: "b", top: 300 }, { id: "c", top: 900 }];

test("currentSection: the last heading above the line; the first above the first heading", () => {
  expect(currentSection(tops, 250)).toBe("a");
  expect(currentSection(tops, 300)).toBe("b");
  expect(currentSection(tops, 899)).toBe("b");
  expect(currentSection(tops, 5000)).toBe("c");
  expect(currentSection([{ id: "a", top: 400 }, { id: "b", top: 800 }], 100)).toBe("a");
  expect(currentSection([], 100)).toBe("");
});

afterEach(() => vi.unstubAllGlobals());

function setup() {
  const queue: FrameRequestCallback[] = [];
  vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => { queue.push(cb); return queue.length; });
  const main = document.createElement("main");
  Object.defineProperty(main, "clientHeight", { value: 800 });
  main.getBoundingClientRect = () => ({ top: 0, bottom: 800, left: 0, right: 0, width: 0, height: 800, x: 0, y: 0, toJSON() {} });
  const offsets: Record<string, number> = { a: 0, b: 300, c: 900 };
  for (const id of ["a", "b", "c"]) {
    const h = document.createElement("h2");
    h.id = id;
    h.getBoundingClientRect = () => { const t = offsets[id] - main.scrollTop; return { top: t, bottom: t + 20, left: 0, right: 0, width: 0, height: 20, x: 0, y: t, toJSON() {} }; };
    main.append(h);
  }
  document.body.append(main);
  const flush = () => { const q = queue.splice(0); q.forEach((cb) => cb(0)); };
  return { main, queue, flush };
}

test("one update per frame, and only a change is reported", () => {
  const { main, queue, flush } = setup();
  const seen: string[] = [];
  const stop = trackSections(main, ["a", "b", "c"], (id) => seen.push(id));
  expect(seen).toEqual(["a"]); // told at once
  for (let i = 0; i < 10; i++) main.dispatchEvent(new Event("scroll"));
  expect(queue.length).toBe(1);
  main.scrollTop = 200; // line at 200: b's top (300) minus 200 = 100 <= 200
  flush();
  expect(seen).toEqual(["a", "b"]);
  main.dispatchEvent(new Event("scroll"));
  flush();
  expect(seen).toEqual(["a", "b"]);
  stop();
  main.scrollTop = 900;
  main.dispatchEvent(new Event("scroll"));
  expect(queue.length).toBe(0);
});

test("ids that are not on the page are skipped", () => {
  const { main } = setup();
  const seen: string[] = [];
  trackSections(main, ["missing", "b"], (id) => seen.push(id))();
  expect(seen).toEqual(["b"]);
});
