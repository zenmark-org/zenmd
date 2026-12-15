// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, test, vi, type Mock } from "vitest";
import { AGENT_NOT_ALLOWED, type AgentInfo, type AgentOutput, type AgentRequest, type KitHost } from "../host";
import { createLayout } from "../shell/layout";
import { agentSession, AGENT_PANEL, createAgentPanel, type AgentPanel, type AgentSession } from "./ask";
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
  expect(send().textContent).toBe("Send");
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
  expect(lastRequest().history).toEqual([{ question: "First?", answer: "One." }]);
  expect(lastRequest().page).toBe(GUIDE);
  await answer(b, "Two.");
  await ask("Third?");
  expect(lastRequest().history).toEqual([{ question: "First?", answer: "One." }, { question: "Second?", answer: "Two." }]);
  expect(lastRequest().page).toBe(GUIDE);
  // The page is in the newest request only, not in the turns.
  expect(JSON.stringify(lastRequest().history)).not.toContain("body of the guide");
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
  expect(lastRequest().history).toEqual([{ question: "Works?", answer: "Yes." }]);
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
  expect(lastRequest().history).toEqual([{ question: "Chat question?", answer: "Chat answer." }]);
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

// ---- Phase 2e (behaviours 64 to 66, 69): the Edit toggle, the target and the chip

const editToggle = () => panel().querySelector<HTMLButtonElement>('button[data-action="chat-edit"]')!;
const openInEditor = () => shown(panel().querySelector<HTMLButtonElement>('button[data-action="chat-open-editor"]'));
const hint = () => shown(panel().querySelector<HTMLElement>(".zen-chat-edit-hint"))?.textContent ?? "";
const entry = () => sessions[0].entries()[0];

/** The editor of this window, as the editor registers it: its text, its selection and the way to replace a range. */
function openEditor(text = GUIDE, path = "docs/guide.md") {
  const state = { text, sel: null as { start: number; end: number } | null, replaced: [] as string[] };
  const subs = new Set<() => void>();
  const target: EditorTarget = {
    path,
    source: () => state.text,
    selection: () => state.sel,
    replace: (r, t) => { state.replaced.push(`${r.start}-${r.end}:${t}`); state.text = state.text.slice(0, r.start) + t + state.text.slice(r.end); },
    subscribe: (fn) => { subs.add(fn); return () => subs.delete(fn); },
  };
  const off = registerEditor(document, target);
  return { state, off, changed: () => subs.forEach((fn) => fn()) };
}

test("the Edit toggle sits beside Send; in the reader it is disabled, says why, and offers Open in Editor", async () => {
  const { host } = mount();
  await settle();
  const t = editToggle();
  expect(t.textContent).toBe("Edit");
  expect(t.getAttribute("aria-pressed")).toBe("false");
  expect(t.disabled).toBe(true);
  expect(t.title).toBe("Open the page in the editor to edit it");
  expect(hint()).toBe("Open the page in the editor to edit it");
  expect(t.parentElement).toBe(send().parentElement); // beside Send
  type("Tidy the headings");
  t.click();
  expect(t.getAttribute("aria-pressed")).toBe("false"); // nothing happens
  openInEditor()!.click();
  expect((host.openEditor as Mock<(p: string) => unknown>).mock.calls).toEqual([["docs/guide.md"]]);
  // With no page open there is nothing to open.
  showPage(null);
  await settle();
  expect(openInEditor()).toBeNull();
});

test("with the page in the editor the toggle works, and the chip says Page or Selection: n words", async () => {
  mount();
  const ed = openEditor();
  await settle();
  const t = editToggle();
  expect(t.disabled).toBe(false);
  expect(openInEditor()).toBeNull();
  expect(hint()).toBe("");
  t.click();
  expect(t.getAttribute("aria-pressed")).toBe("true");
  expect(chip()!.textContent).toContain("Page: The Guide");
  // A selection in the editor is the target now.
  ed.state.sel = { start: 0, end: 15 }; // "# The Guide\n\nThe"
  ed.changed();
  expect(chip()!.textContent).toContain("Selection: 4 words");
  ed.state.sel = { start: 2, end: 5 };
  ed.changed();
  expect(chip()!.textContent).toContain("Selection: 1 word");
  expect(chip()!.textContent).not.toContain("1 words");
  // Whitespace alone is not a selection: the page.
  ed.state.sel = { start: 11, end: 13 };
  ed.changed();
  expect(chip()!.textContent).toContain("Page: The Guide");
  // The toggle again: the chip is the page's, as before.
  t.click();
  expect(t.getAttribute("aria-pressed")).toBe("false");
  expect(chip()!.textContent).toContain("Page: The Guide");
  // The editor going away disables the toggle again, and turns an edit off.
  t.click();
  ed.off();
  await settle();
  expect(editToggle().disabled).toBe(true);
  expect(editToggle().getAttribute("aria-pressed")).toBe("false");
});

