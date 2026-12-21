// The heading rail (ui/heading-rail): with the sidebar closed, a thin rail at the window's edge shows the page's
// headings as short lines. Hover a line for its heading, rest on the rail for the whole outline, click to jump.
// This file draws the rail, the label and the outline; the nav feature (nav/index.ts) says when and for which page.
import { button, el } from "../shell/dom";
import { OUTLINE_MAX, outlineRows, type OutlineItem } from "./outline";
import "../shell/single.css";
import "./rail.css";

export const RAIL_WIDTH = 24;
export const RAIL_KEY = "zen.nav.rail";
/** Fired on the document by the frame when the sidebar shows or hides (CustomEvent<{ visible: boolean }>). */
export const SIDEBAR_STATE = "zen:sidebar-state";
/** Fired on the document by setRailEnabled (CustomEvent<boolean>). */
export const RAIL_ENABLED = "zen:rail-enabled";

const DWELL_MS = 400;
const LEAVE_MS = 300;
const LABEL_CHARS = 40;
const HEAD_MIN = 16;
const HEAD_STEP = 4;
const FLOOR = 6;

/** Whether the rail shows when the sidebar is closed (Settings › Appearance › Navigation); on by default, kept on this Mac. */
export function railEnabled(): boolean {
  try { return localStorage.getItem(RAIL_KEY) !== "off"; } catch { return true; }
}
export function setRailEnabled(on: boolean): void {
  try {
    if (on) localStorage.removeItem(RAIL_KEY);
    else localStorage.setItem(RAIL_KEY, "off");
  } catch { /* not remembered; it still applies for this session */ }
  document.dispatchEvent(new CustomEvent(RAIL_ENABLED, { detail: on }));
}

/** The length of a line in px: 16 for the page's highest level, 4 less for each level below, never under 6. */
export function lineLength(level: number, min: number): number {
  return Math.max(FLOOR, HEAD_MIN - HEAD_STEP * Math.max(0, level - min));
}

/**
 * Which levels and row height fit in `height` px: rows of 10px; else of 6px; else the deepest levels are left out
 * until they fit or only the page's highest level is left; then the rail scrolls. An unmeasured height (0) fits all.
 */
export function railLayout(items: OutlineItem[], height: number): { rowHeight: 10 | 6; maxLevel: number; scrolls: boolean } {
  if (!items.length) return { rowHeight: 10, maxLevel: 1, scrolls: false };
  const levels = Array.from(new Set(items.map((i) => i.level))).sort((a, b) => a - b);
  const deepest = levels[levels.length - 1];
  if (height <= 0 || items.length * 10 <= height) return { rowHeight: 10, maxLevel: deepest, scrolls: false };
  const count = (max: number) => items.filter((i) => i.level <= max).length;
  for (let i = levels.length - 1; i >= 0; i--) {
    if (count(levels[i]) * 6 <= height) return { rowHeight: 6, maxLevel: levels[i], scrolls: false };
  }
  return { rowHeight: 6, maxLevel: levels[0], scrolls: true };
}

export type RailHandle = {
  /** `page` names the page the headings are of: a new page (or other headings) closes the label and the outline. */
  update(s: { items: OutlineItem[]; current: string; side: "left" | "right"; page?: string }): void;
  show(on: boolean): void;
  destroy(): void;
};

const clip = (text: string) => (text.length > LABEL_CHARS ? text.slice(0, LABEL_CHARS - 1) + "…" : text);

