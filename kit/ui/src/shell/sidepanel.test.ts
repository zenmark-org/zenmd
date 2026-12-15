// @vitest-environment happy-dom
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { beforeEach, expect, test, vi } from "vitest";
import { createSidePanel, SIDEPANEL_DEFAULT, SIDEPANEL_MAX, SIDEPANEL_MIN, SIDEPANEL_PAGE_MIN, sidePanelKey, type SidePanel } from "./sidepanel";

beforeEach(() => { localStorage.clear(); document.body.replaceChildren(); });

const make = (o: Partial<Parameters<typeof createSidePanel>[1]> = {}): SidePanel => {
  const p = createSidePanel(document, { id: "agent", title: "Agent", onClose: () => {}, ...o });
  document.body.append(p.el);
  return p;
};
const edge = (p: SidePanel) => p.el.querySelector<HTMLElement>('[role="separator"]')!;
const key = (target: HTMLElement, k: string) => target.dispatchEvent(new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true }));

// ---- behaviours 38, 42 (Tests row 25)

test("it is an aside named by its title, with a header (title, extra buttons, ×) and a body", () => {
  const clear = document.createElement("button");
  clear.textContent = "Clear";
  const p = make({ headerButtons: [clear] });
  expect(p.el.tagName).toBe("ASIDE");
  expect(p.el.getAttribute("aria-label")).toBe("Agent");
  const head = p.el.querySelector(".zen-panel-head")!;
  expect(head.querySelector(".zen-sidepanel-title")!.textContent).toBe("Agent");
  const labels = Array.from(head.querySelectorAll("button")).map((b) => b.getAttribute("aria-label") ?? b.textContent);
  expect(labels).toEqual(["Clear", "Close Agent"]); // the extra buttons come before the ×
  expect(p.el.contains(p.body)).toBe(true);
  expect(head.contains(p.body)).toBe(false);
});

test("nothing in it is about agents", () => {
  const src = readFileSync(resolve(__dirname, "sidepanel.ts"), "utf8") + readFileSync(resolve(__dirname, "sidepanel.css"), "utf8");
  expect(src.toLowerCase()).not.toContain("agent");
});

test("the width is 360 by default, between 280 and 560, and the edge reports it", () => {
  expect([SIDEPANEL_DEFAULT, SIDEPANEL_MIN, SIDEPANEL_MAX, SIDEPANEL_PAGE_MIN]).toEqual([360, 280, 560, 400]);
  const p = make();
  expect(p.width()).toBe(360);
  p.setWidth(100);
  expect(p.width()).toBe(280);
  p.setWidth(9000);
  expect(p.width()).toBe(560);
  p.setWidth(400.4);
  expect(p.width()).toBe(400);
  expect(p.el.style.getPropertyValue("--sidepanel-width")).toBe("400px");
  const e = edge(p);
  expect(e.getAttribute("aria-valuenow")).toBe("400");
  expect(e.getAttribute("aria-valuemin")).toBe("280");
  expect(e.getAttribute("aria-valuemax")).toBe("560");
  expect(e.getAttribute("aria-orientation")).toBe("vertical");
  expect(e.getAttribute("aria-label")).toBe("Resize Agent");
  expect(e.tabIndex).toBe(0);
});

test("the width is remembered per id, like the sidebar's", () => {
  make().setWidth(420);
  expect(localStorage.getItem(sidePanelKey("agent"))).toBe("420");
  expect(make().width()).toBe(420);
  const other = createSidePanel(document, { id: "outline", title: "Outline", onClose: () => {} });
  expect(other.width()).toBe(360);
  localStorage.setItem(sidePanelKey("bad"), "wide");
  expect(createSidePanel(document, { id: "bad", title: "Bad", onClose: () => {} }).width()).toBe(360);
  localStorage.setItem(sidePanelKey("big"), "5000");
  expect(createSidePanel(document, { id: "big", title: "Big", onClose: () => {} }).width()).toBe(560);
});

test("the edge moves with the arrow keys, Home and End; with the sidebar on the right the arrows are mirrored", () => {
  const frame = document.createElement("div");
  frame.className = "zen-frame";
  document.body.append(frame);
  const p = createSidePanel(document, { id: "agent", title: "Agent", onClose: () => {} });
  frame.append(p.el);
  key(edge(p), "ArrowLeft"); // the panel is on the right: its edge is on its left, so ← widens
  expect(p.width()).toBe(376);
  key(edge(p), "ArrowRight");
  key(edge(p), "ArrowRight");
  expect(p.width()).toBe(344);
  key(edge(p), "Home");
  expect(p.width()).toBe(280);
  key(edge(p), "End");
  expect(p.width()).toBe(560);
  frame.dataset.navSide = "right"; // the panel is on the left now
  key(edge(p), "ArrowLeft");
  expect(p.width()).toBe(544);
  key(edge(p), "ArrowRight");
  key(edge(p), "ArrowRight");
  expect(p.width()).toBe(560);
  const other = new KeyboardEvent("keydown", { key: "ArrowUp", bubbles: true, cancelable: true });
  edge(p).dispatchEvent(other);
  expect(other.defaultPrevented).toBe(false);
});

