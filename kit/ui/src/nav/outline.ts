// The outline of a rendered page and its rows. The one-file sidebar (shell/single.ts) and the heading rail's outline
// (nav/rail.ts) draw the same rows: fix the pattern here, not in either place.
import { el } from "../shell/dom";

/** One heading of a page. */
export type OutlineItem = { level: number; text: string; id: string };

/** The most headings the rail and its outline take from a page. */
export const OUTLINE_MAX = 500;

const INDENT = 14; // px per level, as the tree's

/**
 * The headings of a rendered page, in order. The html is read into an inert document, so nothing in it runs or
 * loads. A heading without an id cannot be scrolled to and is left out.
 */
export function outlineOf(html: string): OutlineItem[] {
  if (!html) return [];
  const parsed = new DOMParser().parseFromString(html, "text/html");
  const out: OutlineItem[] = [];
  for (const h of Array.from(parsed.querySelectorAll<HTMLElement>("h1, h2, h3, h4, h5, h6"))) {
    const id = h.id;
    const text = (h.textContent ?? "").trim();
    if (id && text) out.push({ level: Number(h.tagName.slice(1)), text, id });
  }
  return out;
}

/**
 * The outline as a list of tree rows (`.zen-nav-row`), indented 14px a level from the page's highest level. The
 * first row is the tab stop. `current` is marked aria-current="location"; a click on a row calls `onPick(id)`.
 * Text is written with textContent only.
 */
export function outlineRows(items: OutlineItem[], o: { current?: string; onPick(id: string): void; label?: string }): HTMLUListElement {
  const min = items.length ? Math.min(...items.map((i) => i.level)) : 1;
  const ul = el("ul", "zen-nav-list");
  ul.setAttribute("aria-label", o.label ?? "Outline");
  items.forEach((it, i) => {
    const li = el("li", "zen-nav-item");
    li.dataset.id = it.id;
    if (o.current && o.current === it.id) li.setAttribute("aria-current", "location");
    const row = el("button", "zen-nav-row zen-single-row");
    row.type = "button";
    row.title = it.text;
    row.dataset.id = it.id;
    row.tabIndex = i === 0 ? 0 : -1;
    row.style.paddingLeft = `calc(var(--space-2) + ${(it.level - min) * INDENT}px)`;
    row.append(el("span", "zen-nav-label", it.text));
    row.addEventListener("click", () => o.onPick(it.id));
    li.append(row);
    ul.append(li);
  });
  return ul;
}
