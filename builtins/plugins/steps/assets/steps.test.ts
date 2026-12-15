// @vitest-environment happy-dom
// Tests for steps.js. happy-dom has no Web Animations or SVG geometry, so animate and getTotalLength are
// stubbed and the calls are asserted.
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
// @ts-ignore plain JS module
import steps, { createState, matchParts, plan, show, stepGroups, timing } from "./steps.js";
import { installDiagramView } from "../../../../runtime/src/diagramview/diagramview";

const here = dirname(fileURLToPath(import.meta.url));

type Call = { el: Element; kf: any[]; opts: any; cancel: ReturnType<typeof vi.fn>; onfinish: null | (() => void) };
let calls: Call[] = [];
let n = 0;
const lens = new Map<any, any>();
const proto = Element.prototype as any;
const saved = { animate: proto.animate, len: proto.getTotalLength };

beforeEach(() => {
  calls = [];
  proto.animate = vi.fn(function (this: Element, kf: any[], opts: any) {
    const a: Call = { el: this, kf, opts, cancel: vi.fn(), onfinish: null };
    calls.push(a);
    return a;
  });
  proto.getTotalLength = () => 100;
  // happy-dom's shapes may have their own getTotalLength, which shadows one on Element
  const holder = document.createElement("div");
  holder.innerHTML = `<svg><path/><line/><polyline/><polygon/></svg>`;
  for (const shape of holder.querySelectorAll("path, line, polyline, polygon")) {
    let p = Object.getPrototypeOf(shape);
    while (p && !Object.prototype.hasOwnProperty.call(p, "getTotalLength")) p = Object.getPrototypeOf(p);
    if (p && !lens.has(p)) {
      lens.set(p, p.getTotalLength);
      p.getTotalLength = () => 100;
    }
  }
  document.body.replaceChildren();
  delete document.documentElement.dataset.reduceMotion;
});
afterEach(() => {
  proto.animate = saved.animate;
  proto.getTotalLength = saved.len;
  for (const [p, f] of lens) p.getTotalLength = f;
  lens.clear();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

const SVG =
  `<svg viewBox="0 0 100 100">` +
  `<g data-id="board"><rect width="100" height="100" fill="white" stroke="black"/></g>` +
  `<g data-id="u1"><rect width="10" height="10" fill="white" stroke="black"/></g>` +
  `<g data-id="r1"><rect width="5" height="5" fill="white" stroke="black"/></g>` +
  `<g data-id="w1"><path d="M0 0 L10 0" fill="none" stroke="black"/></g>` +
  `<g data-id="w2"><path d="M0 0 L0 10" fill="none" stroke="black"/></g>` +
  `<g data-id="deco"><rect width="3" height="3"/></g>` +
  `</svg>`;
const LIST = [
  ["board", "The board"],
  ["u1, r*", "The <strong>parts</strong>"],
  ["w*", "The wires"],
];

function listHtml(items = LIST) {
  return `<ol class="zen-steps-list">${items.map(([ids, cap]) => `<li><code>${ids}</code> ${cap}</li>`).join("")}</ol>`;
}
function page(opts: { items?: string[][]; drawn?: boolean; inline?: boolean; svg?: string; attrs?: Record<string, string>; host?: HTMLElement } = {}) {
  const wrapper = document.createElement("div");
  wrapper.setAttribute("data-zen-plugin", "steps");
  wrapper.setAttribute("data-zen-name", "steps");
  const svg = opts.svg ?? SVG;
  const figure = opts.inline
    ? svg
    : `<div class="zen-lini"${opts.drawn === false ? "" : " data-drawn"}><div class="zen-lini-svg" data-zen-zoomable>${opts.drawn === false ? "<pre>x</pre>" : svg}</div></div>`;
  wrapper.innerHTML = `<div class="zen-block zen-steps">${listHtml(opts.items)}<div class="zen-steps-figure">${figure}</div></div>`;
  (opts.host ?? document.body).append(wrapper);
  return wrapper;
}
const ctxFor = (attrs: Record<string, string> = {}) => ({ attrs, page: { path: `p${++n}.md`, title: "" }, name: "steps" });
const tick = async () => { for (let i = 0; i < 5; i++) await Promise.resolve(); };
const macro = () => new Promise<void>((r) => setTimeout(r, 0));
const part = (w: HTMLElement, id: string) => w.querySelector<SVGElement>(`[data-id="${id}"]`)!;
const anywhere = (id: string) => document.querySelector<SVGElement>(`[data-id="${id}"]`)!; // the figure view may have moved it
const hidden = (_w: HTMLElement, id: string) => anywhere(id).style.display === "none";
const btn = (w: HTMLElement, label: string) => w.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`)!;
const labelOf = (w: HTMLElement) => w.querySelector(".zen-steps-label")!;
const slider = (w: HTMLElement) => w.querySelector<HTMLInputElement>(".zen-steps-slider")!;
const click = (el: Element) => el.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
const key = (el: Element, k: string) => {
  const e = new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true });
  el.dispatchEvent(e);
  return e;
};
async function mount(w: HTMLElement, attrs: Record<string, string> = {}) {
  const off = await steps.mount(w, ctxFor(attrs));
  await tick();
  return off as () => void;
}

describe("matchParts", () => {
  const root = document.createElement("div");
  root.innerHTML =
    `<svg><g data-id="Feather"/><g data-id="st1"/><g data-id="st2"/><g data-id="ST3"/><g id="node-a"/><g data-id="x" id="y"/><g data-id='we"ird[0]'/></svg>`;
  const ids = (names: string[]) => matchParts(root, names).map((e) => e.getAttribute("data-id") ?? e.id);
  test("exact, ignoring case", () => {
    expect(ids(["feather"])).toEqual(["Feather"]);
    expect(ids(["FEATHER", "st1"])).toEqual(["Feather", "st1"]);
    expect(ids(["feath"])).toEqual([]);
  });
  test("prefix*", () => {
    expect(ids(["st*"])).toEqual(["st1", "st2", "ST3"]);
    expect(ids(["ST*"])).toEqual(["st1", "st2", "ST3"]);
  });
  test("data-id first, then id", () => {
    expect(ids(["node-a"])).toEqual(["node-a"]);
    expect(ids(["x"])).toEqual(["x"]);
    expect(ids(["y"])).toEqual([]);
  });
  test("names with quotes and brackets are only values", () => {
    expect(ids([`we"ird[0]`])).toEqual([`we"ird[0]`]);
    expect(() => matchParts(root, [`"]; x[`, `a"b`, `*`, `[data-id]`, `'`, ``])).not.toThrow();
    expect(ids([`"] , [id`, `a" b`, `[data-id]`])).toEqual([]);
  });
});

