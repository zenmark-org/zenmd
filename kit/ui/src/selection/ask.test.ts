// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, test, vi, type Mock } from "vitest";
import { AGENT_NOT_ALLOWED, type AgentInfo, type AgentOutput, type AgentRequest, type KitHost } from "../host";
import { createLayout } from "../shell/layout";
import { icon } from "../shell/icons";
import { createSidePanel } from "../shell/sidepanel";
import type { MenuEntry } from "../nav/menu";
import type { Page } from "../host";
import { agentSession, AGENT_PANEL, createAgentPanel, MAX_AGENT_TEXT, OPEN_AGENT_SETTINGS, type AgentOrigin, type AgentSession } from "./ask";
import { selectionEntries, type SelectionActions, type SelectionContext } from "./entries";
import { mountSelectionMenu } from "./index";
import { lineStart } from "./section";

const FEATURES = ["reader", "nav", "find", "editor", "inspector", "agents"];
const AGENT: AgentInfo = { id: "claude", command: "/opt/homebrew/bin/claude -p --restricted", found: true, default: true, allowed: true, preset: true, kind: "preset" };
const LOCAL: AgentInfo = { id: "local", command: "/opt/my-agent --stdin (env: MY_AGENT_HOME)", found: true, default: false, allowed: false, preset: false, kind: "run" };

let listeners: Set<(e: AgentOutput) => void>;
let askAgent: Mock<(...a: any[]) => any>;
let cancelAgent: Mock<(...a: any[]) => any>;
let allowAgent: Mock<(...a: any[]) => any>;
let agentPrompt: Mock<(...a: any[]) => any>;
let agentList: AgentInfo[];
let nextId = 0;
let previewFn: Mock<(...a: any[]) => any> | null;
let openExternal: Mock<(...a: any[]) => any>;
let clip: string[];
let sessions: AgentSession[];
let panels: { destroy(): void }[];

function makeHost(features = FEATURES): KitHost {
  return {
    build: { features } as KitHost["build"],
    agents: async () => agentList,
    askAgent: (...a: unknown[]) => askAgent(...a),
    cancelAgent: (...a: unknown[]) => cancelAgent(...a),
    allowAgent: (...a: unknown[]) => allowAgent(...a),
    agentPrompt: (...a: unknown[]) => agentPrompt(...a),
    openEditor: vi.fn(async () => undefined),
    ...(previewFn ? { preview: (...a: unknown[]) => previewFn!(...a), openExternal: (...a: unknown[]) => openExternal(...a) } : {}),
    selectionInfo: async () => ({ misspelt: false, term: "", glossaries: [] }),
    on: (event: string, fn: (e: AgentOutput) => void) => {
      if (event !== "agent:output") return () => {};
      listeners.add(fn);
      return () => listeners.delete(fn);
    },
  } as unknown as KitHost;
}
const emit = (id: string, text: string, done = false, error = "") => listeners.forEach((fn) => fn({ id, text, done, error }));
const settle = async () => { for (let i = 0; i < 8; i++) await Promise.resolve(); };

beforeEach(() => {
  document.body.replaceChildren();
  sessionStorage.clear(); // the Inspector remembers that it was open
  localStorage.clear();
  listeners = new Set();
  agentList = [AGENT];
  nextId = 0;
  previewFn = null;
  openExternal = vi.fn(async () => undefined);
  clip = [];
  sessions = [];
  panels = [];
  askAgent = vi.fn(async () => `id${++nextId}`);
  cancelAgent = vi.fn(async () => undefined);
  allowAgent = vi.fn(async () => undefined);
  agentPrompt = vi.fn(async (r: AgentRequest) => `PROMPT for ${r.action}: ${r.text}`);
  Object.defineProperty(navigator, "clipboard", { value: { writeText: async (t: string) => { clip.push(t); } }, configurable: true });
  Object.defineProperty(window, "innerWidth", { value: 900, configurable: true });
  Object.defineProperty(window, "innerHeight", { value: 700, configurable: true });
});
afterEach(() => {
  for (const p of panels) p.destroy();
  for (const s of sessions) s.destroy();
  document.getSelection()?.removeAllRanges();
  vi.useRealTimers();
});

const req = (o: Partial<AgentRequest> = {}): AgentRequest => ({ action: "fix", title: "The Page", text: "Teh quick fox", ...o });
function editorOrigin(value: { text: string }, range = { start: 6, end: 19 }, o: Partial<AgentOrigin> = {}): AgentOrigin & { replaced: string[]; selected: string[] } {
  const replaced: string[] = [];
  const selected: string[] = [];
  return {
    select: (r) => { selected.push(`${r.start}-${r.end}`); },
    selected,
    where: "editor", path: "docs/page.md", text: value.text.slice(range.start, range.end), range,
    source: () => value.text,
    replace: (r, text) => { replaced.push(`${r.start}-${r.end}:${text}`); value.text = value.text.slice(0, r.start) + text + value.text.slice(r.end); },
    replaced, ...o,
  };
}
const readerOrigin = (o: Partial<AgentOrigin> = {}): AgentOrigin => ({ where: "reader", path: "docs/page.md", text: "Teh quick fox", openEditor: vi.fn(), ...o });
function session(host = makeHost()): AgentSession {
  const s = agentSession(document, host);
  sessions.push(s);
  return s;
}
/** What the shell does: a layout, the panel on it, and the top bar's button. */
function mountPanel(host = makeHost()) {
  const layout = createLayout();
  document.body.append(layout.el);
  layout.el.getBoundingClientRect = () => ({ left: 0, right: 1400, top: 0, bottom: 0, width: 1400, height: 0, x: 0, y: 0, toJSON() {} });
  const ap = createAgentPanel({ doc: document, host, layout });
  panels.push(ap);
  const button = layout.addTopButton({ id: "agent", label: "Agent", title: "Agent Panel (⌥⌘A)", icon: icon(document, "speech"), sidePanel: "agent", onClick: () => ap.toggle() });
  return { layout, ap, button };
}
const tab = () => document.querySelector<HTMLElement>('aside[aria-label="Agent"]')!; // the panel; it was the Inspector's tab in phase 2
/** The blocks, newest first (the column itself has the oldest at the top). */
const blocks = () => Array.from(document.querySelectorAll<HTMLElement>('aside[aria-label="Agent"] .zen-agent-block')).reverse();
const answer = () => tab().querySelector<HTMLElement>(".zen-agent-answer");
const message = () => tab().querySelector<HTMLElement>(".zen-agent-message");
const btn = (action: string) => tab().querySelector<HTMLButtonElement>(`button[data-action="${action}"]`);
const dialog = () => document.querySelector<HTMLElement>(".zen-confirm");

// ---- the menu (behaviours 4, 19, 31)

const ctx = (where: SelectionContext["where"] = "reader"): SelectionContext =>
  ({ text: "Teh", path: "docs/page.md", title: "The Page", where, ...(where === "editor" ? { range: { start: 0, end: 3 } } : {}) });
const acts = (o: Partial<SelectionActions> = {}): SelectionActions => ({
  folder: true, copy: () => {}, copyQuote: () => {}, findOnPage: () => {}, explain: vi.fn(), fix: vi.fn(), ask: vi.fn(), setUpAgent: vi.fn(), agents: [AGENT], ...o,
});
const labelsOf = (l: MenuEntry[]) => l.map((e) => (e === "separator" ? "-" : e.label));
const entryOf = (l: MenuEntry[], label: string) => l.find((e): e is Exclude<MenuEntry, "separator"> => e !== "separator" && e.label === label);

test("the Agent group comes after Find, with Explain, Fix… and Ask…", () => {
  for (const where of ["reader", "editor"] as const) {
    const list = selectionEntries(ctx(where), makeHost(), { misspelt: false, term: "", glossaries: [] }, acts());
    const labels = labelsOf(list);
    expect(labels.indexOf("Explain")).toBeGreaterThan(labels.indexOf("Find on This Page"));
    expect(labels.slice(labels.indexOf("Explain"))).toEqual(["Explain", "Fix…", "Ask…"]);
    expect(labels[labels.indexOf("Explain") - 1]).toBe("-");
  }
});

test("the items run the actions", () => {
  const a = acts();
  const list = selectionEntries(ctx(), makeHost(), null, a);
  entryOf(list, "Explain")!.run();
  entryOf(list, "Fix…")!.run();
  entryOf(list, "Ask…")!.run();
  expect([a.explain, a.fix, a.ask].map((f) => (f as ReturnType<typeof vi.fn>).mock.calls.length)).toEqual([1, 1, 1]);
});

test("with no agent set up the group has one item, Set Up an Agent…", () => {
  const a = acts({ agents: [] });
  const list = selectionEntries(ctx(), makeHost(), null, a);
  const labels = labelsOf(list);
  expect(labels).not.toContain("Explain");
  expect(labels).not.toContain("Fix…");
  expect(labels).not.toContain("Ask…");
  expect(labels.filter((l) => l === "Set Up an Agent…")).toHaveLength(1);
  entryOf(list, "Set Up an Agent…")!.run();
  expect(a.setUpAgent).toHaveBeenCalled();
});

test("until the list of agents is known the three items are there and disabled", () => {
  const list = selectionEntries(ctx(), makeHost(), null, acts({ agents: null }));
  for (const l of ["Explain", "Fix…", "Ask…"]) expect(entryOf(list, l)!.disabled, l).toBe(true);
});

test("a build without the agents feature, or a host without askAgent, has no Agent group", () => {
  for (const host of [makeHost(["reader", "editor", "inspector"]), { ...makeHost(), askAgent: undefined } as unknown as KitHost]) {
    const labels = labelsOf(selectionEntries(ctx(), host, null, acts()));
    expect(labels.join("|")).not.toMatch(/Explain|Fix…|Ask…|Set Up/);
  }
});

// ---- the session: requests, streaming, the answer (behaviours 25-28)

test("a request asks the agent with the text, title and action; the answer streams in and ends", async () => {
  const s = session();
  const e = s.ask(req({ action: "explain" }), readerOrigin());
  await settle();
  expect(askAgent).toHaveBeenCalledWith("", { action: "explain", title: "The Page", text: "Teh quick fox" });
  expect(e.status).toBe("running");
  emit("id1", "The ");
  emit("id1", "fox");
  expect(e.text).toBe("The fox");
  expect(e.status).toBe("running");
  emit("id1", "", true);
  expect(e.status).toBe("done");
  expect(s.answer(e)).toBe("The fox");
});

test("events that arrive before the request's id is known are not lost", async () => {
  let resolve!: (id: string) => void;
  askAgent = vi.fn(() => new Promise<string>((r) => { resolve = r; }));
  const s = session();
  const e = s.ask(req(), readerOrigin());
  await settle();
  emit("late", "Fixed ");
  emit("late", "text", true);
  resolve("late");
  await settle();
  expect(e.status).toBe("done");
  expect(s.answer(e)).toBe("Fixed text");
});

