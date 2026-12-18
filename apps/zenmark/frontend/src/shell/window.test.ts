// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { createFakeApi, sampleWorkspace, ZENMARK_BUILD, type FakeApi } from "../api/fake";
import { createShell, windowKind, type Shell } from "./shell";
import { editorFeature } from "@zenmd/kit";
import type { Ctx, Feature, Slots } from "@zenmd/kit";

let root: HTMLElement;
let shell: Shell | undefined;
let log: string[];

function recorder(id: Feature["id"]): Feature {
  return {
    id,
    mount(slots: Slots, ctx: Ctx) {
      log.push(`mount ${id} ${ctx.store.get().path}`);
      const mark = document.createElement("p");
      mark.dataset.feature = id;
      (id === "nav" ? slots.nav : slots.main).append(mark);
      const action = document.createElement("button");
      action.textContent = `${id} action`;
      slots.actions.append(action);
      return () => { log.push(`unmount ${id}`); mark.remove(); action.remove(); };
    },
  };
}
const features = () => [recorder("nav"), recorder("reader"), recorder("editor")];
const EDITOR = "?window=editor&path=guides%2Finstall.md";

function boot(api: FakeApi, search = EDITOR, feats: Feature[] = features()): Shell {
  shell = createShell(root, { api, features: feats, search });
  return shell;
}
const withWorkspace = () => createFakeApi({ startup: { workspace: sampleWorkspace(), page: "README.md", mode: "read" } });
const tick = () => new Promise((r) => setTimeout(r, 0));
const key = (k: string) =>
  document.dispatchEvent(new KeyboardEvent("keydown", { key: k, metaKey: true, bubbles: true, cancelable: true }));

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  root = document.createElement("div");
  document.body.append(root);
  log = [];
});
afterEach(() => {
  shell?.destroy();
  shell = undefined;
  root.remove();
});

test("windowKind reads ?window=editor&path=", () => {
  expect(windowKind("")).toEqual({ kind: "main" });
  expect(windowKind("?")).toEqual({ kind: "main" });
  expect(windowKind("?window=main")).toEqual({ kind: "main" });
  expect(windowKind("?window=editor&path=README.md")).toEqual({ kind: "editor", path: "README.md" });
  expect(windowKind("?path=docs%2Fa%20b.md&window=editor")).toEqual({ kind: "editor", path: "docs/a b.md" });
  expect(windowKind("window=editor&path=a+b.md")).toEqual({ kind: "editor", path: "a b.md" });
  expect(windowKind("?window=editor")).toEqual({ kind: "main" }); // nothing to edit
  expect(windowKind("?window=editor&path=")).toEqual({ kind: "main" });
  expect(windowKind("?window=other&path=a.md")).toEqual({ kind: "main" });
});

test("an editor window mounts only the editor, under a header with the page title", async () => {
  const s = boot(withWorkspace());
  await s.start();
  expect(log).toEqual(["mount editor guides/install.md"]);
  expect(s.store.get()).toMatchObject({ path: "guides/install.md", mode: "edit" });
  expect(root.querySelector("nav")).toBeNull();
  expect(root.querySelector(".zen-breadcrumb")).toBeNull();
  expect(Array.from(root.querySelectorAll("button")).map((b) => b.textContent)).toEqual(["", "editor action"]); // the Agent button (an icon), then the editor's
  const header = root.querySelector("header")!;
  expect(header.querySelector(".zen-editor-window-title")?.textContent).toBe("Install");
  expect(header.querySelector(".zen-actions")?.textContent).toBe("editor action");
  expect(root.querySelector('main [data-feature="editor"]')).not.toBeNull();
  expect(document.title).toBe("Install — Edit — Zenmark");
});

test("the title is plain text; unknown pages fall back to the file name", async () => {
  const ws = sampleWorkspace();
  ws.tree[0].title = '<img src=x onerror="window.pwned=1">';
  const api = createFakeApi({ startup: { workspace: ws, page: "", mode: "read" } });
  let s = boot(api, "?window=editor&path=README.md");
  await s.start();
  expect(root.querySelector("img")).toBeNull();
  expect(root.querySelector(".zen-editor-window-title")?.textContent).toBe(ws.tree[0].title);
  s.destroy();

  s = boot(api, "?window=editor&path=notes%2Fnew-page.md");
  await s.start();
  expect(root.querySelector(".zen-editor-window-title")?.textContent).toBe("new-page.md");
});

