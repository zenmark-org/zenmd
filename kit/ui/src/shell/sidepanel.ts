// The side panel (ui/selection-menu, phase 2b): a column of the window beside the page, on the side away from the sidebar.
// A header (the title, the buttons the caller gives, ×), a body for the caller's content, and a resize edge on its inner
// side. It knows nothing of what is in it, so any later panel (an outline, notes) is this component with its own body.
//
// Layout.setSidePanel puts it in the frame and tells it how much room there is (fit). It is not in the view group of
// Settings, Export and the Inspector, and at most one is in the frame at a time.
import "../panel/panel.css";
import "./sidepanel.css";
import { button, el } from "./dom";

export const SIDEPANEL_DEFAULT = 360;
export const SIDEPANEL_MIN = 280;
export const SIDEPANEL_MAX = 560;
/** The page never gets narrower than this beside a side panel. */
export const SIDEPANEL_PAGE_MIN = 480;
const KEY_STEP = 16;

/** The localStorage key of a panel's remembered width: per id, kept per machine like the sidebar's. */
export const sidePanelKey = (id: string): string => `zen.sidepanel.${id}.width`;

export type SidePanelOptions = {
  /** The panel's id; the width is remembered under it. */
  id: string;
  /** The title in the header, and the accessible name of the panel. */
  title: string;
  /** Buttons of the header, before the ×. */
  headerButtons?: HTMLButtonElement[];
  /** The ×, and Esc inside the panel. */
  onClose(): void;
  /** Another side panel took the place: the panel is out of the frame without having been closed. */
  onReplaced?(): void;
};

export type SidePanel = {
  id: string;
  el: HTMLElement;
  body: HTMLElement;
  /** The width the user chose, 280–560. */
  width(): number;
  /** Clamps to 280–560, applies and remembers the width. */
  setWidth(px: number): void;
  /** The room for the page and the panel together; the panel gets narrower first so the page keeps 480 px, and below 280 it replaces the page. */
  fit(space: number): void;
  /** The width as shown, after fit. */
  shownWidth(): number;
  /** Whether the window is too narrow for both: the panel takes the place of the page until it is closed. */
  replacesPage(): boolean;
  /** Layout calls it when another panel takes the place. */
  replaced(): void;
  destroy(): void;
};

const clamp = (px: number) => Math.min(SIDEPANEL_MAX, Math.max(SIDEPANEL_MIN, Math.round(px)));

function stored(id: string): number {
  try {
    const n = Number.parseFloat(localStorage.getItem(sidePanelKey(id)) ?? "");
    return Number.isFinite(n) ? clamp(n) : SIDEPANEL_DEFAULT;
  } catch {
    return SIDEPANEL_DEFAULT; // storage unavailable
  }
}

export function createSidePanel(doc: Document, o: SidePanelOptions): SidePanel {
  const win = (doc.defaultView ?? window) as Window & typeof globalThis;
  const root = el("aside", "zen-sidepanel");
  root.setAttribute("aria-label", o.title);
  root.dataset.panel = o.id;

  const edge = el("div", "zen-sidepanel-edge");
  edge.setAttribute("role", "separator");
  edge.setAttribute("aria-orientation", "vertical");
  edge.setAttribute("aria-label", `Resize ${o.title}`);
  edge.setAttribute("aria-valuemin", String(SIDEPANEL_MIN));
  edge.setAttribute("aria-valuemax", String(SIDEPANEL_MAX));
  edge.tabIndex = 0;

  // The header is the bottom panel's: the same bar, tools and close button.
  const head = el("div", "zen-panel-head zen-sidepanel-head");
  const title = el("span", "zen-sidepanel-title", o.title);
  const tools = el("div", "zen-panel-tools");
  tools.append(...(o.headerButtons ?? []));
  const close = button(`Close ${o.title}`, () => o.onClose(), { className: "zen-panel-close ghost", text: "✕", title: `Close ${o.title} (Esc)` });
  tools.append(close);
  head.append(title, tools);
  const body = el("div", "zen-sidepanel-body");
  root.append(edge, head, body);

  let width = stored(o.id);
  let space: number | null = null;
  let replacing = false;
  let shown = width;
  let dragging = false;

  const paint = () => {
    if (space === null) {
      shown = width;
      replacing = false;
    } else {
      const room = space - SIDEPANEL_PAGE_MIN;
      replacing = room < SIDEPANEL_MIN;
      shown = replacing ? width : clamp(Math.min(width, room));
    }
    root.style.setProperty("--sidepanel-width", `${shown}px`);
    root.classList.toggle("is-replacing", replacing);
    edge.setAttribute("aria-valuenow", String(shown));
  };

  /** Which side of the window the panel is on: away from the sidebar. */
  const onRight = () => (root.closest<HTMLElement>(".zen-frame")?.dataset.navSide ?? "left") !== "right";

  const remember = () => {
    try {
      localStorage.setItem(sidePanelKey(o.id), String(width));
    } catch {
      // not remembered; the width still applies for this session
    }
  };
  const setWidth = (px: number) => {
    width = clamp(px);
    paint();
    remember();
  };

  const onMove = (e: MouseEvent) => {
    if (!dragging) return;
    const box = root.getBoundingClientRect();
    width = clamp(onRight() ? box.right - e.clientX : e.clientX - box.left);
    paint();
  };
  const onUp = () => {
    if (!dragging) return;
    dragging = false;
    root.closest(".zen-frame")?.classList.remove("is-resizing");
    remember();
  };
  edge.addEventListener("mousedown", (e) => {
    if (e.button !== 0) return;
    e.preventDefault(); // no text selection while dragging
    dragging = true;
    root.closest(".zen-frame")?.classList.add("is-resizing");
  });
  edge.addEventListener("keydown", (e) => {
    const widen = onRight() ? "ArrowLeft" : "ArrowRight";
    const narrow = onRight() ? "ArrowRight" : "ArrowLeft";
    const to = e.key === widen ? width + KEY_STEP : e.key === narrow ? width - KEY_STEP : e.key === "Home" ? SIDEPANEL_MIN : e.key === "End" ? SIDEPANEL_MAX : undefined;
    if (to === undefined) return;
    e.preventDefault();
    setWidth(to);
  });
  win.addEventListener("mousemove", onMove);
  win.addEventListener("mouseup", onUp);

  root.addEventListener("keydown", (e) => {
    if (e.key !== "Escape" || e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return;
    e.preventDefault();
    e.stopPropagation();
    o.onClose();
  });

  paint();
  return {
    id: o.id,
    el: root,
    body,
    width: () => width,
    setWidth,
    fit(room) {
      space = room;
      paint();
    },
    shownWidth: () => shown,
    replacesPage: () => replacing,
    replaced: () => o.onReplaced?.(),
    destroy() {
      win.removeEventListener("mousemove", onMove);
      win.removeEventListener("mouseup", onUp);
      dragging = false;
      root.remove();
    },
  };
}