describe("plan", () => {
  test("the same part named twice belongs to the first step", () => {
    const root = document.createElement("div");
    root.innerHTML = SVG;
    const p = plan([{ ids: ["board", "w1"] }, { ids: ["w*", "u1"] }], root);
    expect(p.parts[0].map((e: Element) => e.getAttribute("data-id"))).toEqual(["board", "w1"]);
    expect(p.parts[1].map((e: Element) => e.getAttribute("data-id"))).toEqual(["w2", "u1"]);
  });
  test("missing names, and a step whose names all miss", () => {
    const root = document.createElement("div");
    root.innerHTML = SVG;
    const p = plan([{ ids: ["board", "dak"] }, { ids: ["nope", "zip*"] }], root);
    expect(p.missing).toEqual([["dak"], ["nope", "zip*"]]);
    expect(p.parts[1]).toEqual([]);
  });
});

describe("timing", () => {
  test("a step takes about 0.8 s, and never over 2 s", () => {
    expect(timing(1).dur).toBe(800);
    for (const sp of ["slow", "normal", "fast"]) for (const k of [1, 2, 10, 100, 500]) {
      const t = timing(k, sp);
      expect(t.dur + (k - 1) * t.stagger).toBeLessThanOrEqual(2000);
    }
    expect(timing(5).stagger).toBeGreaterThan(0);
    expect(timing(1).stagger).toBe(0);
    expect(timing(3, "slow").dur).toBeGreaterThan(timing(3, "fast").dur);
  });
});

describe("mounting", () => {
  test("the list until drawn, then the controls", async () => {
    const w = page({ drawn: false });
    await mount(w);
    expect(w.querySelector("ol.zen-steps-list")).not.toBeNull();
    expect(w.querySelector(".zen-steps-controls")).toBeNull();
    expect(w.querySelector(".zen-steps-js")).toBeNull();
    // the figure is drawn
    w.querySelector(".zen-lini")!.innerHTML = `<div class="zen-lini-svg">${SVG}</div>`;
    w.querySelector(".zen-lini")!.setAttribute("data-drawn", "");
    await vi.waitFor(() => expect(w.querySelector(".zen-steps-controls")).not.toBeNull());
    expect(hidden(w, "w1")).toBe(true);
  });

  test("mounts after data-drawn: later steps hidden, the first shown, the controls built", async () => {
    const w = page();
    await mount(w);
    expect(hidden(w, "board")).toBe(false);
    expect(hidden(w, "u1")).toBe(true);
    expect(hidden(w, "r1")).toBe(true);
    expect(hidden(w, "w1")).toBe(true);
    expect(w.querySelector(".zen-steps")!.classList.contains("zen-steps-js")).toBe(true);
    expect(w.querySelector("ol.zen-steps-list")).not.toBeNull(); // stays for screen readers
    expect(calls).toHaveLength(0); // nothing animates on the way in
  });

  test("inline svg at once", async () => {
    const w = page({ inline: true });
    await mount(w);
    expect(w.querySelector(".zen-steps-controls")).not.toBeNull();
    expect(hidden(w, "w2")).toBe(true);
  });

  test("a figure that errors has no controls", async () => {
    const w = page({ drawn: false });
    w.querySelector(".zen-lini")!.innerHTML = `<div class="zen-block-status">could not draw</div>`;
    await mount(w);
    await macro();
    expect(w.querySelector(".zen-steps-controls")).toBeNull();
    expect(w.querySelector("ol.zen-steps-list")).not.toBeNull();
  });

  test("a missing part warns once, by step and name", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const w = page({ items: [["board", "A"], ["u1", "B"], ["dak", "C"]] });
    await mount(w);
    expect(warn).toHaveBeenCalledTimes(1);
    expect(String(warn.mock.calls[0][0])).toBe(`steps: step 3 names "dak", which is not in the figure`);
  });

  test("parts in no step stay shown", async () => {
    const w = page();
    await mount(w);
    expect(hidden(w, "deco")).toBe(false);
    click(btn(w, "Last step"));
    expect(hidden(w, "deco")).toBe(false);
    click(btn(w, "First step"));
    expect(hidden(w, "deco")).toBe(false);
  });

  test("start=last shows the finished figure", async () => {
    const w = page();
    await mount(w, { start: "last" });
    for (const id of ["board", "u1", "r1", "w1", "w2"]) expect(hidden(w, id)).toBe(false);
    expect(labelOf(w).textContent).toContain("Step 3 of 3");
    const w2 = page();
    await mount(w2, { start: "2" });
    expect(labelOf(w2).textContent).toContain("Step 2 of 3");
    const w3 = page();
    await mount(w3, { start: "99" });
    expect(labelOf(w3).textContent).toContain("Step 3 of 3");
  });
});