test("workspace:changed renames, workspace:opened and navigation keys are ignored", async () => {
  const api = withWorkspace();
  const s = boot(api);
  await s.start();
  const ws = sampleWorkspace();
  ws.tree[1].children[0].title = "Installing";
  api.emit("workspace:changed", ws);
  expect(root.querySelector(".zen-editor-window-title")?.textContent).toBe("Installing");
  expect(document.title).toBe("Installing — Edit — Zenmark");

  api.emit("workspace:opened", { workspace: { ...sampleWorkspace(), name: "other" }, page: "README.md", mode: "read" });
  expect(s.store.get().path).toBe("guides/install.md");
  expect(log).toEqual(["mount editor guides/install.md"]);

  key("o");
  key("[");
  key("\\");
  await tick();
  expect(api.callsTo("pickFolder")).toHaveLength(0);
  expect(s.store.get().path).toBe("guides/install.md");
});

test("an editor window without a folder shows the error view", async () => {
  const s = boot(createFakeApi());
  await s.start();
  expect(root.querySelector('[role="alert"]')?.textContent).toContain("No folder is open");
  expect(log).toEqual([]);
});

const GLOBAL = "?window=editor&path=zen%3Aconfig%2Fglobal";

test("the global config opens in an editor window without a folder", async () => {
  const s = boot(createFakeApi(), GLOBAL);
  await s.start();
  expect(root.querySelector('[role="alert"]')).toBeNull();
  expect(log).toEqual(["mount editor zen:config/global"]);
  expect(root.querySelector(".zen-editor-window-title")?.textContent).toMatch(/^config\.yml/);
  expect(s.store.get().workspace).toBeNull();
  expect(s.store.get().path).toBe("zen:config/global");
});

test("the global config opens although the launch folder failed", async () => {
  const s = boot(createFakeApi({ startup: { workspace: null, page: "", mode: "read", error: "could not open" } as never }), GLOBAL);
  await s.start();
  expect(root.querySelector('[role="alert"]')).toBeNull();
  expect(log).toEqual(["mount editor zen:config/global"]);
});

test("the workspace config without a folder still shows the error view", async () => {
  const s = boot(createFakeApi(), "?window=editor&path=zen%3Aconfig%2Fworkspace");
  await s.start();
  expect(root.querySelector('[role="alert"]')?.textContent).toContain("No folder is open");
});

test("opening a folder later does not replace the global config window", async () => {
  const api = createFakeApi();
  const s = boot(api, GLOBAL);
  await s.start();
  api.emit("workspace:changed", sampleWorkspace());
  api.emit("workspace:opened", { workspace: sampleWorkspace(), page: "README.md", mode: "read" } as never);
  await tick();
  expect(s.store.get().workspace).toBeNull();
  expect(root.querySelector(".zen-editor-window-title")?.textContent).toMatch(/^config\.yml/);
  expect(log).toEqual(["mount editor zen:config/global"]);
});

test("destroy unmounts the editor", async () => {
  const s = boot(withWorkspace());
  await s.start();
  s.destroy();
  shell = undefined;
  expect(log).toEqual(["mount editor guides/install.md", "unmount editor"]);
  expect(root.childElementCount).toBe(0);
});

test("the main window ignores the editor feature and startup mode", async () => {
  const api = createFakeApi({ startup: { workspace: sampleWorkspace(), page: "README.md", mode: "edit" } });
  const s = boot(api, "");
  await s.start();
  expect(log).toEqual(["mount nav README.md", "mount reader README.md"]);
  expect(s.store.get().mode).toBe("read");
});

// ---- ⌘W (app/menu): the window closes through the same guard as its close button

function closeRequests(): { count: () => number; off: () => void } {
  let n = 0;
  const on = () => { n++; };
  window.addEventListener("zen:close-window", on);
  return { count: () => n, off: () => window.removeEventListener("zen:close-window", on) };
}

