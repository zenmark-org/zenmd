// Ask an agent (ui/selection-menu, phases 2 and 2b): the requests of one window, the Agent panel beside the page that shows
// them (a side panel, shell/sidepanel.ts), and the two dialogs (the first use of an agent, and the question of Ask…).
//
// Zenmark does not talk to a model. The host runs a command-line agent the user has installed (engine/agents) and sends
// its output as agent:output events. What is here is the state of each request, kept so that a request that did not
// finish well can never be used by Replace, whatever the buttons do: the state says what an answer is.
//
// Everything that comes from an agent goes in through textContent. Nothing is ever replaced without a click.
import { AGENT_NOT_ALLOWED, hasFeature, type AgentInfo, type AgentOutput, type AgentRequest, type AssistCheck, type KitHost } from "../host";
import { confirmDialog } from "../nav/menu";
import { panelEmpty } from "../panel";
import { keyLabel } from "../shell/platform";
import { copyText } from "../shell/clipboard";
import { button, el } from "../shell/dom";
import type { Layout } from "../shell/layout";
import { createSidePanel, type SidePanel } from "../shell/sidepanel";
import { createChat, MAX_CHAT_PAGE, MAX_CHAT_QUESTION, type PageFollower } from "./chat";
import { changeHeader, diffBody, insertHeader, renderAnswer, sectionTitle, splitFinished, stripMarkers, type HeaderParts } from "./answer";
import { insertionAfter, lineEnd, lineOf, lineStart } from "./section";
import { diffCounts, diffRows, replacePageLabel } from "./changes";
import { shortText } from "./entries";
import { showStatus } from "./status";

/** The longest selection that is sent, in characters (the Go side counts the same way). */
export const MAX_AGENT_TEXT = 8000;
/** Set Up an Agent… asks the shell to show Settings › Agents; whoever does it calls preventDefault. detail: { section: "agents" }. */
export const OPEN_AGENT_SETTINGS = "zen:open-agent-settings";
/** Opens, closes or toggles the Agent panel (detail: `{ open?: boolean }`; no detail toggles). A request sends `{ open: true }`. */
export const AGENT_PANEL = "zen:agent-panel";
/** The id of the Agent panel's top bar button and of the side panel: `layout.addTopButton({ id: AGENT_BUTTON, sidePanel: AGENT_BUTTON, … })`. */
export const AGENT_BUTTON = "agent";

/** The host calls the agents use; a host that leaves one out gets no agent items. */
export type AgentHost = Pick<KitHost, "build"> & Partial<Pick<KitHost, "agents" | "agentPrompt" | "allowAgent" | "askAgent" | "cancelAgent" | "assistCheck" | "on" | "openEditor" | "source" | "preview" | "openExternal">>;

/** Where the selected text came from, and what can be done with an answer there. */
export type AgentOrigin = {
  where: "reader" | "editor";
  path: string;
  /** The selected text as it was when the request was made. */
  text: string;
  /** The editor's range, in UTF-16 units of its source. */
  range?: { start: number; end: number };
  /** Edit (phase 2e): the text is the whole page and the range is 0..length; Replace then needs the page to have the same length. */
  whole?: boolean;
  /** The editor's source as it is now; Replace compares it with `text` at `range`. */
  source?(): string;
  /** Replaces the range in the editor's source, as one undo step. */
  replace?(range: { start: number; end: number }, text: string): void;
  /** Selects the range in the editor and scrolls it into view, changing nothing (phase 2g, behaviour 87). */
  select?(range: { start: number; end: number }): void;
  /** The reader: opens the page in the editor. */
  openEditor?(): void;
};

export type AgentStatus = "waiting" | "running" | "done" | "failed" | "cancelled";

/** One request. Its fields are read-only here: only the session changes them. */
export interface AgentEntry {
  readonly n: number;
  readonly request: AgentRequest;
  readonly origin: AgentOrigin;
  readonly agent: string;
  readonly status: AgentStatus;
  /** What the agent printed so far. An answer only when `status` is "done": use AgentSession.answer. */
  readonly text: string;
  /** The failure's message. */
  readonly error: string;
  /** Why it is waiting: "turn" (another request runs) or "permission" (the first-use dialog is open). */
  readonly waitingFor: "turn" | "permission" | "";
  readonly replaced: boolean;
  /** The lines the request is about, for an edit (phase 2g): its own `from` and `to`, else those of the selection in the editor. */
  readonly lines: { from: number; to: number } | null;
}

type Entry = { -readonly [K in keyof AgentEntry]: AgentEntry[K] } & { id: string; dialog: { close(): void } | null };

export type AgentChange = "added" | "status" | "text" | "cleared";

export type AgentSession = {
  /** Newest first. */
  entries(): readonly AgentEntry[];
  /** Makes a request. A text over the limit fails at once, without asking anyone. */
  ask(request: AgentRequest, origin: AgentOrigin, agent?: string): AgentEntry;
  /** Cancels a waiting or running request; one that is over is left as it is. */
  cancel(entry: AgentEntry): void;
  /**
   * Removes the requests that are over (done, failed or cancelled); the ones that wait or run stay. `"requests"` leaves the
   * turns of the conversation (phase 2d), `"chat"` leaves the menu's requests; the default is both.
   */
  clear(scope?: "all" | "requests" | "chat"): void;
  /** Asks the same again, as a new request. */
  retry(entry: AgentEntry): AgentEntry;
  /** The answer: only a request that finished successfully with some text has one. */
  answer(entry: AgentEntry): string | null;
  /** Whether Replace can be done now, and if not why (the reason of "The text has changed"; "" when it is not a thing for this request). */
  replaceState(entry: AgentEntry): { ok: boolean; why: string };
  /** Whether the text the request was made on is still there, where it was (the lines of an edit, the line of an insert). */
  targetKept(entry: AgentEntry): boolean;
  /** Replace: puts the answer in place of the selection if the original text is still there. */
  replace(entry: AgentEntry): "replaced" | "changed" | "unavailable";
  subscribe(fn: (entry: AgentEntry | null, change: AgentChange) => void): () => void;
  destroy(): void;
};

const sessions = new WeakMap<Document, { host: AgentHost; session: AgentSession }>();
const message = (err: unknown) => (err instanceof Error ? err.message : String(err));
const isNotAllowed = (err: unknown) => message(err).includes(AGENT_NOT_ALLOWED);
const count = (s: string) => { let n = 0; for (const _ of s) n++; return n; };
const group = (n: number) => String(n).replace(/\B(?=(\d{3})+(?!\d))/g, ",");

/** The answer for the place of `original`: the agent's own line ends at the edges are the selection's. */
function fit(answer: string, original: string): string {
  const head = /^(\r?\n)+/.exec(original)?.[0] ?? "";
  const tail = /(\r?\n)+$/.exec(original)?.[0] ?? "";
  return head + answer.replace(/^(\r?\n)+/, "").replace(/(\r?\n)+$/, "") + tail;
}

