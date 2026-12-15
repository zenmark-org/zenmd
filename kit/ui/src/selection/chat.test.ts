// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, test, vi, type Mock } from "vitest";
import { AGENT_NOT_ALLOWED, type AgentInfo, type AgentOutput, type AgentRequest, type KitHost } from "../host";
import { createLayout } from "../shell/layout";
import { agentSession, AGENT_PANEL, createAgentPanel, type AgentPanel, type AgentSession } from "./ask";
import { insertionAfter, lineStart } from "./section";
import { cutPage, MAX_CHAT_HISTORY, MAX_CHAT_PAGE, MAX_CHAT_QUESTION, pageTitle, registerEditor, trimHistory, type EditorTarget } from "./chat";

// Phase 2d (behaviours 54 to 63): the box at the bottom of the Agent panel, the Page chip, the conversation.

const FEATURES = ["reader", "nav", "find", "editor", "inspector", "agents"];
const AGENT: AgentInfo = { id: "claude", command: "/opt/homebrew/bin/claude -p", found: true, default: true, allowed: true, preset: true, kind: "preset" };
const GUIDE = "# The Guide\n\nThe body of the guide.\n";

let listeners: Map<string, Set<(e: any) => void>>;
let askAgent: Mock<(...a: any[]) => any>;
let cancelAgent: Mock<(...a: any[]) => any>;
let allowAgent: Mock<(...a: any[]) => any>;
let agentPrompt: Mock<(...a: any[]) => any>;
let source: Mock<(path: string) => Promise<string>>;
let sources: Record<string, string>;
let agentList: AgentInfo[];
let nextId = 0;
let current: string | null;
let pageSubs: Set<() => void>;
let sessions: AgentSession[];
let panels: AgentPanel[];

function makeHost(): KitHost {
  return {
    build: { features: FEATURES } as KitHost["build"],
    agents: async () => agentList,
    askAgent: (...a: unknown[]) => askAgent(...a),
    cancelAgent: (...a: unknown[]) => cancelAgent(...a),
    allowAgent: (...a: unknown[]) => allowAgent(...a),
    agentPrompt: (...a: unknown[]) => agentPrompt(...a),
    source: (p: string) => source(p),
    openEditor: vi.fn(async () => undefined),
    on: (event: string, fn: (e: any) => void) => {
      const set = listeners.get(event) ?? new Set();
      set.add(fn);
      listeners.set(event, set);
      return () => set.delete(fn);
    },
  } as unknown as KitHost;
}
const fire = (event: string, payload: unknown) => listeners.get(event)?.forEach((fn) => fn(payload));
const emit = (id: string, text: string, done = false, error = "") => fire("agent:output", { id, text, done, error } satisfies AgentOutput);
const settle = async () => { for (let i = 0; i < 12; i++) await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); };
const showPage = (path: string | null) => { current = path; pageSubs.forEach((fn) => fn()); };

beforeEach(() => {
  document.body.replaceChildren();
  sessionStorage.clear();
  localStorage.clear();
  listeners = new Map();
  agentList = [AGENT];
  nextId = 0;
  sessions = [];
  panels = [];
  pageSubs = new Set();
  sources = { "docs/guide.md": GUIDE, "docs/other.md": "---\ntitle: From Front Matter\n---\nNo heading here.\n", "docs/plain.md": "Just words.\n" };
  current = "docs/guide.md";
  source = vi.fn(async (p: string) => { if (!(p in sources)) throw new Error("not a page"); return sources[p]; });
  askAgent = vi.fn(async () => `id${++nextId}`);
  cancelAgent = vi.fn(async () => undefined);
  allowAgent = vi.fn(async () => undefined);
  agentPrompt = vi.fn(async (r: AgentRequest) => `PROMPT ${r.action}: ${r.question ?? r.text}\n${r.page ?? ""}`);
  Object.defineProperty(navigator, "clipboard", { value: { writeText: async () => undefined }, configurable: true });
  Object.defineProperty(window, "innerWidth", { value: 900, configurable: true });
});
afterEach(() => {
  for (const p of panels) p.destroy();
  for (const s of sessions) s.destroy();
  vi.useRealTimers();
});

function mount(o: { pages?: boolean } = {}) {
  const host = makeHost();
  const layout = createLayout();
  document.body.append(layout.el);
  layout.el.getBoundingClientRect = () => ({ left: 0, right: 1400, top: 0, bottom: 0, width: 1400, height: 0, x: 0, y: 0, toJSON() {} });
  const ap = createAgentPanel({
    doc: document, host, layout,
    pages: o.pages === false ? undefined : { current: () => current, subscribe: (fn) => { pageSubs.add(fn); return () => pageSubs.delete(fn); } },
  });
  panels.push(ap);
  sessions.push(agentSession(document, host));
  ap.open();
  return { host, layout, ap, session: agentSession(document, host) };
}

const panel = () => document.querySelector<HTMLElement>('aside[aria-label="Agent"]')!;
const box = () => panel().querySelector<HTMLTextAreaElement>("textarea")!;
const send = () => panel().querySelector<HTMLButtonElement>('button[data-action="chat-send"]')!;
/** What is hidden is not there. */
const shown = <T extends HTMLElement>(e: T | null): T | null => (e && !e.hidden && !e.closest("[hidden]") ? e : null);
const stop = () => shown(panel().querySelector<HTMLButtonElement>('button[data-action="chat-stop"]'));
const chip = () => shown(panel().querySelector<HTMLButtonElement>("button.zen-chat-chip"));
const note = () => shown(panel().querySelector<HTMLElement>(".zen-chat-note"))?.textContent ?? "";
/** The blocks, newest first (the column itself has the oldest at the top). */
const blocks = () => Array.from(panel().querySelectorAll<HTMLElement>(".zen-agent-block")).reverse();
const newConversation = () => panel().querySelector<HTMLButtonElement>('button[data-action="new-conversation"]')!;
const key = (target: HTMLElement, k: string, o: KeyboardEventInit = {}) => {
  const e = new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true, ...o });
  target.dispatchEvent(e);
  return e;
};
function type(text: string) {
  box().value = text;
  box().dispatchEvent(new Event("input", { bubbles: true }));
}
const lastRequest = (): AgentRequest => askAgent.mock.calls.at(-1)![1] as AgentRequest;
/** Types a question and presses ↩, then lets the call go through. */
async function ask(q: string): Promise<string> {
  type(q);
  key(box(), "Enter");
  await settle();
  return `id${nextId}`;
}
/** The agent answers and ends. */
async function answer(id: string, text: string) {
  emit(id, text);
  emit(id, "", true);
  await settle();
}

// ---- pure helpers

