// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, test, vi, type Mock } from "vitest";
import { AGENT_NOT_ALLOWED, type AgentInfo, type AgentOutput, type AgentRequest, type KitHost } from "../host";
import { createInspector } from "../inspector";
import type { MenuEntry } from "../nav/menu";
import { agentSession, MAX_AGENT_TEXT, OPEN_AGENT_SETTINGS, type AgentOrigin, type AgentSession } from "./ask";
import { selectionEntries, type SelectionActions, type SelectionContext } from "./entries";
import { mountSelectionMenu } from "./index";

const FEATURES = ["reader", "nav", "find", "editor", "inspector", "agents"];
const AGENT: AgentInfo = { id: "claude", command: "/opt/homebrew/bin/claude -p --restricted", found: true, default: true, allowed: true, preset: true };
const LOCAL: AgentInfo = { id: "local", command: "/opt/my-agent --stdin (env: MY_AGENT_HOME)", found: true, default: false, allowed: false, preset: false };

let listeners: Set<(e: AgentOutput) => void>;
let askAgent: Mock<(...a: any[]) => any>;
let cancelAgent: Mock<(...a: any[]) => any>;
let allowAgent: Mock<(...a: any[]) => any>;
let agentPrompt: Mock<(...a: any[]) => any>;
let agentList: AgentInfo[];
let nextId = 0;
let clip: string[];
let sessions: AgentSession[];

function makeHost(features = FEATURES): KitHost {
  return {
    build: { features } as KitHost["build"],
    agents: async () => agentList,
    askAgent: (...a: unknown[]) => askAgent(...a),
    cancelAgent: (...a: unknown[]) => cancelAgent(...a),
    allowAgent: (...a: unknown[]) => allowAgent(...a),
    agentPrompt: (...a: unknown[]) => agentPrompt(...a),
    openEditor: vi.fn(async () => undefined),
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
  clip = [];
  sessions = [];
  askAgent = vi.fn(async () => `id${++nextId}`);
  cancelAgent = vi.fn(async () => undefined);
  allowAgent = vi.fn(async () => undefined);
  agentPrompt = vi.fn(async (r: AgentRequest) => `PROMPT for ${r.action}: ${r.text}`);
  Object.defineProperty(navigator, "clipboard", { value: { writeText: async (t: string) => { clip.push(t); } }, configurable: true });
  Object.defineProperty(window, "innerWidth", { value: 900, configurable: true });
  Object.defineProperty(window, "innerHeight", { value: 700, configurable: true });
});
afterEach(() => {
  for (const s of sessions) s.destroy();
  document.getSelection()?.removeAllRanges();
  vi.useRealTimers();
});

