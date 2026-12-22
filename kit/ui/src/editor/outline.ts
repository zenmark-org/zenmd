// The editor window's outline strip: the sections of the page's template as a checklist (✓ present, "missing"),
// in a strip beside the source that collapses to its toggle. The engine decides what is on it (Page.outline).
// Text goes in through textContent only. There is no animation, so prefers-reduced-motion has nothing to turn off.
import type { OutlineItem } from "../host";
import { el } from "../shell/dom";

/** "1" when the strip is collapsed; remembered per machine, like the editor's other panel settings. */
export const OUTLINE_KEY = "zen.editor.outline.collapsed";

export type Outline = {
  el: HTMLElement;
  /** The checklist for the text now; an empty list hides the strip (the page follows no template). */
  set(items: readonly OutlineItem[]): void;
  collapsed(): boolean;
  setCollapsed(on: boolean): void;
};

function readCollapsed(): boolean {
  try { return localStorage.getItem(OUTLINE_KEY) === "1"; } catch { return false; }
}

export function createOutline(doc: Document, o: { onSelect(line: number): void }): Outline {
  const root = el("aside", "zen-editor-outline");
  root.setAttribute("aria-label", "Template outline");
  const toggle = el("button", "ghost zen-outline-toggle");
  toggle.type = "button";
  const label = el("span", "zen-outline-title", "Outline");
  const chevron = el("span", "zen-outline-chevron");
  chevron.setAttribute("aria-hidden", "true");
  toggle.append(chevron, label);
  const list = el("ul", "zen-outline-list");
  list.id = `zen-outline-${Math.random().toString(36).slice(2, 8)}`;
  list.setAttribute("aria-label", "Sections of the template");
  toggle.setAttribute("aria-controls", list.id);
  root.append(toggle, list);
  root.hidden = true;

  let isCollapsed = readCollapsed();
  const apply = () => {
    root.classList.toggle("is-collapsed", isCollapsed);
    toggle.setAttribute("aria-expanded", String(!isCollapsed));
    toggle.title = isCollapsed ? "Show the template outline" : "Hide the template outline";
    list.hidden = isCollapsed;
  };
  apply();
  toggle.addEventListener("click", () => {
    isCollapsed = !isCollapsed;
    try { localStorage.setItem(OUTLINE_KEY, isCollapsed ? "1" : "0"); } catch { /* not remembered */ }
    apply();
  });

  return {
    el: root,
    collapsed: () => isCollapsed,
    setCollapsed(on) { isCollapsed = on; apply(); },
    set(items) {
      root.hidden = items.length === 0;
      const rows = items.map((it) => {
        const li = el("li", `zen-outline-item${it.present ? " is-present" : " is-missing"}`);
        li.style.paddingLeft = `calc(var(--space-2) + ${it.depth * 12}px)`;
        const mark = el("span", "zen-outline-mark", it.present ? "✓" : "");
        mark.setAttribute("aria-hidden", "true");
        if (it.present && it.line > 0) {
          const b = el("button", "ghost zen-outline-link", it.text);
          b.type = "button";
          b.title = `Go to line ${it.line}`;
          b.addEventListener("click", () => o.onSelect(it.line));
          li.append(mark, b, el("span", "zen-outline-state zen-outline-sr", "present"));
        } else {
          li.append(mark, el("span", "zen-outline-name", it.text));
          const state = it.present ? "present" : it.optional ? "missing (optional)" : "missing";
          li.append(el("span", "zen-outline-state", state));
        }
        return li;
      });
      list.replaceChildren(...rows);
    },
  };
}