test("the limits and the pure helpers", () => {
  expect([MAX_CHAT_PAGE, MAX_CHAT_QUESTION, MAX_CHAT_HISTORY]).toEqual([48000, 4000, 96000]);
  // The page is cut at 48,000 characters, counted as characters and not UTF-16 units.
  expect(cutPage("é".repeat(48000)).text).toBe("é".repeat(48000));
  expect(cutPage("é".repeat(48000)).cut).toBe(false);
  const emoji = "😀".repeat(48001);
  const cut = cutPage(emoji);
  expect(cut.cut).toBe(true);
  expect(Array.from(cut.text)).toHaveLength(48000);
  // The title is the first H1; the front matter's title only without an H1; the file name last.
  expect(pageTitle("# The Guide\n\nx", "docs/guide.md")).toBe("The Guide");
  expect(pageTitle("---\ntitle: FM\n---\n# Real Title\n", "a.md")).toBe("Real Title");
  expect(pageTitle("---\ntitle: From FM\n---\ntext\n", "a.md")).toBe("From FM");
  expect(pageTitle("---\ntitle: 'Quoted'\n---\ntext\n", "a.md")).toBe("Quoted");
  expect(pageTitle("words only", "docs/my-page.md")).toBe("my-page");
  // The oldest turns go first, past 96,000 characters.
  const t = (tag: string, n: number) => ({ question: tag + "q".repeat(n / 2 - 1), answer: "a".repeat(n / 2) });
  const kept = trimHistory([t("1", 40000), t("2", 40000), t("3", 40000)]);
  expect(kept.map((x) => x.question[0])).toEqual(["2", "3"]);
  expect(trimHistory([t("1", 48000), t("2", 48000)]).length).toBe(2); // 96,000 stays...
  expect(trimHistory([{ ...t("1", 48000) }, { ...t("2", 48000), answer: "a".repeat(24001) }]).length).toBe(1); // ...one more drops the oldest
  expect(trimHistory([t("1", 100000)])).toEqual([]);
});

// ---- behaviours 54 and 63: the box

test("the box is a labelled textarea at the bottom of the panel, with Send disabled while it is empty", async () => {
  mount();
  const ta = box();
  expect(ta).not.toBeNull();
  expect(ta.getAttribute("aria-label")).toBe("Ask the agent");
  expect(ta.placeholder).toBe("Ask about this page…");
  expect(send().textContent).toBe("Ask"); // the reader can only ask
  expect(send().disabled).toBe(true);
  type("   \n ");
  expect(send().disabled).toBe(true);
  type("What is this?");
  expect(send().disabled).toBe(false);
  expect(stop()).toBeNull();
  // The box is below the thread: last in the panel's body.
  const body = panel().querySelector(".zen-sidepanel-body")!;
  expect(body.lastElementChild!.contains(ta)).toBe(true);
});

test("↩ sends and ⇧↩ adds a new line", async () => {
  mount();
  type("line one");
  const shift = key(box(), "Enter", { shiftKey: true });
  expect(shift.defaultPrevented).toBe(false); // the textarea adds its new line
  expect(askAgent).not.toHaveBeenCalled();
  const composing = key(box(), "Enter", { isComposing: true });
  expect(composing.defaultPrevented).toBe(false); // an input method's own ↩
  expect(askAgent).not.toHaveBeenCalled();
  type("line one\nline two");
  const enter = key(box(), "Enter");
  expect(enter.defaultPrevented).toBe(true);
  await settle();
  expect(askAgent).toHaveBeenCalledTimes(1);
  expect(lastRequest().question).toBe("line one\nline two");
  expect(lastRequest().action).toBe("chat");
  expect(box().value).toBe(""); // cleared once sent
  // Send does the same.
  await answer("id1", "Done.");
  type("another");
  send().click();
  await settle();
  expect(askAgent).toHaveBeenCalledTimes(2);
});

test("the box grows with its text up to 8 lines, then scrolls", () => {
  mount();
  type("one");
  expect(Number(box().rows)).toBe(1);
  type("a\nb\nc");
  expect(Number(box().rows)).toBe(3);
  type(Array.from({ length: 12 }, (_, i) => `line ${i}`).join("\n"));
  expect(Number(box().rows)).toBe(8);
  expect(box().style.overflowY).toBe("auto");
  type("a\nb");
  expect(Number(box().rows)).toBe(2);
  expect(box().style.overflowY).not.toBe("auto");
  type("");
  expect(Number(box().rows)).toBe(1);
});

test("while a request runs Send is off and Stop is in its place; Stop cancels; the box stays usable", async () => {
  mount();
  const id = await ask("First?");
  expect(send().disabled).toBe(true);
  expect(send().hidden).toBe(true);
  expect(stop()).not.toBeNull();
  type("Second?");
  expect(send().disabled).toBe(true); // a request runs
  const enter = key(box(), "Enter");
  expect(enter.defaultPrevented).toBe(true); // no new line, and nothing sent
  await settle();
  expect(askAgent).toHaveBeenCalledTimes(1);
  expect(box().value).toBe("Second?");
  stop()!.click();
  await settle();
  expect(cancelAgent).toHaveBeenCalledWith(id);
  expect(stop()).toBeNull();
  expect(send().hidden).toBe(false);
  expect(send().disabled).toBe(false); // what was typed is there to send
});

test("the box keeps what was typed when the panel closes and opens", async () => {
  const { ap } = mount();
  type("half a question");
  ap.close();
  expect(document.querySelector('aside[aria-label="Agent"]')).toBeNull();
  ap.open();
  expect(box().value).toBe("half a question");
  expect(localStorage.length + sessionStorage.length).toBe(0); // never written anywhere
});

test("Esc in the box empties it when it has text, and closes the panel when it is empty", () => {
  const { ap } = mount();
  type("some text");
  const first = key(box(), "Escape");
  expect(first.defaultPrevented).toBe(true);
  expect(box().value).toBe("");
  expect(ap.isOpen()).toBe(true);
  key(box(), "Escape");
  expect(ap.isOpen()).toBe(false);
});

test("no agent set up: no box", async () => {
  agentList = [];
  mount();
  await settle();
  expect(panel().querySelector<HTMLElement>(".zen-chat")!.hidden).toBe(true);
});

// ---- behaviour 55: the Page chip

test("the Page chip follows the page shown, shows its title and toggles", async () => {
  mount();
  await settle();
  const c = chip()!;
  expect(c.textContent).toContain("Page: The Guide");
  expect(c.getAttribute("aria-pressed")).toBe("true");
  expect(source).toHaveBeenCalledWith("docs/guide.md");
  // Another page: the chip follows (a title from the front matter when there is no H1).
  showPage("docs/other.md");
  await settle();
  expect(chip()!.textContent).toContain("Page: From Front Matter");
  showPage("docs/plain.md");
  await settle();
  expect(chip()!.textContent).toContain("Page: plain");
  // No page open: no chip.
  showPage(null);
  await settle();
  expect(chip()).toBeNull();
  showPage("docs/guide.md");
  await settle();
  expect(chip()).not.toBeNull();
  // × leaves the page out; a click puts it back.
  chip()!.click();
  expect(chip()!.getAttribute("aria-pressed")).toBe("false");
  chip()!.click();
  expect(chip()!.getAttribute("aria-pressed")).toBe("true");
});