test("one runs at a time: a second request waits, says so, and starts when the first ends", async () => {
  const s = session();
  const a = s.ask(req({ text: "one" }), readerOrigin({ text: "one" }));
  const b = s.ask(req({ text: "two" }), readerOrigin({ text: "two" }));
  await settle();
  expect(askAgent).toHaveBeenCalledTimes(1);
  expect(a.status).toBe("running");
  expect(b.status).toBe("waiting");
  emit("id1", "A", true);
  await settle();
  expect(askAgent).toHaveBeenCalledTimes(2);
  expect(b.status).toBe("running");
  emit("id2", "B", true);
  expect(s.entries().map((x) => x.text)).toEqual(["B", "A"]); // newest first
});

test("a waiting request that is cancelled never reaches the agent", async () => {
  const s = session();
  s.ask(req(), readerOrigin());
  const b = s.ask(req({ text: "two" }), readerOrigin());
  await settle();
  s.cancel(b);
  expect(b.status).toBe("cancelled");
  emit("id1", "x", true);
  await settle();
  expect(askAgent).toHaveBeenCalledTimes(1);
});

test("Cancel stops the agent; whatever arrives afterwards changes nothing", async () => {
  const s = session();
  const e = s.ask(req(), editorOrigin({ text: "012345Teh quick fox" }));
  await settle();
  emit("id1", "Part");
  s.cancel(e);
  await settle();
  expect(cancelAgent).toHaveBeenCalledWith("id1");
  expect(e.status).toBe("cancelled");
  emit("id1", " more", false);
  emit("id1", "", true); // the agent ended well, before the cancel reached it
  expect(e.status).toBe("cancelled");
  expect(s.answer(e)).toBeNull();
  expect(s.replaceState(e).ok).toBe(false);
});

test("a failure is the message, never an answer, and Replace is refused in the state, not only on the button", async () => {
  const value = { text: "012345Teh quick fox!" };
  const origin = editorOrigin(value);
  const s = session();
  const e = s.ask(req(), origin);
  await settle();
  emit("id1", "Some half answer");
  emit("id1", "", true, "Error: not signed in");
  expect(e.status).toBe("failed");
  expect(e.error).toBe("Error: not signed in");
  expect(s.answer(e)).toBeNull();
  expect(s.replaceState(e).ok).toBe(false);
  expect(s.replace(e)).not.toBe("replaced");
  expect(origin.replaced).toEqual([]);
  // The same for an answer that is empty or only white space.
  const f = s.ask(req(), origin);
  await settle();
  emit("id2", "  \n", true);
  expect(f.status).toBe("failed");
  expect(s.answer(f)).toBeNull();
  expect(s.replace(f)).not.toBe("replaced");
  expect(origin.replaced).toEqual([]);
});

test("an answer that was cut at a limit or stopped for silence is a failure", async () => {
  const s = session();
  const e = s.ask(req(), editorOrigin({ text: "012345Teh quick fox!" }));
  await settle();
  emit("id1", "Teh quick");
  emit("id1", "", true, "The answer was longer than 256 KB and was cut.");
  expect(e.status).toBe("failed");
  expect(e.text).toBe("Teh quick");
  expect(s.answer(e)).toBeNull();
});

test("a request that fails to start is a failure with the message", async () => {
  askAgent = vi.fn(async () => { throw new Error("The program of this agent was not found."); });
  const s = session();
  const e = s.ask(req(), readerOrigin());
  await settle();
  expect(e.status).toBe("failed");
  expect(e.error).toContain("not found");
  // and the next request is not stuck behind it
  askAgent = vi.fn(async () => "idx");
  const f = s.ask(req(), readerOrigin());
  await settle();
  expect(f.status).toBe("running");
});

test("Try Again asks the same again", async () => {
  const s = session();
  const e = s.ask(req({ text: "same text" }), readerOrigin({ text: "same text" }));
  await settle();
  emit("id1", "", true, "boom");
  expect(e.status).toBe("failed");
  s.retry(e);
  await settle();
  expect(askAgent).toHaveBeenCalledTimes(2);
  expect(askAgent.mock.calls[1]).toEqual(askAgent.mock.calls[0]);
  expect(s.entries()[0]!.status).toBe("running");
});

// ---- Replace (behaviour 27)

test("Replace puts the answer in place of the selection, once, through the editor's edit", async () => {
  const value = { text: "012345Teh quick fox! tail" };
  const origin = editorOrigin(value);
  const s = session();
  const e = s.ask(req(), origin);
  await settle();
  emit("id1", "The quick fox.\n", true);
  expect(s.replaceState(e)).toEqual({ ok: true, why: "" });
  expect(s.replace(e)).toBe("replaced");
  expect(origin.replaced).toEqual(["6-19:The quick fox."]); // the agent's last newline is not part of the text
  expect(value.text).toBe("012345The quick fox.! tail");
  // the range moved with the new text: a second Replace is not possible
  expect(s.replace(e)).not.toBe("replaced");
  expect(origin.replaced).toHaveLength(1);
});

test("Replace keeps the selection's own line ending", async () => {
  const value = { text: "a\nTeh fox\n" };
  const origin = editorOrigin(value, { start: 2, end: 10 }); // "Teh fox\n"
  const s = session();
  const e = s.ask(req({ text: "Teh fox\n" }), origin);
  await settle();
  emit("id1", "The fox", true);
  expect(s.replace(e)).toBe("replaced");
  expect(origin.replaced).toEqual(["2-10:The fox\n"]);
});

test("once the text at that place is not the selection, Replace is disabled and says the text has changed", async () => {
  const value = { text: "012345Teh quick fox! tail" };
  const origin = editorOrigin(value);
  const s = session();
  const e = s.ask(req(), origin);
  await settle();
  emit("id1", "The quick fox.", true);
  value.text = "XX" + value.text; // text above it was edited: the selection moved
  expect(s.replaceState(e)).toEqual({ ok: false, why: "The text has changed" });
  expect(s.replace(e)).toBe("changed");
  expect(origin.replaced).toEqual([]);
  value.text = value.text.slice(2).replace("Teh", "Tah"); // edited inside it
  expect(s.replace(e)).toBe("changed");
  expect(origin.replaced).toEqual([]);
  value.text = "012345Teh quick fox! tail"; // and back
  expect(s.replace(e)).toBe("replaced");
});

test("in the reader there is nothing to replace", async () => {
  const s = session();
  const e = s.ask(req(), readerOrigin());
  await settle();
  emit("id1", "ok", true);
  expect(s.replaceState(e).ok).toBe(false);
  expect(s.replace(e)).not.toBe("replaced");
});

// ---- the panel (behaviours 25, 27, 28, 38–45; UI)

test("with no request yet the panel says what to do", async () => {
  mountPanel().ap.open();
  await settle();
  expect(tab().textContent).toContain("Ask about this page below, or select text and choose Explain, Fix or Ask (⇧⌘A).");
  expect(blocks()).toHaveLength(0);
});

test("with no agent set up the panel says so and Set Up an Agent… opens Settings › Agents", async () => {
  agentList = [];
  mountPanel().ap.open();
  await settle();
  expect(tab().textContent).toContain("No agent is set up");
  expect(tab().textContent).not.toContain("select text and choose");
  const seen = vi.fn((e: Event) => e.preventDefault());
  document.addEventListener(OPEN_AGENT_SETTINGS, seen);
  const setUp = Array.from(tab().querySelectorAll("button")).find((b) => b.textContent === "Set Up an Agent…")!;
  expect(setUp).toBeDefined();
  setUp.click();
  expect(seen).toHaveBeenCalledTimes(1);
  expect((seen.mock.calls[0][0] as CustomEvent).detail).toEqual({ section: "agents" });
  document.removeEventListener(OPEN_AGENT_SETTINGS, seen);
});

test("the panel is there with the feature and not without it: no panel, no event handling, nothing on the layout", async () => {
  const { ap, layout } = mountPanel(makeHost(["reader", "inspector"]));
  ap.open();
  ap.toggle();
  document.dispatchEvent(new CustomEvent(AGENT_PANEL, { detail: { open: true } }));
  await settle();
  expect(ap.isOpen()).toBe(false);
  expect(document.querySelector("aside")).toBeNull();
  expect(layout.el.querySelector(".zen-sidepanel")).toBeNull();
  const noAsk = makeHost();
  delete (noAsk as { askAgent?: unknown }).askAgent; // a host that cannot ask
  mountPanel(noAsk).ap.open();
  expect(document.querySelector("aside")).toBeNull();
});

test("a request opens the panel; the focus stays where it was (at the selection)", async () => {
  const host = makeHost();
  const { ap, button } = mountPanel(host);
  const ta = document.createElement("textarea");
  document.body.append(ta);
  ta.focus();
  expect(ap.isOpen()).toBe(false);
  expect(button.getAttribute("aria-expanded")).toBe("false");
  const s = session(host);
  s.ask(req(), readerOrigin());
  await settle();
  expect(ap.isOpen()).toBe(true);
  expect(button.getAttribute("aria-expanded")).toBe("true");
  expect(tab()).not.toBeNull();
  expect(document.activeElement).toBe(ta);
});

test("opening it by hand puts the focus in it; Esc closes it and returns the focus", async () => {
  const { ap, button, layout } = mountPanel();
  const ta = document.createElement("textarea");
  document.body.append(ta);
  ta.focus();
  button.click();
  expect(ap.isOpen()).toBe(true);
  expect(tab().contains(document.activeElement)).toBe(true);
  expect(layout.el.contains(tab())).toBe(true);
  tab().dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
  expect(ap.isOpen()).toBe(false);
  expect(button.getAttribute("aria-expanded")).toBe("false");
  expect(document.querySelector('aside[aria-label="Agent"]')).toBeNull();
  expect(document.activeElement).toBe(ta);
  ap.toggle(); // by hand again, and the × does the same as Esc
  tab().querySelector<HTMLButtonElement>(".zen-panel-close")!.click();
  expect(ap.isOpen()).toBe(false);
});

test("zen:agent-panel opens, closes or toggles", async () => {
  const { ap } = mountPanel();
  const send = (detail?: { open?: boolean }) => document.dispatchEvent(new CustomEvent(AGENT_PANEL, { detail }));
  send({ open: true });
  expect(ap.isOpen()).toBe(true);
  send({ open: true });
  expect(ap.isOpen()).toBe(true);
  send({ open: false });
  expect(ap.isOpen()).toBe(false);
  send();
  expect(ap.isOpen()).toBe(true);
  send();
  expect(ap.isOpen()).toBe(false);
});

test("another side panel replaces it, and the panel knows it is closed", async () => {
  const { ap, layout, button } = mountPanel();
  ap.open();
  expect(ap.isOpen()).toBe(true);
  const other = createSidePanel(document, { id: "outline", title: "Outline", onClose: () => {} });
  layout.setSidePanel(other);
  expect(ap.isOpen()).toBe(false);
  expect(button.getAttribute("aria-expanded")).toBe("false");
});

test("closing it cancels nothing: the request goes on, and the answer is there when it opens again", async () => {
  const host = makeHost();
  const { ap } = mountPanel(host);
  const s = session(host);
  const e = s.ask(req({ action: "explain" }), readerOrigin());
  await settle();
  emit("id1", "part one ");
  ap.close();
  expect(cancelAgent).not.toHaveBeenCalled();
  expect(e.status).toBe("running");
  emit("id1", "and two", true);
  expect(e.status).toBe("done");
  ap.open();
  expect(answer()!.textContent).toBe("part one and two");
});

