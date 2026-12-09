// @vitest-environment happy-dom
// Tests for spec.js: the Copy Prompt button and the links to dependencies.
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
// @ts-ignore plain JS module
import spec from "./spec.js";

const PATH = "specs/plugins/x/spec.md";

const HEAD = (deps: string[]) =>
  `<header class="zen-block zl-spec-head"><dl class="zl-spec-facts">` +
  `<div class="zl-spec-fact"><dt>Status</dt><dd><span class="zen-status zen-status-draft">draft</span></dd></div>` +
  (deps.length
    ? `<div class="zl-spec-fact"><dt>Depends on</dt><dd><ul class="zl-spec-list">${deps.map((d) => `<li class="zl-spec-dep"></li>`).join("")}</ul></dd></div>`
    : "") +
  `</dl></header>`;

const PROMPT =
  `<h2 id="prompt">Prompt</h2><p>Implement the spec.</p>` +
  `<blockquote><p>Quoted line</p><ul><li>one</li><li>two<ul><li>nested</li></ul></li></ul><ol><li>first</li><li>second</li></ol></blockquote>` +
  `<pre><code>go test ./...\n</code></pre><h2 id="notes">Notes</h2><p>after</p>`;

let host: HTMLElement;
let unmount: (() => void) | void;
const writeText = vi.fn<(t: string) => Promise<void>>();

function setClipboard(value: unknown) {
  Object.defineProperty(navigator, "clipboard", { value, configurable: true });
}

/** A rendered spec page inside the layout wrapper; deps become the text of the dependency items. */
function page(body: string, deps: string[] = []): HTMLElement {
  const w = document.createElement("div");
  w.setAttribute("data-zen-layout", "spec");
  w.innerHTML = `<article class="zl-spec">${HEAD(deps)}<div class="zl-spec-text"><h1>plugins/x</h1><h2>Purpose</h2><p>text</p>${body}</div></article>`;
  w.querySelectorAll(".zl-spec-dep").forEach((li, i) => (li.textContent = deps[i]));
  document.body.replaceChildren(w);
  return w;
}
async function mount(w: HTMLElement, attrs: Record<string, string> = { root: "specs" }) {
  unmount = await spec.mount(w, { kind: "layout", id: "spec", attrs, page: { path: PATH, title: "x" } });
  host = w;
}
const button = () => host.querySelector<HTMLButtonElement>("button.zl-spec-copy");
const live = () => host.querySelector<HTMLElement>(".zl-spec-live");

beforeEach(() => {
  vi.useFakeTimers();
  writeText.mockReset();
  writeText.mockResolvedValue(undefined);
  setClipboard({ writeText });
});
afterEach(() => {
  if (typeof unmount === "function") unmount();
  unmount = undefined;
  vi.useRealTimers();
  document.body.replaceChildren();
});

describe("links", () => {
  test("a valid id links to <root>/<id>/spec.md inside the folder; anything else stays text", async () => {
    const deps = ["engine/page-query", "../../etc/passwd", "a/../b", "javascript:alert(1)", "<b>x</b>", "Upper/Case", "a//b", "ok.v1/x_y"];
    await mount(page("", deps));
    const items = Array.from(host.querySelectorAll<HTMLElement>(".zl-spec-dep"));
    const a = items[0].querySelector("a")!;
    expect(a.getAttribute("data-zen-link")).toBe("internal");
    expect(a.getAttribute("data-path")).toBe("specs/engine/page-query/spec.md");
    expect(a.textContent).toBe("engine/page-query");
    expect(items[7].querySelector("a")?.getAttribute("data-path")).toBe("specs/ok.v1/x_y/spec.md");
    for (const i of [1, 2, 3, 4, 5, 6]) {
      expect(items[i].querySelector("a")).toBeNull();
      expect(items[i].textContent).toBe(deps[i]);
    }
    expect(host.querySelector("a[href^='javascript']")).toBeNull();
  });

  test("the root option decides the folder; a bad root falls back to specs", async () => {
    await mount(page("", ["a/b"]), { root: "docs/specs" });
    expect(host.querySelector("a")?.getAttribute("data-path")).toBe("docs/specs/a/b/spec.md");
    unmount?.();
    await mount(page("", ["a/b"]), { root: "../out" });
    expect(host.querySelector("a")?.getAttribute("data-path")).toBe("specs/a/b/spec.md");
    unmount?.();
    await mount(page("", ["a/b"]), {});
    expect(host.querySelector("a")?.getAttribute("data-path")).toBe("specs/a/b/spec.md");
  });
});