test("a path that is not a page has no chip", async () => {
  mount();
  showPage("docs/missing.md");
  await settle();
  expect(chip()).toBeNull();
});

// ---- behaviour 56: what a question sends

test("a question sends the title and the page's source with the chip on, and never the path", async () => {
  mount();
  await settle();
  await ask("What is this?");
  const r = lastRequest();
  expect(r).toMatchObject({ action: "chat", title: "The Guide", question: "What is this?", page: GUIDE });
  expect(r.text).toBe("");
  expect(r.history ?? []).toEqual([]);
  expect(JSON.stringify(askAgent.mock.calls)).not.toContain("docs/guide.md");
  expect(JSON.stringify(askAgent.mock.calls)).not.toContain("guide.md");
});

test("the chip off sends the question alone", async () => {
  mount();
  await settle();
  chip()!.click();
  await ask("Just a question");
  const r = lastRequest();
  expect(r.page).toBeUndefined();
  expect(r.question).toBe("Just a question");
});

test("with no page open nothing but the question goes", async () => {
  showPage(null);
  mount();
  await settle();
  await ask("Hello?");
  expect(lastRequest().page).toBeUndefined();
  expect(lastRequest().title).toBe("");
});

test("the page is sent as it is when the question is asked: the file's newest text, or the editor's draft", async () => {
  mount();
  await settle();
  sources["docs/guide.md"] = "# The Guide\n\nChanged on disk.\n";
  const id = await ask("First?");
  expect(lastRequest().page).toBe("# The Guide\n\nChanged on disk.\n");
  await answer(id, "ok");
  // The editor's unsaved text (page:draft) wins over the file.
  fire("page:draft", { path: "docs/guide.md", content: "# The Guide\n\nUnsaved words.\n" });
  const id2 = await ask("Second?");
  expect(lastRequest().page).toBe("# The Guide\n\nUnsaved words.\n");
  await answer(id2, "ok");
  // A draft of another page is not this page's.
  fire("page:draft", { path: "docs/other.md", content: "ELSEWHERE" });
  const id3 = await ask("Third?");
  expect(lastRequest().page).not.toContain("ELSEWHERE");
  expect(lastRequest().page).toContain("Unsaved words");
  await answer(id3, "ok");
  // The draft is gone (saved or discarded): back to the file.
  fire("page:draft", { path: "docs/guide.md", content: null });
  await ask("Fourth?");
  expect(lastRequest().page).toBe("# The Guide\n\nChanged on disk.\n");
});

test("a draft's heading is the chip's title", async () => {
  mount();
  await settle();
  fire("page:draft", { path: "docs/guide.md", content: "# A New Title\n\nx" });
  await settle();
  expect(chip()!.textContent).toContain("Page: A New Title");
});

test("a page over 48,000 characters is cut there, and the chip says so", async () => {
  sources["docs/guide.md"] = "# Big\n" + "é".repeat(50000);
  mount();
  await settle();
  expect(note()).toContain("Only the first 48,000 characters are sent");
  await ask("Summarise");
  const page = lastRequest().page!;
  expect(Array.from(page)).toHaveLength(48000);
  expect(page.startsWith("# Big\n")).toBe(true);
  // A short page has no note.
  showPage("docs/plain.md");
  await settle();
  expect(note()).not.toContain("48,000");
});

test("a question is at most 4,000 characters: over it Send is off and says why", async () => {
  mount();
  type("q".repeat(4000));
  expect(send().disabled).toBe(false);
  type("q".repeat(4001));
  expect(send().disabled).toBe(true);
  expect(note()).toContain("4,000");
  key(box(), "Enter");
  await settle();
  expect(askAgent).not.toHaveBeenCalled();
  type("q".repeat(4000));
  expect(note()).not.toContain("4,000");
  type("😀".repeat(4000)); // characters, not UTF-16 units
  expect(send().disabled).toBe(false);
});

// ---- behaviours 57 and 58: follow-ups remember

test("each new question sends the earlier turns, and the page once per question", async () => {
  mount();
  await settle();
  const a = await ask("First?");
  expect(lastRequest().history ?? []).toEqual([]);
  await answer(a, "One.");
  const b = await ask("Second?");
  // phase 2g: the first turn carries the page it saw; a turn that saw the same page as the one before carries none
  expect(lastRequest().history).toEqual([{ question: "First?", answer: "One.", page: GUIDE }]);
  expect(lastRequest().page).toBe(GUIDE);
  await answer(b, "Two.");
  await ask("Third?");
  expect(lastRequest().history).toEqual([{ question: "First?", answer: "One.", page: GUIDE }, { question: "Second?", answer: "Two." }]);
  expect(lastRequest().page).toBe(GUIDE);
  // The page goes once in the turns, whatever their number.
  expect(JSON.stringify(lastRequest().history).split("body of the guide")).toHaveLength(2);
});

test("a failed or cancelled turn is not kept", async () => {
  mount();
  await settle();
  const a = await ask("Fails?");
  emit(a, "", true, "The agent said no.");
  await settle();
  const b = await ask("Cancelled?");
  stop()!.click();
  await settle();
  expect(cancelAgent).toHaveBeenCalledWith(b);
  const c = await ask("Works?");
  expect(lastRequest().history ?? []).toEqual([]);
  await answer(c, "Yes.");
  await ask("Next?");
  expect(lastRequest().history).toEqual([{ question: "Works?", answer: "Yes.", page: GUIDE }]);
});

test("turns past 96,000 characters lose the oldest first", async () => {
  mount();
  await settle();
  for (const tag of ["ONE", "TWO", "THREE"]) {
    const id = await ask(`${tag} question`);
    await answer(id, "a".repeat(60000)); // 60,000 each
  }
  await ask("Newest?");
  const h = lastRequest().history!;
  expect(h.map((t) => t.question.slice(0, 3))).toEqual(["THR"]); // 2 x 60,000 > 96,000
  expect(JSON.stringify(lastRequest())).not.toContain("ONE ");
});

test("Try Again sends the question again, with the earlier turns, and keeps it once it works", async () => {
  mount();
  await settle();
  const a = await ask("First?");
  await answer(a, "One.");
  const b = await ask("Second?");
  emit(b, "", true, "Not signed in.");
  await settle();
  const retry = panel().querySelector<HTMLButtonElement>('.zen-agent-block button[data-action="retry"]')!;
  expect(retry).not.toBeNull();
  retry.click();
  await settle();
  expect(lastRequest()).toMatchObject({ action: "chat", question: "Second?", history: [{ question: "First?", answer: "One." }] });
  await answer(`id${nextId}`, "Two.");
  await ask("Third?");
  expect(lastRequest().history!.map((t) => t.question)).toEqual(["First?", "Second?"]);
});

test("New Conversation starts again with no earlier turns and clears the thread", async () => {
  mount();
  await settle();
  const a = await ask("First?");
  await answer(a, "One.");
  expect(blocks()).toHaveLength(1);
  newConversation().click();
  await settle();
  expect(blocks()).toHaveLength(0);
  await ask("Fresh?");
  expect(lastRequest().history ?? []).toEqual([]);
});

