// @vitest-environment happy-dom
// Tests for openapi.js: the filter, Expand all / Collapse all, Copy, the URL fragment and print. The markup is what
// render.go writes; the script touches only its own block and never calls the network.
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
// @ts-ignore plain JS module
import openapi, { filterOps, openAll, restoreOpen, textOf } from "./openapi.js";

const op = (id: string, method: string, path: string, summary: string, extra = "") =>
  `<li id="op-${id}" class="zo-op"><details><summary><span class="zo-method">${method}</span> <span class="zo-path">${path}</span> <span class="zo-summary">${summary}</span></summary>` +
  `<div class="zo-detail"><div class="zo-pathrow"><code class="zo-pathcode">${method} ${path}</code></div>${extra}</div></details></li>`;
const example = (code: string) =>
  `<div class="zo-example"><div class="zo-exhead"><span class="zo-exlabel">Example</span></div><pre class="chroma"><code class="language-json">${code}</code></pre></div>`;

function block(host: HTMLElement = document.body, withOps = true) {
  const w = document.createElement("div");
  w.setAttribute("data-zen-plugin", "openapi");
  w.setAttribute("data-zen-name", "openapi");
  w.innerHTML =
    `<div class="zen-block zo"><div class="zen-block-body"><div class="zo-ref">` +
    (withOps
      ? `<div class="zo-tag"><h2 id="tag-pets">pets</h2><ul class="zo-ops">` +
        op("listPets", "GET", "/pets", "List all pets", example("{&quot;id&quot;: 1}")) +
        op("createPets", "POST", "/pets", "Create a pet") +
        `</ul></div><div class="zo-tag"><h2 id="tag-store">store</h2><ul class="zo-ops">` +
        op("getInventory", "GET", "/store/inventory", "Inventory") +
        `</ul></div>`
      : `<p class="zo-empty">This file has no operations</p>`) +
    `</div></div></div>`;
  host.append(w);
  return w;
}
const ctx = () => ({ attrs: {}, page: { path: "p.md", title: "" }, name: "openapi" });
const mounted = async (w = block()) => { await openapi.mount(w, ctx()); return w; };
const input = (w: HTMLElement) => w.querySelector<HTMLInputElement>("input.zen-field")!;
const button = (w: HTMLElement, label: string) => Array.from(w.querySelectorAll<HTMLButtonElement>("button")).find((b) => b.textContent === label)!;
const rows = (w: HTMLElement) => Array.from(w.querySelectorAll<HTMLElement>("li.zo-op"));
const shown = (w: HTMLElement) => rows(w).filter((r) => !r.hidden).map((r) => r.id);
const type = (el: HTMLInputElement, v: string) => { el.value = v; el.dispatchEvent(new Event("input", { bubbles: true })); };

let fetchSpy: ReturnType<typeof vi.fn>;
beforeEach(() => {
  document.body.replaceChildren();
  location.hash = "";
  fetchSpy = vi.fn(() => { throw new Error("no network"); });
  vi.stubGlobal("fetch", fetchSpy);
});
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

describe("controls", () => {
  test("adds a labelled filter and the two buttons in the kit's classes", async () => {
    const w = await mounted();
    const f = input(w);
    expect(f).toBeTruthy();
    const label = w.querySelector(`label[for="${f.id}"]`) ?? f.closest("label");
    expect(label?.textContent).toContain("Filter by path, method or summary");
    expect(f.classList.contains("zen-field")).toBe(true);
    for (const l of ["Expand all", "Collapse all"]) {
      const b = button(w, l);
      expect(b, l).toBeTruthy();
      expect(b.classList.contains("zen-btn-quiet")).toBe(true);
      expect(b.type).toBe("button");
    }
    expect(w.querySelectorAll(".zen-btn-primary").length).toBe(0);
  });

  test("a block with no operations gets no controls", async () => {
    const w = await mounted(block(document.body, false));
    expect(w.querySelector("input")).toBeNull();
    expect(w.querySelector("button")).toBeNull();
  });

  test("mounting twice does not add the controls twice", async () => {
    const w = await mounted();
    await openapi.mount(w, ctx());
    expect(w.querySelectorAll("input.zen-field").length).toBe(1);
  });
});

describe("filter", () => {
  test("by method, path and summary; hides empty tag groups", async () => {
    const w = await mounted();
    type(input(w), "inventory");
    expect(shown(w)).toEqual(["op-getInventory"]);
    const groups = Array.from(w.querySelectorAll<HTMLElement>(".zo-tag"));
    expect(groups.map((g) => g.hidden)).toEqual([true, false]);
    type(input(w), "post");
    expect(shown(w)).toEqual(["op-createPets"]);
    type(input(w), "/pets");
    expect(shown(w)).toEqual(["op-listPets", "op-createPets"]);
    type(input(w), "LIST ALL");
    expect(shown(w)).toEqual(["op-listPets"]);
    type(input(w), "");
    expect(shown(w).length).toBe(3);
    expect(groups.every((g) => !g.hidden)).toBe(true);
  });

  test("a status line says how many match; nothing matching says so", async () => {
    const w = await mounted();
    const status = w.querySelector(".zen-block-status")!;
    expect(status.getAttribute("role")).toBe("status");
    type(input(w), "get");
    expect(status.textContent).toContain("2");
    type(input(w), "zzz");
    expect(status.textContent?.toLowerCase()).toContain("no operations");
  });

  test("Escape clears it", async () => {
    const w = await mounted();
    type(input(w), "post");
    input(w).dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
    expect(input(w).value).toBe("");
    expect(shown(w).length).toBe(3);
  });

  test("filterOps is plain text matching, never HTML", () => {
    const w = block();
    filterOps(w, "<img src=x onerror=alert(1)>");
    expect(shown(w)).toEqual([]);
    expect(w.querySelector("img")).toBeNull();
  });
});

