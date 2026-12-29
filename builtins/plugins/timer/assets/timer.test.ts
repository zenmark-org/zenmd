// @vitest-environment happy-dom
// Tests for timer.js: found durations (the cases of testdata/durations.json, shared with the Go tests),
// the buttons, the tray, done, storage and keys. Time is faked, so the clock is what the script reads.
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const cases = JSON.parse(readFileSync(join(dirname(fileURLToPath(import.meta.url)), "../testdata/durations.json"), "utf8"));

let mod: any;
let store: Map<string, string>;
let tones: { start: ReturnType<typeof vi.fn>; stop: ReturnType<typeof vi.fn> }[];
let cleanups: (() => void)[] = [];

class FakeAudio {
  currentTime = 0;
  destination = {};
  state = "running";
  resume = () => Promise.resolve();
  createGain() {
    return { gain: { value: 0, setValueAtTime() {}, linearRampToValueAtTime() {} }, connect() {} };
  }
  createOscillator() {
    const o = { type: "", frequency: { value: 0 }, connect() {}, start: vi.fn(), stop: vi.fn() };
    tones.push(o);
    return o;
  }
}

beforeEach(async () => {
  vi.useFakeTimers({ now: new Date("2026-12-29T12:00:00Z") });
  vi.resetModules();
  store = new Map();
  tones = [];
  (globalThis as any).AudioContext = FakeAudio;
  document.body.replaceChildren();
  // @ts-ignore plain JS module
  mod = await import("./timer.js");
});
afterEach(() => {
  for (const c of cleanups.splice(0)) c();
  vi.useRealTimers();
  delete (globalThis as any).AudioContext;
});

const ctx = (name = "timer", path = "recipes/a.md") => ({
  name,
  page: { path, title: "A" },
  storage: {
    get: async (k: string) => (store.has(k) ? JSON.parse(store.get(k)!) : null),
    set: async (k: string, v: unknown) => void store.set(k, JSON.stringify(v)),
  },
});

const written = (seconds: number, text: string, attrs = "") =>
  `<span data-zen-plugin="timer" data-zen-name="timer"><span class="zt-timer" data-seconds="${seconds}" ${attrs}>${text}</span></span>`;

/** Puts html on the page and mounts every timer wrapper, as the runtime does. */
async function mount(html: string, path = "recipes/a.md") {
  const root = document.createElement("main");
  root.innerHTML = html;
  document.body.append(root);
  const offs: (() => void)[] = [];
  for (const el of Array.from(root.querySelectorAll<HTMLElement>("[data-zen-plugin]"))) {
    const off = await mod.default.mount(el, ctx(el.dataset.zenName, path));
    if (off) offs.push(off);
  }
  await vi.advanceTimersByTimeAsync(0);
  const unmount = () => {
    for (const off of offs.splice(0).reverse()) off();
    root.remove();
  };
  cleanups.push(unmount);
  return { root, unmount };
}

const mains = (root: ParentNode) => Array.from(root.querySelectorAll<HTMLButtonElement>(".zt-main"));
const tray = () => document.querySelector<HTMLElement>(".zt-tray");
const entries = () => Array.from(document.querySelectorAll<HTMLElement>(".zt-entry"));
const byText = (el: ParentNode, text: string) =>
  Array.from(el.querySelectorAll<HTMLButtonElement>("button")).find((b) => !b.hidden && b.textContent === text)!;
const time = (b: Element) => b.querySelector(".zt-time")!.textContent;
const live = () => document.querySelector(".zt-live")!.textContent;
const wait = (s: number) => vi.advanceTimersByTimeAsync(s * 1000);