test("New Conversation stops a turn that runs", async () => {
  mount();
  await settle();
  const a = await ask("Running?");
  newConversation().click();
  await settle();
  expect(cancelAgent).toHaveBeenCalledWith(a);
  expect(blocks()).toHaveLength(0);
  expect(stop()).toBeNull();
  emit(a, "late text", true); // the old turn's late output changes nothing
  await settle();
  expect(blocks()).toHaveLength(0);
  await ask("Again?");
  expect(lastRequest().history ?? []).toEqual([]);
});

test("⌘N in the panel starts a new conversation; elsewhere it is not taken", async () => {
  const { ap } = mount();
  await settle();
  const a = await ask("First?");
  await answer(a, "One.");
  const outside = key(document.body, "n", { metaKey: true });
  expect(outside.defaultPrevented).toBe(false);
  expect(blocks()).toHaveLength(1);
  box().focus();
  const inside = key(box(), "n", { metaKey: true });
  expect(inside.defaultPrevented).toBe(true);
  await settle();
  expect(blocks()).toHaveLength(0);
  await ask("Fresh?");
  expect(lastRequest().history ?? []).toEqual([]);
  // The shell asks the panel too (the menu's ⌘N arrives as an event, not a key).
  expect(ap.hasFocus()).toBe(true);
  expect(typeof ap.newConversation).toBe("function");
});

test("the conversation is per window and in memory: a new panel starts empty", async () => {
  const first = mount();
  await settle();
  const a = await ask("First?");
  await answer(a, "One.");
  first.ap.destroy();
  sessions.forEach((s) => s.destroy());
  document.body.replaceChildren();
  mount();
  await settle();
  await ask("Fresh?");
  expect(lastRequest().history ?? []).toEqual([]);
});

// ---- behaviour 59: the thread

test("turns show in the column as a thread: the question, the answer streaming in, Copy; Try Again after a failure", async () => {
  mount();
  await settle();
  const a = await ask("What is it?");
  let b = blocks()[0];
  expect(b.textContent).toContain("What is it?");
  expect(b.querySelector(".zen-agent-quote")).toBeNull(); // no selection in a chat turn
  expect(b.querySelector('button[data-action="stop"]')).not.toBeNull();
  emit(a, "It is ");
  emit(a, "a guide.");
  await settle();
  const answerEl = panel().querySelector<HTMLElement>(".zen-agent-answer")!;
  expect(answerEl.textContent).toBe("It is a guide.");
  expect(answerEl.getAttribute("aria-live")).toBe("polite");
  expect(answerEl.getAttribute("aria-busy")).toBe("true");
  emit(a, "", true);
  await settle();
  b = blocks()[0];
  expect(panel().querySelector(".zen-agent-answer")!.getAttribute("aria-busy")).toBe("false");
  expect(b.querySelector('button[data-action="copy"]')).not.toBeNull();
  expect(b.querySelector('button[data-action="replace"]')).toBeNull();
  expect(b.querySelector('button[data-action="open-editor"]')).toBeNull();
  // A failure shows its message, with Try Again.
  const c = await ask("And then?");
  emit(c, "", true, "The agent failed.");
  await settle();
  expect(blocks()[0].textContent).toContain("The agent failed.");
  expect(blocks()[0].querySelector('button[data-action="retry"]')).not.toBeNull();
});

test("menu requests stay separate blocks, and do not read or join the conversation", async () => {
  const { session } = mount();
  await settle();
  const a = await ask("Chat question?");
  await answer(a, "Chat answer.");
  const e = session.ask({ action: "explain", title: "The Guide", text: "selected words" }, { where: "reader", path: "docs/guide.md", text: "selected words" });
  await settle();
  const explainRequest = askAgent.mock.calls.at(-1)![1] as AgentRequest;
  expect(explainRequest).toEqual({ action: "explain", title: "The Guide", text: "selected words" }); // no page, no history
  await answer(`id${nextId}`, "An explanation.");
  expect(e.status).toBe("done");
  expect(blocks()).toHaveLength(2);
  expect(blocks().some((b) => b.querySelector(".zen-agent-quote"))).toBe(true);
  // The next chat turn knows the chat turn only.
  await ask("Follow-up?");
  expect(lastRequest().history).toEqual([{ question: "Chat question?", answer: "Chat answer.", page: GUIDE }]);
  // Clear removes the finished menu requests, not the thread.
  panel().querySelector<HTMLButtonElement>('button[data-action="clear"]')!.click();
  await settle();
  expect(blocks().some((b) => b.querySelector(".zen-agent-quote"))).toBe(false);
  expect(blocks().some((b) => b.textContent!.includes("Chat question?"))).toBe(true);
});

test("a chat question needs the first-use permission like any request, and the dialog shows the prompt with the page", async () => {
  askAgent = vi.fn(async () => { throw new Error(`${AGENT_NOT_ALLOWED}: claude`); });
  mount();
  await settle();
  await ask("Allowed?");
  const d = document.querySelector<HTMLElement>(".zen-confirm")!;
  expect(d).not.toBeNull();
  expect(agentPrompt).toHaveBeenCalledWith(expect.objectContaining({ action: "chat", question: "Allowed?", page: GUIDE }));
  expect(d.querySelector(".zen-agent-sent")!.textContent).toContain("The body of the guide");
  expect(allowAgent).not.toHaveBeenCalled();
});

test("a request opens the panel; the chat does not steal the focus from the page when it opens by itself", async () => {
  const { ap } = mount();
  ap.close();
  document.dispatchEvent(new CustomEvent(AGENT_PANEL, { detail: { open: true } }));
  expect(ap.isOpen()).toBe(true);
  expect(document.activeElement).not.toBe(box());
});

// Behaviour 43: oldest at the top, the newest at the bottom beside the box; the thread scrolls to a new request and follows
// an answer only for someone who is at the bottom.
test("the column is oldest first, and scrolls to a new request and follows an answer only from the bottom", async () => {
  mount();
  await settle();
  const a = await ask("First question?");
  await answer(a, "One.");
  await ask("Shorter, please.");
  const dom = Array.from(panel().querySelectorAll(".zen-agent-block")).map((b) => b.textContent);
  expect(dom[0]).toContain("First question?");
  expect(dom[1]).toContain("Shorter, please.");
  const thread = panel().querySelector<HTMLElement>(".zen-agent-thread")!;
  let top = 0;
  Object.defineProperty(thread, "scrollHeight", { get: () => 1000, configurable: true });
  Object.defineProperty(thread, "clientHeight", { get: () => 200, configurable: true });
  Object.defineProperty(thread, "scrollTop", { get: () => top, set: (v) => { top = v; }, configurable: true });
  emit(`id${nextId}`, "x");
  expect(top).toBe(0); // reading higher up: not pulled down
  top = 800;
  emit(`id${nextId}`, "y");
  expect(top).toBe(1000); // at the bottom: stays with the answer
  await answer(`id${nextId}`, "z");
  top = 0;
  await ask("A third?");
  expect(top).toBe(1000); // a new request scrolls to it
});