/** An answer split at its leading reasoning: `<think>…</think>` as Qwen3 and other reasoning models write it. */
export type Thinking = {
  /** The reasoning; null when the answer does not start with `<think>`. */
  thinking: string | null;
  /** The section has not ended yet: it is still streaming. */
  open: boolean;
  /** What follows it: the answer, with its leading white space left off. */
  answer: string;
};

/** Only a section at the very start counts (white space before it is allowed). A `<think>` that never ends has no answer. */
export function splitThinking(text: string): Thinking {
  const m = /^\s*<think>/.exec(text);
  if (!m) {
    const t = text.trimStart();
    // The first characters of the tag, while it streams in: not an answer yet.
    return t !== "" && t.length < 7 && "<think>".startsWith(t) ? { thinking: null, open: false, answer: "" } : { thinking: null, open: false, answer: text };
  }
  const rest = text.slice(m[0].length);
  const end = rest.indexOf("</think>");
  if (end < 0) return { thinking: rest, open: true, answer: "" };
  return { thinking: rest.slice(0, end), open: false, answer: rest.slice(end + "</think>".length).replace(/^\s+/, "") };
}

/**
 * An edit's answer as it is offered to Replace (behaviour 68): the reasoning is gone, and an answer that is one code fence
 * and nothing else is the fence's content. Nothing else changes. The same rule as engine/agents CleanReplacement.
 */