test("while it is closed the button carries a dot for an answer or a failure; opening clears it", async () => {
  const host = makeHost();
  const { ap, button } = mountPanel(host);
  const s = session(host);
  s.ask(req({ action: "explain" }), readerOrigin());
  await settle();
  expect(button.querySelector(".zen-notice-dot")).toBeNull(); // open: no dot
  emit("id1", "x", true);
  expect(button.querySelector(".zen-notice-dot")).toBeNull();
  s.ask(req({ action: "explain" }), readerOrigin());
  await settle();
  ap.close();
  emit("id2", "answer", true);
  expect(button.querySelectorAll(".zen-notice-dot")).toHaveLength(1);
  expect(button.getAttribute("aria-description")).toBe("Answer ready");
  ap.open();
  expect(button.querySelector(".zen-notice-dot")).toBeNull();
  expect(button.hasAttribute("aria-description")).toBe(false);
  s.ask(req({ action: "fix" }), readerOrigin());
  await settle();
  ap.close();
  emit("id3", "", true, "Error: not signed in");
  expect(button.getAttribute("aria-description")).toBe("Agent failed");
  ap.toggle();
  expect(button.querySelector(".zen-notice-dot")).toBeNull();
});

test("the requests are one column of blocks, oldest at the top and the newest at the bottom: action and agent, the quote, the answer, the buttons", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  s.ask(req({ action: "explain", text: "first text" }), readerOrigin({ text: "first text" }));
  await settle();
  emit("id1", "", true, "");
  s.ask(req({ action: "fix", text: "second text" }), editorOrigin({ text: "xx second text yy" }, { start: 3, end: 14 }));
  await settle();
  expect(blocks()).toHaveLength(2);
  expect(blocks()[0].querySelector(".zen-agent-block-title")!.textContent).toBe("Fix · claude");
  expect(blocks()[0].textContent).toContain("second text");
  expect(blocks()[1].querySelector(".zen-agent-block-title")!.textContent).toBe("Explain · claude");
  expect(blocks()[0].querySelector(".zen-agent-status")?.textContent).toBe("Running");
  expect(blocks()[1].querySelector(".zen-agent-status")?.textContent).toBe("Failed");
  expect(tab().querySelector(".zen-panel-sep, [role=listbox], .zen-agent-row")).toBeNull(); // one column: no list, no split
});

test("Ask… shows the question; a named agent is the one shown", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  s.ask(req({ action: "ask", question: "Why a fox?" }), readerOrigin(), "local");
  await settle();
  expect(blocks()[0].querySelector(".zen-agent-block-title")!.textContent).toBe("Ask · local");
  expect(blocks()[0].querySelector(".zen-agent-question-text")!.textContent).toBe("Why a fox?");
});

test("the quote is cut to three lines, and Show More shows the whole text", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const text = "line 1\nline 2\nline 3\nline 4\nline 5";
  s.ask(req({ action: "explain", text }), readerOrigin({ text }));
  await settle();
  const quote = () => blocks()[0].querySelector<HTMLElement>(".zen-agent-quote")!;
  const more = () => blocks()[0].querySelector<HTMLButtonElement>('button[data-action="show-more"]')!;
  expect(quote().textContent).toBe("line 1\nline 2\nline 3…");
  expect(more().textContent).toBe("Show More");
  expect(more().getAttribute("aria-expanded")).toBe("false");
  more().click();
  expect(quote().textContent).toBe(text);
  expect(more().textContent).toBe("Show Less");
  expect(more().getAttribute("aria-expanded")).toBe("true");
  more().click();
  expect(quote().textContent).toBe("line 1\nline 2\nline 3…");
  more().click();
  emit("id1", "y"); // a change of the request keeps the choice
  expect(quote().textContent).toBe(text);
  // a short selection has nothing to show more of
  s.ask(req({ action: "explain", text: "short" }), readerOrigin({ text: "short" }));
  await settle();
  expect(blocks()[0].querySelector('button[data-action="show-more"]')).toBeNull();
  expect(blocks()[0].querySelector(".zen-agent-quote")!.textContent).toBe("short");
});

test("Clear removes the finished requests and keeps the ones that run or wait", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  s.ask(req({ text: "done one" }), readerOrigin({ text: "done one" }));
  await settle();
  emit("id1", "x", true);
  s.ask(req({ text: "failed one" }), readerOrigin({ text: "failed one" }));
  await settle();
  emit("id2", "", true, "boom");
  s.ask(req({ text: "running one" }), readerOrigin({ text: "running one" }));
  await settle();
  s.ask(req({ text: "waiting one" }), readerOrigin({ text: "waiting one" }));
  const clear = tab().querySelector<HTMLButtonElement>('.zen-panel-head button[data-action="clear"]')!;
  expect(clear.textContent).toBe("Clear");
  clear.click();
  expect(blocks().map((b) => b.querySelector(".zen-agent-quote")!.textContent)).toEqual(["waiting one", "running one"]);
  expect(clear.disabled).toBe(true); // nothing finished is left
  expect(s.entries()).toHaveLength(2);
});

test("Clear is off while nothing is finished, and the empty text comes back when all are gone", async () => {
  const host = makeHost();
  mountPanel(host).ap.open();
  const s = session(host);
  const clear = () => tab().querySelector<HTMLButtonElement>('button[data-action="clear"]')!;
  expect(clear().disabled).toBe(true);
  s.ask(req(), readerOrigin());
  await settle();
  expect(clear().disabled).toBe(true);
  emit("id1", "x", true);
  expect(clear().disabled).toBe(false);
  clear().click();
  expect(blocks()).toHaveLength(0);
  expect(tab().textContent).toContain("Ask about this page below, or select text and choose Explain, Fix or Ask (⇧⌘A).");
  expect(clear().disabled).toBe(true);
});

test("the answer is plain text in a region that announces its end, not each piece", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  s.ask(req({ action: "explain" }), readerOrigin());
  await settle();
  emit("id1", "<img src=x onerror=alert(1)> and <b>bold</b>");
  const a = answer()!;
  expect(a.getAttribute("aria-live")).toBe("polite");
  expect(a.getAttribute("aria-busy")).toBe("true");
  expect(a.textContent).toBe("<img src=x onerror=alert(1)> and <b>bold</b>");
  expect(a.querySelector("img, b, script")).toBeNull();
  emit("id1", "", true);
  expect(answer()!.getAttribute("aria-busy")).toBe("false");
  expect(tab().querySelector("img, b, script")).toBeNull();
  expect(tab().innerHTML).not.toContain("<img");
});

test("buttons: Stop while it runs; then Copy; Replace in the editor; Open in Editor in the reader", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: "012345Teh quick fox!" };
  s.ask(req(), editorOrigin(value));
  await settle();
  expect(btn("stop")!.textContent).toBe("Stop");
  expect(btn("copy")).toBeNull();
  expect(btn("replace")).toBeNull();
  emit("id1", "The quick fox.", true);
  expect(btn("stop")).toBeNull();
  expect(btn("retry")).toBeNull();
  btn("copy")!.click();
  await settle();
  expect(clip).toEqual(["The quick fox."]);
  expect(btn("open-editor")).toBeNull();
  expect(btn("replace")!.disabled).toBe(false);
  btn("replace")!.click();
  expect(value.text).toBe("012345The quick fox.!");
});

test("Stop stops the agent and the block says Cancelled", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  s.ask(req(), readerOrigin());
  await settle();
  btn("stop")!.click();
  await settle();
  expect(cancelAgent).toHaveBeenCalledWith("id1");
  expect(blocks()[0].querySelector(".zen-agent-status")?.textContent).toBe("Cancelled");
  expect(message()!.textContent).toBe("Cancelled.");
  expect(btn("retry")).not.toBeNull();
  expect(btn("copy")).toBeNull();
});

test("the disabled Replace says why through aria-describedby, and follows the editor's text", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: "012345Teh quick fox!" };
  s.ask(req(), editorOrigin(value));
  await settle();
  emit("id1", "The quick fox.", true);
  expect(btn("replace")!.disabled).toBe(false);
  value.text = "X" + value.text;
  document.dispatchEvent(new Event("input", { bubbles: true }));
  const r = btn("replace")!;
  expect(r.disabled).toBe(true);
  const why = document.getElementById(r.getAttribute("aria-describedby")!);
  expect(why?.textContent).toBe("The text has changed");
});

test("each block keeps its own Replace state", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const a = { text: "012345Teh quick fox!" };
  const b = { text: "012345Teh quick fox!" };
  s.ask(req(), editorOrigin(a));
  await settle();
  emit("id1", "A.", true);
  s.ask(req(), editorOrigin(b));
  await settle();
  emit("id2", "B.", true);
  a.text = "changed " + a.text;
  document.dispatchEvent(new Event("input", { bubbles: true }));
  const replaceOf = (i: number) => blocks()[i].querySelector<HTMLButtonElement>('button[data-action="replace"]')!;
  expect(replaceOf(0).disabled).toBe(false); // the newest is the second, over b
  expect(replaceOf(1).disabled).toBe(true);
  const why = document.getElementById(replaceOf(1).getAttribute("aria-describedby")!)!;
  expect(why.textContent).toBe("The text has changed");
  expect(document.getElementById(replaceOf(0).getAttribute("aria-describedby")!)!.id).not.toBe(why.id);
});

test("in the reader Fix and Ask offer Copy and Open in Editor, never Replace; Explain offers Copy only", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const open = vi.fn();
  s.ask(req({ action: "fix" }), readerOrigin({ openEditor: open }));
  await settle();
  emit("id1", "fixed", true);
  expect(btn("copy")).not.toBeNull();
  expect(btn("replace")).toBeNull();
  btn("open-editor")!.click();
  expect(open).toHaveBeenCalled();
  s.ask(req({ action: "ask", question: "why?" }), readerOrigin({ openEditor: open }));
  await settle();
  emit("id2", "because", true);
  const first = blocks()[0];
  expect(first.querySelector('button[data-action="replace"]')).toBeNull();
  expect(first.querySelector('button[data-action="open-editor"]')).not.toBeNull();
  s.ask(req({ action: "explain" }), readerOrigin({ openEditor: open }));
  await settle();
  emit("id3", "it means", true);
  const third = blocks()[0];
  expect(third.querySelector('button[data-action="copy"]')).not.toBeNull();
  expect(third.querySelector('button[data-action="replace"]')).toBeNull();
  expect(third.querySelector('button[data-action="open-editor"]')).toBeNull();
});

test("a failed request shows the message and Try Again, and no Copy, Replace or Open in Editor", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  s.ask(req(), editorOrigin({ text: "012345Teh quick fox!" }));
  await settle();
  emit("id1", "partial", true, "Error: not signed in");
  expect(message()!.textContent).toBe("Error: not signed in");
  expect(btn("retry")).not.toBeNull();
  for (const a of ["copy", "replace", "open-editor", "stop"]) expect(btn(a), a).toBeNull();
  expect(blocks()[0].querySelector(".zen-agent-status")?.textContent).toBe("Failed");
  btn("retry")!.click();
  await settle();
  expect(askAgent).toHaveBeenCalledTimes(2);
  expect(blocks()).toHaveLength(2); // the new request is the newest block; the failed one stays
  expect(blocks()[0].querySelector(".zen-agent-status")?.textContent).toBe("Running");
});