// ---- Phase 2e and 2f (behaviours 64 to 66, 69, 72 to 74, 79): the mode control, the target that follows the cursor, the chip

const modes = () => panel().querySelector<HTMLElement>('[role="radiogroup"]')!;
const mode = (m: "ask" | "edit" | "insert") => modes().querySelector<HTMLInputElement>(`input[type="radio"][value="${m}"]`)!;
const pick = (m: "ask" | "edit" | "insert") => mode(m).click();
const checked = () => Array.from(modes().querySelectorAll<HTMLInputElement>("input:checked")).map((i) => i.value);
const openInEditor = () => shown(panel().querySelector<HTMLButtonElement>('button[data-action="chat-open-editor"]'));
const hint = () => shown(panel().querySelector<HTMLElement>(".zen-chat-edit-hint"))?.textContent ?? "";
const caret = () => shown(panel().querySelector<HTMLButtonElement>("button.zen-chat-chip-menu"));
const entry = () => sessions[0].entries()[0];
const chipText = () => chip()!.textContent!.replace(/[×+]$/, "").trim();
const menuItems = () => Array.from(document.querySelectorAll<HTMLElement>("[role=menuitem]"));

const editorOffs: (() => void)[] = [];
afterEach(() => { for (const off of editorOffs.splice(0)) off(); });

/** A page with sections: the cursor and the selection decide the target. */
const DOC = "# The Guide\n\nIntro.\n\n## Install\n\nRun it.\n\n## Usage\n\nUse it well.\n";
const at = (text: string, needle: string): number => text.indexOf(needle);

/** The editor of this window, as the editor registers it: its text, its selection, its cursor and the way to replace a range. */
function openEditor(text = GUIDE, path = "docs/guide.md") {
  const state = { text, sel: null as { start: number; end: number } | null, cursor: 0, replaced: [] as string[] };
  const subs = new Set<() => void>();
  const target: EditorTarget = {
    path,
    source: () => state.text,
    selection: () => state.sel,
    cursor: () => state.cursor,
    replace: (r, t) => { state.replaced.push(`${r.start}-${r.end}:${t}`); state.text = state.text.slice(0, r.start) + t + state.text.slice(r.end); },
    subscribe: (fn) => { subs.add(fn); return () => subs.delete(fn); },
  };
  const off = registerEditor(document, target);
  editorOffs.push(off);
  return { state, off, changed: () => subs.forEach((fn) => fn()) };
}

// Behaviour 72
test("the reader has no modes: its button says Ask, with the way to the editor; the editor's say Send", async () => {
  const { host } = mount();
  await settle();
  expect(modes().hidden).toBe(true);
  expect(send().textContent).toBe("Ask");
  expect(hint()).toBe("Open the page in the editor to edit it");
  openInEditor()!.click();
  expect((host.openEditor as Mock<(p: string) => unknown>).mock.calls).toEqual([["docs/guide.md"]]);
  openEditor();
  await settle();
  expect(modes().hidden).toBe(false);
  expect(send().textContent).toBe("Send");
});

test("the modes are a radio group of three beside Send: Ask, Edit, Insert; Ask is first; the reader has only Ask", async () => {
  const { host } = mount();
  await settle();
  const group = modes();
  expect(group.getAttribute("aria-label")).toBeTruthy();
  const labels = Array.from(group.querySelectorAll("label")).map((l) => l.textContent);
  expect(labels).toEqual(["Ask", "Edit", "Insert"]);
  expect(Array.from(group.querySelectorAll("label")).every((l) => l.classList.contains("zen-choice"))).toBe(true); // the plugin kit's choice
  expect(group.parentElement).toBe(send().parentElement); // beside Send
  expect(checked()).toEqual(["ask"]);
  // In the reader the page has no place in the editor's text: Edit and Insert are off, with the way out.
  expect(mode("edit").disabled).toBe(true);
  expect(mode("insert").disabled).toBe(true);
  expect(mode("ask").disabled).toBe(false);
  expect(hint()).toBe("Open the page in the editor to edit it");
  pick("edit");
  expect(checked()).toEqual(["ask"]);
  openInEditor()!.click();
  expect((host.openEditor as Mock<(p: string) => unknown>).mock.calls).toEqual([["docs/guide.md"]]);
  showPage(null); // with no page open there is nothing to open
  await settle();
  expect(openInEditor()).toBeNull();
});

test("with the page in the editor the modes work, one is chosen at a time, and the choice is the user's: the words never decide", async () => {
  mount();
  const ed = openEditor();
  await settle();
  expect(mode("edit").disabled).toBe(false);
  expect(mode("insert").disabled).toBe(false);
  expect(openInEditor()).toBeNull();
  expect(hint()).toBe("");
  pick("edit");
  expect(checked()).toEqual(["edit"]);
  pick("insert");
  expect(checked()).toEqual(["insert"]);
  pick("ask");
  // "Edit this page" typed in Ask is a question, not an edit.
  await ask("Edit this page so it is shorter");
  expect(lastRequest().action).toBe("chat");
  // The editor going away puts Ask back.
  pick("edit");
  ed.off();
  await settle();
  expect(mode("edit").disabled).toBe(true);
  expect(checked()).toEqual(["ask"]);
});

test("⌘1, ⌘2 and ⌘3 in the box pick Ask, Edit and Insert; in the reader only ⌘1 does anything", async () => {
  mount();
  await settle();
  key(box(), "2", { metaKey: true });
  expect(checked()).toEqual(["ask"]);
  const ed = openEditor();
  await settle();
  for (const [k, m] of [["2", "edit"], ["3", "insert"], ["1", "ask"]] as const) {
    const e = key(box(), k, { metaKey: true });
    expect(e.defaultPrevented).toBe(true);
    expect(checked()).toEqual([m]);
  }
  // Not with other modifiers.
  key(box(), "2", { metaKey: true, shiftKey: true });
  key(box(), "2", { ctrlKey: true });
  expect(checked()).toEqual(["ask"]);
  ed.off();
});

test("the mode is kept per window: a new panel in the same window starts in the mode the user left", async () => {
  const first = mount();
  const ed = openEditor();
  await settle();
  pick("edit");
  first.ap.destroy();
  panels.length = 0;
  document.body.replaceChildren();
  mount();
  await settle();
  expect(checked()).toEqual(["edit"]);
  ed.off();
});

