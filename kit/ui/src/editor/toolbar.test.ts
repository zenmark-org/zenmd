// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import { createProblemCount, createToolbar, problemCountLabel, TOOLS } from "./toolbar";

describe("toolbar", () => {
  it("has the toolbar role and one labelled button per command", () => {
    const bar = createToolbar(() => {});
    expect(bar.getAttribute("role")).toBe("toolbar");
    expect(bar.getAttribute("aria-label")).toBeTruthy();
    const buttons = Array.from(bar.querySelectorAll("button"));
    expect(buttons.map((b) => b.dataset.command)).toEqual(
      ["bold", "italic", "strike", "h1", "h2", "quote", "bullet", "numbered", "task", "code", "link", "table"]);
    for (const b of buttons) expect(b.getAttribute("aria-label")).toBeTruthy();
  });

  it("tooltips include the shortcut", () => {
    const bar = createToolbar(() => {});
    const title = (id: string) => bar.querySelector<HTMLButtonElement>(`[data-command=${id}]`)!.title;
    expect(title("bold")).toMatch(/⌘B/);
    expect(title("italic")).toMatch(/⌘I/);
    expect(title("link")).toMatch(/⌘K/);
    expect(TOOLS.find((t) => t.id === "bold")!.key).toBe("b");
  });

  it("runs the command on click", () => {
    const run = vi.fn();
    const bar = createToolbar(run);
    bar.querySelector<HTMLButtonElement>("[data-command=quote]")!.click();
    expect(run).toHaveBeenCalledWith("quote");
  });

  it("uses a roving tabindex moved by arrow keys, Home and End", () => {
    const bar = createToolbar(() => {});
    document.body.append(bar);
    const buttons = Array.from(bar.querySelectorAll("button"));
    expect(buttons.filter((b) => b.tabIndex === 0)).toHaveLength(1);
    buttons[0].focus();
    const key = (k: string) => bar.dispatchEvent(new KeyboardEvent("keydown", { key: k, bubbles: true }));
    key("ArrowRight");
    expect(document.activeElement).toBe(buttons[1]);
    expect(buttons[1].tabIndex).toBe(0);
    expect(buttons[0].tabIndex).toBe(-1);
    key("ArrowLeft");
    key("ArrowLeft");
    expect(document.activeElement).toBe(buttons[buttons.length - 1]);
    key("Home");
    expect(document.activeElement).toBe(buttons[0]);
    key("End");
    expect(document.activeElement).toBe(buttons[buttons.length - 1]);
    bar.remove();
  });
});

describe("problem count", () => {
  const none = { errors: 0, warnings: 0, suggestions: 0, checking: false };

  it("problemCountLabel", () => {
    expect(problemCountLabel(none)).toBe("No problems");
    expect(problemCountLabel({ ...none, errors: 1 })).toBe("1 problem");
    expect(problemCountLabel({ ...none, errors: 1, warnings: 2 })).toBe("3 problems");
    expect(problemCountLabel({ ...none, suggestions: 2 })).toBe("2 suggestions");
    expect(problemCountLabel({ ...none, suggestions: 1 })).toBe("1 suggestion");
    expect(problemCountLabel({ ...none, errors: 1, suggestions: 4 })).toBe("1 problem");
    expect(problemCountLabel({ ...none, checking: true })).toBe("Checking…");
  });

  it("an error count carries the mark and aria-label", () => {
    const on = vi.fn();
    const c = createProblemCount(document, on);
    expect(c.el.getAttribute("aria-live")).toBe("polite");
    expect(c.el.textContent).toBe("No problems");
    c.update({ ...none, errors: 1, warnings: 2 });
    expect(c.el.textContent).toBe("● 3 problems");
    expect(c.el.getAttribute("aria-label")).toBe("Problems: 3, open in Inspector");
    expect(c.el.classList.contains("is-error")).toBe(true);
    c.update({ ...none, warnings: 1 });
    expect(c.el.textContent).toBe("1 problem");
    expect(c.el.classList.contains("is-error")).toBe(false);
    c.el.click();
    expect(on).toHaveBeenCalledTimes(1);
  });
});