describe("moving", () => {
  test("forward animates: wires draw along their length, other parts fade", async () => {
    const w = page();
    await mount(w);
    click(btn(w, "Next step"));
    expect(hidden(w, "u1")).toBe(false);
    expect(hidden(w, "r1")).toBe(false);
    expect(calls).toHaveLength(2);
    expect(calls.map((c) => c.el.getAttribute("data-id"))).toEqual(["u1", "r1"]);
    expect(calls[0].kf[0]).toMatchObject({ opacity: 0 });
    expect(calls[0].kf[1]).toMatchObject({ opacity: 1 });
    expect(calls[0].opts.delay).toBe(0);
    expect(calls[1].opts.delay).toBeGreaterThan(0); // the stagger
    expect(calls[0].opts.duration).toBe(800);
    calls = [];
    click(btn(w, "Next step"));
    expect(calls).toHaveLength(2);
    for (const c of calls) {
      expect(c.el.localName).toBe("path");
      expect(c.kf[0]).toMatchObject({ strokeDashoffset: 100, strokeDasharray: "100" });
      expect(c.kf[1]).toMatchObject({ strokeDashoffset: 0 });
    }
  });

  test("100 wires in one step stay under 2 s", () => {
    const parts = [Array.from({ length: 100 }, () => document.createElementNS("http://www.w3.org/2000/svg", "g"))];
    const st = createState([[], ...parts]);
    show(st, 0, { animate: false });
    const anims = show(st, 1, { animate: true });
    expect(anims).toHaveLength(100);
    const end = Math.max(...calls.map((c) => c.opts.delay + c.opts.duration));
    expect(end).toBeLessThanOrEqual(2000);
  });

  test("back fades the step out quickly, then hides it", async () => {
    const w = page({ attrs: {} });
    await mount(w, { start: "2" });
    calls = [];
    click(btn(w, "Previous step"));
    expect(calls).toHaveLength(2);
    expect(calls[0].kf).toEqual([{ opacity: 1 }, { opacity: 0 }]);
    expect(calls[0].opts.duration).toBeLessThanOrEqual(250);
    expect(hidden(w, "u1")).toBe(false); // still there while it fades
    for (const c of calls) c.onfinish?.();
    expect(hidden(w, "u1")).toBe(true);
    expect(hidden(w, "r1")).toBe(true);
    expect(labelOf(w).textContent).toContain("Step 1 of 3");
  });

  test("a jump shows the target state at once, with no animation", async () => {
    const w = page();
    await mount(w);
    click(btn(w, "Last step"));
    expect(calls).toHaveLength(0);
    for (const id of ["board", "u1", "r1", "w1", "w2"]) expect(hidden(w, id)).toBe(false);
    const s = slider(w);
    s.value = "1";
    s.dispatchEvent(new Event("input", { bubbles: true }));
    expect(calls).toHaveLength(0);
    expect(hidden(w, "w1")).toBe(true);
    expect(hidden(w, "u1")).toBe(true);
    click(btn(w, "Next step")); // one step is animated again
    expect(calls.length).toBeGreaterThan(0);
  });

  test("a new move cancels what still runs", async () => {
    const w = page();
    await mount(w);
    click(btn(w, "Next step"));
    const first = calls.slice();
    click(btn(w, "Next step"));
    for (const c of first) expect(c.cancel).toHaveBeenCalled();
  });

  test("show with a state and nothing to animate", () => {
    const el = document.createElementNS("http://www.w3.org/2000/svg", "g");
    const st = createState([[el], []]);
    expect(show(st, 0, { animate: true })).toEqual([]); // the first show is never animated
    expect(el.style.display).not.toBe("none");
  });
});

describe("controls", () => {
  test("buttons, label with the caption, slider", async () => {
    const w = page();
    await mount(w);
    for (const l of ["First step", "Previous step", "Play", "Next step", "Last step"]) {
      const b = btn(w, l);
      expect(b, l).not.toBeNull();
      expect(b.classList.contains("zen-btn-quiet")).toBe(true);
      expect(b.type).toBe("button");
    }
    expect(labelOf(w).getAttribute("aria-live")).toBe("polite");
    expect(labelOf(w).textContent).toBe("Step 1 of 3 · The board");
    const s = slider(w);
    expect(s.type).toBe("range");
    expect([s.min, s.max, s.value]).toEqual(["1", "3", "1"]);
    expect(s.getAttribute("aria-valuetext")).toBe("Step 1 of 3, The board");
    expect(btn(w, "Previous step").disabled).toBe(true);
    click(btn(w, "Next step"));
    expect(labelOf(w).textContent).toBe("Step 2 of 3 · The parts");
    expect(labelOf(w).querySelector("strong")!.textContent).toBe("parts");
    expect(s.value).toBe("2");
    expect(s.getAttribute("aria-valuetext")).toBe("Step 2 of 3, The parts");
  });

  test("caption markup moved, never parsed", async () => {
    const w = page({ items: [["board", `Text <strong>bold</strong> and &lt;script&gt;alert(1)&lt;/script&gt; &lt;b&gt;x&lt;/b&gt;`], ["u1", "Two"]] });
    const set = vi.spyOn(Element.prototype, "innerHTML", "set");
    await mount(w);
    expect(set).not.toHaveBeenCalled();
    const l = labelOf(w);
    expect(l.querySelector("strong")!.textContent).toBe("bold");
    expect(l.querySelector("script")).toBeNull();
    expect(l.querySelector("b")).toBeNull();
    expect(l.textContent).toContain("<script>alert(1)</script> <b>x</b>");
    expect(w.querySelector("ol.zen-steps-list li strong")).not.toBeNull(); // the list keeps its captions
  });

  test("keys: arrows, Home, End, Space", async () => {
    vi.useFakeTimers();
    const w = page();
    await mount(w);
    const c = w.querySelector(".zen-steps-controls")!;
    expect(key(c, "ArrowRight").defaultPrevented).toBe(true);
    expect(labelOf(w).textContent).toContain("Step 2 of 3");
    key(c, "ArrowRight");
    key(c, "ArrowRight"); // stays at the end
    expect(labelOf(w).textContent).toContain("Step 3 of 3");
    key(c, "ArrowLeft");
    expect(labelOf(w).textContent).toContain("Step 2 of 3");
    key(c, "Home");
    expect(labelOf(w).textContent).toContain("Step 1 of 3");
    key(c, "End");
    expect(labelOf(w).textContent).toContain("Step 3 of 3");
    key(slider(w), "Home"); // from a control inside
    expect(labelOf(w).textContent).toContain("Step 1 of 3");
    key(c, " ");
    expect(btn(w, "Pause")).not.toBeNull();
    key(c, " ");
    expect(btn(w, "Play")).not.toBeNull();
  });

  test("the figure takes the arrows when it has focus, unless the figure view used them", async () => {
    const w = page();
    await mount(w);
    const fig = w.querySelector(".zen-steps-figure")!;
    key(fig, "ArrowRight");
    expect(labelOf(w).textContent).toContain("Step 2 of 3");
    const inner = w.querySelector(".zen-lini-svg")!;
    inner.addEventListener("keydown", (e) => e.preventDefault(), { once: true }); // the view panned
    inner.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true, cancelable: true }));
    expect(labelOf(w).textContent).toContain("Step 2 of 3");
    key(fig, "ArrowLeft");
    expect(labelOf(w).textContent).toContain("Step 1 of 3");
  });

  test("two steps blocks on one page stay apart", async () => {
    const a = page();
    const b = page();
    await mount(a);
    await mount(b);
    click(btn(a, "Next step"));
    expect(labelOf(a).textContent).toContain("Step 2 of 3");
    expect(labelOf(b).textContent).toContain("Step 1 of 3");
    expect(a.querySelector(".zen-steps-slider")!.id).not.toBe(b.querySelector(".zen-steps-slider")!.id);
  });
});