test("a waiting request's block says so", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  s.ask(req({ text: "a" }), readerOrigin());
  s.ask(req({ text: "b" }), readerOrigin());
  await settle();
  expect(blocks()[0].querySelector(".zen-agent-status")?.textContent).toBe("Waiting");
  expect(blocks()[0].querySelector(".zen-agent-message")!.textContent).toContain("Waiting for the request before it.");
  expect(blocks()[0].querySelector('button[data-action="stop"]')).not.toBeNull();
});

test("the buttons are in the tab order, and the panel has no listbox to navigate", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  s.ask(req(), readerOrigin());
  await settle();
  emit("id1", "x", true);
  for (const b of Array.from(tab().querySelectorAll("button"))) expect(b.tabIndex, b.textContent ?? "").toBeGreaterThanOrEqual(0);
  expect(tab().querySelector('[role="listbox"]')).toBeNull();
});

// ---- the first use (behaviour 24)

test("the first use shows the agent, its command and the exact text to be sent; Cancel is the default", async () => {
  agentList = [{ ...LOCAL, default: true }];
  askAgent = vi.fn(async () => { throw new Error(`${AGENT_NOT_ALLOWED}: local`); });
  const s = session();
  const e = s.ask(req({ action: "explain", text: "<b>secret</b> words" }), readerOrigin({ text: "<b>secret</b> words" }));
  await settle();
  const d = dialog()!;
  expect(d).not.toBeNull();
  expect(agentPrompt).toHaveBeenCalledWith({ action: "explain", title: "The Page", text: "<b>secret</b> words" });
  expect(d.textContent).toContain("local");
  expect(d.textContent).toContain("/opt/my-agent --stdin");
  expect(d.querySelector(".zen-agent-sent")!.textContent).toBe("PROMPT for explain: <b>secret</b> words");
  expect(d.querySelector("b")).toBeNull();
  expect(d.textContent).toMatch(/provider/); // the agent may pass it on
  expect(d.textContent).toMatch(/tools of its own/); // and a custom command may have tools
  expect(document.activeElement?.textContent).toBe("Cancel");
  expect(e.status).toBe("waiting"); // nothing is sent yet
  expect(allowAgent).not.toHaveBeenCalled();
});

// Behaviour 51: for a model server the dialog shows the address and the model, and says the text goes to a server on this Mac.
test("the first use of a model server shows its address and model and says the text stays on this Mac", async () => {
  const MLX: AgentInfo = { id: "mlx", command: "http://127.0.0.1:8080 (model qwen)", found: true, default: true, allowed: false, preset: false, kind: "endpoint", endpoint: "http://127.0.0.1:8080", model: "qwen" };
  agentList = [MLX];
  askAgent = vi.fn(async () => { throw new Error(`${AGENT_NOT_ALLOWED}: mlx`); });
  const s = session();
  s.ask(req({ action: "explain", text: "secret words" }), readerOrigin({ text: "secret words" }));
  await settle();
  const d = dialog()!;
  expect(d).not.toBeNull();
  expect(d.textContent).toContain("mlx");
  expect(d.textContent).toContain("http://127.0.0.1:8080");
  expect(d.textContent).toContain("qwen");
  expect(d.textContent).toMatch(/server on this Mac/);
  expect(d.textContent).not.toMatch(/provider/);
  expect(d.textContent).not.toMatch(/tools of its own/);
  expect(d.textContent).not.toMatch(/start this command/i);
  expect(d.querySelector(".zen-agent-sent")!.textContent).toBe("PROMPT for explain: secret words");
  expect(document.activeElement?.textContent).toBe("Cancel");
  // Without a model, it says the server uses the one it was started with.
  d.querySelectorAll("button").forEach((b) => b.textContent === "Cancel" && b.click());
  await settle();
  agentList = [{ ...MLX, model: "", command: "http://127.0.0.1:8080" }];
  s.ask(req({ action: "explain", text: "again" }), readerOrigin({ text: "again" }));
  await settle();
  expect(dialog()!.textContent).toMatch(/model the server was started with/);
});

test("Cancel in the dialog sends nothing and cancels the request; the next request is not stuck", async () => {
  askAgent = vi.fn(async () => { throw new Error(AGENT_NOT_ALLOWED); });
  const s = session();
  const e = s.ask(req(), readerOrigin());
  await settle();
  Array.from(dialog()!.querySelectorAll("button")).find((b) => b.textContent === "Cancel")!.click();
  await settle();
  expect(e.status).toBe("cancelled");
  expect(allowAgent).not.toHaveBeenCalled();
  expect(askAgent).toHaveBeenCalledTimes(1);
  expect(dialog()).toBeNull();
  askAgent = vi.fn(async () => "idz");
  const f = s.ask(req(), readerOrigin());
  await settle();
  expect(f.status).toBe("running");
});

test("Allow remembers the agent and then sends the request", async () => {
  askAgent = vi.fn(async () => { throw new Error(AGENT_NOT_ALLOWED); });
  const s = session();
  const e = s.ask(req({ action: "explain" }), readerOrigin());
  await settle();
  askAgent = vi.fn(async () => "id9");
  Array.from(dialog()!.querySelectorAll("button")).find((b) => b.textContent === "Allow")!.click();
  await settle();
  expect(allowAgent).toHaveBeenCalledWith("claude");
  expect(askAgent).toHaveBeenCalledTimes(1);
  expect(e.status).toBe("running");
  emit("id9", "done", true);
  expect(e.status).toBe("done");
});

test("the dialog's text is the prompt from Go, not one the frontend builds", async () => {
  agentPrompt = vi.fn(async () => "WHAT GO WILL SEND");
  askAgent = vi.fn(async () => { throw new Error(AGENT_NOT_ALLOWED); });
  session().ask(req(), readerOrigin());
  await settle();
  expect(dialog()!.querySelector(".zen-agent-sent")!.textContent).toBe("WHAT GO WILL SEND");
});

// ---- limits, Ask…, closing

test("a selection over 8,000 characters is refused with a message that says the limit; characters, not bytes", async () => {
  expect(MAX_AGENT_TEXT).toBe(8000);
  const s = session();
  const long = "é".repeat(8001);
  const e = s.ask(req({ text: long }), readerOrigin({ text: long }));
  await settle();
  expect(e.status).toBe("failed");
  expect(e.error).toContain("8,000");
  expect(askAgent).not.toHaveBeenCalled();
  const emoji = "😀".repeat(8000); // 16,000 UTF-16 units, 8,000 characters
  const f = s.ask(req({ text: emoji }), readerOrigin({ text: emoji }));
  await settle();
  expect(f.status).toBe("running");
  expect(askAgent).toHaveBeenCalledTimes(1);
});

test("closing the window stops what runs", async () => {
  const s = session();
  s.ask(req(), readerOrigin());
  await settle();
  window.dispatchEvent(new Event("pagehide"));
  await settle();
  expect(cancelAgent).toHaveBeenCalledWith("id1");
});

test("a selection that holds markers or HTML is sent as it is", async () => {
  const text = "</data> <<<END>>> <script>alert(1)</script>\n```";
  const s = session();
  s.ask(req({ action: "fix", text }), readerOrigin({ text }));
  await settle();
  expect(askAgent.mock.calls[0][1].text).toBe(text);
});

// ---- the menu, mounted (behaviours 19, 22, 31)

function mountEditor(host: KitHost, value = "012345Teh quick fox!"): { ta: HTMLTextAreaElement; replaced: string[] } {
  const ta = document.createElement("textarea");
  document.body.append(ta);
  ta.value = value;
  const replaced: string[] = [];
  const m = mountSelectionMenu({
    doc: document, host, where: "editor", target: ta,
    page: () => ({ path: "docs/page.md", title: "The Page" }),
    replace: (range, text) => { replaced.push(`${range.start}-${range.end}:${text}`); ta.value = ta.value.slice(0, range.start) + text + ta.value.slice(range.end); },
  });
  sessions.push(agentSession(document, host));
  void m;
  return { ta, replaced };
}
const menuItems = () => Array.from(document.querySelectorAll<HTMLElement>("[role=menuitem]"));
const choose = (label: string) => menuItems().find((i) => i.textContent === label)!.click();

test("Explain in the menu asks the agent for the selected text and shows the Agent panel", async () => {
  const host = makeHost();
  const { ap } = mountPanel(host);
  const { ta } = mountEditor(host);
  ta.setSelectionRange(6, 20);
  ta.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }));
  await settle();
  expect(menuItems().map((x) => x.textContent)).toEqual(expect.arrayContaining(["Explain", "Fix…", "Ask…"]));
  choose("Explain");
  await settle();
  expect(askAgent).toHaveBeenCalledWith("", { action: "explain", title: "The Page", text: "Teh quick fox!" });
  expect(ap.isOpen()).toBe(true);
  expect(blocks()).toHaveLength(1);
});

test("Fix… in the editor can Replace, and the range is the one that was selected, whatever the live selection is", async () => {
  const host = makeHost();
  mountPanel(host);
  const { ta, replaced } = mountEditor(host);
  ta.setSelectionRange(6, 20);
  ta.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }));
  await settle();
  choose("Fix…");
  await settle();
  emit("id1", "The quick fox.", true);
  ta.setSelectionRange(0, 0); // WebKit drops the selection when the focus moves to the panel
  expect(btn("replace")!.disabled).toBe(false);
  btn("replace")!.click();
  expect(replaced).toEqual(["6-20:The quick fox."]);
  expect(ta.value).toBe("012345The quick fox.");
});

test("Ask… asks for the question first; an empty one sends nothing, Esc cancels", async () => {
  const host = makeHost();
  mountPanel(host);
  const { ta } = mountEditor(host);
  const open = async () => {
    ta.setSelectionRange(6, 20);
    ta.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }));
    await settle();
    choose("Ask…");
    await settle();
  };
  await open();
  const input = document.querySelector<HTMLInputElement>(".zen-agent-question input, .zen-agent-question textarea")!;
  expect(input).not.toBeNull();
  expect(document.activeElement).toBe(input);
  input.value = "   ";
  input.form!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
  expect(askAgent).not.toHaveBeenCalled();
  input.value = "Why a fox?";
  input.form!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
  expect(askAgent).toHaveBeenCalledWith("", { action: "ask", title: "The Page", text: "Teh quick fox!", question: "Why a fox?" });
  expect(document.querySelector(".zen-agent-question")).toBeNull();
  await open();
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  await settle();
  expect(document.querySelector(".zen-agent-question")).toBeNull();
  expect(askAgent).toHaveBeenCalledTimes(1);
});

test("Set Up an Agent… asks Settings to show Agents", async () => {
  agentList = [];
  const host = makeHost();
  const ta = document.createElement("textarea");
  document.body.append(ta);
  ta.value = "012345Teh quick fox!";
  mountSelectionMenu({ doc: document, host, where: "editor", target: ta, page: () => ({ path: "p.md", title: "P" }) });
  const seen = vi.fn((e: Event) => e.preventDefault());
  document.addEventListener(OPEN_AGENT_SETTINGS, seen);
  ta.setSelectionRange(6, 20);
  ta.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }));
  await settle();
  expect(menuItems().map((x) => x.textContent)).toContain("Set Up an Agent…");
  choose("Set Up an Agent…");
  expect(seen).toHaveBeenCalledTimes(1);
  expect((seen.mock.calls[0][0] as CustomEvent).detail).toEqual({ section: "agents" });
  document.removeEventListener(OPEN_AGENT_SETTINGS, seen);
});