export function cleanReplacement(text: string): string {
  const answer = splitThinking(text).answer;
  const lines = answer.replace(/\s+$/, "").replace(/\r\n/g, "\n").split("\n");
  if (lines.length < 2) return answer;
  const open = /^ *(`{3,})[^`]*$/.exec(lines[0]);
  if (!open) return answer;
  const n = open[1].length;
  const closes = (l: string) => { const t = l.trim(); return t.length >= n && /^`+$/.test(t); };
  const last = lines.length - 1;
  if (!closes(lines[last]) || lines.slice(1, last).some(closes)) return answer;
  return last === 1 ? "" : lines.slice(1, last).join("\n") + "\n";
}

/** What of the agent's output is the answer: without the reasoning, and for an edit as Replace gets it (when it is over). */
function visible(e: { request: AgentRequest; text: string; status: AgentStatus }): string {
  const text = stripMarkers(e.text); // a marker line the agent repeated is not part of the answer (behaviour 84)
  return (e.request.action === "edit" || e.request.action === "insert") && e.status === "done" ? cleanReplacement(text) : splitThinking(text).answer;
}

/** The lines an edit is about: the request's own, else those of its selection in the editor as it was when the request was made. */
function linesOf(request: AgentRequest, origin: AgentOrigin): { from: number; to: number } | null {
  if (request.from && request.to) return { from: request.from, to: request.to };
  if (request.action !== "edit" || origin.where !== "editor" || !origin.range || !origin.source) return null;
  const src = origin.source();
  return { from: lineOf(src, origin.range.start), to: lineOf(src, Math.max(origin.range.start, origin.range.end - 1)) };
}

/** The session of a document (a window): made on first use, so the menu and the Agent panel share it. */
export function agentSession(doc: Document, host: AgentHost): AgentSession {
  const have = sessions.get(doc);
  if (have?.host === host) return have.session;
  have?.session.destroy(); // another host (a window that was set up again): the old requests end with it
  const list: Entry[] = []; // oldest first
  const byRemote = new Map<string, Entry>();
  const early = new Map<string, AgentOutput[]>();
  const subs = new Set<(e: AgentEntry | null, c: AgentChange) => void>();
  let active: Entry | null = null;
  let seq = 0;
  let destroyed = false;

  const notify = (e: Entry | null, c: AgentChange) => subs.forEach((fn) => fn(e, c));
  const setStatus = (e: Entry, status: AgentStatus) => { e.status = status; notify(e, "status"); };
  /** Whether the request is in this state now: the state changes under a running function (cancel, the dialog), so the compiler's narrowing is not to be trusted. */
  const is = (e: Entry, ...states: AgentStatus[]): boolean => states.includes(e.status);

  function release(e: Entry): void {
    if (active === e) active = null;
    early.clear();
    pump();
  }
  function fail(e: Entry, error: string): void {
    e.error = error;
    e.waitingFor = "";
    setStatus(e, "failed");
    release(e);
  }

  function pump(): void {
    if (destroyed || active) return;
    const next = list.find((e) => e.status === "waiting" && e.waitingFor === "turn");
    if (!next) return;
    active = next;
    void run(next);
  }

  async function run(e: Entry): Promise<void> {
    let allowed = false;
    for (;;) {
      if (is(e, "cancelled")) return release(e);
      e.waitingFor = "";
      setStatus(e, "running");
      let id: string;
      try {
        id = await host.askAgent!(e.agent, e.request);
      } catch (err) {
        if (!is(e, "running")) return; // cancelled meanwhile; cancel() released it
        if (isNotAllowed(err) && !allowed) {
          allowed = true;
          e.waitingFor = "permission";
          setStatus(e, "waiting");
          const yes = await confirmAgentUse({ doc, host, agent: e.agent, request: e.request, onOpen: (d) => { e.dialog = d; } });
          e.dialog = null;
          if (!is(e, "waiting")) return;
          if (!yes) { cancel(e); return; }
          try {
            await host.allowAgent!(await agentId(host, e.agent));
          } catch (err2) {
            return fail(e, message(err2));
          }
          continue; // ask again, now that it is allowed
        }
        return fail(e, message(err));
      }
      if (!is(e, "running")) { // cancelled while the call was on its way: stop what started
        void host.cancelAgent?.(id)?.catch(() => {});
        return;
      }
      e.id = id;
      byRemote.set(id, e);
      for (const o of early.get(id) ?? []) apply(e, o);
      early.delete(id);
      return;
    }
  }

  function apply(e: Entry, o: AgentOutput): void {
    if (!is(e, "running")) return; // after a cancel, a failure or the end nothing changes the request
    if (o.text) {
      e.text += o.text;
      notify(e, "text");
    }
    if (!o.done) return;
    if (o.error) return fail(e, o.error);
    if (!visible({ request: e.request, text: e.text, status: "done" }).trim()) return fail(e, "The agent printed nothing.");
    setStatus(e, "done");
    release(e);
  }

  const off = host.on?.("agent:output", (o) => {
    const e = byRemote.get(o.id);
    if (e) return apply(e, o);
    if (active && active.status === "running" && !active.id) { // the call that gives the id has not come back yet
      const q = early.get(o.id) ?? [];
      q.push(o);
      early.set(o.id, q);
    }
  });

  function cancel(e: Entry): void {
    if (e.status !== "waiting" && e.status !== "running") return;
    const wasRunning = e.status === "running";
    e.waitingFor = "";
    e.dialog?.close();
    setStatus(e, "cancelled");
    if (wasRunning && e.id) void host.cancelAgent?.(e.id)?.catch(() => {});
    release(e);
  }

  const onHide = () => { for (const e of list) if (e.status === "running" || e.status === "waiting") cancel(e); };
  doc.defaultView?.addEventListener("pagehide", onHide);

  const session: AgentSession = {
    entries: () => list.slice().reverse(),
    ask(request, origin, agent = "") {
      const e: Entry = { n: ++seq, request, origin: { ...origin }, agent, status: "waiting", text: "", error: "", waitingFor: "turn", replaced: false, lines: linesOf(request, origin), id: "", dialog: null };
      list.push(e);
      notify(e, "added");
      doc.dispatchEvent(new CustomEvent(AGENT_PANEL, { detail: { open: true } }));
      const n = count(request.text);
      // A whole page or a section is never cut: it is sent whole or not at all. An insert's text is only context: Go cuts it.
      const unit = request.action !== "edit" ? "" : request.whole === true || request.target === "page" ? "page" : request.target === "section" ? "section" : "";
      const page = unit !== "";
      const refuse = (error: string) => {
        e.error = error;
        e.waitingFor = "";
        setStatus(e, "failed");
      };
      if (request.action === "chat" && count(request.question ?? "") > MAX_CHAT_QUESTION) {
        refuse(`The question has more than ${group(MAX_CHAT_QUESTION)} characters, which is the most Zenmark sends.`);
      } else if ((request.action === "edit" || request.action === "insert") && count(request.instruction ?? "") > MAX_CHAT_QUESTION) {
        refuse(`The instruction has more than ${group(MAX_CHAT_QUESTION)} characters, which is the most Zenmark sends.`);
      } else if (page && n > MAX_CHAT_PAGE) {
        refuse(`This ${unit} is longer than ${group(MAX_CHAT_PAGE)} characters: select the part to edit.`);
      } else if (!page && request.action !== "insert" && n > MAX_AGENT_TEXT) {
        refuse(`The selection has ${group(n)} characters. Zenmark sends at most 8,000: select less.`);
      } else {
        pump();
      }
      return e;
    },
    cancel: (e) => cancel(e as Entry),
    clear(scope = "all") {
      const over = (e: Entry) => (e.status === "done" || e.status === "failed" || e.status === "cancelled")
        && (scope === "all" || (scope === "chat") === (e.request.action === "chat"));
      if (!list.some(over)) return;
      for (let i = list.length - 1; i >= 0; i--) if (over(list[i])) list.splice(i, 1);
      notify(null, "cleared");
    },
    retry: (e) => session.ask(e.request, e.origin, e.agent),
    answer: (e) => {
      if (e.status !== "done") return null;
      const a = visible(e);
      return a.trim() ? a : null;
    },
    targetKept(e) {
      const o = e.origin;
      if (o.where !== "editor" || !o.range || !o.source) return false;
      const now = o.source();
      if (e.request.action === "insert") {
        const line = e.request.line ?? 0;
        return now.slice(o.range.start, o.range.end) === o.text && lineStart(now, line) === o.range.start && lineEnd(now, line) === o.range.end;
      }
      return now.slice(o.range.start, o.range.end) === o.text && !(o.whole && now.length !== o.range.end);
    },
    replaceState(e) {
      const o = e.origin;
      const insert = e.request.action === "insert";
      if (e.replaced) return { ok: false, why: insert ? "Already inserted" : "Already replaced" };
      const answer = session.answer(e);
      if (answer === null || o.where !== "editor" || !o.range || !o.source || !o.replace || e.request.action === "explain") return { ok: false, why: "" };
      const now = o.source();
      // An insert goes after a line: that line must still be there, at the same place.
      if (insert) {
        const line = e.request.line ?? 0;
        return now.slice(o.range.start, o.range.end) === o.text && lineStart(now, line) === o.range.start && lineEnd(now, line) === o.range.end
          ? { ok: true, why: "" } : { ok: false, why: "The text has changed" };
      }
      // A whole page is the range 0..length: text added after it was captured is a change too.
      if (now.slice(o.range.start, o.range.end) !== o.text || (o.whole && now.length !== o.range.end)) return { ok: false, why: "The text has changed" };
      if (o.whole && fit(answer, o.text) === o.text) return { ok: false, why: "No changes" };
      return { ok: true, why: "" };
    },
    replace(e) {
      const answer = session.answer(e);
      const o = e.origin;
      const state = session.replaceState(e);
      if (answer === null || !state.ok) return state.why === "The text has changed" ? "changed" : "unavailable";
      if (e.request.action === "insert") { // one insertion at the end of the line: one undo step, nothing removed
        const at = insertionAfter(o.source!(), e.request.line ?? 0, answer);
        o.replace!({ start: at.at, end: at.at }, at.text);
        (e as Entry).replaced = true;
        notify(e as Entry, "status");
        return "replaced";
      }
      const text = fit(answer, o.text);
      const range = o.range!;
      o.replace!(range, text);
      (e as Entry).replaced = true;
      notify(e as Entry, "status");
      return "replaced";
    },
    subscribe(fn) { subs.add(fn); return () => subs.delete(fn); },
    destroy() {
      if (destroyed) return;
      onHide();
      destroyed = true;
      off?.();
      doc.defaultView?.removeEventListener("pagehide", onHide);
      subs.clear();
      if (sessions.get(doc)?.session === session) sessions.delete(doc);
    },
  };
  sessions.set(doc, { host, session });
  return session;
}

/** The id of the agent a request goes to: the one named, else the default, else the first. */
async function agentId(host: AgentHost, agent: string): Promise<string> {
  if (agent) return agent;
  const list = (await host.agents?.()) ?? [];
  return (list.find((a) => a.default) ?? list[0])?.id ?? "";
}

// ---- the first use of an agent (behaviour 24)

export type ConfirmAgentOptions = {
  doc: Document;
  /** Lists the agents and builds the exact text: Settings' Test has no more of the host than this. */
  host: Partial<Pick<KitHost, "agents" | "agentPrompt">>;
  /** The agent's id; "" is the default one. */
  agent: string;
  request: AgentRequest;
  /** Pictures sent with the text, as data: addresses (engine/page-import): the dialog shows them. */
  photos?: string[];
  /** Called with the dialog once it is open (so a cancelled request can close it). */
  onOpen?(dialog: { close(): void }): void;
};

/**
 * The dialog of the first use: it names the agent and its command, shows the exact text that will be sent (asked of the host,
 * which builds it), and says that the agent may pass it to its provider and that a custom command may have tools of its
 * own. For a model server on this Mac (phase 2c) it shows the address and the model instead, and says the text goes to a
 * server on this Mac. Cancel is the default; resolves true only for Allow.
 */
export async function confirmAgentUse(o: ConfirmAgentOptions): Promise<boolean> {
  const { doc, host } = o;
  let info: AgentInfo | undefined;
  let prompt = "";
  try {
    const list = (await host.agents?.()) ?? [];
    info = o.agent ? list.find((a) => a.id === o.agent) : list.find((a) => a.default) ?? list[0];
    prompt = (await host.agentPrompt?.(o.request)) ?? "";
  } catch (err) {
    showStatus(doc, message(err), { error: true });
    return false;
  }
  if (!info || !prompt) {
    showStatus(doc, "Zenmark could not show what would be sent, so nothing was sent.", { error: true });
    return false;
  }
  const server = info.kind === "endpoint";
  return new Promise<boolean>((resolve) => {
    let allowed = false;
    const d = confirmDialog({
      doc,
      title: server ? `Ask the agent “${info!.id}”?` : `Run the agent “${info!.id}”?`,
      message: server
        ? "Zenmark will send the text below to a model server on this Mac, and to nothing else."
        : "Zenmark will start this command and send it the text below on its standard input. The agent may pass the text to its provider.",
      confirm: "Allow",
      onConfirm: () => { allowed = true; },
      onClose: () => queueMicrotask(() => resolve(allowed)), // onConfirm runs just after onClose
    });
    const box = d.el.querySelector(".zen-confirm")!;
    const command = el("p", "zen-agent-command", server ? `${info!.endpoint ?? info!.command} · ${info!.model ? `model ${info!.model}` : "the model the server was started with"}` : info!.command);
    const sent = el("pre", "zen-agent-sent", prompt);
    sent.tabIndex = 0;
    sent.setAttribute("aria-label", "The text that will be sent");
    const caveat = el("p", "zen-confirm-message", server
      ? "The server runs on this Mac. You are asked once for this address and model; changing either asks again."
      : info!.preset
        ? "Zenmark starts it with its tools turned off. You are asked once for this command; changing it asks again."
        : "This is a command of your own: it may have tools of its own, which Zenmark cannot prevent. You are asked once for this command; changing it asks again.");
    box.querySelector(".zen-confirm-message")!.after(command, sent, caveat);
    if (o.photos?.length) {
      const pictures = el("div", "zen-agent-photos");
      pictures.append(...o.photos.map((src, i) => Object.assign(el("img"), { src, alt: `Photo ${i + 1} that will be sent` })));
      const where = server ? "These photos are sent with the text, and stay on this Mac." : "These photos are sent with the text.";
      sent.before(el("p", "zen-confirm-message", where), pictures);
    }
    o.onOpen?.(d);
  });
}

// ---- Ask… (behaviour 22)

/** What the dialog says: Ask… asks a question; Edit… (phase 2e) the instruction. */
export type QuestionWords = { title: string; label: string; button: string; empty: string };
const ASK_WORDS: QuestionWords = { title: "Ask about the selection", label: "Question", button: "Ask", empty: "Type a question." };
export const EDIT_WORDS: QuestionWords = { title: "Edit the selection", label: "Instruction", button: "Edit", empty: "Type an instruction." };

/** The question dialog of Ask…, the New Page dialog's frame (and Edit…'s, with its own words). Resolves with the text typed, null when it is cancelled. */
export function askQuestion(doc: Document, selected: string, words: QuestionWords = ASK_WORDS): Promise<string | null> {
  return new Promise((resolve) => {
    const back = el("div", "zen-newpage-backdrop");
    const form = el("form", "zen-newpage zen-agent-question");
    form.setAttribute("role", "dialog");
    form.setAttribute("aria-modal", "true");
    form.noValidate = true;
    const title = el("h2", "zen-newpage-title", words.title);
    title.id = "zen-agent-question-title";
    form.setAttribute("aria-labelledby", title.id);
    const label = el("label", "zen-newpage-label", words.label);
    const input = el("input", "zen-newpage-name");
    input.type = "text";
    input.id = "zen-agent-question-input";
    input.autocomplete = "off";
    label.htmlFor = input.id;
    const hint = el("p", "zen-newpage-hint", `About: ${shortText(selected)}`);
    const error = el("p", "zen-newpage-error");
    error.setAttribute("role", "alert");
    const actions = el("div", "zen-newpage-actions");
    const cancel = button("Cancel", () => close(null));
    const send = el("button", "primary", words.button);
    send.type = "submit";
    actions.append(cancel, send);
    form.append(title, label, input, hint, error, actions);
    back.append(form);
    doc.body.append(back);
    const before = doc.activeElement as HTMLElement | null;
    input.focus();
    let closed = false;
    function close(value: string | null): void {
      if (closed) return;
      closed = true;
      doc.removeEventListener("keydown", onKey, true);
      back.remove();
      if (before?.isConnected) before.focus();
      resolve(value);
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      e.preventDefault();
      e.stopPropagation();
      close(null);
    };
    doc.addEventListener("keydown", onKey, true);
    back.addEventListener("mousedown", (e) => { if (e.target === back) close(null); });
    form.addEventListener("submit", (e) => {
      e.preventDefault();
      const q = input.value.trim();
      if (!q) {
        error.textContent = words.empty;
        input.focus();
        return;
      }
      close(q);
    });
  });
}


// ---- the Agent panel

const ACTION: Record<AgentRequest["action"], string> = { explain: "Explain", fix: "Fix", ask: "Ask", chat: "Chat", edit: "Edit", insert: "Insert" };
const STATUS: Record<AgentStatus, string> = { waiting: "Waiting", running: "Running", done: "Done", failed: "Failed", cancelled: "Cancelled" };
/** The quote of a request shows this many lines (and characters) until Show More. */
const QUOTE_LINES = 3;
const QUOTE_CHARS = 160;
let panelSeq = 0;

/** The selected text cut to three lines, with … when something was left out; the text itself when it is short. */
function cutQuote(text: string): string {
  const head = text.split("\n").slice(0, QUOTE_LINES).join("\n");
  const cut = head.length > QUOTE_CHARS ? head.slice(0, QUOTE_CHARS) : head;
  return cut === text ? text : cut + "…";
}

type ThinkView = { el: HTMLDetailsElement; summary: HTMLElement; body: HTMLElement };
const STREAM_EVERY = 250; // ms between two renders of a streaming answer (behaviour 90)
type Stream = { source: string; node: HTMLElement | null; busy: boolean; dirty: boolean; last: number; timer: ReturnType<typeof setTimeout> | null };
type Block = { el: HTMLElement; answer: HTMLElement | null; think: ThinkView | null };

export type AgentPanel = {
  /** Opens it by hand: the focus goes into the panel (into its box, when it has one). */
  open(): void;
  /** Closes it. Cancels nothing: a request goes on and its answer is there when the panel opens again. */
  close(): void;
  toggle(): void;
  isOpen(): boolean;
  /** Phase 2d: starts the conversation again (⌘N in the panel, and the header's New Conversation). */
  newConversation(): void;
  /** Whether the focus is inside the panel: the shell leaves ⌘N to it then. */
  hasFocus(): boolean;
  destroy(): void;
};

/**
 * The Agent panel: this window's requests as one column of blocks, newest first, in the shared side panel (the panel has the
 * frame, the width and the header; this fills its body). The request session, Replace and Try Again are phase 2's, as they
 * are. A build without the `agents` feature, or a host that cannot ask, gets an inert panel: nothing is added anywhere.
 *
 * It opens by itself when a request starts (the AGENT_PANEL event, the focus stays at the selection) and by hand (open,
 * toggle: the focus goes into the panel). While it is closed, the button carries a notice dot for an answer or a failure.
 */
export function createAgentPanel(o: {
  doc: Document; host: AgentHost; layout: Pick<Layout, "setSidePanel" | "setNotice">; pages?: PageFollower;
  /** A link of a rendered answer to a page of the folder (phase 2g): its path and anchor. Without it such a link does nothing. */
  openPage?: (path: string, anchor: string) => void;
}): AgentPanel {
  const { doc, host, layout } = o;
  if (!hasFeature(host, "agents") || !host.askAgent) {
    return { open() {}, close() {}, toggle() {}, isOpen: () => false, newConversation() {}, hasFocus: () => false, destroy() {} };
  }
  const session = agentSession(doc, host);
  const id = ++panelSeq;
  const blocks = new Map<number, Block>();
  const thinkOpen = new Set<number>(); // the requests whose Thinking the user opened (kept when the block is drawn again)
  const expanded = new Set<number>(); // the requests whose whole quote is shown
  const timers = new Set<ReturnType<typeof setTimeout>>();
  let known: readonly AgentInfo[] | null = null; // the agents, once the host has told
  let opened = false;
  let before: HTMLElement | null = null; // where the focus was when the panel was opened by hand

  const chat = createChat({ doc, host, session, pages: o.pages });
  const fresh = button("New Conversation", () => chat.newConversation(), { className: "ghost" });
  fresh.dataset.action = "new-conversation";
  fresh.title = keyLabel("Start again with no earlier questions (⌘N in the panel)");
  const clear = button("Clear", () => session.clear("requests"), { className: "ghost" });
  clear.dataset.action = "clear";
  const sp: SidePanel = createSidePanel(doc, {
    id: AGENT_BUTTON,
    title: "Agent",
    headerButtons: [fresh, clear],
    onClose: () => close(),
    onReplaced: () => { opened = false; },
  });
  sp.body.tabIndex = -1; // the focus can be put in it
  sp.body.classList.add("zen-agent-body");
  const thread = el("div", "zen-agent-thread"); // the column of blocks scrolls; the box under it does not
  sp.body.append(thread, chat.el);
  // ⌘N inside the panel starts the conversation again (the app's menu sends the same through hasFocus/newConversation).
  sp.el.addEventListener("keydown", (e) => {
    if (e.metaKey && !e.shiftKey && !e.altKey && !e.ctrlKey && e.key.toLowerCase() === "n") {
      e.preventDefault();
      e.stopPropagation();
      chat.newConversation();
    }
  });

  const isOver = (e: AgentEntry) => e.status === "done" || e.status === "failed" || e.status === "cancelled";
  /** Clear takes the menu's finished requests; New Conversation takes the thread: each is off when it has nothing to do. */
  function syncHeader(): void {
    clear.disabled = !session.entries().some((e) => isOver(e) && !chat.isTurn(e));
    fresh.disabled = !chat.hasConversation();
  }
  chat.onChange(syncHeader);
  // Phase 2f (behaviour 77): what checking an answer found, by request: "checking", or the lines to show (none shows no line).
  const checks = new Map<number, string>();
  /** The words under an answer: the new problems and the fixed ones; "" when there is nothing to say. */
  function checkText(r: AssistCheck): string {
    const out: string[] = [];
    if (r.new.length === 1) out.push(`1 new problem: line ${r.new[0].line}: ${r.new[0].message}`);
    else if (r.new.length > 1) out.push(`${r.new.length} new problems:`, ...r.new.map((p) => `  line ${p.line}: ${p.message}`));
    if (r.fixed > 0) out.push(`${r.fixed} ${r.fixed === 1 ? "problem" : "problems"} fixed`);
    return out.join("\n");
  }
  /** The page as it would be with the answer in place; null when there is no such place (the text changed, a reader, no path). */
  function afterAnswer(e: AgentEntry): { before: string; after: string } | null {
    const o = e.origin;
    const a = session.answer(e);
    if (a === null || !e.request.path || o.where !== "editor" || !o.source || !o.range || !session.replaceState(e).ok) return null;
    const before = o.source();
    if (e.request.action === "insert") {
      const at = insertionAfter(before, e.request.line ?? 0, a);
      return { before, after: before.slice(0, at.at) + at.text + before.slice(at.at) };
    }
    return { before, after: before.slice(0, o.range.start) + fit(a, o.text) + before.slice(o.range.end) };
  }
  function startCheck(e: AgentEntry): void {
    if ((e.request.action !== "edit" && e.request.action !== "insert") || !host.assistCheck || checks.has(e.n)) return;
    const w = afterAnswer(e);
    if (!w) return;
    checks.set(e.n, "Checking…");
    void host.assistCheck(e.request.path!, w.before, w.after).then(
      (r) => checks.set(e.n, checkText(r)),
      () => checks.set(e.n, ""), // a check that failed says nothing
    ).then(() => { if (opened && session.entries().includes(e)) redraw(e); });
  }
  const defaultAgent = () => (known?.find((a) => a.default) ?? known?.[0])?.id ?? "";

  // Phase 2g (behaviours 85 and 86): answers rendered by the host, once per request and view, and the toggles of Preview and Source.
  const rendered = new Map<string, Promise<HTMLElement | null>>();
  const toggled = new Set<number>(); // the requests whose Preview (an edit) or Source (an insert) is on
  /** What a request is shown as when it is done: its answer as markdown, the change it makes, the text it adds, or plain text. */
  function kindOf(e: AgentEntry): "markdown" | "edit" | "insert" | "plain" {
    const a = e.request.action;
    if (a === "explain" || a === "ask" || a === "chat") return "markdown";
    if ((a === "edit" || a === "insert") && e.origin.where === "editor" && session.answer(e) !== null) return a;
    return "plain";
  }
  // Phase 2g, behaviour 90: while an Ask answer streams, its finished blocks are rendered (throttled, one at a time) and the
  // block being written stays plain text below. Per running request: the head shown, and the render in flight.
  const streams = new Map<number, Stream>();
  const asksMarkdown = (e: AgentEntry) => e.request.action === "explain" || e.request.action === "ask" || e.request.action === "chat";
  function dropStream(n: number): void {
    const st = streams.get(n);
    if (!st) return;
    if (st.timer) { clearTimeout(st.timer); timers.delete(st.timer); }
    streams.delete(n);
  }
  /** The plain tail: what the shown head does not cover. */
  function tailOf(e: AgentEntry, st: Stream | undefined): string {
    const v = visible(e);
    if (!st?.node) return v;
    return v.startsWith(st.source) ? v.slice(st.source.length) : splitFinished(v).tail;
  }
  /** The answer's two parts: the rendered head (if there is one) and the plain tail. */
  function streamParts(e: AgentEntry, answer: HTMLElement): void {
    const st = streams.get(e.n);
    const head = el("div", "zen-agent-stream-head");
    if (st?.node) head.append(st.node);
    answer.replaceChildren(head, el("span", "zen-agent-stream-tail", tailOf(e, st)));
  }
  function scheduleStream(e: AgentEntry): void {
    if (!opened || e.status !== "running" || !host.preview || !asksMarkdown(e)) return;
    let st = streams.get(e.n);
    if (!st) streams.set(e.n, st = { source: "", node: null, busy: false, dirty: false, last: -Infinity, timer: null });
    if (st.busy) { st.dirty = true; return; }
    if (st.timer) return;
    const wait = Math.max(0, st.last + STREAM_EVERY - Date.now());
    if (wait === 0) return runStream(e, st);
    const t = setTimeout(() => { timers.delete(t); st!.timer = null; runStream(e, st!); }, wait);
    st.timer = t;
    timers.add(t);
  }
  function runStream(e: AgentEntry, st: Stream): void {
    if (e.status !== "running") return;
    const head = splitFinished(visible(e)).head;
    if (!head.trim() || head === st.source) return; // nothing new has been finished
    st.busy = true;
    st.dirty = false;
    st.last = Date.now();
    void renderAnswer({ doc, host, path: e.origin.path || e.request.path || "", source: head, openPage: o.openPage }).catch(() => null).then((node) => {
      st.busy = false;
      if (streams.get(e.n) !== st || e.status !== "running" || !session.entries().includes(e)) return; // late: the answer ended or is gone
      if (node) {
        st.node = node;
        st.source = head;
        const b = blocks.get(e.n);
        const box = b?.answer?.querySelector(".zen-agent-stream-head");
        if (b?.answer && box) {
          const stick = atBottom();
          box.replaceChildren(node); // the new render replaces the old one only now that it is ready
          b.answer.querySelector(".zen-agent-stream-tail")!.textContent = tailOf(e, st);
          if (stick) toBottom();
        }
      }
      if (st.dirty) scheduleStream(e);
    });
  }

  /** Renders `source` into `box` once the host has done it; a failure leaves the plain text that is there. */
  function paintRendered(e: AgentEntry, box: HTMLElement, source: string, view: string, done?: (ok: boolean) => void): void {
    if (!host.preview) return done?.(false);
    const key = `${e.n}:${view}`;
    let p = rendered.get(key);
    if (!p) {
      p = renderAnswer({ doc, host, path: e.origin.path || e.request.path || "", source, openPage: o.openPage }).catch(() => null);
      rendered.set(key, p);
    }
    void p.then((node) => {
      if (!box.isConnected) return; // the block was drawn again: its new box paints itself
      if (!node) return done?.(false);
      box.replaceChildren(node);
      done?.(true);
    });
  }
  /** The header of a change: its words, with the range as the button that shows the lines in the editor. */
  function changeHead(e: AgentEntry, parts: HeaderParts): HTMLElement {
    const p = el("p", "zen-agent-change-head");
    p.append(parts.prefix);
    if (e.origin.select && e.origin.range) {
      const b = button(`Show ${parts.range} in the editor`, () => { if (session.targetKept(e)) e.origin.select!(e.origin.range!); }, { text: parts.range, className: "ghost zen-agent-lines" });
      b.dataset.action = "show-lines";
      syncLines(e, b);
      p.append(b);
    } else {
      p.append(parts.range);
    }
    p.append(parts.rest);
    return p;
  }
  /** The range button is off, with the reason, when the text is no longer where the request found it (behaviour 87). */
  function syncLines(e: AgentEntry, b: HTMLButtonElement): void {
    const ok = session.targetKept(e);
    b.disabled = !ok;
    b.title = ok ? "Show these lines in the editor" : "The text has changed";
  }

  function drawBlock(e: AgentEntry): Block {
    const block = el("section", "zen-agent-block");
    block.dataset.n = String(e.n);
    const name = e.agent || defaultAgent();
    const head = el("div", "zen-agent-block-head");
    head.append(el("span", "zen-agent-block-title", name ? `${ACTION[e.request.action]} · ${name}` : ACTION[e.request.action]), el("span", "zen-agent-status", STATUS[e.status]));
    block.append(head);

    const turn = chat.isTurn(e); // a question of the box has no selected text to quote
    const whole = e.request.text;
    const quoted = el("pre", "zen-agent-quote");
    const short = cutQuote(whole);
    const full = expanded.has(e.n);
    quoted.textContent = full ? whole : short;
    const quote = !turn && e.request.action !== "insert"; // an insert's text is only the context
    if (quote) block.append(quoted);
    if (quote && short !== whole) {
      const more = button(full ? "Show Less" : "Show More", () => {
        if (expanded.has(e.n)) expanded.delete(e.n);
        else expanded.add(e.n);
        const full2 = expanded.has(e.n);
        quoted.textContent = full2 ? whole : short;
        more.textContent = full2 ? "Show Less" : "Show More";
        more.setAttribute("aria-expanded", String(full2));
      }, { className: "ghost zen-agent-more" });
      more.dataset.action = "show-more";
      more.setAttribute("aria-expanded", String(full));
      block.append(more);
    }
    if (e.request.question) block.append(el("p", "zen-agent-question-text", e.request.question));
    if (e.request.instruction) block.append(el("p", "zen-agent-question-text", e.request.instruction));

    let answer: HTMLElement | null = null;
    let think: ThinkView | null = null;
    let insertSource: HTMLButtonElement | null = null; // the Source toggle of an insert: shown once the text is rendered
    const busy = e.status === "running" || e.status === "waiting";
    if (e.status === "running" || e.status === "done") {
      const parts = splitThinking(e.text);
      think = parts.thinking === null ? null : drawThinking(e, parts);
      if (think) block.append(think.el);
      answer = el("div", "zen-agent-answer");
      const kind = e.status === "done" ? kindOf(e) : "plain";
      const streamed = e.status === "running" && host.preview !== undefined && asksMarkdown(e);
      // a finished answer starts from what streamed (the rendered head and the plain tail), so nothing blanks before the last render
      if (streamed || (kind === "markdown" && streams.get(e.n)?.node)) streamParts(e, answer);
      else answer.textContent = visible(e);
      if (e.status !== "running") dropStream(e.n);
      else if (streamed) scheduleStream(e);
      answer.setAttribute("aria-live", "polite"); // it announces the end, not each piece: busy holds it back
      answer.setAttribute("aria-busy", String(busy));
      const full = session.answer(e) ?? "";
      if (kind === "markdown") {
        block.append(answer);
        paintRendered(e, answer, visible(e), "md");
      } else if (kind === "edit") {
        // The change, not only the new text: the lines that go and come, or with Preview the new text rendered.
        const after = fit(full, e.origin.text);
        const rows = diffRows(e.origin.text, after, e.lines?.from ?? 1);
        const n = diffCounts(rows);
        const scope = e.request.target ?? (e.request.whole || e.origin.whole ? "page" : "selection");
        block.append(changeHead(e, changeHeader({ target: scope, from: e.lines?.from ?? 1, to: e.lines?.to ?? 1, removed: n.removed, added: n.added, title: sectionTitle(e.origin.text) })));
        const previewing = toggled.has(e.n) && Boolean(host.preview);
        answer.hidden = !previewing;
        block.append(answer);
        if (previewing) paintRendered(e, answer, full, "preview");
        else block.append(diffBody(doc, rows));
      } else if (kind === "insert") {
        block.append(changeHead(e, insertHeader(full, e.request.line ?? 1)));
        block.append(answer);
        if (!toggled.has(e.n)) paintRendered(e, answer, full, "md", (ok) => { if (insertSource) insertSource.hidden = !ok; });
      } else {
        block.append(answer);
      }
      const found = checks.get(e.n);
      if (found) {
        const c = el("p", "zen-agent-check", found);
        c.setAttribute("aria-live", "polite");
        block.append(c);
      }
    }
    if (e.status === "waiting") block.append(el("p", "zen-agent-message", e.waitingFor === "permission" ? "Waiting for your answer to the question about running this agent." : "Waiting for the request before it."));
    if (e.status === "failed") {
      const m = el("p", "zen-agent-message", e.error);
      m.setAttribute("role", "alert");
      block.append(m);
    }
    if (e.status === "cancelled") block.append(el("p", "zen-agent-message", "Cancelled."));

    const actions = el("div", "zen-inspector-actions");
    const add = (action: string, label: string, run: () => void): HTMLButtonElement => {
      const b = button(label, run);
      b.dataset.action = action;
      actions.append(b);
      return b;
    };
    if (busy) add("stop", "Stop", () => session.cancel(e));
    if (e.status === "failed" || e.status === "cancelled") add("retry", "Try Again", () => { if (turn) chat.retry(e); else session.retry(e); });
    if (e.status === "done") {
      const text = session.answer(e) ?? "";
      const copy = add("copy", "Copy", () => {
        void copyText(doc, text).then((ok) => {
          if (!ok) return showStatus(doc, "Could not copy to the clipboard", { error: true });
          copy.textContent = "Copied";
          const t = setTimeout(() => { timers.delete(t); copy.textContent = "Copy"; }, 1500);
          timers.add(t);
        });
      });
      const kind = kindOf(e);
      if (host.preview && (kind === "edit" || kind === "insert")) {
        const on = toggled.has(e.n);
        const t = add(kind === "edit" ? "preview" : "source", kind === "edit" ? "Preview" : "Source", () => {
          if (toggled.has(e.n)) toggled.delete(e.n);
          else toggled.add(e.n);
          redraw(e);
        });
        t.setAttribute("aria-pressed", String(on));
        if (kind === "insert") { insertSource = t; t.hidden = !on; }
      }
      const edits = e.request.action !== "explain" && !turn;
      if (edits && e.origin.where === "editor" && e.origin.replace) {
        const why = el("p", "zen-agent-why");
        why.id = `zen-agent-why-${id}-${e.n}`;
        const page = e.origin.whole === true; // an edit of the whole page says how much it changes
        const insert = e.request.action === "insert";
        const section = e.request.target === "section";
        const label = insert ? `Insert at Line ${e.request.line ?? 1}` : page ? replacePageLabel(e.origin.text, fit(text, e.origin.text)) : section ? "Replace Section" : "Replace";
        const r = add("replace", label, () => {
          const done = session.replace(e);
          if (done === "replaced") showStatus(doc, insert ? "Inserted the text. Undo takes it out." : page ? "Replaced the page. Undo puts it back." : section ? "Replaced the section. Undo puts it back." : "Replaced the selection. Undo puts it back.");
          else if (done === "changed") showStatus(doc, "The text has changed", { error: true });
          refreshReplace();
        });
        r.setAttribute("aria-describedby", why.id);
        block.append(why);
        block.append(actions);
        return { el: block, answer, think };
      }
      if (edits && e.origin.where === "reader" && e.origin.openEditor) add("open-editor", "Open in Editor", () => e.origin.openEditor!());
    }
    if (actions.childElementCount) block.append(actions);
    return { el: block, answer, think };
  }

  /** The reasoning of an answer, folded: a closed details above the answer, "Thinking…" while it still streams. Text only. */
  function drawThinking(e: AgentEntry, parts: Thinking): ThinkView {
    const d = el("details", "zen-agent-thinking");
    d.open = thinkOpen.has(e.n);
    d.addEventListener("toggle", () => { if (d.open) thinkOpen.add(e.n); else thinkOpen.delete(e.n); });
    const summary = el("summary", "zen-agent-thinking-title");
    const body = el("div", "zen-agent-thinking-text");
    d.append(summary, body);
    const view = { el: d, summary, body };
    paintThinking(view, parts, e.status === "running");
    return view;
  }
  function paintThinking(v: ThinkView, parts: Thinking, running: boolean): void {
    v.summary.textContent = parts.open && running ? "Thinking…" : "Thinking";
    v.body.textContent = (parts.thinking ?? "").trim();
  }

  const atBottom = () => thread.scrollHeight - thread.scrollTop - thread.clientHeight <= 24;
  const toBottom = () => { thread.scrollTop = thread.scrollHeight; };

  /** The body: the blocks, or the text that says what to do. Redrawn when a request is added or removed. */
  function draw(): void {
    const entries = session.entries();
    const focused = sp.body.contains(doc.activeElement);
    for (const n of Array.from(streams.keys())) if (!entries.some((x) => x.n === n)) dropStream(n);
    for (const k of Array.from(rendered.keys())) if (!entries.some((x) => k.startsWith(`${x.n}:`))) rendered.delete(k);
    blocks.clear();
    syncHeader();
    if (entries.length === 0) {
      if (known !== null && known.length === 0) {
        const none = panelEmpty("No agent is set up", "Zenmark runs a command-line agent you have installed. Add one under agents: in config.yml, then choose it in Settings › Agents.");
        const setUp = button("Set Up an Agent…", () => {
          const handled = !doc.dispatchEvent(new CustomEvent(OPEN_AGENT_SETTINGS, { detail: { section: "agents" }, cancelable: true }));
          if (!handled) showStatus(doc, "Add an agent under agents: in config.yml, then choose it in Settings › Agents.");
        });
        none.append(setUp);
        thread.replaceChildren(none);
      } else {
        thread.replaceChildren(panelEmpty("No requests yet", "Ask about this page below, or select text and choose Explain, Fix or Ask (⇧⌘A)."));
      }
    } else {
      const col = el("div", "zen-agent-blocks");
      for (const e of entries.slice().reverse()) { // oldest at the top, the newest at the bottom beside the box
        const b = drawBlock(e);
        blocks.set(e.n, b);
        col.append(b.el);
      }
      thread.replaceChildren(col);
    }
    refreshReplace();
    if (focused && !sp.body.contains(doc.activeElement)) sp.body.focus(); // what had the focus was redrawn
  }

  /** Redraws one block after its request changed (its status), in place. */
  function redraw(e: AgentEntry): void {
    const old = blocks.get(e.n);
    if (!old) return draw();
    const focused = old.el.contains(doc.activeElement);
    const stick = atBottom(); // a thread that was at the bottom keeps the new buttons and the check line in view
    const next = drawBlock(e);
    old.el.replaceWith(next.el);
    blocks.set(e.n, next);
    syncHeader();
    refreshReplace();
    if (stick) toBottom();
    if (focused && !sp.body.contains(doc.activeElement)) sp.body.focus();
  }

  /** The Replace buttons follow the editor's text: each says why it is off. */
  function refreshReplace(): void {
    for (const e of session.entries()) {
      const lines = blocks.get(e.n)?.el.querySelector<HTMLButtonElement>('button[data-action="show-lines"]');
      if (lines) syncLines(e, lines);
      const b = blocks.get(e.n)?.el.querySelector<HTMLButtonElement>('button[data-action="replace"]');
      if (!b) continue;
      const s = session.replaceState(e);
      b.disabled = !s.ok;
      const why = doc.getElementById(b.getAttribute("aria-describedby") ?? "");
      if (why) why.textContent = s.ok || s.why === "No changes" ? "" : s.why; // the button says No changes itself
    }
  }
  const onInput = () => { if (opened) refreshReplace(); };
  doc.addEventListener("input", onInput, true);

  function refreshAgents(): void {
    void Promise.resolve(host.agents?.()).then((list) => {
      const next = list ?? [];
      const changed = known === null || next.length !== known.length || next.some((a, i) => a.id !== known![i].id || a.default !== known![i].default);
      known = next;
      chat.setAgents(next);
      if (opened && changed) draw();
    }, () => {});
  }

  // A new default in Settings, or a changed list: the box follows at once, and when the window comes back (behaviour 89).
  const offAgents = host.on?.("agents:changed", () => refreshAgents());
  const onFocus = () => refreshAgents();
  doc.defaultView?.addEventListener("focus", onFocus);

  function notice(e: AgentEntry): void {
    if (opened) return;
    if (e.status === "done") layout.setNotice(AGENT_BUTTON, "Answer ready");
    else if (e.status === "failed") layout.setNotice(AGENT_BUTTON, "Agent failed");
    else if (e.status === "running") layout.setNotice(AGENT_BUTTON, "Agent working");
    else if (e.status === "cancelled") layout.setNotice(AGENT_BUTTON, null);
  }

  const off = session.subscribe((e, change) => {
    if (e && change === "status") notice(e);
    if (e && change === "status" && e.status === "done") startCheck(e);
    if (!opened) return;
    if (change === "added" || change === "cleared" || !e) {
      draw();
      if (change === "added") toBottom(); // a new request: the thread scrolls to it
      return;
    }
    if (change === "text") {
      const b = blocks.get(e.n);
      const stick = atBottom(); // an answer stays in view only for someone who was already at the bottom
      if (b?.answer) {
        const parts = splitThinking(e.text);
        if (parts.thinking !== null && !b.think) { // the reasoning begins: its fold goes above the answer
          b.think = drawThinking(e, parts);
          b.answer.before(b.think.el);
        } else if (b.think && parts.thinking !== null) paintThinking(b.think, parts, true);
        const tail = b.answer.querySelector(".zen-agent-stream-tail");
        if (tail) {
          tail.textContent = tailOf(e, streams.get(e.n));
          scheduleStream(e);
        } else b.answer.textContent = visible(e);
      }
      if (stick) toBottom();
      return;
    }
    redraw(e);
  });

  function show(focus: boolean): void {
    const was = opened;
    if (!was) {
      opened = true;
      layout.setNotice(AGENT_BUTTON, null);
      layout.setSidePanel(sp);
      draw();
      toBottom();
      refreshAgents();
    }
    if (focus) {
      if (!was && !sp.el.contains(doc.activeElement)) before = doc.activeElement instanceof HTMLElement && doc.activeElement !== doc.body ? doc.activeElement : null;
      if (chat.el.hidden) sp.body.focus();
      else chat.focus();
    }
  }

  function close(): void {
    if (!opened) return;
    opened = false;
    const back = sp.el.contains(doc.activeElement) && before?.isConnected ? before : null;
    before = null;
    layout.setSidePanel(null);
    back?.focus();
  }

  const onEvent = (ev: Event) => {
    const want = (ev as CustomEvent<{ open?: boolean } | null>).detail?.open;
    if (want === true) show(false);
    else if (want === false) close();
    else if (opened) close();
    else show(true);
  };
  doc.addEventListener(AGENT_PANEL, onEvent);

  return {
    open: () => show(true),
    close,
    toggle: () => (opened ? close() : show(true)),
    isOpen: () => opened,
    newConversation: () => chat.newConversation(),
    hasFocus: () => sp.el.contains(doc.activeElement),
    destroy() {
      off();
      offAgents?.();
      doc.defaultView?.removeEventListener("focus", onFocus);
      chat.destroy();
      doc.removeEventListener(AGENT_PANEL, onEvent);
      doc.removeEventListener("input", onInput, true);
      timers.forEach((t) => clearTimeout(t));
      timers.clear();
      if (opened) {
        opened = false;
        layout.setSidePanel(null);
      }
      sp.destroy();
    },
  };
}