describe("play", () => {
  test("steps every 2 s and stops at the last step", async () => {
    vi.useFakeTimers();
    const w = page();
    await mount(w);
    click(btn(w, "Play"));
    expect(btn(w, "Pause")).not.toBeNull();
    vi.advanceTimersByTime(1900);
    expect(labelOf(w).textContent).toContain("Step 1 of 3");
    vi.advanceTimersByTime(200);
    expect(labelOf(w).textContent).toContain("Step 2 of 3");
    vi.advanceTimersByTime(2000);
    expect(labelOf(w).textContent).toContain("Step 3 of 3");
    expect(btn(w, "Play")).not.toBeNull(); // stopped at the end
    vi.advanceTimersByTime(10000);
    expect(labelOf(w).textContent).toContain("Step 3 of 3");
  });

  test("speed scales the pace", async () => {
    vi.useFakeTimers();
    const w = page();
    await mount(w, { speed: "fast" });
    click(btn(w, "Play"));
    vi.advanceTimersByTime(1300);
    expect(labelOf(w).textContent).toContain("Step 2 of 3");
  });

  test("pauses when the reader uses a control", async () => {
    vi.useFakeTimers();
    const w = page();
    await mount(w);
    click(btn(w, "Play"));
    click(btn(w, "Next step"));
    expect(btn(w, "Play")).not.toBeNull();
    vi.advanceTimersByTime(10000);
    expect(labelOf(w).textContent).toContain("Step 2 of 3");
  });

  test("pauses when the window is hidden", async () => {
    vi.useFakeTimers();
    const w = page();
    await mount(w);
    click(btn(w, "Play"));
    Object.defineProperty(document, "hidden", { value: true, configurable: true });
    document.dispatchEvent(new Event("visibilitychange"));
    Object.defineProperty(document, "hidden", { value: false, configurable: true });
    vi.advanceTimersByTime(10000);
    expect(labelOf(w).textContent).toContain("Step 1 of 3");
    expect(btn(w, "Play")).not.toBeNull();
  });

  test("play option starts once visible and pauses out of view", async () => {
    vi.useFakeTimers();
    const observers: any[] = [];
    class IO {
      cb: any;
      constructor(cb: any) { this.cb = cb; observers.push(this); }
      observe() {}
      disconnect() {}
    }
    (window as any).IntersectionObserver = IO;
    try {
      const w = page();
      await mount(w, { play: "" });
      vi.advanceTimersByTime(5000);
      expect(labelOf(w).textContent).toContain("Step 1 of 3"); // not visible yet
      observers[0].cb([{ isIntersecting: true }]);
      vi.advanceTimersByTime(2100);
      expect(labelOf(w).textContent).toContain("Step 2 of 3");
      observers[0].cb([{ isIntersecting: false }]);
      vi.advanceTimersByTime(10000);
      expect(labelOf(w).textContent).toContain("Step 2 of 3");
      expect(btn(w, "Play")).not.toBeNull();
    } finally {
      delete (window as any).IntersectionObserver;
    }
  });
});

describe("reduced motion", () => {
  test("the app's option: steps appear and disappear at once", async () => {
    document.documentElement.dataset.reduceMotion = "on";
    const w = page();
    await mount(w);
    click(btn(w, "Next step"));
    expect(hidden(w, "u1")).toBe(false);
    click(btn(w, "Previous step"));
    expect(hidden(w, "u1")).toBe(true);
    expect(calls).toHaveLength(0);
  });
  test("the system's preference", async () => {
    const mm = vi.spyOn(window, "matchMedia").mockImplementation((q: string) => ({ matches: q.includes("reduce"), media: q, addEventListener() {}, removeEventListener() {} }) as any);
    const w = page();
    await mount(w);
    click(btn(w, "Next step"));
    expect(calls).toHaveLength(0);
    expect(hidden(w, "u1")).toBe(false);
    mm.mockRestore();
  });
  test("play still steps at the same pace", async () => {
    vi.useFakeTimers();
    document.documentElement.dataset.reduceMotion = "on";
    const w = page();
    await mount(w);
    click(btn(w, "Play"));
    vi.advanceTimersByTime(2100);
    expect(labelOf(w).textContent).toContain("Step 2 of 3");
    expect(calls).toHaveLength(0);
  });
});