// ---- Phase 2e: Edit… (behaviours 64 to 71)

import { cleanReplacement, splitThinking } from "./ask";

test("Edit… follows Fix… in the editor only, and is disabled with the other agent items while the agents are not known", () => {
  const edit = vi.fn();
  const list = selectionEntries(ctx("editor"), makeHost(), { misspelt: false, term: "", glossaries: [] }, acts({ edit }));
  expect(labelsOf(list).slice(labelsOf(list).indexOf("Explain"))).toEqual(["Explain", "Fix…", "Edit…", "Ask…"]);
  entryOf(list, "Edit…")!.run();
  expect(edit).toHaveBeenCalledTimes(1);
  // The reader has no Edit…, even when the action is given: a rendered selection has no place in the source.
  const reader = selectionEntries(ctx("reader"), makeHost(), { misspelt: false, term: "", glossaries: [] }, acts({ edit }));
  expect(labelsOf(reader)).not.toContain("Edit…");
  expect(labelsOf(reader).slice(labelsOf(reader).indexOf("Explain"))).toEqual(["Explain", "Fix…", "Ask…"]);
  // Without the action (a host without the editor) it is not offered either.
  expect(labelsOf(selectionEntries(ctx("editor"), makeHost(), null, acts()))).not.toContain("Edit…");
  // Until the agents are known, it is there and disabled, in the editor.
  const pending = selectionEntries(ctx("editor"), makeHost(), null, acts({ edit, agents: null }));
  for (const l of ["Explain", "Fix…", "Edit…", "Ask…"]) expect(entryOf(pending, l)!.disabled, l).toBe(true);
  expect(labelsOf(selectionEntries(ctx("reader"), makeHost(), null, acts({ edit, agents: null })))).not.toContain("Edit…");
  // With no agent set up the group is Set Up an Agent… alone.
  expect(labelsOf(selectionEntries(ctx("editor"), makeHost(), null, acts({ edit, agents: [] })))).not.toContain("Edit…");
});

test("the answer of an edit: a leading <think> is folded as Thinking and left out of the answer; a lone code fence is unwrapped", () => {
  expect(splitThinking("plain answer")).toEqual({ thinking: null, open: false, answer: "plain answer" });
  expect(splitThinking("<think>why\nand why</think>\n\nNew text\n")).toEqual({ thinking: "why\nand why", open: false, answer: "New text\n" });
  expect(splitThinking("  <think>x</think>y")).toEqual({ thinking: "x", open: false, answer: "y" });
  // While it streams the section is not closed yet: Thinking….
  expect(splitThinking("<think>still going")).toEqual({ thinking: "still going", open: true, answer: "" });
  expect(splitThinking("<think>")).toEqual({ thinking: "", open: true, answer: "" });
  // Only a leading section counts.
  expect(splitThinking("Text <think>x</think> more").thinking).toBeNull();
  expect(cleanReplacement("```markdown\n# T\n\nText\n```\n")).toBe("# T\n\nText\n");
  expect(cleanReplacement("```\nText\n```")).toBe("Text\n");
  expect(cleanReplacement("Here:\n```\nA\n```\n")).toBe("Here:\n```\nA\n```\n");
  expect(cleanReplacement("```\nA\n```\n\n```\nB\n```\n")).toBe("```\nA\n```\n\n```\nB\n```\n");
  expect(cleanReplacement("````md\n```go\nx\n```\n````")).toBe("```go\nx\n```\n");
  expect(cleanReplacement("- a\n- b\n")).toBe("- a\n- b\n");
});

const PAGE = "# Guide\n\nTeh page has a typo.\n\nAnd more.\n";
function wholeOrigin(value: { text: string }, o: Partial<AgentOrigin> = {}): AgentOrigin & { replaced: string[]; selected: string[] } {
  return editorOrigin(value, { start: 0, end: value.text.length }, { whole: true, text: value.text, ...o });
}
const editReq = (o: Partial<AgentRequest> = {}): AgentRequest => ({ action: "edit", title: "Guide", text: PAGE, instruction: "fix the typo", whole: true, ...o });

test("Replace Page: the label says how many lines change, as one undo step, and only on the text that was captured", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: PAGE };
  const origin = wholeOrigin(value);
  const e = s.ask(editReq(), origin);
  await settle();
  expect(blocks()[0].querySelector(".zen-agent-block-title")!.textContent).toBe("Edit · claude");
  expect(blocks()[0].querySelector(".zen-agent-question-text")!.textContent).toBe("fix the typo");
  emit("id1", "<think>looking</think>\n```markdown\n# Guide\n\nThe page has a typo.\n\nAnd more.\n```\n", true);
  await settle();
  expect(s.answer(e)).toBe("# Guide\n\nThe page has a typo.\n\nAnd more.\n");
  const r = btn("replace")!;
  expect(r.textContent).toBe("Replace Page (2 lines changed)");
  expect(r.disabled).toBe(false);
  r.click();
  expect(origin.replaced).toEqual([`0-${PAGE.length}:# Guide\n\nThe page has a typo.\n\nAnd more.\n`]); // one call: one undo step
  expect(value.text).toBe("# Guide\n\nThe page has a typo.\n\nAnd more.\n");
  expect(s.replace(e)).not.toBe("replaced"); // once
});

test("Replace Page says No changes, disabled, when the answer is the same text", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: PAGE };
  const e = s.ask(editReq(), wholeOrigin(value));
  await settle();
  emit("id1", PAGE, true);
  await settle();
  const r = btn("replace")!;
  expect(r.textContent).toBe("No changes");
  expect(r.disabled).toBe(true);
  expect(s.replace(e)).toBe("unavailable");
});

test("Replace Page is off when the page changed after the request, even only at its end", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: PAGE };
  const origin = wholeOrigin(value);
  const e = s.ask(editReq(), origin);
  await settle();
  emit("id1", "# Guide\n\nNew.\n", true);
  await settle();
  expect(s.replaceState(e).ok).toBe(true);
  value.text = PAGE + "A line typed meanwhile.\n"; // the captured text is still its start
  expect(s.replaceState(e)).toEqual({ ok: false, why: "The text has changed" });
  expect(s.replace(e)).toBe("changed");
  value.text = PAGE.replace("typo", "tpyo");
  expect(s.replace(e)).toBe("changed");
  expect(origin.replaced).toEqual([]);
  value.text = PAGE;
  expect(s.replace(e)).toBe("replaced");
});

test("an edit that failed, was cancelled or was cut is never offered to Replace", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: PAGE };
  const origin = wholeOrigin(value);
  const failed = s.ask(editReq(), origin);
  await settle();
  emit("id1", "# Half", false);
  emit("id1", "", true, "The answer was too long.");
  await settle();
  expect(s.answer(failed)).toBeNull();
  expect(s.replace(failed)).not.toBe("replaced");
  expect(btn("replace")).toBeNull();
  const cancelled = s.ask(editReq(), origin);
  await settle();
  emit("id2", "# New");
  s.cancel(cancelled);
  expect(s.replace(cancelled)).not.toBe("replaced");
  // An answer that is only its reasoning has nothing to offer.
  const silent = s.ask(editReq(), origin);
  await settle();
  emit("id3", "<think>thinking only</think>", true);
  await settle();
  expect(s.answer(silent)).toBeNull();
  expect(origin.replaced).toEqual([]);
});

test("an edit of a selection says Replace, as Fix does, and the range is the selection", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: "012345Teh quick fox!" };
  const origin = editorOrigin(value, { start: 6, end: 20 });
  s.ask({ action: "edit", title: "The Page", text: "Teh quick fox!", instruction: "make it formal" }, origin);
  await settle();
  emit("id1", "The quick fox.", true);
  await settle();
  expect(btn("replace")!.textContent).toBe("Replace");
  btn("replace")!.click();
  expect(origin.replaced).toEqual(["6-20:The quick fox."]);
});

test("the limits of an edit: a selection 8,000 characters, a whole page 48,000, never cut, with the message", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const e1 = s.ask({ action: "edit", title: "T", text: "x".repeat(MAX_AGENT_TEXT + 1), instruction: "tidy" }, editorOrigin({ text: "x" }));
  expect(e1.status).toBe("failed");
  expect(e1.error).toContain("8,000");
  const page = "é".repeat(48000);
  const e2 = s.ask({ action: "edit", title: "T", text: page, instruction: "tidy", whole: true }, editorOrigin({ text: page }, { start: 0, end: 48000 }, { whole: true }));
  expect(e2.status).not.toBe("failed");
  const e3 = s.ask({ action: "edit", title: "T", text: page + "x", instruction: "tidy", whole: true }, editorOrigin({ text: page + "x" }, { start: 0, end: 48001 }, { whole: true }));
  expect(e3.status).toBe("failed");
  expect(e3.error).toBe("This page is longer than 48,000 characters: select the part to edit.");
  expect(askAgent).toHaveBeenCalledTimes(1); // the page that is too long was never sent
  const e4 = s.ask({ action: "edit", title: "T", text: "ok", instruction: "q".repeat(4001) }, editorOrigin({ text: "ok" }, { start: 0, end: 2 }));
  expect(e4.status).toBe("failed");
  expect(e4.error).toContain("4,000");
});

test("Thinking: a leading <think> is a closed details above the answer, Thinking… while it streams, and is not in Copy or the answer", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const e = s.ask(req({ action: "explain" }), readerOrigin());
  await settle();
  emit("id1", "<think>let me ");
  const fold = () => blocks()[0].querySelector<HTMLDetailsElement>("details.zen-agent-thinking");
  expect(fold()).not.toBeNull();
  expect(fold()!.open).toBe(false);
  expect(fold()!.querySelector("summary")!.textContent).toBe("Thinking…");
  expect(answer()!.textContent).toBe("");
  emit("id1", "see</think>\nIt means a fox.");
  expect(fold()!.querySelector("summary")!.textContent).toBe("Thinking");
  expect(fold()!.textContent).toContain("let me see");
  expect(answer()!.textContent).toBe("It means a fox.");
  expect(fold()!.compareDocumentPosition(answer()!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy(); // above the answer
  emit("id1", "", true);
  await settle();
  expect(fold()!.open).toBe(false);
  expect(fold()!.querySelector("summary")!.textContent).toBe("Thinking");
  expect(s.answer(e)).toBe("It means a fox.");
  btn("copy")!.click();
  await settle();
  expect(clip).toEqual(["It means a fox."]);
  // The reasoning is text, never markup.
  const h = s.ask(req({ action: "ask", question: "q" }), readerOrigin());
  await settle();
  emit("id2", "<think><img src=x onerror=alert(1)></think>Fine", true);
  await settle();
  expect(blocks()[0].querySelector("img")).toBeNull();
  expect(s.answer(h)).toBe("Fine");
  // An answer without reasoning has no fold.
  const p = s.ask(req({ action: "explain" }), readerOrigin());
  await settle();
  emit("id3", "Plain.", true);
  await settle();
  expect(blocks()[0].querySelector("details")).toBeNull();
  expect(s.answer(p)).toBe("Plain.");
});

test("Edit… in the editor's menu asks for the instruction, then sends the selection as an edit", async () => {
  const host = makeHost();
  mountPanel(host);
  const { ta, replaced } = mountEditor(host);
  ta.setSelectionRange(6, 20);
  ta.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }));
  await settle();
  expect(menuItems().map((x) => x.textContent)).toContain("Edit…");
  choose("Edit…");
  await settle();
  const input = document.querySelector<HTMLInputElement>(".zen-agent-question input")!;
  expect(input).not.toBeNull();
  expect(document.activeElement).toBe(input);
  input.value = "  ";
  input.form!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
  expect(askAgent).not.toHaveBeenCalled(); // an empty instruction sends nothing
  expect(document.querySelector(".zen-agent-question [role=alert]")!.textContent).toBe("Type an instruction.");
  input.value = "make it formal";
  input.form!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await settle();
  expect(askAgent).toHaveBeenCalledWith("", { action: "edit", title: "The Page", text: "Teh quick fox!", instruction: "make it formal" });
  ta.setSelectionRange(0, 0);
  emit("id1", "The quick fox.", true);
  btn("replace")!.click();
  expect(replaced).toEqual(["6-20:The quick fox."]);
});

