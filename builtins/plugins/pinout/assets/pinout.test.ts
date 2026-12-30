// @vitest-environment happy-dom
import { beforeEach, describe, expect, test } from "vitest";
// @ts-ignore plain JS module
import pinout from "./pinout.js";

const PINS = [0, 1].map((i) => `<g data-i="${i}" data-pin="${i + 1}"><rect data-ring=""></rect><title>${i + 1}</title></g>`).join("");
const ROWS = [0, 1].map((i) => `<tr data-i="${i}"><td>${i + 1}</td></tr>`).join("");

function make(table = true): HTMLElement {
  const el = document.createElement("div");
  el.innerHTML = `<div class="zen-block zen-pinout"><div class="zen-block-body"><div class="zen-pinout-drawing"><svg>${PINS}</svg></div>` +
    (table ? `<table><tbody>${ROWS}</tbody></table>` : "") + `</div></div>`;
  document.body.append(el);
  return el;
}
const pins = (el: HTMLElement) => Array.from(el.querySelectorAll<HTMLElement>("g[data-i]"));
const rows = (el: HTMLElement) => Array.from(el.querySelectorAll<HTMLElement>("tr[data-i]"));
const fire = (t: Element, type: string, init: KeyboardEventInit = {}) =>
  t.dispatchEvent(type === "keydown" ? new KeyboardEvent(type, { bubbles: true, cancelable: true, ...init }) : new Event(type));
const lit = (els: HTMLElement[]) => els.map((e) => e.hasAttribute("data-lit"));

beforeEach(() => document.body.replaceChildren());

describe("pinout", () => {
  test("is static until mounted", () => {
    const el = make();
    expect(el.querySelector("[tabindex]")).toBeNull();
  });

  test("marks the drawing zoomable", () => {
    const el = make();
    pinout.mount(el);
    expect(el.querySelector(".zen-pinout-drawing")!.hasAttribute("data-zen-zoomable")).toBe(true);
  });

  test("pointing at a pin lights its row, and the reverse", () => {
    const el = make();
    pinout.mount(el);
    fire(pins(el)[1], "pointerenter");
    expect(lit(rows(el))).toEqual([false, true]);
    expect(lit(pins(el))).toEqual([false, true]);
    fire(pins(el)[1], "pointerleave");
    expect(lit(rows(el))).toEqual([false, false]);
    fire(rows(el)[0], "pointerenter");
    expect(lit(pins(el))).toEqual([true, false]);
  });

  test("keyboard: pins are in Tab order, focus lights, Enter moves to the row", () => {
    const el = make();
    pinout.mount(el);
    expect(pins(el).map((p) => p.getAttribute("tabindex"))).toEqual(["0", "0"]);
    expect(pins(el)[0].getAttribute("role")).toBe("button");
    expect(rows(el).map((r) => r.getAttribute("tabindex"))).toEqual(["-1", "-1"]);
    fire(pins(el)[0], "focus");
    expect(lit(rows(el))).toEqual([true, false]);
    // leaving with the pointer keeps the focused pair lit
    fire(pins(el)[0], "pointerenter");
    fire(pins(el)[0], "pointerleave");
    expect(lit(rows(el))).toEqual([true, false]);
    fire(pins(el)[0], "keydown", { key: "Enter" });
    expect(document.activeElement).toBe(rows(el)[0]);
    fire(pins(el)[0], "blur");
    fire(rows(el)[0], "focus");
    expect(lit(pins(el))).toEqual([true, false]);
  });

  test("still works after the figure view moved the svg away", () => {
    const el = make();
    pinout.mount(el);
    const overlay = document.createElement("div");
    overlay.className = "zen-zoom";
    document.body.append(overlay);
    const [first] = pins(el);
    overlay.append(el.querySelector("svg")!);
    fire(first, "pointerenter");
    expect(lit(rows(el))).toEqual([true, false]);
    rows(el)[0].setAttribute("tabindex", "-1");
    first.focus?.();
    fire(first, "keydown", { key: "Enter" });
    expect(document.activeElement).not.toBe(rows(el)[0]);
  });

  test("without a table the pins are focusable, not buttons", () => {
    const el = make(false);
    pinout.mount(el);
    expect(pins(el)[0].getAttribute("tabindex")).toBe("0");
    expect(pins(el)[0].hasAttribute("role")).toBe(false);
  });

  test("clean-up removes what mount added", () => {
    const el = make();
    const off = pinout.mount(el);
    fire(pins(el)[0], "pointerenter");
    off();
    expect(el.querySelector("[tabindex], [data-lit], [role], [data-zen-zoomable]")).toBeNull();
    fire(pins(el)[0], "pointerenter");
    expect(lit(rows(el))).toEqual([false, false]);
  });
});