test("an edit from the box sends the instruction with the whole page, as the editor has it now", async () => {
  mount();
  const ed = openEditor();
  await settle();
  ed.state.text = GUIDE + "Unsaved line.\n"; // the editor's draft, not the saved file
  editToggle().click();
  await ask("Tidy the headings");
  expect(askAgent).toHaveBeenCalledTimes(1);
  const r = lastRequest();
  expect(r).toEqual({ action: "edit", title: "The Guide", text: GUIDE + "Unsaved line.\n", instruction: "Tidy the headings", whole: true });
  expect(r.question).toBeUndefined();
  const o = entry().origin;
  expect(o.where).toBe("editor");
  expect(o.range).toEqual({ start: 0, end: (GUIDE + "Unsaved line.\n").length });
  expect(o.whole).toBe(true);
  expect(JSON.stringify(askAgent.mock.calls)).not.toContain("guide.md");
  // The toggle is for the next message only.
  expect(editToggle().getAttribute("aria-pressed")).toBe("false");
  expect(box().value).toBe("");
});

test("an edit from the box with text selected sends the selection, captured when it is sent", async () => {
  mount();
  const ed = openEditor();
  await settle();
  ed.state.sel = { start: 2, end: 11 }; // "The Guide"
  ed.changed();
  editToggle().click();
  await ask("Make it a title case");
  const r = lastRequest();
  expect(r).toEqual({ action: "edit", title: "The Guide", text: "The Guide", instruction: "Make it a title case" });
  expect(r.whole).toBeUndefined();
  // Moving the selection or typing afterwards changes nothing of what was captured.
  ed.state.sel = null;
  ed.state.text = "changed";
  ed.changed();
  expect(entry().request.text).toBe("The Guide");
  expect(entry().origin.text).toBe("The Guide");
  expect(entry().origin.range).toEqual({ start: 2, end: 11 });
  expect(entry().origin.whole).toBeUndefined();
});

test("the earlier turns go with an edit as context, and the edit is not a turn", async () => {
  mount();
  const ed = openEditor();
  await settle();
  const id1 = await ask("What is this?");
  await answer(id1, "A guide.");
  editToggle().click();
  await ask("Tidy it");
  const edit = lastRequest();
  expect(edit.action).toBe("edit");
  expect(edit.history).toEqual([{ question: "What is this?", answer: "A guide." }]);
  await answer("id2", "# The Guide\n\nTidy.\n");
  // The next question sends the first turn only: the edit and its answer are not remembered.
  await ask("And now?");
  expect(lastRequest().action).toBe("chat");
  expect(lastRequest().history).toEqual([{ question: "What is this?", answer: "A guide." }]);
  expect(ed.state.replaced).toEqual([]); // nothing was replaced without a click
  // New Conversation leaves the edit's block alone; the edit has no turn to forget.
  expect(blocks().map((b) => b.querySelector(".zen-agent-block-title")!.textContent)).toEqual(["Chat · claude", "Edit · claude", "Chat · claude"]);
});

test("an edit streams and Replace Page puts the answer in the editor as one step; Stop and Try Again work as for any request", async () => {
  mount();
  const ed = openEditor();
  await settle();
  editToggle().click();
  const id = await ask("Add a summary");
  expect(stop()).not.toBeNull();
  expect(send().hidden).toBe(true);
  await answer(id, "<think>ok</think># The Guide\n\nThe body of the guide.\n\nSummary.\n");
  const replace = panel().querySelector<HTMLButtonElement>('button[data-action="replace"]')!;
  expect(replace.textContent).toBe("Replace Page (2 lines changed)");
  replace.click();
  expect(ed.state.replaced).toEqual([`0-${GUIDE.length}:# The Guide\n\nThe body of the guide.\n\nSummary.\n`]);
  // Try Again after a failure sends the same edit.
  editToggle().click();
  await ask("Again");
  emit("id2", "", true, "Error: not signed in");
  await settle();
  panel().querySelector<HTMLButtonElement>('button[data-action="retry"]')!.click();
  await settle();
  expect(askAgent).toHaveBeenCalledTimes(3);
  expect(lastRequest()).toMatchObject({ action: "edit", instruction: "Again", whole: true });
});

test("a page over 48,000 characters is not cut: the edit is refused with the message, and a selection can be edited", async () => {
  mount();
  const long = "# Long\n\n" + "é".repeat(48000);
  const ed = openEditor(long);
  await settle();
  editToggle().click();
  expect(note()).toContain("This page is longer than 48,000 characters: select the part to edit.");
  await ask("Tidy it");
  expect(askAgent).not.toHaveBeenCalled(); // nothing was sent
  const e = entry();
  expect(e.status).toBe("failed");
  expect(e.error).toBe("This page is longer than 48,000 characters: select the part to edit.");
  // With a part selected the note goes and the selection is sent.
  ed.state.sel = { start: 0, end: 6 };
  ed.changed();
  editToggle().click();
  expect(note()).not.toContain("longer than 48,000");
  await ask("Tidy it");
  expect(askAgent).toHaveBeenCalledTimes(1);
  expect(lastRequest().text).toBe("# Long");
});

test("a question over 4,000 characters is not an instruction either", async () => {
  mount();
  openEditor();
  await settle();
  editToggle().click();
  type("q".repeat(MAX_CHAT_QUESTION + 1));
  expect(send().disabled).toBe(true);
  expect(note()).toContain("4,000");
});

test("the Edit toggle is a keyboard-reachable button and is read out with its state", async () => {
  mount();
  openEditor();
  await settle();
  const t = editToggle();
  expect(t.tagName).toBe("BUTTON");
  expect(t.type).toBe("button");
  expect(t.getAttribute("aria-pressed")).toBe("false");
  expect(t.tabIndex).toBeGreaterThanOrEqual(0);
  t.click();
  expect(t.getAttribute("aria-pressed")).toBe("true");
});