describe("re-render and clean-up", () => {
  test("keeps the step", async () => {
    const ctx = ctxFor();
    const a = page();
    const off = await steps.mount(a, ctx);
    await tick();
    click(btn(a, "Next step"));
    off();
    a.remove();
    const b = page();
    await steps.mount(b, ctx); // the same page and block, drawn again
    await tick();
    expect(labelOf(b).textContent).toContain("Step 2 of 3");
    expect(hidden(b, "w1")).toBe(true);
    expect(hidden(b, "u1")).toBe(false);
  });

  test("clean-up cancels, stops play and restores every part", async () => {
    vi.useFakeTimers();
    const w = page();
    w.querySelector<SVGElement>("[data-id=u1]")!.setAttribute("style", "display: block");
    const off = await mount(w);
    click(btn(w, "Next step"));
    click(btn(w, "Play"));
    const running = calls.slice();
    off();
    for (const c of running) expect(c.cancel).toHaveBeenCalled();
    for (const id of ["board", "u1", "r1", "w1", "w2", "deco"]) {
      expect(hidden(w, id)).toBe(false);
      expect(part(w, id).hasAttribute("data-zen-step-hidden")).toBe(false);
    }
    expect(part(w, "u1").getAttribute("style")).toContain("display: block");
    expect(part(w, "w1").hasAttribute("style")).toBe(false);
    expect(w.querySelector(".zen-steps-controls")).toBeNull();
    expect(w.querySelector(".zen-steps-js")).toBeNull();
    expect(vi.getTimerCount()).toBe(0);
  });

  test("clean-up before the figure is drawn stops waiting", async () => {
    const w = page({ drawn: false });
    const off = await mount(w);
    off();
    w.querySelector(".zen-lini")!.innerHTML = `<div class="zen-lini-svg">${SVG}</div>`;
    w.querySelector(".zen-lini")!.setAttribute("data-drawn", "");
    await macro();
    await macro();
    expect(w.querySelector(".zen-steps-controls")).toBeNull();
  });
});

describe("with the figure view", () => {
  test("steps keep working after the zoom view expands the figure", async () => {
    const proto2 = Element.prototype;
    const savedRect = proto2.getBoundingClientRect;
    proto2.getBoundingClientRect = function (this: Element) {
      const r = (width: number, height: number) => ({ x: 0, y: 0, left: 0, top: 0, width, height, right: width, bottom: height, toJSON() {} }) as DOMRect;
      if (this.classList.contains("zen-zoom-stage")) return r(1000, 800);
      if (this.classList.contains("zen-figure-view")) return r(600, parseFloat((this as HTMLElement).style.height) || 0);
      return r(Number(this.getAttribute("data-test-w") ?? 0), Number(this.getAttribute("data-test-h") ?? 0));
    };
    const root = document.body.appendChild(document.createElement("article"));
    root.className = "zen-page";
    const dv = installDiagramView(root);
    try {
      const w = page({ host: root, svg: SVG.replace("<svg ", `<svg data-test-w="600" data-test-h="300" `) });
      dv.refresh();
      await mount(w);
      click(btn(w, "Next step"));
      expect(hidden(w, "u1")).toBe(false);
      const expand = root.querySelector<HTMLButtonElement>('button[aria-label="Expand"]');
      expect(expand).not.toBeNull();
      click(expand!);
      const overlay = document.querySelector<HTMLElement>(".zen-zoom")!;
      expect(overlay.contains(anywhere("u1"))).toBe(true); // moved, not copied
      // the controls go with the figure into the full window, under it
      const controls = overlay.querySelector<HTMLElement>(".zen-figure-zoom-extra > .zen-steps-controls")!;
      expect(controls).not.toBeNull();
      expect(w.querySelector(".zen-steps-controls")).toBeNull();
      click(btn(overlay, "Next step"));
      expect(hidden(w, "w1")).toBe(false);
      // their keys stay theirs: the view does not pan on → there
      const ev = new KeyboardEvent("keydown", { key: "ArrowLeft", bubbles: true, cancelable: true });
      controls.dispatchEvent(ev);
      expect(ev.defaultPrevented).toBe(true);
      expect(controls.textContent).toContain("Step 2 of 3");
      click(btn(overlay, "Last step"));
      click(btn(overlay, "First step"));
      expect(hidden(w, "w1")).toBe(true);
      expect(hidden(w, "u1")).toBe(true);
      // closing gives them back to the page
      document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
      expect(document.querySelector(".zen-zoom")).toBeNull();
      expect(w.querySelector(".zen-steps-controls")).toBe(controls);
    } finally {
      dv.destroy();
      proto2.getBoundingClientRect = savedRect;
    }
  });
});