const req = (o: Partial<AgentRequest> = {}): AgentRequest => ({ action: "fix", title: "The Page", text: "Teh quick fox", ...o });
function editorOrigin(value: { text: string }, range = { start: 6, end: 19 }, o: Partial<AgentOrigin> = {}): AgentOrigin & { replaced: string[] } {
  const replaced: string[] = [];
  return {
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
function inspector(host = makeHost()) {
  const i = createInspector({ doc: document, host: host as never, pageWarnings: true });
  document.body.append(i.el);
  i.setPage("docs/page.md", { path: "docs/page.md", title: "The Page", html: "<p>x</p>", frontmatter: {}, breadcrumb: [], assets: { css: [], js: [] }, warnings: [], layout: { name: "article", source: "" }, structure: [] } as never, document.createElement("div"));
  return i;
}
const tab = () => document.querySelector<HTMLElement>('[data-section="agent"]')!;
const rows = () => Array.from(tab().querySelectorAll<HTMLElement>(".zen-agent-row"));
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

// ---- the tab (behaviours 25, 27, 28; UI)

test("the Agent tab has no requests at first: the empty text is in the left column", () => {
  inspector();
  expect(tab().querySelector(".zen-panel-col-main .zen-panel-empty-title")?.textContent).toBe("No requests yet");
  expect(tab().querySelector(".zen-panel-col-side")?.textContent).toBe("");
  expect(tab().querySelector(".zen-panel-sep")).not.toBeNull(); // the panel's two resizable columns
});

test("the tab is there with the feature and not without it", () => {
  inspector(makeHost(["reader", "inspector"]));
  expect(document.querySelector('[data-section="agent"]')).toBeNull();
  document.body.replaceChildren();
  inspector();
  expect(document.querySelector('[role="tab"][data-tab="agent"]')?.textContent).toContain("Agent");
});

test("a request shows in the tab: the list on the left, newest first, the text and answer on the right", async () => {
  const host = makeHost();
  inspector(host);
  const s = session(host);
  s.ask(req({ action: "explain", text: "first text" }), readerOrigin({ text: "first text" }));
  await settle();
  emit("id1", "", true, "");
  s.ask(req({ action: "fix", text: "second text" }), editorOrigin({ text: "xx second text yy" }, { start: 3, end: 14 }));
  await settle();
  expect(rows()).toHaveLength(2);
  expect(rows()[0].textContent).toContain("Fix");
  expect(rows()[0].textContent).toContain("second text");
  expect(rows()[1].textContent).toContain("Explain");
  expect(rows()[0].querySelector(".zen-agent-row-status")?.textContent).toBe("Running");
  expect(tab().textContent).toContain("second text");
  // the second request is the chosen one; the first is chosen by a click
  rows()[1].click();
  expect(rows()[1].getAttribute("aria-selected")).toBe("true");
  expect(tab().querySelector(".zen-panel-col-side")?.textContent).toContain("first text");
});

test("the answer is plain text in a region that announces its end, not each piece", async () => {
  const host = makeHost();
  inspector(host);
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
  expect(tab().querySelector(".zen-panel-col-side")!.innerHTML).not.toContain("<img");
});

test("a request opens the Inspector on the Agent tab", async () => {
  const host = makeHost();
  const i = inspector(host);
  expect(i.isOpen).toBe(false);
  const s = session(host);
  s.ask(req(), readerOrigin());
  await settle();
  expect(i.isOpen).toBe(true);
  expect(document.querySelector('[role="tab"][data-tab="agent"]')?.getAttribute("aria-selected")).toBe("true");
});

test("buttons: Cancel while it runs; then Copy; Replace in the editor; Open in Editor in the reader", async () => {
  const host = makeHost();
  inspector(host);
  const s = session(host);
  const value = { text: "012345Teh quick fox!" };
  s.ask(req(), editorOrigin(value));
  await settle();
  expect(btn("cancel")).not.toBeNull();
  expect(btn("copy")).toBeNull();
  expect(btn("replace")).toBeNull();
  emit("id1", "The quick fox.", true);
  expect(btn("cancel")).toBeNull();
  expect(btn("retry")).toBeNull();
  btn("copy")!.click();
  await settle();
  expect(clip).toEqual(["The quick fox."]);
  expect(btn("open-editor")).toBeNull();
  expect(btn("replace")!.disabled).toBe(false);
  btn("replace")!.click();
  expect(value.text).toBe("012345The quick fox.!");
});

test("the disabled Replace says why through aria-describedby, and follows the editor's text", async () => {
  const host = makeHost();
  inspector(host);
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

test("in the reader Fix and Ask offer Copy and Open in Editor, never Replace; Explain offers Copy only", async () => {
  const host = makeHost();
  inspector(host);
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
  expect(btn("replace")).toBeNull();
  expect(btn("open-editor")).not.toBeNull();
  s.ask(req({ action: "explain" }), readerOrigin({ openEditor: open }));
  await settle();
  emit("id3", "it means", true);
  expect(btn("copy")).not.toBeNull();
  expect(btn("replace")).toBeNull();
  expect(btn("open-editor")).toBeNull();
});

test("a failed request shows the message and Try Again, and no Copy, Replace or Open in Editor", async () => {
  const host = makeHost();
  inspector(host);
  const s = session(host);
  s.ask(req(), editorOrigin({ text: "012345Teh quick fox!" }));
  await settle();
  emit("id1", "partial", true, "Error: not signed in");
  expect(message()!.textContent).toBe("Error: not signed in");
  expect(btn("retry")).not.toBeNull();
  for (const a of ["copy", "replace", "open-editor", "cancel"]) expect(btn(a), a).toBeNull();
  expect(rows()[0].querySelector(".zen-agent-row-status")?.textContent).toBe("Failed");
  btn("retry")!.click();
  await settle();
  expect(askAgent).toHaveBeenCalledTimes(2);
});

test("a cancelled request says so and offers Try Again", async () => {
  const host = makeHost();
  inspector(host);
  const s = session(host);
  s.ask(req(), readerOrigin());
  await settle();
  btn("cancel")!.click();
  await settle();
  expect(rows()[0].querySelector(".zen-agent-row-status")?.textContent).toBe("Cancelled");
  expect(btn("retry")).not.toBeNull();
  expect(btn("copy")).toBeNull();
});

test("a waiting request's row says so", async () => {
  const host = makeHost();
  inspector(host);
  const s = session(host);
  s.ask(req({ text: "a" }), readerOrigin());
  s.ask(req({ text: "b" }), readerOrigin());
  await settle();
  expect(rows()[0].querySelector(".zen-agent-row-status")?.textContent).toBe("Waiting");
});

test("rows are keyboard reachable: one tab stop, arrow keys move", async () => {
  const host = makeHost();
  inspector(host);
  const s = session(host);
  s.ask(req({ text: "a" }), readerOrigin());
  await settle();
  emit("id1", "x", true);
  s.ask(req({ text: "b" }), readerOrigin());
  await settle();
  const list = tab().querySelector<HTMLElement>('[role="listbox"]')!;
  expect(list.getAttribute("aria-label")).toBe("Agent requests");
  rows()[0].focus();
  rows()[0].dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowDown", bubbles: true }));
  expect(rows()[1].getAttribute("aria-selected")).toBe("true");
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

test("Explain in the menu asks the agent for the selected text and shows the Agent tab", async () => {
  const host = makeHost();
  const i = inspector(host);
  const { ta } = mountEditor(host);
  ta.setSelectionRange(6, 20);
  ta.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }));
  await settle();
  expect(menuItems().map((x) => x.textContent)).toEqual(expect.arrayContaining(["Explain", "Fix…", "Ask…"]));
  choose("Explain");
  await settle();
  expect(askAgent).toHaveBeenCalledWith("", { action: "explain", title: "The Page", text: "Teh quick fox!" });
  expect(i.isOpen).toBe(true);
  expect(rows()).toHaveLength(1);
});

test("Fix… in the editor can Replace, and the range is the one that was selected, whatever the live selection is", async () => {
  const host = makeHost();
  inspector(host);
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
  inspector(host);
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