test("⌘W asks before closing a dirty editor: it requests a close, the editor's guard decides", async () => {
  const s = boot(withWorkspace());
  await s.start();
  const closes = closeRequests();
  const e = new KeyboardEvent("keydown", { key: "w", metaKey: true, bubbles: true, cancelable: true });
  document.dispatchEvent(e);
  expect(closes.count()).toBe(1);
  expect(e.defaultPrevented).toBe(true);
  closes.off();
});

test("⌘W also closes the main window; other W combos do not", async () => {
  const s = boot(withWorkspace(), "");
  await s.start();
  const closes = closeRequests();
  key("w");
  expect(closes.count()).toBe(1);
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "w", metaKey: true, shiftKey: true, bubbles: true }));
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "w", bubbles: true }));
  expect(closes.count()).toBe(1);
  closes.off();
});

test("⌘R does nothing in production builds (the key is swallowed) and in dev is left alone", async () => {
  const s = boot(withWorkspace(), "");
  await s.start();
  const press = () => {
    const e = new KeyboardEvent("keydown", { key: "r", metaKey: true, bubbles: true, cancelable: true });
    document.dispatchEvent(e);
    return e.defaultPrevented;
  };
  expect(press()).toBe(false);
  vi.stubEnv("PROD", true);
  try {
    expect(press()).toBe(true);
  } finally {
    vi.unstubAllEnvs();
  }
});

// ---- the Agent panel in an editor window (ui/selection-menu, phase 2e review fix)

const agentButton = () => root.querySelector<HTMLButtonElement>('.zen-actions button[data-action="agent"]');
const panelEl = () => root.querySelector<HTMLElement>('aside[aria-label="Agent"]');
const allowed = [{ id: "claude", command: "claude -p", found: true, default: true, allowed: true, preset: true, kind: "preset" as const }];

test("an editor window has the Agent panel and its button when the build has agents, and neither without", async () => {
  const s = boot(withWorkspace());
  await s.start();
  const b = agentButton()!;
  expect(b).not.toBeNull();
  expect(b.getAttribute("aria-expanded")).toBe("false");
  expect(b.title).toBe("Agent Panel (⌥⌘A)");
  expect(b.parentElement!.lastElementChild!.textContent).toBe("editor action"); // the editor's own button stays last
  expect(panelEl()).toBeNull();
  b.click();
  expect(panelEl()).not.toBeNull();
  expect(b.getAttribute("aria-expanded")).toBe("true");
  expect(panelEl()!.parentElement!.classList.contains("zen-sidepanel-host")).toBe(true);
  b.click();
  expect(panelEl()).toBeNull();
  expect(b.getAttribute("aria-expanded")).toBe("false");
  s.destroy();
  shell = undefined;

  const bare = createFakeApi({ startup: { workspace: sampleWorkspace(), page: "README.md", mode: "read" }, build: { features: ZENMARK_BUILD.features.filter((f) => f !== "agents") } });
  const s2 = boot(bare);
  await s2.start();
  expect(agentButton()).toBeNull();
  expect(root.querySelector(".zen-sidepanel-host")).toBeNull();
  api_emit_menu(bare);
  expect(panelEl()).toBeNull();
});
function api_emit_menu(api: FakeApi) { api.emit("menu:agent-panel", undefined); }

test("View › Agent Panel opens and closes it in the editor window in front, and the chip shows the page being edited", async () => {
  const api = withWorkspace();
  const s = boot(api);
  await s.start();
  api.emit("menu:agent-panel", undefined);
  expect(panelEl()).not.toBeNull();
  await tick();
  await tick();
  expect(panelEl()!.querySelector(".zen-chat-chip")!.textContent).toContain("Page: Install");
  api.emit("menu:agent-panel", undefined);
  expect(panelEl()).toBeNull();
});