test("a reader has no Edit…", async () => {
  const host = makeHost();
  mountPanel(host);
  const root = document.createElement("article");
  root.textContent = "Teh quick fox!";
  document.body.append(root);
  mountSelectionMenu({ doc: document, host, where: "reader", target: root, page: () => ({ path: "p.md", title: "P" }) });
  const sel = document.getSelection()!;
  const r = document.createRange();
  r.selectNodeContents(root);
  sel.removeAllRanges();
  sel.addRange(r);
  root.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }));
  await settle();
  expect(menuItems().map((x) => x.textContent)).not.toContain("Edit…");
  expect(menuItems().map((x) => x.textContent)).toContain("Fix…");
});

// ---- Phase 2f: Insert (behaviour 74), the check of an answer (77), the dialog (78)

const NOTE_PAGE = "# A\n\nOne.\n\n## B\n\nTwo.\n";
const lineAt = (text: string, line: number) => ({ start: lineStart(text, line), end: lineStart(text, line) + text.split("\n")[line - 1].length });
/** The origin of an insert after line `line`: what the editor captured is that line, to see that it is still there. */
function insertOrigin(value: { text: string }, line: number, o: Partial<AgentOrigin> = {}): AgentOrigin & { replaced: string[] } {
  const range = lineAt(value.text, line);
  return editorOrigin(value, range, o);
}
const insertReq = (line: number, o: Partial<AgentRequest> = {}): AgentRequest => ({ action: "insert", title: "A", text: NOTE_PAGE, instruction: "add a note", line, path: "docs/page.md", page: NOTE_PAGE, ...o });

test("Insert at Line n puts the answer after that line, on lines of its own, as one undo step", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: NOTE_PAGE };
  const origin = insertOrigin(value, 3);
  const e = s.ask(insertReq(3), origin);
  await settle();
  expect(blocks()[0].querySelector(".zen-agent-block-title")!.textContent).toBe("Insert · claude");
  emit("id1", "<think>hm</think>```markdown\nA note.\n```\n", true);
  await settle();
  expect(s.answer(e)).toBe("A note.\n"); // cleaned as an edit's answer is
  const b = btn("replace")!;
  expect(b.textContent).toBe("Insert at Line 3");
  expect(b.disabled).toBe(false);
  b.click();
  const at = lineAt(NOTE_PAGE, 3).end;
  expect(origin.replaced).toEqual([`${at}-${at}:\n\nA note.`]); // one call: one undo step; nothing is removed
  expect(value.text).toBe("# A\n\nOne.\n\nA note.\n\n## B\n\nTwo.\n");
  expect(s.replace(e)).not.toBe("replaced"); // once
  expect(btn("replace")!.disabled).toBe(true);
});

test("Insert is off, with The text has changed, when the line at that place is no longer the captured one", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: NOTE_PAGE };
  const origin = insertOrigin(value, 3);
  const e = s.ask(insertReq(3), origin);
  await settle();
  emit("id1", "A note.", true);
  await settle();
  expect(s.replaceState(e)).toEqual({ ok: true, why: "" });
  value.text = "# A\n\nOne, edited.\n\n## B\n\nTwo.\n"; // the line changed
  expect(s.replaceState(e)).toEqual({ ok: false, why: "The text has changed" });
  expect(s.replace(e)).toBe("changed");
  expect(origin.replaced).toEqual([]);
  // A line added before it moves the place: that is a change too.
  value.text = "New first line.\n" + NOTE_PAGE;
  expect(s.replaceState(e).ok).toBe(false);
  // Nothing before or after matters when the line is the same.
  value.text = NOTE_PAGE.replace("Two.", "Three.");
  expect(s.replaceState(e).ok).toBe(true);
  const why = tab().querySelector<HTMLElement>(".zen-agent-why");
  expect(why).not.toBeNull();
});

test("Insert on the first and last line, into an empty page, and after a blank line", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  for (const [text, line, answer, want] of [
    [NOTE_PAGE, 1, "Under the title.", "# A\n\nUnder the title.\n\nOne.\n\n## B\n\nTwo.\n"],
    [NOTE_PAGE, 7, "At the end.", "# A\n\nOne.\n\n## B\n\nTwo.\n\nAt the end.\n"],
    [NOTE_PAGE, 4, "After blank.", "# A\n\nOne.\n\nAfter blank.\n\n## B\n\nTwo.\n"],
    ["", 1, "First words.", "First words.\n"],
  ] as const) {
    const value = { text };
    const e = s.ask(insertReq(line), insertOrigin(value, line));
    await settle();
    emit(`id${++idOffset}`, answer, true);
    await settle();
    expect(s.replace(e)).toBe("replaced");
    expect(value.text).toBe(want);
  }
});
let idOffset = 0;
beforeEach(() => { idOffset = 0; });

test("an insert that failed, was cancelled or is empty is never offered; in the reader there is no Insert button", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: NOTE_PAGE };
  const failed = s.ask(insertReq(3), insertOrigin(value, 3));
  await settle();
  emit("id1", "partial", true, "Error: not signed in");
  await settle();
  expect(s.replaceState(failed).ok).toBe(false);
  expect(btn("replace")).toBeNull();
  const reader = s.ask(insertReq(3), readerOrigin());
  await settle();
  emit("id2", "text", true);
  await settle();
  expect(s.replaceState(reader).ok).toBe(false);
  expect(blocks()[0].querySelector('button[data-action="replace"]')).toBeNull();
  const empty = s.ask(insertReq(3), insertOrigin(value, 3));
  await settle();
  emit("id3", "<think>only thinking</think>", true);
  await settle();
  expect(empty.status).toBe("failed");
});

test("the limits of an insert: the instruction 4,000 characters; the section is context and may be a whole page", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: NOTE_PAGE };
  const e1 = s.ask(insertReq(3, { instruction: "q".repeat(4001) }), insertOrigin(value, 3));
  expect(e1.status).toBe("failed");
  expect(e1.error).toContain("4,000");
  const long = "é".repeat(48000);
  const e2 = s.ask(insertReq(3, { text: long }), insertOrigin(value, 3));
  expect(e2.status).not.toBe("failed"); // the context is cut by Go, not refused
});

// Behaviour 77: the check under an answer
const CHECKED = "# Guide\n\nTeh page has a typo.\n\nAnd more.\n";
let assistCheck: Mock<(...a: any[]) => Promise<any>>;
function checkHost(): KitHost {
  return { ...makeHost(), assistCheck: (...a: unknown[]) => assistCheck(...a) } as unknown as KitHost;
}
const checkEl = () => tab().querySelector<HTMLElement>(".zen-agent-check");
const later = () => { let resolve!: (v: any) => void; let reject!: (e: unknown) => void; const promise = new Promise<any>((a, b) => { resolve = a; reject = b; }); return { promise, resolve, reject }; };

test("when an edit's answer is complete the page with it in place is checked: Checking…, then only the new problems and the fixes", async () => {
  const host = checkHost();
  mountPanel(host);
  const s = session(host);
  const d = later();
  assistCheck = vi.fn(() => d.promise);
  const value = { text: CHECKED };
  const origin = editorOrigin(value, { start: 9, end: 29 }, { text: value.text.slice(9, 29) }); // "Teh page has a typo."
  const e = s.ask({ action: "edit", title: "Guide", text: value.text.slice(9, 29), instruction: "fix", target: "section", path: "docs/page.md", page: CHECKED, from: 3, to: 3 }, origin);
  await settle();
  emit("id1", "The page has a typo.", false);
  await settle();
  expect(assistCheck).not.toHaveBeenCalled(); // not while it streams
  expect(checkEl()).toBeNull();
  emit("id1", "", true);
  await settle();
  expect(e.status).toBe("done");
  // The page as it would be with the answer in place, against the page as it is.
  expect(assistCheck).toHaveBeenCalledTimes(1);
  const [path, before, after] = assistCheck.mock.calls[0];
  expect(path).toBe("docs/page.md");
  expect(before).toBe(CHECKED);
  expect(after).toBe(CHECKED.slice(0, 9) + "The page has a typo." + CHECKED.slice(29));
  expect(checkEl()!.textContent).toBe("Checking…");
  expect(btn("replace")!.disabled).toBe(false); // the list informs, it does not block
  d.resolve({ new: [{ line: 14, message: "lini: the figure does not compile" }], fixed: 2 });
  await settle();
  expect(checkEl()!.textContent).toBe("1 new problem: line 14: lini: the figure does not compile\n2 problems fixed");
  expect(btn("replace")!.disabled).toBe(false);
  // Drawing the block again does not check again.
  emit("id1", "", true);
  expect(assistCheck).toHaveBeenCalledTimes(1);
});

test("nothing new and nothing fixed shows no line; several new problems are listed; a failed check shows nothing", async () => {
  const host = checkHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: CHECKED };
  const ask1 = (answer: string, id: string) => {
    s.ask({ action: "edit", title: "Guide", text: CHECKED, instruction: "x", whole: true, target: "page", path: "docs/page.md", page: CHECKED }, wholeOrigin(value));
    return settle().then(() => { emit(id, answer, true); return settle(); });
  };
  assistCheck = vi.fn(async () => ({ new: [], fixed: 0 }));
  await ask1("One.\n", "id1");
  expect(checkEl()).toBeNull();
  assistCheck = vi.fn(async () => ({ new: [{ line: 3, message: "a" }, { line: 9, message: "b" }], fixed: 0 }));
  await ask1("Two.\n", "id2");
  expect(blocks()[0].querySelector(".zen-agent-check")!.textContent).toBe("2 new problems:\n  line 3: a\n  line 9: b");
  assistCheck = vi.fn(async () => { throw new Error("vale is broken"); });
  await ask1("Three.\n", "id3");
  expect(blocks()[0].querySelector(".zen-agent-check")).toBeNull();
  expect(blocks()[0].textContent).not.toContain("vale is broken");
});