export function mountRail(host: HTMLElement, o: { jump(id: string): void; showSidebar(): void }): RailHandle {
  const doc = host.ownerDocument;
  const root = el("nav", "zen-rail");
  root.setAttribute("aria-label", "Page outline");
  root.hidden = true;
  const labelEl = el("div", "zen-rail-label");
  labelEl.setAttribute("role", "tooltip");
  labelEl.hidden = true;
  const outlineEl = el("div", "zen-rail-outline");
  outlineEl.hidden = true;
  outlineEl.style.maxWidth = "320px";
  outlineEl.style.maxHeight = "70vh";
  host.append(root, labelEl, outlineEl);

  let items: OutlineItem[] = [];
  let current = "";
  let side: "left" | "right" = "left";
  let page: string | undefined;
  let idsKey = "";
  let layoutKey = "";
  let tabId = "";
  let hoverId = "";
  let shown = false;
  let dwell: ReturnType<typeof setTimeout> | undefined;
  let leave: ReturnType<typeof setTimeout> | undefined;
  const lineOf = new Map<string, HTMLButtonElement>();

  const outlineOpen = () => !outlineEl.hidden;
  const labelOpen = () => !labelEl.hidden;
  const lineList = () => Array.from(lineOf.values());

  /** The line that stands for the current heading: itself, or the nearest shown parent when it was left out. */
  function markedId(maxLevel: number): string {
    let at = items.findIndex((i) => i.id === current);
    if (at < 0) return "";
    while (at >= 0 && items[at].level > maxLevel) {
      const level = items[at].level;
      let p = at - 1;
      while (p >= 0 && items[p].level >= level) p--;
      at = p;
    }
    return at >= 0 ? items[at].id : "";
  }

  let layout = railLayout([], 0);
  function mark(): void {
    const min = items.length ? Math.min(...items.map((i) => i.level)) : 1;
    const on = markedId(layout.maxLevel);
    for (const [id, line] of Array.from(lineOf)) {
      const it = items.find((i) => i.id === id)!;
      const isCurrent = id === on;
      line.classList.toggle("is-current", isCurrent);
      if (isCurrent) line.setAttribute("aria-current", "location");
      else line.removeAttribute("aria-current");
      (line.firstElementChild as HTMLElement).style.width = `${lineLength(it.level, min) + (isCurrent ? 2 : 0)}px`;
    }
    if (!lineOf.has(tabId)) tabId = on && lineOf.has(on) ? on : lineList()[0]?.dataset.id ?? "";
    for (const [id, line] of Array.from(lineOf)) line.tabIndex = id === tabId ? 0 : -1;
  }

  function draw(): void {
    layout = railLayout(items, root.clientHeight);
    layoutKey = `${layout.rowHeight}|${layout.maxLevel}`;
    root.dataset.scrolls = String(layout.scrolls);
    lineOf.clear();
    const min = items.length ? Math.min(...items.map((i) => i.level)) : 1;
    const frag = doc.createDocumentFragment();
    for (const it of items) {
      if (it.level > layout.maxLevel) continue;
      const line = el("button", "zen-rail-line");
      line.type = "button";
      line.dataset.id = it.id;
      line.style.height = `${layout.rowHeight}px`;
      line.setAttribute("aria-label", `${it.text}, heading level ${it.level}`);
      const bar = el("span", "zen-rail-bar");
      bar.style.width = `${lineLength(it.level, min)}px`;
      line.append(bar);
      lineOf.set(it.id, line);
      frag.append(line);
    }
    root.replaceChildren(frag);
    tabId = lineOf.has(tabId) ? tabId : "";
    hoverId = lineOf.has(hoverId) ? hoverId : "";
    mark();
  }

  // ---- the label ----
  function showLabel(id: string): void {
    const line = lineOf.get(id);
    const it = items.find((i) => i.id === id);
    if (!line || !it || outlineOpen()) return;
    hoverId = id;
    for (const l of lineList()) l.classList.toggle("is-hover", l === line);
    labelEl.textContent = clip(it.text);
    labelEl.title = it.text;
    labelEl.style.top = `${root.offsetTop + line.offsetTop - root.scrollTop + line.offsetHeight / 2}px`;
    labelEl.hidden = false;
  }
  function hideLabel(): void {
    hoverId = "";
    labelEl.hidden = true;
    for (const l of lineList()) l.classList.remove("is-hover");
  }

  // ---- the outline ----
  function openOutline(focusId = "", moveFocus = false): void {
    clearTimeout(dwell);
    const hovered = focusId || hoverId;
    hideLabel();
    const ul = outlineRows(items, { current, label: "Outline", onPick: pick });
    if (hovered) ul.querySelector(`.zen-nav-row[data-id="${CSS.escape(hovered)}"]`)?.classList.add("is-hover");
    const foot = el("div", "zen-single-foot zen-rail-foot");
    foot.append(button("Show Sidebar ⌘\\", () => { closeAll(); o.showSidebar(); }, { className: "ghost zen-sidebar-btn zen-single-folder zen-rail-showsidebar" }));
    outlineEl.replaceChildren(ul, foot);
    outlineEl.hidden = false;
    if (moveFocus) {
      const rows = Array.from(ul.querySelectorAll<HTMLElement>(".zen-nav-row"));
      const row = rows.find((r) => r.dataset.id === hovered) ?? rows[0];
      for (const r of rows) r.tabIndex = r === row ? 0 : -1;
      row?.focus();
    }
  }
  function closeAll(): void {
    clearTimeout(dwell);
    clearTimeout(leave);
    hideLabel();
    outlineEl.hidden = true;
    outlineEl.replaceChildren();
  }
  function closeToRail(): void {
    const had = host.contains(doc.activeElement);
    closeAll();
    if (had) lineOf.get(tabId)?.focus();
  }
  function pick(id: string): void {
    closeAll();
    jump(id);
  }
  function jump(id: string): void {
    current = id; // the clicked heading is the current section at once
    mark();
    o.jump(id);
  }
  const scheduleClose = () => {
    clearTimeout(leave);
    leave = setTimeout(closeAll, LEAVE_MS);
  };

  // ---- pointer ----
  root.addEventListener("pointerenter", () => {
    clearTimeout(leave);
    clearTimeout(dwell);
    if (!outlineOpen()) dwell = setTimeout(() => openOutline(), DWELL_MS);
  });
  root.addEventListener("pointerleave", () => {
    clearTimeout(dwell);
    if (labelOpen() || outlineOpen()) scheduleClose();
  });
  outlineEl.addEventListener("pointerenter", () => clearTimeout(leave));
  outlineEl.addEventListener("pointerleave", () => { if (outlineOpen()) scheduleClose(); });
  root.addEventListener("click", (e) => {
    const line = (e.target as Element).closest<HTMLElement>(".zen-rail-line");
    if (line) {
      jump(line.dataset.id!);
      return;
    }
    openOutline(); // between the lines
  });
  // pointerenter does not bubble: lines get their own.
  const wireLine = (line: HTMLButtonElement) => line.addEventListener("pointerenter", () => showLabel(line.dataset.id!));
  const drawAndWire = () => { draw(); lineList().forEach(wireLine); };
  const onFocus = (e: Event) => {
    const line = (e.target as Element).closest<HTMLButtonElement>(".zen-rail-line");
    if (!line || !root.contains(line)) return;
    tabId = line.dataset.id!;
    for (const [id, l] of Array.from(lineOf)) l.tabIndex = id === tabId ? 0 : -1;
    showLabel(tabId);
  };
  root.addEventListener("focusin", onFocus);
  root.addEventListener("focus", onFocus, true);

  // ---- keyboard ----
  const focusAt = (to: number) => {
    const list = lineList();
    const next = list[Math.min(list.length - 1, Math.max(0, to))];
    next?.focus();
  };
  root.addEventListener("keydown", (e) => {
    const line = (e.target as Element).closest<HTMLButtonElement>(".zen-rail-line");
    if (!line) return;
    const list = lineList();
    const at = list.indexOf(line);
    const open = side === "left" ? "ArrowRight" : "ArrowLeft";
    const stop = () => { e.preventDefault(); e.stopPropagation(); };
    if (e.key === "ArrowDown" && e.altKey) { stop(); openOutline(line.dataset.id, true); return; }
    switch (e.key) {
      case "ArrowDown": stop(); focusAt(at + 1); break;
      case "ArrowUp": stop(); focusAt(at - 1); break;
      case "Home": stop(); focusAt(0); break;
      case "End": stop(); focusAt(list.length - 1); break;
      case "Enter": case " ": stop(); jump(line.dataset.id!); break;
      case open: stop(); openOutline(line.dataset.id, true); break;
    }
  });
  root.addEventListener("keyup", (e) => { if (e.key === " ") e.preventDefault(); }); // no second click on Space
  outlineEl.addEventListener("keydown", (e) => {
    const rows = Array.from(outlineEl.querySelectorAll<HTMLElement>(".zen-nav-row"));
    const at = rows.indexOf(doc.activeElement as HTMLElement);
    if (at < 0) return;
    const to = ({ ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: rows.length - 1 } as Record<string, number>)[e.key];
    if (to === undefined) return;
    e.preventDefault();
    const next = rows[Math.min(rows.length - 1, Math.max(0, to))];
    for (const r of rows) r.tabIndex = r === next ? 0 : -1;
    next.focus();
  });
  const onDocKey = (e: Event) => {
    if ((e as KeyboardEvent).key !== "Escape" || !(labelOpen() || outlineOpen())) return;
    closeToRail();
  };
  const onDocDown = (e: Event) => {
    if ((labelOpen() || outlineOpen()) && !host.contains(e.target as Node)) closeAll();
  };
  doc.addEventListener("keydown", onDocKey);
  doc.addEventListener("mousedown", onDocDown, true);

  const ro = typeof ResizeObserver === "function" ? new ResizeObserver(() => {
    if (!shown) return;
    const next = railLayout(items, root.clientHeight);
    if (`${next.rowHeight}|${next.maxLevel}` !== layoutKey) drawAndWire();
  }) : null;
  ro?.observe(root);

  return {
    update(s) {
      const nextItems = s.items.slice(0, OUTLINE_MAX);
      const key = nextItems.map((i) => `${i.level}:${i.id}`).join("|");
      const changedPage = s.page !== undefined && s.page !== page;
      const changedIds = key !== idsKey;
      if (changedPage || changedIds) closeAll();
      if (changedIds) root.scrollTop = 0;
      page = s.page ?? page;
      items = nextItems;
      current = s.current;
      side = s.side;
      for (const n of [root, labelEl, outlineEl]) n.dataset.side = side;
      if (changedIds) {
        idsKey = key;
        tabId = "";
        drawAndWire();
      } else {
        mark();
        if (outlineOpen()) { // the outline marks the current section too
          outlineEl.querySelectorAll("[aria-current]").forEach((n) => n.removeAttribute("aria-current"));
          outlineEl.querySelector(`.zen-nav-item[data-id="${CSS.escape(current)}"]`)?.setAttribute("aria-current", "location");
        }
      }
    },
    show(on) {
      const was = shown;
      shown = on;
      root.hidden = !on;
      if (!on) closeAll();
      else if (!was) { tabId = ""; drawAndWire(); }
    },
    destroy() {
      closeAll();
      ro?.disconnect();
      doc.removeEventListener("keydown", onDocKey);
      doc.removeEventListener("mousedown", onDocDown, true);
      root.remove();
      labelEl.remove();
      outlineEl.remove();
    },
  };
}