test("Fix… in an editor window opens the panel, shows the answer, and Replace puts it in the editor as one step", async () => {
  const api = createFakeApi({
    startup: { workspace: sampleWorkspace(), page: "README.md", mode: "read" },
    agents: allowed,
    agentAnswer: (action) => (action === "edit" ? "# Install\n\nEdited.\n" : "FIXED"),
  });
  const s = boot(api, EDITOR, [editorFeature]);
  await s.start();
  await new Promise((r) => setTimeout(r, 30));
  const ta = root.querySelector<HTMLTextAreaElement>("textarea")!;
  expect(ta).not.toBeNull();
  const original = ta.value;
  const at = original.indexOf("single application");
  ta.setSelectionRange(at, at + "single application".length);
  const choose = async (label: string) => {
    ta.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }));
    await new Promise((r) => setTimeout(r, 5));
    Array.from(document.querySelectorAll<HTMLElement>("[role=menuitem]")).find((i) => i.textContent === label)!.click();
  };
  await choose("Fix…");
  expect(panelEl()).not.toBeNull(); // the request opened it
  await new Promise((r) => setTimeout(r, 200));
  expect(panelEl()!.querySelector(".zen-agent-answer")!.textContent).toBe("FIXED");
  panelEl()!.querySelector<HTMLButtonElement>('button[data-action="replace"]')!.click();
  expect(ta.value).toBe(original.replace("single application", "FIXED"));

  // The box's Edit mode works against this window's textarea: widened to the whole page.
  const edit = panelEl()!.querySelector<HTMLInputElement>('input[type="radio"][value="edit"]')!;
  ta.setSelectionRange(0, 0);
  ta.dispatchEvent(new Event("select"));
  expect(edit.disabled).toBe(false);
  edit.click();
  const chip = panelEl()!.querySelector<HTMLButtonElement>("button.zen-chat-chip")!;
  for (let i = 0; i < 3 && !chip.textContent!.startsWith("Page:"); i++) chip.click();
  expect(chip.textContent).toMatch(/^Page:/);
  const box = panelEl()!.querySelector<HTMLTextAreaElement>("textarea")!;
  box.value = "rewrite it";
  box.dispatchEvent(new Event("input", { bubbles: true }));
  box.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true, cancelable: true }));
  await new Promise((r) => setTimeout(r, 400));
  const replace = Array.from(panelEl()!.querySelectorAll<HTMLButtonElement>('button[data-action="replace"]'))[1];
  expect(replace.textContent).toMatch(/^Replace Page \(\d+ lines? changed\)$/);
  replace.click();
  expect(ta.value).toBe("# Install\n\nEdited.\n");
});

// ---- ui/editor-panels: quiet defaults, one order of buttons

test("editor window opens with the Agent panel closed", async () => {
  localStorage.setItem("zen.agent.open", "1");
  sessionStorage.setItem("zen.agent.open", "1");
  const s = boot(withWorkspace(), EDITOR, [editorFeature]);
  await s.start();
  expect(panelEl()).toBeNull();
  expect(agentButton()!.getAttribute("aria-expanded")).toBe("false");
  expect(root.querySelector<HTMLElement>(".zen-inspector")!.hidden).toBe(true);
});

test("editor header order is dot, Split, Agent, Inspector, Done", async () => {
  const s = boot(withWorkspace(), EDITOR, [editorFeature]);
  await s.start();
  await tick();
  const order = Array.from(root.querySelectorAll(".zen-actions > *")).map((n) =>
    n.classList.contains("zen-editor-dot") ? "dot" : n.textContent === "Split" ? "Split" : (n as HTMLElement).dataset.action === "agent" ? "Agent" : n.classList.contains("zen-inspector-toggle") ? "Inspector" : n.textContent === "Done" ? "Done" : "?");
  expect(order).toEqual(["dot", "Split", "Agent", "Inspector", "Done"]);
});

test("inspector is inside the editor frame, agent panel beside it", async () => {
  const s = boot(withWorkspace(), EDITOR, [editorFeature]);
  await s.start();
  await tick();
  agentButton()!.click();
  root.querySelector<HTMLButtonElement>(".zen-inspector-toggle")!.click();
  const frame = root.querySelector(".zen-editor-window")!;
  const inspector = root.querySelector(".zen-inspector")!;
  expect(frame.contains(inspector)).toBe(true);
  expect(frame.contains(panelEl())).toBe(false);
  expect(panelEl()!.parentElement).toBe(root.querySelector(".zen-sidepanel-host"));
  expect(root.querySelectorAll(".zen-inspector").length).toBe(1);
});