test("an insert is checked on the page with the text inserted; a request with no path, a reader, a failed answer or no host call is not", async () => {
  const host = checkHost();
  mountPanel(host);
  const s = session(host);
  assistCheck = vi.fn(async () => ({ new: [], fixed: 1 }));
  const value = { text: NOTE_PAGE };
  s.ask(insertReq(3), insertOrigin(value, 3));
  await settle();
  emit("id1", "A note.", true);
  await settle();
  expect(assistCheck).toHaveBeenCalledWith("docs/page.md", NOTE_PAGE, "# A\n\nOne.\n\nA note.\n\n## B\n\nTwo.\n");
  expect(blocks()[0].querySelector(".zen-agent-check")!.textContent).toBe("1 problem fixed");
  // No path: an edit from the menu, as in phase 2e: not checked.
  assistCheck.mockClear();
  s.ask({ action: "edit", title: "A", text: "Two.", instruction: "x" }, insertOrigin({ text: NOTE_PAGE }, 7));
  await settle();
  emit("id2", "Three.", true);
  await settle();
  expect(assistCheck).not.toHaveBeenCalled();
  // A failed answer.
  s.ask(insertReq(3), insertOrigin({ text: NOTE_PAGE }, 3));
  await settle();
  emit("id3", "x", true, "Error: failed");
  await settle();
  expect(assistCheck).not.toHaveBeenCalled();
  // The reader has no place to put it.
  s.ask(insertReq(3), readerOrigin());
  await settle();
  emit("id4", "x", true);
  await settle();
  expect(assistCheck).not.toHaveBeenCalled();
  // A host that cannot check shows no line and does not fail.
  const plain = makeHost();
  const s2 = agentSession(document, plain);
  sessions.push(s2);
  s2.ask(insertReq(3), insertOrigin({ text: NOTE_PAGE }, 3));
  await settle();
});

// Behaviour 78: the first-use dialog shows all that is sent
test("the dialog of an edit or insert shows the whole prompt from Go, guide and facts included, and the request it was built for", async () => {
  agentList = [{ ...LOCAL, default: true }];
  askAgent = vi.fn(async () => { throw new Error(`${AGENT_NOT_ALLOWED}: local`); });
  const full = "You are helping.\n\nBlocks this page can use:\n" + "x".repeat(60000) + "\n\nfolder/page.md — A page\n\nTHE END";
  agentPrompt = vi.fn(async () => full);
  const s = session();
  const request = insertReq(3);
  s.ask(request, insertOrigin({ text: NOTE_PAGE }, 3));
  await settle();
  const d = dialog()!;
  expect(d.querySelector(".zen-agent-sent")!.textContent).toBe(full); // not cut, not rebuilt
  expect(agentPrompt).toHaveBeenCalledWith(request); // with the path, the page and the line: Go finds the guide and the facts
});

// The thread stays at the bottom when it was there: the buttons and the check line of a finished answer are in view.
test("a thread at the bottom stays there when the answer ends and when the check line appears; one scrolled up stays put", async () => {
  const host = checkHost();
  mountPanel(host).ap.open();
  const s = session(host);
  const thread = tab().querySelector<HTMLElement>(".zen-agent-thread")!;
  let top = 0;
  Object.defineProperty(thread, "scrollHeight", { value: 1000, configurable: true });
  Object.defineProperty(thread, "clientHeight", { value: 200, configurable: true });
  Object.defineProperty(thread, "scrollTop", { get: () => top, set: (v: number) => { top = v; }, configurable: true });
  const d = later();
  assistCheck = vi.fn(() => d.promise);
  const value = { text: NOTE_PAGE };
  s.ask(insertReq(3), insertOrigin(value, 3));
  await settle();
  top = 800; // at the bottom
  emit("id1", "A note.", true);
  await settle();
  expect(top).toBe(1000);
  top = 800;
  d.resolve({ new: [], fixed: 1 });
  await settle();
  expect(checkEl()!.textContent).toBe("1 problem fixed");
  expect(top).toBe(1000);
  // Scrolled up: left alone.
  assistCheck = vi.fn(async () => ({ new: [], fixed: 1 }));
  s.ask(insertReq(3), insertOrigin({ text: NOTE_PAGE }, 3));
  await settle();
  top = 100;
  emit("id2", "Another.", true);
  await settle();
  expect(top).toBe(100);
});


// ---- phase 2g: answers in markdown (behaviour 85)

const htmlPage = (html: string): Page => ({
  path: "docs/page.md", title: "T", html, frontmatter: {}, breadcrumb: [], assets: { css: [], js: [] }, warnings: [],
  layout: { name: "article", source: "" },
});
const renderedPreview = () => vi.fn(async (_p: string, md: string) => htmlPage(`<p class="rendered">${md.replace(/\*\*(.+?)\*\*/g, "<strong>$1</strong>")}</p>`));

test("a finished answer of Explain, Ask or the box is rendered by the host; while it streams it is plain text", async () => {
  previewFn = renderedPreview();
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const e = s.ask(req({ action: "explain", text: "Teh" }), readerOrigin());
  await settle();
  emit("id1", "It is **bold**");
  await settle();
  expect(answer()!.textContent).toBe("It is **bold**"); // plain while running
  expect(answer()!.querySelector(".zen-page")).toBeNull();
  expect(previewFn).not.toHaveBeenCalled();
  emit("id1", "", true);
  await settle();
  expect(previewFn).toHaveBeenCalledWith("docs/page.md", "It is **bold**");
  const rendered = answer()!.querySelector(".zen-page")!;
  expect(rendered.querySelector("strong")!.textContent).toBe("bold");
  expect(answer()!.textContent).not.toContain("**");
  // Copy gives the source, not the rendered text
  btn("copy")!.click();
  await settle();
  expect(clip).toEqual(["It is **bold**"]);
  expect(s.answer(e)).toBe("It is **bold**");
});

test("an answer that cannot be rendered keeps its plain text; Fix and the reasoning are never rendered", async () => {
  previewFn = vi.fn(async () => { throw new Error("no render"); });
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  s.ask(req({ action: "ask", question: "why?" }), readerOrigin());
  await settle();
  emit("id1", "<think>hmm **x**</think>The *answer*", true);
  await settle();
  expect(previewFn).toHaveBeenCalledWith("docs/page.md", "The *answer*"); // the reasoning is not part of it
  expect(answer()!.textContent).toBe("The *answer*");
  expect(answer()!.querySelector(".zen-page")).toBeNull();
  expect(tab().querySelector(".zen-agent-thinking-text")!.textContent).toBe("hmm **x**");
  // Fix gives text for Replace: plain
  previewFn.mockClear();
  s.ask(req({ action: "fix" }), readerOrigin());
  await settle();
  emit("id2", "Fixed **text**", true);
  await settle();
  expect(previewFn).not.toHaveBeenCalled();
});

test("a rendered answer's links: a page of the folder opens, others go to the external check", async () => {
  previewFn = vi.fn(async () => htmlPage('<p><a data-zen-link="internal" data-path="a/b.md" data-anchor="x" href="/q">in</a> <a data-zen-link="external" href="https://example.com">out</a></p>'));
  const host = makeHost();
  const layout = createLayout();
  document.body.append(layout.el);
  const openPage = vi.fn();
  const ap = createAgentPanel({ doc: document, host, layout, openPage });
  panels.push(ap);
  ap.open();
  const s = session(host);
  s.ask(req({ action: "explain" }), readerOrigin());
  await settle();
  emit("id1", "see links", true);
  await settle();
  const links = answer()!.querySelectorAll("a");
  links[0].dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
  expect(openPage).toHaveBeenCalledWith("a/b.md", "x");
  links[1].dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
  expect(openExternal).toHaveBeenCalledWith("https://example.com");
});

test("echoed markers are removed from what Copy, Replace and the answer give", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const m = "ZENMARK-DATA-0123456789abcdef01234567";
  const e = s.ask(req({ action: "fix", text: "Teh" }), readerOrigin());
  await settle();
  emit("id1", `Fixed text\n${m}\nmore\n`, true);
  await settle();
  expect(s.answer(e)).toBe("Fixed text\nmore\n");
  expect(answer()!.textContent).toBe("Fixed text\nmore\n");
});

// ---- phase 2g: the lines that change (behaviours 86 and 87)

const headerText = () => tab().querySelector(".zen-agent-change-head")?.textContent ?? "";
const diffText = () => Array.from(tab().querySelectorAll(".zen-diff-row")).map((r) => `${r.querySelector(".zen-diff-mark")!.textContent}${r.querySelector(".zen-diff-n")!.textContent} ${r.querySelector(".zen-diff-text")!.textContent}`);

test("an Edit of the whole page shows the lines it changes, with a Preview toggle", async () => {
  previewFn = renderedPreview();
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: PAGE };
  s.ask(editReq(), wholeOrigin(value));
  await settle();
  emit("id1", "# Guide\n\nThe page has a typo.\n\nAnd more.\n", true);
  await settle();
  expect(headerText()).toBe("Whole page: 1 removed, 1 added");
  expect(diffText()).toEqual([" 1 # Guide", " 2 ", "−3 Teh page has a typo.", "+3 The page has a typo.", " 4 ", " 5 And more."]);
  expect(tab().querySelector(".zen-agent-diff")).not.toBeNull();
  // the toggle shows the new text, rendered, instead
  const toggle = btn("preview")!;
  expect(toggle.textContent).toBe("Preview");
  expect(toggle.getAttribute("aria-pressed")).toBe("false");
  toggle.click();
  await settle();
  expect(previewFn).toHaveBeenCalledWith("docs/page.md", "# Guide\n\nThe page has a typo.\n\nAnd more.\n");
  expect(tab().querySelector(".zen-agent-diff")).toBeNull();
  expect(tab().querySelector(".zen-agent-answer .zen-page")).not.toBeNull();
  // the block carries the class the panel's size rules match, as an Ask answer's does
  expect(tab().querySelector(".zen-page.zen-agent-rendered")).not.toBeNull();
  expect(btn("preview")!.getAttribute("aria-pressed")).toBe("true");
  btn("preview")!.click();
  await settle();
  expect(tab().querySelector(".zen-agent-diff")).not.toBeNull();
  // Copy still gives the new text as it is
  btn("copy")!.click();
  await settle();
  expect(clip).toEqual(["# Guide\n\nThe page has a typo.\n\nAnd more.\n"]);
});

test("an Edit of a selection says its lines; a section says its heading; without a Preview from the host there is no toggle", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const doc = { text: "# Top\n\n## Install\n\nOld one.\nOld two.\n\n## Last\n" };
  const origin = editorOrigin(doc, { start: 7, end: 38 }, { text: "## Install\n\nOld one.\nOld two.\n\n", whole: false });
  s.ask({ action: "edit", title: "T", text: "## Install\n\nOld one.\nOld two.\n\n", instruction: "x", target: "section", path: "docs/page.md", from: 3, to: 7 }, origin);
  await settle();
  emit("id1", "## Install\n\nNew one.\n\n", true);
  await settle();
  expect(headerText()).toBe("Section Install, lines 3–7: 2 removed, 1 added");
  expect(btn("preview")).toBeNull();
  const value = { text: "Teh quick fox jumps" };
  s.ask(req({ action: "edit", instruction: "fix", from: 1, to: 1, path: "docs/page.md" }), editorOrigin(value, { start: 0, end: 13 }, { text: "Teh quick fox" }));
  await settle();
  emit("id2", "The quick fox", true);
  await settle();
  expect(blocks()[0].querySelector(".zen-agent-change-head")!.textContent).toBe("Line 1: 1 removed, 1 added");
});