test("dragging the edge sets the width from the pointer and remembers it", () => {
  const p = make();
  p.el.getBoundingClientRect = () => ({ left: 640, right: 1000, top: 0, bottom: 0, width: 360, height: 0, x: 640, y: 0, toJSON() {} });
  edge(p).dispatchEvent(new MouseEvent("mousedown", { button: 0, bubbles: true, cancelable: true }));
  window.dispatchEvent(new MouseEvent("mousemove", { clientX: 560 }));
  expect(p.width()).toBe(440); // the panel is on the right: its width is the distance to the right edge
  window.dispatchEvent(new MouseEvent("mouseup"));
  expect(localStorage.getItem(sidePanelKey("agent"))).toBe("440");
  window.dispatchEvent(new MouseEvent("mousemove", { clientX: 300 }));
  expect(p.width()).toBe(440); // the drag is over
});

test("the page keeps 400 px: the panel gets narrower first, and below 280 it replaces the page", () => {
  const p = make();
  p.fit(1200);
  expect(p.shownWidth()).toBe(360);
  expect(p.replacesPage()).toBe(false);
  p.fit(900); // 900 - 400 = 500 left for the panel
  expect(p.shownWidth()).toBe(360);
  p.fit(720);
  expect(p.shownWidth()).toBe(320);
  expect(p.el.style.getPropertyValue("--sidepanel-width")).toBe("320px");
  expect(p.width()).toBe(360); // what the user chose is kept
  p.fit(680);
  expect(p.shownWidth()).toBe(280);
  expect(p.replacesPage()).toBe(false);
  p.fit(600); // 200 would be left: not beside the page
  expect(p.replacesPage()).toBe(true);
  expect(p.el.classList.contains("is-replacing")).toBe(true);
  p.fit(1200);
  expect(p.replacesPage()).toBe(false);
  expect(p.el.classList.contains("is-replacing")).toBe(false);
  expect(p.shownWidth()).toBe(360);
});

test("the edge cannot make the page narrower than 400 px", () => {
  const p = make();
  p.fit(720);
  key(edge(p), "End");
  expect(p.shownWidth()).toBe(320);
  expect(p.width()).toBe(560); // asked for, shown as far as it fits
});

// ---- behaviour 40: the × and Esc

test("× and Esc inside the panel call onClose, nothing else does", () => {
  const onClose = vi.fn();
  const p = make({ onClose });
  p.el.querySelector<HTMLButtonElement>(".zen-panel-close")!.click();
  expect(onClose).toHaveBeenCalledTimes(1);
  const inner = document.createElement("button");
  p.body.append(inner);
  key(inner, "Escape");
  expect(onClose).toHaveBeenCalledTimes(2);
  key(inner, "a");
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })); // outside the panel
  expect(onClose).toHaveBeenCalledTimes(2);
  const used = new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true });
  used.preventDefault(); // something inside (a dialog, a menu) took it
  inner.dispatchEvent(used);
  expect(onClose).toHaveBeenCalledTimes(2);
});

test("destroy takes the panel out and stops the drag", () => {
  const p = make();
  edge(p).dispatchEvent(new MouseEvent("mousedown", { button: 0, bubbles: true, cancelable: true }));
  p.destroy();
  expect(p.el.isConnected).toBe(false);
  window.dispatchEvent(new MouseEvent("mousemove", { clientX: 10 }));
  expect(localStorage.getItem(sidePanelKey("agent"))).toBeNull();
});

// A window without a layout (the editor window): a row with the content and the panel.
test("createSidePanelHost puts a panel beside the content, follows aria-expanded and notices, and gives the page its room", async () => {
  const { createSidePanelHost } = await import("./sidepanel");
  const content = document.createElement("div");
  const host = createSidePanelHost(document, content);
  document.body.append(host.el);
  const btn = document.createElement("button");
  host.addButton("p", btn);
  expect(btn.getAttribute("aria-expanded")).toBe("false");
  const panel = createSidePanel(document, { id: "p", title: "P", onClose: () => host.setSidePanel(null) });
  host.setSidePanel(panel);
  expect(host.el.lastElementChild).toBe(panel.el);
  expect(host.el.firstElementChild).toBe(content);
  expect(btn.getAttribute("aria-expanded")).toBe("true");
  host.setNotice("p", "Answer ready");
  expect(btn.querySelector(".zen-notice-dot")).not.toBeNull();
  expect(btn.getAttribute("aria-description")).toBe("Answer ready");
  host.setNotice("p", null);
  expect(btn.querySelector(".zen-notice-dot")).toBeNull();
  host.setSidePanel(null);
  expect(panel.el.isConnected).toBe(false);
  expect(btn.getAttribute("aria-expanded")).toBe("false");
  expect(content.hidden).toBe(false);
  host.destroy();
});