describe("finds durations", () => {
  test("the shared cases", () => {
    for (const c of cases.found) {
      const got = mod.findDurations(c.text).map((s: any) => [c.text.slice(s.start, s.end), s.seconds, s.range]);
      expect(got, c.text).toEqual(c.spans);
    }
  });

  const recipe = (steps: string) =>
    `<article class="zl-recipe"><div class="zl-recipe-ingredients"><ul><li>5 minutes of patience</li></ul></div>` +
    `<div class="zl-recipe-method"><ol>${steps}</ol>` +
    `<div data-zen-plugin="timer" data-zen-name="auto"><span class="zt-config"></span></div></div></article>`;

  test("become buttons in the method, not in links or code", async () => {
    const { root, unmount } = await mount(recipe(
      `<li>Chop.</li><li>Fry 5 minutes, then <a href="#">bake 10 minutes</a> or <code>2 hours</code>; simmer 30 to 40 minutes.</li>`,
    ));
    expect(mains(root).map((b) => b.querySelector(".zt-text")!.textContent)).toEqual(["5 minutes", "30 to 40 minutes"]);
    expect(mains(root)[1].getAttribute("aria-label")).toContain("30 to 40 minutes");
    mains(root)[1].click();
    expect(time(mains(root)[1])).toBe("30:00");
    unmount();
    expect(root.querySelector("button")).toBeNull();
  });

  test("the label is the step and its first words, cut at 40", async () => {
    const { root } = await mount(recipe(`<li>Chop.</li><li>Add the lentils and the stock and let it all simmer gently for 20 minutes.</li>`));
    mains(root)[0].click();
    const label = entries()[0].querySelector(".zt-label")!.textContent!;
    expect(label.startsWith("Step 2: Add the lentils")).toBe(true);
    expect(label.length).toBeLessThanOrEqual(40);
  });

  test("outside a recipe nothing changes", async () => {
    const { root } = await mount(`<ol><li>Wait 5 minutes.</li></ol><div data-zen-plugin="timer" data-zen-name="auto"><span class="zt-config"></span></div>`);
    expect(root.querySelector("button")).toBeNull();
  });
});

describe("running", () => {
  test("start, pause, resume, reset", async () => {
    const { root } = await mount(written(1200, "20 min", `data-label="Lentils"`));
    const b = mains(root)[0];
    expect(tray()).toBeNull();
    expect(b.classList.contains("zen-btn-quiet")).toBe(true);
    b.click();
    expect(b.classList.contains("zen-btn-primary")).toBe(true);
    await wait(2);
    expect(time(b)).toBe("19:58");
    expect(entries()[0].textContent).toContain("Lentils");
    expect(entries()[0].textContent).toContain("19:58");
    b.click(); // pause
    await wait(60);
    expect(time(b)).toBe("19:58");
    byText(root, "Resume").click();
    await wait(1);
    expect(time(b)).toBe("19:57");
    byText(entries()[0], "Pause").click();
    expect(byText(root, "Resume")).toBeTruthy();
    byText(root, "Reset").click();
    expect(tray()).toBeNull();
    expect(b.querySelector<HTMLElement>(".zt-text")!.hidden).toBe(false);
    expect(time(b)).toBe("");
  });

  test("counts from the clock, not from ticks", async () => {
    const { root } = await mount(written(3900, "65 min"));
    mains(root)[0].click();
    expect(time(mains(root)[0])).toBe("1:05:00");
    vi.setSystemTime(Date.now() + 1_800_000); // a sleeping tab: no ticks ran
    await wait(1);
    expect(time(mains(root)[0])).toBe("34:59");
  });

  test("ten at once, no more", async () => {
    const { root } = await mount(Array.from({ length: 11 }, () => written(600, "10 min")).join(" "));
    for (const b of mains(root)) b.click();
    expect(entries()).toHaveLength(10);
    expect(mains(root)[10].classList.contains("zen-btn-primary")).toBe(false);
    expect(live()).toContain("10");
  });

  test("label is text", async () => {
    const { root } = await mount(written(60, "1 min", `data-label="&lt;img src=x onerror=alert(1)&gt;"`));
    mains(root)[0].click();
    expect(tray()!.querySelector("img")).toBeNull();
    expect(entries()[0].querySelector(".zt-label")!.textContent).toBe("<img src=x onerror=alert(1)>");
  });
});