describe("steps.css", () => {
  const css = readFileSync(join(here, "steps.css"), "utf8");
  test("print shows everything and the list, and hides the controls", () => {
    const m = css.match(/@media print\s*\{([\s\S]*)\}\s*$/);
    expect(m).not.toBeNull();
    const print = m![1];
    expect(print).toMatch(/\.zen-steps-controls\s*\{[^}]*display:\s*none/);
    expect(print).toMatch(/\[data-zen-step-hidden\][^{]*\{[^}]*display:\s*inline\s*!important/);
    expect(print).toMatch(/\.zen-steps-js\s+\.zen-steps-list\s*\{[^}]*position:\s*static/);
  });
  test("tokens only, and no motion that ignores the preference", () => {
    expect(css).not.toMatch(/#[0-9a-fA-F]{3,8}\b|rgba?\(|hsla?\(/);
    expect(css).not.toMatch(/animation:|transition:/);
  });
});

// ---- src: steps through an SVG file of the folder (plugins/steps-svg-files) ----

const NS = `xmlns="http://www.w3.org/2000/svg"`;
const FILE =
  `<svg ${NS} viewBox="0 0 100 100">` +
  `<rect id="board" width="100" height="100" fill="white" stroke="black"/>` +
  `<g class="step"><title>The chip</title><rect id="u1" width="10" height="10" fill="white" stroke="black"/></g>` +
  `<g data-step="" aria-label="The wires"><path id="w1" d="M0 0 L10 0" fill="none" stroke="black"/></g>` +
  `<g class="step"><rect id="r1" width="5" height="5"/></g>` +
  `</svg>`;

function svgDoc(text: string) {
  return new DOMParser().parseFromString(text, "image/svg+xml").documentElement as unknown as SVGSVGElement;
}

describe("stepGroups", () => {
  test("g.step and g[data-step], in order, with the title, aria-label or Step N as the caption", () => {
    const g = stepGroups(svgDoc(FILE));
    expect(g.map((x: any) => x.caption)).toEqual(["The chip", "The wires", "Step 3"]);
    expect(g[0].el.localName).toBe("g");
  });
  test("the first child title only, not a deeper one", () => {
    const g = stepGroups(svgDoc(`<svg ${NS}><g class="step"><g><title>deep</title></g></g><g class="step"><title>  Own  </title></g></svg>`));
    expect(g.map((x: any) => x.caption)).toEqual(["Step 1", "Own"]);
  });
  test("none without groups", () => {
    expect(stepGroups(svgDoc(`<svg ${NS}><g/></svg>`))).toEqual([]);
  });
  test("a group inside a step group is not a step of its own", () => {
    const g = stepGroups(svgDoc(`<svg ${NS}><g class="step"><title>A</title><g class="step"><title>B</title></g></g></svg>`));
    expect(g.map((x: any) => x.caption)).toEqual(["A"]);
  });
});

function srcPage2(opts: { items?: string[][]; url?: string } = {}) {
  const wrapper = document.createElement("div");
  wrapper.setAttribute("data-zen-plugin", "steps");
  wrapper.setAttribute("data-zen-name", "steps");
  const list = opts.items ? listHtml(opts.items) : "";
  wrapper.innerHTML = `<div class="zen-block zen-steps zen-steps-src">${list}<div class="zen-steps-figure"><img src="${opts.url ?? "/_ws/hw/wiring.svg"}" alt=""></div></div>`;
  document.body.append(wrapper);
  return wrapper;
}

function stubFetch(body: string | (() => Promise<any>), type = "image/svg+xml") {
  const f = vi.fn(async (_url: string, _init?: any) => {
    if (typeof body !== "string") return body();
    return { ok: true, status: 200, headers: { get: (k: string) => (k.toLowerCase() === "content-type" ? type : null) }, text: async () => body };
  });
  vi.stubGlobal("fetch", f);
  return f;
}

const grp = (w: HTMLElement, sel: string) => w.querySelector(sel)!.parentElement as unknown as SVGElement; // the step group of a part

describe("a file", () => {
  afterEach(() => vi.unstubAllGlobals());

  test("loads the file: the image's URL is fetched, cleaned and replaced; the controls mount", async () => {
    const f = stubFetch(FILE.replace("<rect id=\"board\"", "<script>x()</script><rect onclick=\"y()\" id=\"board\""));
    const w = srcPage2();
    await mount(w);
    expect(f).toHaveBeenCalledTimes(1);
    expect(String(f.mock.calls[0][0])).toContain("/_ws/hw/wiring.svg");
    expect(w.querySelector(".zen-steps-figure img")).toBeNull();
    const svg = w.querySelector(".zen-steps-figure svg")!;
    expect(svg).not.toBeNull();
    expect(svg.querySelector("script")).toBeNull();
    expect(svg.querySelector("#board")!.getAttribute("onclick")).toBeNull();
    expect(w.querySelector(".zen-steps-controls")).not.toBeNull();
    expect(labelOf(w).textContent).toContain("Step 1 of 3 · The chip");
  });

  test("starts paused at step 1, and play stays opt-in", async () => {
    vi.useFakeTimers();
    stubFetch(FILE);
    const w = srcPage2();
    await mount(w);
    expect(btn(w, "Play")).not.toBeNull();
    expect(vi.getTimerCount()).toBe(0);
    expect(w.querySelector<SVGElement>("#u1")!.style.display).not.toBe("none");
    expect(grp(w, "#w1").style.display).toBe("none");
    expect(grp(w, "#r1").style.display).toBe("none");
    expect(w.querySelector<SVGElement>("#board")!.style.display).not.toBe("none");
  });

  test("steps from the groups: next shows the next group, captions follow", async () => {
    stubFetch(FILE);
    const w = srcPage2();
    await mount(w);
    click(btn(w, "Next step"));
    expect(labelOf(w).textContent).toContain("Step 2 of 3 · The wires");
    expect(grp(w, "#w1").style.display).not.toBe("none");
    expect(grp(w, "#r1").style.display).toBe("none");
    click(btn(w, "Last step"));
    expect(labelOf(w).textContent).toContain("Step 3 of 3 · Step 3");
  });

  test("list over a file: names match the file's ids and data-ids", async () => {
    stubFetch(FILE);
    const w = srcPage2({ items: [["board", "The board"], ["u1", "The chip"], ["w1, r1", "The rest"]] });
    await mount(w);
    expect(labelOf(w).textContent).toContain("Step 1 of 3 · The board");
    expect(w.querySelector<SVGElement>("#u1")!.style.display).toBe("none");
    click(btn(w, "Next step"));
    expect(w.querySelector<SVGElement>("#u1")!.style.display).not.toBe("none");
    expect(w.querySelector<SVGElement>("#w1")!.style.display).toBe("none");
  });

  test("no groups and no list: the file shows whole with one warning, no controls", async () => {
    stubFetch(`<svg ${NS}><rect id="a"/></svg>`);
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const w = srcPage2();
    await mount(w);
    expect(warn).toHaveBeenCalledTimes(1);
    expect(String(warn.mock.calls[0][0])).toContain("no step groups");
    expect(w.querySelector(".zen-steps-controls")).toBeNull();
    expect(w.querySelector(".zen-steps-figure svg")).not.toBeNull();
    expect(w.querySelector("#a")!.hasAttribute("data-zen-step-hidden")).toBe(false);
  });

  test("a failed fetch keeps the image and writes one console line", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    stubFetch(async () => { throw new TypeError("network"); });
    const w = srcPage2();
    await mount(w);
    expect(w.querySelector(".zen-steps-figure img")).not.toBeNull();
    expect(w.querySelector(".zen-steps-figure svg")).toBeNull();
    expect(w.querySelector(".zen-steps-controls")).toBeNull();
    expect(warn).toHaveBeenCalledTimes(1);
  });

  test("a bad status, a wrong type and a parse error keep the image", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    stubFetch(async () => ({ ok: false, status: 404, headers: { get: () => null }, text: async () => "" }));
    let w = srcPage2();
    await mount(w);
    expect(w.querySelector("img")).not.toBeNull();
    stubFetch("<svg><g></svg>");
    w = srcPage2();
    await mount(w);
    expect(w.querySelector("img")).not.toBeNull();
    stubFetch("<html>nope</html>", "text/html");
    w = srcPage2();
    await mount(w);
    expect(w.querySelector("img")).not.toBeNull();
    expect(warn).toHaveBeenCalledTimes(3);
  });

  test("an image of another origin is not fetched", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    const f = stubFetch(FILE);
    const w = srcPage2({ url: "https://other.example/x.svg" });
    await mount(w);
    expect(f).not.toHaveBeenCalled();
    expect(w.querySelector("img")).not.toBeNull();
  });

  test("an SVG with no viewBox works", async () => {
    stubFetch(`<svg ${NS}><g class="step"><title>A</title><rect id="a"/></g><g class="step"><title>B</title><rect id="b"/></g></svg>`);
    const w = srcPage2();
    await mount(w);
    expect(labelOf(w).textContent).toContain("Step 1 of 2 · A");
  });

  test("two blocks showing the same file step on their own", async () => {
    stubFetch(FILE);
    const a = srcPage2();
    const b = srcPage2();
    await mount(a);
    await mount(b);
    click(btn(a, "Next step"));
    expect(labelOf(a).textContent).toContain("Step 2 of 3");
    expect(labelOf(b).textContent).toContain("Step 1 of 3");
    expect(grp(a, "#w1").style.display).not.toBe("none");
    expect(grp(b, "#w1").style.display).toBe("none");
  });

  test("clean-up puts the image back or at least removes the controls, and a re-render keeps the step", async () => {
    stubFetch(FILE);
    const ctx = ctxFor();
    const a = srcPage2();
    const off = await steps.mount(a, ctx);
    await tick();
    click(btn(a, "Next step"));
    off();
    expect(a.querySelector(".zen-steps-controls")).toBeNull();
    a.remove();
    const b = srcPage2();
    await steps.mount(b, ctx);
    await tick();
    expect(labelOf(b).textContent).toContain("Step 2 of 3");
  });

  test("a file changed on disk is loaded again on the next render", async () => {
    const f = stubFetch(FILE);
    const a = srcPage2();
    const off = await steps.mount(a, ctxFor());
    await tick();
    off();
    a.remove();
    const b = srcPage2();
    await steps.mount(b, ctxFor());
    await tick();
    expect(f).toHaveBeenCalledTimes(2);
  });

  test("limits: over 5 MB, over 50,000 elements and over 500 groups keep the image", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    stubFetch(`<svg ${NS}><!--${"x".repeat(5 * 1024 * 1024)}--><g class="step"/></svg>`);
    let w = srcPage2();
    await mount(w);
    expect(w.querySelector("img")).not.toBeNull();
    expect(w.querySelector(".zen-steps-controls")).toBeNull();

    stubFetch(`<svg ${NS}>${"<g/>".repeat(50001)}<g class="step"/></svg>`);
    w = srcPage2();
    await mount(w);
    expect(w.querySelector("img")).not.toBeNull();

    stubFetch(`<svg ${NS}>${"<g class=\"step\"/>".repeat(501)}</svg>`);
    w = srcPage2();
    await mount(w);
    expect(w.querySelector(".zen-steps-controls")).toBeNull();
    expect(w.querySelector("img")).not.toBeNull();
  });

  test("a 600 KB file with an embedded PNG and about 1,500 elements loads", async () => {
    const png = "data:image/png;base64," + "A".repeat(500_000);
    const many = Array.from({ length: 1500 }, (_, i) => `<rect id="p${i}" width="1" height="1"/>`).join("");
    stubFetch(`<svg ${NS}><image href="${png}" width="5" height="5"/><g class="step"><title>A</title>${many}</g><g class="step"><title>B</title></g></svg>`);
    const w = srcPage2();
    await mount(w);
    expect(w.querySelector(".zen-steps-controls")).not.toBeNull();
    expect(w.querySelector("image")!.getAttribute("href")).toBe(png);
  });
});