describe("expand and collapse", () => {
  test("Expand all opens every operation of this block only; Collapse all closes them", async () => {
    const a = await mounted();
    const b = await mounted(block());
    button(a, "Expand all").click();
    expect(a.querySelectorAll("details[open]").length).toBe(3);
    expect(b.querySelectorAll("details[open]").length).toBe(0);
    button(a, "Collapse all").click();
    expect(a.querySelectorAll("details[open]").length).toBe(0);
  });

  test("Expand all does not rewrite the URL fragment", async () => {
    const w = await mounted();
    const spy = vi.spyOn(history, "replaceState");
    button(w, "Expand all").click();
    w.querySelectorAll("details").forEach((d) => d.dispatchEvent(new Event("toggle")));
    expect(spy).not.toHaveBeenCalled();
  });
});

describe("copy", () => {
  test("every path and example gets a Copy button that copies its text", async () => {
    const writeText = vi.fn(async () => {});
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    const w = await mounted();
    const copies = Array.from(w.querySelectorAll<HTMLButtonElement>("button.zo-copy"));
    // three paths and one example
    expect(copies.length).toBe(4);
    for (const c of copies) {
      expect(c.classList.contains("zen-btn-quiet")).toBe(true);
      expect(c.getAttribute("aria-label")).toMatch(/^Copy /);
    }
    const ex = w.querySelector(".zo-example button.zo-copy") as HTMLButtonElement;
    ex.click();
    expect(writeText).toHaveBeenLastCalledWith('{"id": 1}');
    const pathBtn = w.querySelector(".zo-pathrow button.zo-copy") as HTMLButtonElement;
    pathBtn.click();
    expect(writeText).toHaveBeenLastCalledWith("GET /pets");
    await Promise.resolve();
    expect(pathBtn.textContent).toBe("Copied");
  });

  test("a failing clipboard leaves the button usable", async () => {
    vi.stubGlobal("navigator", { clipboard: { writeText: vi.fn(async () => { throw new Error("denied"); }) } });
    const w = await mounted();
    const b = w.querySelector("button.zo-copy") as HTMLButtonElement;
    b.click();
    await new Promise((r) => setTimeout(r, 0));
    expect(b.disabled).toBe(false);
    expect(b.textContent).toBe("Copy");
  });
});

describe("fragment", () => {
  test("the URL's fragment opens that operation, and it is scrolled to", async () => {
    location.hash = "#op-createPets";
    const w = block();
    const el = w.querySelector<HTMLElement>("#op-createPets")!;
    el.scrollIntoView = vi.fn();
    await openapi.mount(w, ctx());
    expect(el.querySelector("details")!.open).toBe(true);
    expect(w.querySelector("#op-listPets details")!.hasAttribute("open")).toBe(false);
    expect(el.scrollIntoView).toHaveBeenCalled();
  });

  test("a fragment that names nothing here is ignored", async () => {
    location.hash = "#elsewhere";
    const w = await mounted();
    expect(w.querySelectorAll("details[open]").length).toBe(0);
  });

  test("a later hashchange opens it too", async () => {
    const w = await mounted();
    const el = w.querySelector<HTMLElement>("#op-getInventory")!;
    el.scrollIntoView = vi.fn();
    location.hash = "#op-getInventory";
    window.dispatchEvent(new Event("hashchange"));
    expect(el.querySelector("details")!.open).toBe(true);
  });

  test("opening an operation puts it in the fragment", async () => {
    const w = await mounted();
    const spy = vi.spyOn(history, "replaceState");
    const d = w.querySelector<HTMLDetailsElement>("#op-listPets details")!;
    d.open = true;
    d.dispatchEvent(new Event("toggle"));
    expect(spy).toHaveBeenCalled();
    expect(String(spy.mock.calls.at(-1)?.[2])).toContain("#op-listPets");
  });
});

describe("print", () => {
  test("every operation opens for printing and goes back after", async () => {
    const w = await mounted();
    w.querySelector<HTMLDetailsElement>("#op-listPets details")!.open = true;
    window.dispatchEvent(new Event("beforeprint"));
    expect(w.querySelectorAll("details[open]").length).toBe(3);
    window.dispatchEvent(new Event("afterprint"));
    expect(Array.from(w.querySelectorAll("details")).map((d) => d.hasAttribute("open"))).toEqual([true, false, false]);
  });

  test("openAll and restoreOpen are the same pair", () => {
    const w = block();
    const keep = openAll(w);
    expect(w.querySelectorAll("details[open]").length).toBe(3);
    restoreOpen(keep);
    expect(w.querySelectorAll("details[open]").length).toBe(0);
  });
});

describe("safety", () => {
  test("the script never calls the network", async () => {
    vi.stubGlobal("navigator", { clipboard: { writeText: vi.fn(async () => {}) } });
    const xhr = vi.fn();
    vi.stubGlobal("XMLHttpRequest", xhr);
    const w = await mounted();
    type(input(w), "get");
    button(w, "Expand all").click();
    button(w, "Collapse all").click();
    (w.querySelector("button.zo-copy") as HTMLButtonElement).click();
    window.dispatchEvent(new Event("beforeprint"));
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(xhr).not.toHaveBeenCalled();
  });

  test("textOf reads text, not markup", () => {
    const d = document.createElement("div");
    d.innerHTML = "<b>a</b> <i>b</i>";
    expect(textOf(d)).toBe("a b");
  });
});