// Behaviour 73
test("in Edit mode the target follows the cursor: the selection, else the section, else the page; the chip says which", async () => {
  mount();
  const ed = openEditor(DOC);
  await settle();
  pick("edit");
  ed.state.cursor = at(DOC, "Run it.");
  ed.changed();
  expect(chipText()).toBe("Section: Install");
  ed.state.cursor = at(DOC, "Use it");
  ed.changed();
  expect(chipText()).toBe("Section: Usage");
  ed.state.cursor = at(DOC, "Intro.");
  ed.changed();
  expect(chipText()).toBe("Section: The Guide");
  // A selection wins over the section.
  ed.state.sel = { start: at(DOC, "Run it."), end: at(DOC, "Run it.") + 7 };
  ed.state.cursor = ed.state.sel.end;
  ed.changed();
  expect(chipText()).toBe("Selection: 2 words");
  ed.state.sel = { start: at(DOC, "Run"), end: at(DOC, "Run") + 3 };
  ed.changed();
  expect(chipText()).toBe("Selection: 1 word");
  // Whitespace alone is not a selection.
  ed.state.sel = { start: at(DOC, "\n\nRun"), end: at(DOC, "\n\nRun") + 2 };
  ed.changed();
  expect(chipText()).toBe("Section: Install");
  // No headings: the page.
  const plain = openEditor("Just words.\n\nMore words.\n", "docs/plain.md");
  showPage("docs/plain.md");
  await settle();
  expect(chipText()).toBe("Page: plain"); // the file name is the title of a page with no heading
  plain.off();
});

test("the top of the page before the first heading is a section of its own", async () => {
  mount();
  const text = "Intro words.\n\n# Title\n\nBody.\n";
  const ed = openEditor(text);
  await settle();
  pick("edit");
  ed.state.cursor = 2;
  ed.changed();
  expect(chipText()).toBe("Section: Top of page");
});

test("clicking the chip widens the target one step: selection, section, page, and back; moving the cursor starts again", async () => {
  mount();
  const ed = openEditor(DOC);
  await settle();
  pick("edit");
  ed.state.sel = { start: at(DOC, "Run it."), end: at(DOC, "Run it.") + 3 };
  ed.state.cursor = ed.state.sel.end;
  ed.changed();
  expect(chipText()).toBe("Selection: 1 word");
  chip()!.click();
  expect(chipText()).toBe("Section: Install");
  chip()!.click();
  expect(chipText()).toBe("Page: The Guide");
  chip()!.click(); // and back to the narrowest
  expect(chipText()).toBe("Selection: 1 word");
  chip()!.click();
  chip()!.click();
  expect(chipText()).toBe("Page: The Guide");
  // The editor losing the focus (the click on the chip does) changes nothing; a new place does.
  ed.changed();
  expect(chipText()).toBe("Page: The Guide");
  ed.state.sel = null;
  ed.state.cursor = at(DOC, "Use it");
  ed.changed();
  expect(chipText()).toBe("Section: Usage");
});

test("the chip has a menu of the three; Selection is off without a selection", async () => {
  mount();
  const ed = openEditor(DOC);
  await settle();
  pick("edit");
  ed.state.cursor = at(DOC, "Run it.");
  ed.changed();
  const c = caret()!;
  expect(c.getAttribute("aria-haspopup")).toBe("menu");
  c.click();
  expect(menuItems().map((i) => i.textContent)).toEqual(["Selection", "Section: Install", "Page: The Guide"]);
  expect(menuItems()[0].getAttribute("aria-disabled")).toBe("true");
  menuItems()[2].click();
  expect(chipText()).toBe("Page: The Guide");
  c.click();
  menuItems()[1].click();
  expect(chipText()).toBe("Section: Install");
  // With a selection the first item is on.
  ed.state.sel = { start: at(DOC, "Run"), end: at(DOC, "Run") + 3 };
  ed.changed();
  c.click();
  expect(menuItems()[0].getAttribute("aria-disabled")).toBeNull();
  menuItems()[0].click();
  expect(chipText()).toBe("Selection: 1 word");
});

test("an edit sends the section at the cursor, its lines and the page, captured when it is sent; it is not a turn", async () => {
  mount();
  const ed = openEditor(DOC);
  await settle();
  pick("edit");
  ed.state.cursor = at(DOC, "Run it.");
  ed.changed();
  await ask("Make it a list");
  expect(askAgent).toHaveBeenCalledTimes(1);
  const r = lastRequest();
  expect(r).toEqual({
    action: "edit", title: "The Guide", text: "## Install\n\nRun it.", instruction: "Make it a list", target: "section",
    path: "docs/guide.md", page: DOC, from: 5, to: 7, marker: expect.stringMatching(/^[0-9a-f]{32}$/),
  });
  const o = entry().origin;
  expect(o.where).toBe("editor");
  expect(o.text).toBe("## Install\n\nRun it.");
  expect(o.range).toEqual({ start: at(DOC, "## Install"), end: at(DOC, "Run it.") + 7 });
  expect(o.whole).toBeUndefined();
  // Moving or typing afterwards changes nothing of what was captured.
  ed.state.text = "changed";
  ed.state.cursor = 0;
  ed.changed();
  expect(entry().request.text).toBe("## Install\n\nRun it.");
  expect(entry().origin.range).toEqual(o.range);
  // The mode stays Edit: it is the user's choice, not for the next message only.
  expect(checked()).toEqual(["edit"]);
  expect(box().value).toBe("");
});

test("an edit of the whole page sends it as the editor has it now, with whole set and no lines", async () => {
  mount();
  const ed = openEditor();
  await settle();
  ed.state.text = GUIDE + "Unsaved line.\n"; // the editor's draft, not the saved file
  pick("edit");
  chip()!.click(); // only one section: the click goes to the page
  expect(chipText()).toBe("Page: The Guide");
  await ask("Tidy the headings");
  const r = lastRequest();
  expect(r).toEqual({ action: "edit", title: "The Guide", text: GUIDE + "Unsaved line.\n", instruction: "Tidy the headings", whole: true, target: "page", path: "docs/guide.md", page: GUIDE + "Unsaved line.\n", marker: expect.stringMatching(/^[0-9a-f]{32}$/) });
  expect(r.question).toBeUndefined();
  const o = entry().origin;
  expect(o.range).toEqual({ start: 0, end: (GUIDE + "Unsaved line.\n").length });
  expect(o.whole).toBe(true);
});

test("an edit of a selection sends the selection and its lines", async () => {
  mount();
  const ed = openEditor(DOC);
  await settle();
  pick("edit");
  ed.state.sel = { start: at(DOC, "Intro."), end: at(DOC, "Run it.") + 7 };
  ed.state.cursor = ed.state.sel.end;
  ed.changed();
  await ask("Join the lines");
  const r = lastRequest();
  expect(r.target).toBe("selection");
  expect(r.text).toBe("Intro.\n\n## Install\n\nRun it.");
  expect([r.from, r.to]).toEqual([3, 7]);
  expect(r.whole).toBeUndefined();
});

test("the earlier turns go with an edit as context, and the edit is not a turn", async () => {
  mount();
  openEditor();
  await settle();
  const id1 = await ask("What is this?");
  await answer(id1, "A guide.");
  pick("edit");
  await ask("Tidy it");
  const edit = lastRequest();
  expect(edit.action).toBe("edit");
  expect(edit.history).toEqual([{ question: "What is this?", answer: "A guide." }]); // the words only: an edit sends its target, not the turns' pages
  await answer("id2", "# The Guide\n\nTidy.\n");
  pick("ask");
  await ask("And now?");
  expect(lastRequest().action).toBe("chat");
  expect(lastRequest().history).toEqual([{ question: "What is this?", answer: "A guide.", page: expect.stringContaining("The body of the guide.") }]);
  expect(blocks().map((b) => b.querySelector(".zen-agent-block-title")!.textContent)).toEqual(["Chat · claude", "Edit · claude", "Chat · claude"]);
});