// ---- a static Lini figure (plugins/portable-scripts): the lini tool's SVG as a data: image ----

// The shape of `lini` 1.x output: one <style> for the whole figure and data-id on the parts.
const LINI_SVG =
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100" width="100" height="100"><title>Board</title>` +
  `<style>@import url("https://evil.example/f.css");.box{fill:#fff;stroke:#000}.wire{fill:none;stroke:#000;background:url(https://evil.example/x.png)}` +
  `.zen-keep{fill:url(#g)}</style>` +
  `<defs><linearGradient id="g"><stop offset="0"/></linearGradient></defs>` +
  `<g data-id="board"><rect class="box" width="100" height="100"/></g>` +
  `<g data-id="u1"><rect class="box" width="10" height="10"/></g>` +
  `<g data-id="r1"><rect class="box" width="5" height="5"/></g>` +
  `<g data-id="w1"><path class="wire" d="M0 0 L10 0"/></g>` +
  `<g data-id="w2"><path class="wire" d="M0 0 L0 10"/></g>` +
  `</svg>`;
const staticFigure = (svg = LINI_SVG, type = "svg+xml") =>
  `<div class="zen-lini zen-lini-static"><img src="data:image/${type};base64,${btoa(svg)}" alt="Board"></div>`;

function staticPage(svg = LINI_SVG, host: HTMLElement = document.body) {
  const w = document.createElement("div");
  w.setAttribute("data-zen-plugin", "steps");
  w.setAttribute("data-zen-name", "steps");
  w.innerHTML = `<div class="zen-block zen-steps">${listHtml()}<div class="zen-steps-figure">${staticFigure(svg)}</div></div>`;
  host.append(w);
  return w;
}
const shadowOf = (w: HTMLElement) => w.querySelector<HTMLElement>(".zen-steps-figure .zen-steps-svg")!.shadowRoot!;
const sPart = (w: HTMLElement, id: string) => shadowOf(w).querySelector<SVGElement>(`[data-id="${id}"]`)!;
const sHidden = (w: HTMLElement, id: string) => sPart(w, id).style.display === "none";