describe("Copy Prompt", () => {
  test("the button is a kit button in the header, before the title, with a polite live region", async () => {
    await mount(page(PROMPT));
    const b = button()!;
    expect(b).not.toBeNull();
    expect(b.type).toBe("button");
    expect(b.classList.contains("zen-btn")).toBe(true);
    expect(b.textContent).toBe("Copy Prompt");
    expect(host.querySelector(".zl-spec-head")!.contains(b)).toBe(true);
    expect(b.compareDocumentPosition(host.querySelector("h1")!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(live()!.getAttribute("aria-live")).toBe("polite");
    expect(writeText).not.toHaveBeenCalled(); // only on a click
  });

  test("copies the Prompt section as text, with the Spec line first", async () => {
    await mount(page(PROMPT));
    button()!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(writeText).toHaveBeenCalledTimes(1);
    expect(writeText.mock.calls[0][0]).toBe(
      `Spec: ${PATH}\n\nPrompt\n\nImplement the spec.\n\nQuoted line\n\n- one\n- two\n  - nested\n\n1. first\n2. second\n\ngo test ./...`,
    );
  });

  test("says Copied for two seconds, announced, then goes back", async () => {
    await mount(page(PROMPT));
    button()!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(button()!.textContent).toBe("Copied");
    expect(live()!.textContent).toBe("Copied");
    await vi.advanceTimersByTimeAsync(1900);
    expect(button()!.textContent).toBe("Copied");
    await vi.advanceTimersByTimeAsync(200);
    expect(button()!.textContent).toBe("Copy Prompt");
    expect(live()!.textContent).toBe("");
  });

  test("a refused clipboard shows Can't copy here the same way", async () => {
    writeText.mockRejectedValue(new Error("denied"));
    await mount(page(PROMPT));
    button()!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(button()!.textContent).toBe("Can't copy here");
    expect(live()!.textContent).toBe("Can't copy here");
    await vi.advanceTimersByTimeAsync(2000);
    expect(button()!.textContent).toBe("Copy Prompt");
  });

  test("no clipboard at all is a refusal too", async () => {
    setClipboard(undefined);
    await mount(page(PROMPT));
    button()!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(button()!.textContent).toBe("Can't copy here");
  });

  test("no Prompt section, no button", async () => {
    await mount(page(`<h2>Notes</h2><p>x</p><h3>Prompt</h3><p>y</p>`));
    expect(button()).toBeNull();
  });

  test("with two Prompt headings the first wins", async () => {
    await mount(page(`<h2>Prompt</h2><p>first one</p><h2>Prompt</h2><p>second one</p>`));
    button()!.click();
    await vi.advanceTimersByTimeAsync(0);
    const text = writeText.mock.calls[0][0];
    expect(text).toContain("first one");
    expect(text).not.toContain("second one");
  });

  test("the section runs to the end of the page when no h2 follows", async () => {
    await mount(page(`<h2>Prompt</h2><p>one</p><h3>Deeper</h3><p>two</p>`));
    button()!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(writeText.mock.calls[0][0]).toBe(`Spec: ${PATH}\n\nPrompt\n\none\n\nDeeper\n\ntwo`);
  });

  test("unmounting removes the button", async () => {
    await mount(page(PROMPT));
    expect(button()).not.toBeNull();
    (unmount as () => void)();
    unmount = undefined;
    expect(button()).toBeNull();
  });
});