test("an edit streams and Replace Page puts the answer in the editor as one step; Try Again sends the same edit", async () => {
  mount();
  const ed = openEditor();
  await settle();
  pick("edit");
  chip()!.click();
  const id = await ask("Add a summary");
  expect(stop()).not.toBeNull();
  expect(send().hidden).toBe(true);
  await answer(id, "<think>ok</think># The Guide\n\nThe body of the guide.\n\nSummary.\n");
  const replace = panel().querySelector<HTMLButtonElement>('button[data-action="replace"]')!;
  expect(replace.textContent).toBe("Replace Page (2 lines changed)");
  replace.click();
  expect(ed.state.replaced).toEqual([`0-${GUIDE.length}:# The Guide\n\nThe body of the guide.\n\nSummary.\n`]);
  await ask("Again");
  emit("id2", "", true, "Error: not signed in");
  await settle();
  panel().querySelector<HTMLButtonElement>('button[data-action="retry"]')!.click();
  await settle();
  expect(askAgent).toHaveBeenCalledTimes(3);
  expect(lastRequest()).toMatchObject({ action: "edit", instruction: "Again", whole: true });
});

test("a page over 48,000 characters is refused with the message; a section or a selection of it can be edited", async () => {
  mount();
  const long = "# Long\n\nShort part.\n\n# Rest\n\n" + "é".repeat(48000);
  const ed = openEditor(long);
  await settle();
  pick("edit");
  ed.state.cursor = at(long, "Short part.");
  ed.changed();
  expect(chipText()).toBe("Section: Long");
  expect(note()).not.toContain("longer than 48,000");
  chip()!.click();
  expect(chipText()).toBe("Page: Long");
  expect(note()).toContain("This page is longer than 48,000 characters: select the part to edit.");
  await ask("Tidy it");
  expect(askAgent).not.toHaveBeenCalled(); // nothing was sent
  expect(entry().status).toBe("failed");
  expect(entry().error).toBe("This page is longer than 48,000 characters: select the part to edit.");
  // The short section is sent; a section over the limit is refused the same way.
  ed.state.cursor = at(long, "Short part.") + 1;
  ed.changed();
  expect(note()).not.toContain("longer than 48,000");
  await ask("Tidy it");
  expect(askAgent).toHaveBeenCalledTimes(1);
  expect(lastRequest().text).toBe("# Long\n\nShort part.");
  ed.state.cursor = at(long, "éé");
  ed.changed();
  expect(chipText()).toBe("Section: Rest");
  expect(note()).toContain("This section is longer than 48,000 characters: select the part to edit.");
});

test("an instruction over 4,000 characters is not sent", async () => {
  mount();
  openEditor();
  await settle();
  pick("edit");
  type("q".repeat(MAX_CHAT_QUESTION + 1));
  expect(send().disabled).toBe(true);
  expect(note()).toContain("4,000");
});

test("the mode control is reachable by keyboard and each choice is a labelled radio", async () => {
  mount();
  openEditor();
  await settle();
  for (const m of ["ask", "edit", "insert"] as const) {
    const input = mode(m);
    expect(input.type).toBe("radio");
    expect(input.name).toBe(mode("ask").name);
    expect(input.closest("label")).not.toBeNull();
    expect(input.tabIndex).toBeGreaterThanOrEqual(0);
  }
  expect(modes().getAttribute("role")).toBe("radiogroup");
});

// Behaviour 74
test("in Insert mode the chip says the cursor's line, and the request has the section as context and the line", async () => {
  mount();
  const ed = openEditor(DOC);
  await settle();
  pick("insert");
  ed.state.cursor = at(DOC, "Run it.");
  ed.changed();
  expect(chipText()).toBe("At line 7");
  expect(chip()!.disabled).toBe(true); // nothing to widen
  await ask("Add a note about macOS");
  const r = lastRequest();
  expect(r).toEqual({
    action: "insert", title: "The Guide", text: "## Install\n\nRun it.", instruction: "Add a note about macOS", line: 7,
    path: "docs/guide.md", page: DOC, marker: expect.stringMatching(/^[0-9a-f]{32}$/),
  });
  const o = entry().origin;
  expect(o.where).toBe("editor");
  expect(o.text).toBe("Run it."); // the line the cursor was in, to see that it is still there
  expect(o.range).toEqual({ start: lineStart(DOC, 7), end: lineStart(DOC, 7) + 7 });
  expect(checked()).toEqual(["insert"]);
});

test("an insert into a page with no heading sends the page as the context", async () => {
  mount();
  const ed = openEditor("Plain words.\n");
  await settle();
  pick("insert");
  ed.state.cursor = 0;
  ed.changed();
  await ask("Add a title");
  expect(lastRequest()).toMatchObject({ action: "insert", text: "Plain words.\n", line: 1 });
});

test("an insert answer is put after the line as one undo step", async () => {
  mount();
  const ed = openEditor(DOC);
  await settle();
  pick("insert");
  ed.state.cursor = at(DOC, "Run it.");
  ed.changed();
  const id = await ask("Add a note");
  await answer(id, "```markdown\nNote.\n```\n");
  const b = panel().querySelector<HTMLButtonElement>('button[data-action="replace"]')!;
  expect(b.textContent).toBe("Insert at Line 7");
  b.click();
  const ins = insertionAfter(DOC, 7, "Note.");
  expect(ed.state.replaced).toEqual([`${ins.at}-${ins.at}:${ins.text}`]);
  expect(ed.state.text).toBe(DOC.slice(0, ins.at) + ins.text + DOC.slice(ins.at));
});

// Behaviour 79
test("an empty box in Ask mode sends Explain this page., this section or this selection by the chip; Edit and Insert need words", async () => {
  mount();
  await settle();
  // The reader: the page.
  expect(send().disabled).toBe(false);
  key(box(), "Enter");
  await settle();
  expect(lastRequest()).toMatchObject({ action: "chat", question: "Explain this page.", title: "The Guide" });
  expect(lastRequest().page).toBe(GUIDE);
  await answer("id1", "It is a guide.");
  // The chip off: nothing to explain.
  chip()!.click();
  expect(send().disabled).toBe(true);
  chip()!.click();
  // The editor: the chip decides.
  const ed = openEditor(DOC);
  await settle();
  ed.state.cursor = at(DOC, "Run it.");
  ed.changed();
  expect(chipText()).toBe("Section: Install");
  send().click();
  await settle();
  expect(lastRequest()).toMatchObject({ action: "chat", question: "Explain this section.", page: "## Install\n\nRun it." });
  await answer("id2", "Install it.");
  ed.state.sel = { start: at(DOC, "Run"), end: at(DOC, "Run") + 3 };
  ed.changed();
  send().click();
  await settle();
  expect(lastRequest()).toMatchObject({ action: "chat", question: "Explain this selection.", page: "Run" });
  await answer("id3", "It runs.");
  chip()!.click();
  chip()!.click();
  send().click();
  await settle();
  expect(lastRequest().question).toBe("Explain this page.");
  await answer("id4", "A guide.");
  // Edit and Insert need an instruction.
  for (const m of ["edit", "insert"] as const) {
    pick(m);
    expect(send().disabled).toBe(true);
    key(box(), "Enter");
    await settle();
    expect(askAgent).toHaveBeenCalledTimes(4);
    type("do it");
    expect(send().disabled).toBe(false);
    type("");
  }
});

