// The status line of the selection menu: what an item did, or why it failed, in one quiet line at the bottom of the window
// with at most one button (Undo). The sidebar's menu has the same line under its tree (nav/index.ts). Text goes in through
// textContent only.
import { el } from "../shell/dom";

export const STATUS_MS = 6000;

type Line = { el: HTMLElement; timer: ReturnType<typeof setTimeout> };
const lines = new WeakMap<Document, Line>();

export type StatusAction = { label: string; run(): void };

/** Shows `text`; an error is an alert and stays as long as a note. A new line replaces the one that is there. */
export function showStatus(doc: Document, text: string, o: { error?: boolean; action?: StatusAction } = {}): void {
  hideStatus(doc);
  const line = el("div", o.error ? "zen-sel-status zen-sel-status-error" : "zen-sel-status");
  line.setAttribute("role", o.error ? "alert" : "status");
  line.setAttribute("aria-live", o.error ? "assertive" : "polite");
  line.append(el("span", "zen-sel-status-text", text));
  if (o.action) {
    const action = o.action;
    const b = el("button", "zen-sel-status-btn", action.label);
    b.type = "button";
    b.addEventListener("click", () => {
      hideStatus(doc);
      action.run();
    });
    line.append(b);
  }
  doc.body.append(line);
  lines.set(doc, { el: line, timer: setTimeout(() => hideStatus(doc), STATUS_MS) });
}

export function hideStatus(doc: Document): void {
  const line = lines.get(doc);
  if (!line) return;
  clearTimeout(line.timer);
  line.el.remove();
  lines.delete(doc);
}