describe("done", () => {
  test("says Done, is announced, chimes three times, and Dismiss stops it", async () => {
    const { root } = await mount(written(5, "5 sec", `data-label="Lentils"`));
    expect(tones).toHaveLength(0);
    mains(root)[0].click();
    expect(tones).toHaveLength(0);
    await wait(6);
    expect(time(mains(root)[0])).toBe("Done");
    expect(entries()[0].textContent).toContain("Done");
    expect(live()).toBe("Lentils: done");
    expect(document.querySelector('.zt-live')!.getAttribute("aria-live")).toBe("polite");
    expect(tones).toHaveLength(3);
    const stops = tones.map((t) => t.stop.mock.calls.length);
    byText(entries()[0], "Dismiss").click();
    tones.forEach((t, i) => expect(t.stop.mock.calls.length).toBeGreaterThan(stops[i]));
    expect(tray()).toBeNull();
  });

  test("sound off", async () => {
    const { root } = await mount(written(1, "1 sec", `data-sound="off"`));
    mains(root)[0].click();
    await wait(2);
    expect(time(mains(root)[0])).toBe("Done");
    expect(tones).toHaveLength(0);
  });

  test("a timer that ran out while away makes no sound", async () => {
    store.set(mod.storageKey("recipes/a.md"), JSON.stringify({ version: 1, page: "recipes/a.md", timers: [{ id: "w|60|1 min|0", label: "1 min", seconds: 60, end: Date.now() - 1000 }] }));
    const { root } = await mount(written(60, "1 min"));
    await wait(1);
    expect(time(mains(root)[0])).toBe("Done");
    expect(tones).toHaveLength(0);
  });
});

describe("storage", () => {
  test("kept per page", async () => {
    const a = await mount(written(1200, "20 min"));
    mains(a.root)[0].click();
    await wait(10);
    a.unmount();
    expect(tray()).toBeNull();
    const other = await mount(written(1200, "20 min"), "recipes/b.md");
    expect(tray()).toBeNull();
    other.unmount();
    await wait(50);
    const back = await mount(written(1200, "20 min"));
    expect(time(mains(back.root)[0])).toBe("19:00");
    expect(entries()).toHaveLength(1);
  });

  test("entries over 24 h old are dropped, and at most ten are read", async () => {
    const key = mod.storageKey("recipes/a.md");
    const old = { id: "x", label: "old", seconds: 60, end: Date.now() - 25 * 3600_000 };
    const many = Array.from({ length: 14 }, (_, i) => ({ id: `y${i}`, label: "new", seconds: 600, end: Date.now() + 600_000 }));
    store.set(key, JSON.stringify({ version: 1, page: "recipes/a.md", timers: [old, ...many, { id: 3 }, null] }));
    await mount(written(60, "1 min"));
    expect(entries()).toHaveLength(10);
    expect(tray()!.textContent).not.toContain("old");
    byText(entries()[0], "Reset").click();
    await wait(0);
    expect(JSON.parse(store.get(key)!).timers).toHaveLength(9);
  });

  test("nothing left is stored as null", async () => {
    const { root } = await mount(written(60, "1 min"));
    mains(root)[0].click();
    byText(root, "Reset").click();
    await wait(0);
    expect(store.get(mod.storageKey("recipes/a.md"))).toBe("null");
  });
});

describe("keyboard", () => {
  test("every control is a native button and Escape dismisses a ringing timer", async () => {
    const { root } = await mount(written(1, "1 sec") + written(600, "10 min"));
    mains(root)[0].click();
    mains(root)[1].click();
    for (const b of Array.from(document.querySelectorAll("button"))) expect(b.type).toBe("button");
    const esc = () => document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
    expect(esc()).toBe(true); // nothing is ringing: not ours
    await wait(2);
    expect(esc()).toBe(false);
    expect(entries()).toHaveLength(1);
    expect(time(mains(root)[0])).toBe("");
  });

  test("focus is kept when a tray entry goes", async () => {
    const { root } = await mount(written(600, "10 min") + written(900, "15 min"));
    for (const b of mains(root)) b.click();
    const reset = byText(entries()[0], "Reset");
    reset.focus();
    reset.click();
    expect(tray()!.contains(document.activeElement)).toBe(true);
  });
});