test("in Ask mode with the editor the chip names what is sent as context, and a question sends that part", async () => {
  mount();
  const ed = openEditor(DOC);
  await settle();
  ed.state.cursor = at(DOC, "Use it");
  ed.changed();
  expect(chipText()).toBe("Section: Usage");
  await ask("What does this say?");
  expect(lastRequest()).toMatchObject({ action: "chat", question: "What does this say?", page: "## Usage\n\nUse it well." });
  expect(lastRequest().path).toBeUndefined(); // an ask has no guide and no facts: no path
  expect(lastRequest().from).toBeUndefined();
});


// ---- phase 2g: the page once per conversation, markers per conversation (behaviours 81 and 83)

test("a turn's page goes with it only when it differs from the one before; a turn without the page says so", async () => {
  mount();
  await settle();
  const a = await ask("First?");
  await answer(a, "One.");
  sources["docs/guide.md"] = GUIDE + "\nA new paragraph.\n"; // the page changes between two questions
  fire("page:changed", { path: "docs/guide.md" });
  await settle();
  const b = await ask("Second?");
  await answer(b, "Two.");
  expect(lastRequest().page).toBe(GUIDE + "\nA new paragraph.\n");
  chip()!.click(); // the chip off: the question is sent without the page
  const c = await ask("Third?");
  expect(lastRequest().page).toBeUndefined();
  await answer(c, "Three.");
  chip()!.click();
  await ask("Fourth?");
  expect(lastRequest().history).toEqual([
    { question: "First?", answer: "One.", page: GUIDE },
    { question: "Second?", answer: "Two.", page: GUIDE + "\nA new paragraph.\n" },
    { question: "Third?", answer: "Three.", nopage: true },
  ]);
  expect(lastRequest().page).toBe(GUIDE + "\nA new paragraph.\n");
});

test("the conversation's marker is made once, goes with every request, and New Conversation makes another", async () => {
  mount();
  await settle();
  const a = await ask("First?");
  const marker = lastRequest().marker!;
  expect(marker).toMatch(/^[0-9a-f]{32}$/);
  await answer(a, "One.");
  const b = await ask("Second?");
  expect(lastRequest().marker).toBe(marker);
  await answer(b, "Two.");
  newConversation().click();
  await settle();
  await ask("Again?");
  expect(lastRequest().marker).toMatch(/^[0-9a-f]{32}$/);
  expect(lastRequest().marker).not.toBe(marker);
  expect(lastRequest().history ?? []).toEqual([]);
});

// ---- behaviour 89: the agent in the panel

const CODEX: AgentInfo = { ...AGENT, id: "codex", default: false, preset: false, kind: "run" };
const agentBtn = () => shown(panel().querySelector<HTMLButtonElement>("button.zen-chat-agent"));
const radios = () => Array.from(document.querySelectorAll<HTMLElement>("[role=menuitemradio]"));
const chooseAgent = (label: RegExp) => { agentBtn()!.click(); radios().find((r) => label.test(r.textContent ?? ""))!.click(); };
const withTwo = () => { agentList = [AGENT, CODEX]; };

test("the agent button names the agent the next message goes to, with a menu", async () => {
  withTwo();
  mount();
  await settle();
  const b = agentBtn()!;
  expect(b.textContent).toBe("claude ▾");
  expect(b.getAttribute("aria-haspopup")).toBe("menu");
  expect(b.getAttribute("aria-label")).toBe("Agent: claude");
  b.click();
  expect(radios().map((r) => r.textContent)).toEqual(["claude (default)", "codex"]);
  expect(radios().map((r) => r.getAttribute("aria-checked"))).toEqual(["true", "false"]);
  key(document.activeElement as HTMLElement, "Escape");
  expect(radios()).toEqual([]);
});

test("with one agent the name is plain text, with no menu", async () => {
  mount();
  await settle();
  expect(agentBtn()).toBeNull();
  const t = shown(panel().querySelector<HTMLElement>(".zen-chat-agent-name"));
  expect(t?.textContent).toBe("claude");
  expect(t?.tagName).not.toBe("BUTTON");
});

test("the chosen agent gets the next messages, kept for the window; the default is sent as empty", async () => {
  withTwo();
  mount();
  await settle();
  const first = await ask("First?");
  expect(askAgent.mock.calls.at(-1)![0]).toBe("");
  await answer(first, "One.");
  chooseAgent(/codex/);
  expect(agentBtn()!.textContent).toBe("codex ▾");
  expect(agentBtn()!.getAttribute("aria-label")).toBe("Agent: codex");
  const second = await ask("Second?");
  expect(askAgent.mock.calls.at(-1)![0]).toBe("codex");
  await answer(second, "Two.");
  expect(blocks()[0].querySelector(".zen-agent-block-title")!.textContent).toContain("codex");
  // A new panel in the same window starts as the last one was left.
  panels.pop()!.destroy();
  mount();
  await settle();
  expect(agentBtn()!.textContent).toBe("codex ▾");
  chooseAgent(/claude/);
  await ask("Third?");
  expect(askAgent.mock.calls.at(-1)![0]).toBe("");
});

test("a chosen agent that leaves config.yml falls back to the default", async () => {
  withTwo();
  mount();
  await settle();
  chooseAgent(/codex/);
  agentList = [AGENT, { ...CODEX, id: "other" }];
  fire("agents:changed", undefined);
  await settle();
  expect(agentBtn()!.textContent).toBe("claude ▾");
  await ask("Which?");
  expect(askAgent.mock.calls.at(-1)![0]).toBe("");
});

test("agents:changed and the window's focus read the list again", async () => {
  mount();
  await settle();
  expect(agentBtn()).toBeNull();
  agentList = [{ ...AGENT, default: false }, { ...CODEX, default: true }];
  fire("agents:changed", undefined);
  await settle();
  expect(agentBtn()!.textContent).toBe("codex ▾");
  agentList = [{ ...AGENT, default: true }, { ...CODEX, default: false }];
  window.dispatchEvent(new Event("focus"));
  await settle();
  expect(agentBtn()!.textContent).toBe("claude ▾");
  agentBtn()!.click();
  expect(radios().map((r) => r.textContent)).toEqual(["claude (default)", "codex"]);
});