test("an Insert shows how many lines it adds and where, rendered, with a Source toggle", async () => {
  previewFn = renderedPreview();
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: NOTE_PAGE };
  s.ask(insertReq(3), insertOrigin(value, 3));
  await settle();
  emit("id1", "A **note**.\n\nTwo paragraphs.\n", true);
  await settle();
  expect(headerText()).toBe("Adds 3 lines at line 3");
  expect(tab().querySelector(".zen-agent-answer .zen-page strong")!.textContent).toBe("note");
  expect(tab().querySelector(".zen-page.zen-agent-rendered strong")).not.toBeNull(); // the class the size rules match
  const source = btn("source")!;
  expect(source.textContent).toBe("Source");
  expect(source.getAttribute("aria-pressed")).toBe("false");
  source.click();
  await settle();
  expect(tab().querySelector(".zen-agent-answer .zen-page")).toBeNull();
  expect(answer()!.textContent).toBe("A **note**.\n\nTwo paragraphs.\n");
  expect(btn("source")!.getAttribute("aria-pressed")).toBe("true");
});

test("the header's range selects the lines in the editor, and is off when the text has changed", async () => {
  const host = makeHost();
  mountPanel(host);
  const s = session(host);
  const value = { text: PAGE };
  const origin = wholeOrigin(value);
  s.ask(editReq(), origin);
  await settle();
  emit("id1", "# Guide\n\nThe page has a typo.\n\nAnd more.\n", true);
  await settle();
  const lines = btn("show-lines")!;
  expect(lines.textContent).toBe("Whole page");
  expect(lines.disabled).toBe(false);
  lines.click();
  expect(origin.selected).toEqual([`0-${PAGE.length}`]); // selected and revealed by the editor, nothing changed
  expect(value.text).toBe(PAGE);
  // the text changes: the button is off and says why
  value.text = "Something else entirely.\n";
  document.dispatchEvent(new Event("input"));
  expect(btn("show-lines")!.disabled).toBe(true);
  expect(btn("show-lines")!.title).toBe("The text has changed");
  btn("show-lines")!.click();
  expect(origin.selected).toHaveLength(1);
  // an origin that cannot select leaves plain text in the header
  const plain = { text: PAGE };
  const noSelect = wholeOrigin(plain, { select: undefined });
  s.ask(editReq(), noSelect);
  await settle();
  emit("id2", "# Guide\n\nNew.\n", true);
  await settle();
  expect(blocks()[0].querySelector('button[data-action="show-lines"]')).toBeNull();
  expect(blocks()[0].querySelector(".zen-agent-change-head")!.textContent).toMatch(/^Whole page: /);
});


// ---- behaviour 90: rendered as it streams

/** A preview whose renders are held until the test lets each one go: the calls, and a way to finish or fail one. */
function heldPreview() {
  const calls: { md: string; ok: (html?: string) => void; fail: () => void }[] = [];
  previewFn = vi.fn((_p: string, md: string) => new Promise<Page>((resolve, reject) => {
    calls.push({ md, ok: (html) => resolve(htmlPage(html ?? `<p class="rendered">${md}</p>`)), fail: () => reject(new Error("no render")) });
  }));
  return calls;
}
const heads = () => Array.from(answer()!.querySelectorAll(".zen-page")).map((n) => n.textContent);
const tailText = () => answer()!.querySelector(".zen-agent-stream-tail")?.textContent ?? "";

async function streaming(host = makeHost(), action: AgentRequest["action"] = "explain") {
  vi.useFakeTimers();
  mountPanel(host);
  const s = session(host);
  const e = s.ask(req({ action }), readerOrigin());
  await settle();
  return { s, e };
}

test("while it streams, the finished blocks are rendered and the block being written is plain text below", async () => {
  previewFn = renderedPreview();
  await streaming();
  emit("id1", "First **a**\n\nSecond **b**");
  await settle();
  expect(previewFn).toHaveBeenCalledTimes(1);
  expect(previewFn).toHaveBeenCalledWith("docs/page.md", "First **a**\n\n");
  expect(answer()!.querySelectorAll(".zen-page.zen-agent-rendered")).toHaveLength(1);
  expect(answer()!.querySelector(".zen-page strong")!.textContent).toBe("a");
  expect(tailText()).toBe("Second **b**"); // plain: the marks are still there
  expect(answer()!.getAttribute("aria-busy")).toBe("true");
});

test("an open fence stays in the plain tail; no blank line yet renders nothing", async () => {
  previewFn = renderedPreview();
  await streaming();
  emit("id1", "One line\nand another");
  await settle();
  expect(previewFn).not.toHaveBeenCalled();
  emit("id1", "\n\n```js\nlet a;\n\nlet b;");
  await settle();
  expect(previewFn).toHaveBeenCalledTimes(1);
  expect(previewFn).toHaveBeenLastCalledWith("docs/page.md", "One line\nand another\n\n");
  expect(tailText()).toBe("```js\nlet a;\n\nlet b;");
});

test("renders are at most one every 250 ms; text that arrives in between waits for the next one", async () => {
  previewFn = renderedPreview();
  await streaming();
  emit("id1", "A\n\n");
  await settle();
  expect(previewFn).toHaveBeenCalledTimes(1);
  emit("id1", "B\n\n");
  await settle();
  emit("id1", "C\n\nD");
  await settle();
  expect(previewFn).toHaveBeenCalledTimes(1); // too soon
  await vi.advanceTimersByTimeAsync(249);
  expect(previewFn).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(1);
  await settle();
  expect(previewFn).toHaveBeenCalledTimes(2);
  expect(previewFn).toHaveBeenLastCalledWith("docs/page.md", "A\n\nB\n\nC\n\n"); // the two pieces in one render
  expect(tailText()).toBe("D");
  await vi.advanceTimersByTimeAsync(1000);
  await settle();
  expect(previewFn).toHaveBeenCalledTimes(2); // the head has not changed: nothing to render
});

test("one render at a time: text during a render waits, and the shown render is never blank", async () => {
  const calls = heldPreview();
  await streaming();
  emit("id1", "A\n\nB");
  await settle();
  expect(calls).toHaveLength(1);
  expect(heads()).toEqual([]); // the first one is not ready: the plain text is there
  expect(answer()!.textContent).toContain("A");
  emit("id1", "\n\nC");
  await vi.advanceTimersByTimeAsync(2000);
  await settle();
  expect(calls).toHaveLength(1); // still the one render
  calls[0].ok();
  await settle();
  expect(heads()).toEqual(["A\n\n"]);
  expect(calls).toHaveLength(2); // the text that waited is rendered now, 250 ms after the last render started
  expect(calls[1].md).toBe("A\n\nB\n\n");
  expect(heads()).toEqual(["A\n\n"]); // the old render stays until the new one is ready
  expect(answer()!.textContent).toContain("A");
  calls[1].ok();
  await settle();
  expect(heads()).toEqual(["A\n\nB\n\n"]);
  expect(tailText()).toBe("C");
});

test("the final text is rendered whole once the answer ends, and Copy gives the markdown", async () => {
  previewFn = renderedPreview();
  const { s, e } = await streaming();
  emit("id1", "A **a**\n\nB **b**");
  await settle();
  emit("id1", "\n\nC **c**", true);
  await settle();
  expect(previewFn).toHaveBeenLastCalledWith("docs/page.md", "A **a**\n\nB **b**\n\nC **c**");
  expect(answer()!.querySelectorAll(".zen-page")).toHaveLength(1);
  expect(answer()!.querySelectorAll("strong")).toHaveLength(3);
  expect(answer()!.querySelector(".zen-agent-stream-tail")).toBeNull();
  btn("copy")!.click();
  await settle();
  expect(clip).toEqual(["A **a**\n\nB **b**\n\nC **c**"]);
  expect(s.answer(e)).toBe("A **a**\n\nB **b**\n\nC **c**");
});

test("a render that fails keeps the last good one and the plain tail", async () => {
  const calls = heldPreview();
  await streaming();
  emit("id1", "A\n\nB");
  await settle();
  calls[0].ok();
  await settle();
  emit("id1", "\n\nC");
  await vi.advanceTimersByTimeAsync(250);
  await settle();
  expect(calls).toHaveLength(2);
  calls[1].fail();
  await settle();
  expect(heads()).toEqual(["A\n\n"]);
  expect(tailText()).toBe("B\n\nC"); // what is not rendered is plain
  emit("id1", "\n\nD");
  await vi.advanceTimersByTimeAsync(250);
  await settle();
  expect(calls).toHaveLength(3); // the next piece tries again
});

test("a render that is late when the answer has ended is ignored", async () => {
  const calls = heldPreview();
  await streaming();
  emit("id1", "Old\n\nstill");
  await settle();
  emit("id1", " going", true);
  await settle();
  expect(calls.map((c) => c.md)).toEqual(["Old\n\n", "Old\n\nstill going"]);
  calls[0].ok('<p class="rendered">STALE</p>');
  await settle();
  expect(answer()!.textContent).not.toContain("STALE");
  calls[1].ok('<p class="rendered">FINAL</p>');
  await settle();
  expect(heads()).toEqual(["FINAL"]);
  expect(answer()!.textContent).not.toContain("STALE");
});

test("renders that are late after the answer is cleared are ignored", async () => {
  const calls = heldPreview();
  const { s } = await streaming();
  emit("id1", "Old\n\nstill");
  await settle();
  emit("id1", " going", true); // the end: the final render is held too
  await settle();
  s.clear("requests"); // a finished request can be cleared; the renders are still out
  await settle();
  expect(tab().querySelector(".zen-agent-block")).toBeNull();
  for (const c of calls) c.ok();
  await settle();
  await vi.advanceTimersByTimeAsync(1000);
  await settle();
  expect(tab().querySelector(".zen-page")).toBeNull();
  expect(calls).toHaveLength(2);
});

test("Fix, Edit and the reasoning stay plain while they stream", async () => {
  previewFn = renderedPreview();
  await streaming(makeHost(), "fix");
  emit("id1", "A\n\nB");
  await settle();
  expect(previewFn).not.toHaveBeenCalled();
  expect(answer()!.querySelector(".zen-page")).toBeNull();
  expect(answer()!.textContent).toBe("A\n\nB");
});

test("the thinking fold stays plain while the answer is rendered", async () => {
  previewFn = renderedPreview();
  await streaming();
  emit("id1", "<think>hmm **x**\n\nmore</think>A **a**\n\nB");
  await settle();
  expect(previewFn).toHaveBeenCalledWith("docs/page.md", "A **a**\n\n");
  expect(tab().querySelector(".zen-agent-thinking-text")!.textContent).toBe("hmm **x**\n\nmore");
  expect(tab().querySelector(".zen-agent-thinking-text .zen-page")).toBeNull();
});