describe("a static Lini figure", () => {
  test("plays a static Lini figure: the svg goes into a shadow root and its parts step", async () => {
    const w = staticPage();
    await mount(w);
    const root = shadowOf(w);
    expect(root).not.toBeNull();
    expect(root.querySelector("svg")).not.toBeNull();
    expect(root.querySelector("svg style")!.textContent).toContain(".box{fill:#fff;stroke:#000}");
    // the page does not see the figure's parts or its style
    expect(document.querySelector("[data-id]")).toBeNull();
    expect(w.querySelector("svg")).toBeNull();
    expect(document.querySelector("style")).toBeNull();
    // the image stays, hidden, as the fallback
    const img = w.querySelector<HTMLImageElement>("img")!;
    expect(img).not.toBeNull();
    expect(img.hasAttribute("hidden") || img.style.display === "none").toBe(true);
    // steps
    expect(w.querySelector(".zen-steps-controls")).not.toBeNull();
    expect(labelOf(w).textContent).toContain("Step 1 of 3");
    expect(sHidden(w, "board")).toBe(false);
    expect(sHidden(w, "u1")).toBe(true);
    expect(sHidden(w, "r1")).toBe(true);
    expect(sHidden(w, "w1")).toBe(true);
    expect(calls).toHaveLength(0);
    click(btn(w, "Next step"));
    expect(sHidden(w, "u1")).toBe(false);
    expect(sHidden(w, "r1")).toBe(false);
    expect(sHidden(w, "w1")).toBe(true);
    expect(calls.map((c) => c.el)).toEqual(expect.arrayContaining([sPart(w, "u1"), sPart(w, "r1")]));
    click(btn(w, "Last step"));
    expect(sHidden(w, "w2")).toBe(false);
    // a wire is drawn along its length, as in a figure drawn in the browser
    click(btn(w, "First step"));
    calls = [];
    click(btn(w, "Next step"));
    click(btn(w, "Next step"));
    expect(calls.some((c) => c.el.localName === "path" && c.kf[0].strokeDashoffset === 100)).toBe(true);
  });

  test("the figure's own style is cleaned: no @import, no url() that leaves the file", async () => {
    const w = staticPage();
    await mount(w);
    const css = [...shadowOf(w).querySelectorAll("style")].map((s) => s.textContent).join("\n");
    expect(css).not.toMatch(/@import|evil\.example/);
    expect(css).toContain("url(#g)");
    expect(css).toContain(".box{");
  });

  test("the shadow root carries the rules the parts need, print included", async () => {
    const w = staticPage();
    await mount(w);
    const css = [...shadowOf(w).querySelectorAll("style")].map((s) => s.textContent).join("\n");
    expect(css).toMatch(/svg\s*\{[^}]*max-width:\s*100%/);
    expect(css).toMatch(/@media print\s*\{[^}]*\[data-zen-step-hidden\][^}]*display:\s*inline\s*!important/);
    expect(css).not.toMatch(/#[0-9a-fA-F]{3,8}\b(?![^{]*\{)/); // steps' own rules add no colours
  });

  test("clean-up gives the image back and removes the inline figure", async () => {
    const w = staticPage();
    const off = await mount(w);
    off();
    expect(w.querySelector(".zen-steps-svg")).toBeNull();
    const img = w.querySelector<HTMLImageElement>("img")!;
    expect(img.hasAttribute("hidden")).toBe(false);
    expect(img.style.display).not.toBe("none");
    expect(w.querySelector(".zen-steps-controls")).toBeNull();
  });

  test("a static Lini figure keeps or skips zoom: it is never half there", async () => {
    const root = document.body.appendChild(document.createElement("article"));
    root.className = "zen-page";
    const dv = installDiagramView(root);
    try {
      const w = staticPage(LINI_SVG, root);
      dv.refresh();
      await mount(w);
      dv.refresh();
      // Skipped: the view cannot reach into a shadow root, so the figure offers no Expand and carries no zoom mark.
      expect(w.querySelector("[data-zen-zoomable]")).toBeNull();
      expect(root.querySelector('button[aria-label="Expand"]')).toBeNull();
      // and the steps keep working
      click(btn(w, "Next step"));
      expect(sHidden(w, "u1")).toBe(false);
    } finally {
      dv.destroy();
    }
  });

  test("reduced motion: steps appear at once, as for any figure", async () => {
    document.documentElement.dataset.reduceMotion = "on";
    const w = staticPage();
    await mount(w);
    click(btn(w, "Next step"));
    expect(sHidden(w, "u1")).toBe(false);
    click(btn(w, "Previous step"));
    expect(sHidden(w, "u1")).toBe(true);
    expect(calls).toHaveLength(0);
  });

  test("an image that is not an SVG, or does not parse, stays an image with the list", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    for (const fig of [staticFigure("xx", "png"), staticFigure("<svg", "svg+xml"), staticFigure(`<html xmlns="http://www.w3.org/1999/xhtml"/>`)]) {
      const w = document.createElement("div");
      w.setAttribute("data-zen-plugin", "steps");
      w.innerHTML = `<div class="zen-block zen-steps">${listHtml()}<div class="zen-steps-figure">${fig}</div></div>`;
      document.body.append(w);
      await mount(w);
      await macro();
      expect(w.querySelector(".zen-steps-controls")).toBeNull();
      expect(w.querySelector(".zen-steps-svg")).toBeNull();
      expect(w.querySelector("img")).not.toBeNull();
      expect(w.querySelector("ol.zen-steps-list")).not.toBeNull();
    }
    warn.mockRestore();
  });

  test("a figure with no data-id still builds, and warns for every name it cannot find", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const w = staticPage(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><rect id="board" width="1" height="1"/></svg>`);
    await mount(w);
    expect(w.querySelector(".zen-steps-controls")).not.toBeNull();
    expect(warn).toHaveBeenCalled();
    warn.mockRestore();
  });

  test("script, handlers and outside links of the image are removed", async () => {
    const w = staticPage(LINI_SVG.replace("<defs>", `<script>x()</script><a href="https://evil.example/"><text>t</text></a><defs>`).replace(`<g data-id="u1">`, `<g data-id="u1" onclick="y()">`));
    await mount(w);
    const root = shadowOf(w);
    expect(root.querySelector("script")).toBeNull();
    expect(root.querySelector("a")!.getAttribute("href")).toBeNull();
    expect(sPart(w, "u1").getAttribute("onclick")).toBeNull();
  });
});
