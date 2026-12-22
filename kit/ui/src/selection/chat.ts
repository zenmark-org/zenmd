// A conversation about the open page (ui/selection-menu, phase 2d): the box at the bottom of the Agent panel, the Page chip,
// and the earlier turns that each new question sends. The turns themselves are requests of the panel's session (so the queue,
// the first-use dialog, Stop and the streaming are the ones the menu's requests have), with the action "chat".
//
// The conversation lives in this object, in memory, for this window only: it is never written to disk, never logged, and
// closing the window forgets it. Menu requests (Explain, Fix…, Ask…) do not read it and do not join it.
import type { AgentInfo, AgentRequest, AgentTurn } from "../host";
import { openMenu, type MenuEntry } from "../nav/menu";
import { el } from "../shell/dom";
import { keyLabel } from "../shell/platform";
import type { AgentEntry, AgentHost, AgentOrigin, AgentSession } from "./ask";
import { lineEnd, lineOf, lineStart, sectionAt } from "./section";
import { showStatus } from "./status";

/** A page is cut here, in characters (the Go side cuts the same way). */
export const MAX_CHAT_PAGE = 48000;
/** The longest question of the box, in characters. */
export const MAX_CHAT_QUESTION = 4000;
/** The earlier turns together, in characters; the oldest go first. */
export const MAX_CHAT_HISTORY = 96000;
/** The box grows to this many lines, then scrolls. */
export const CHAT_MAX_LINES = 8;

const chars = (s: string): number => { let n = 0; for (const _ of s) n++; return n; };
const group = (n: number): string => String(n).replace(/\B(?=(\d{3})+(?!\d))/g, ",");
const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

/** The page as it is sent: at most 48,000 characters (not UTF-16 units). */
export function cutPage(source: string): { text: string; cut: boolean } {
  if (source.length <= MAX_CHAT_PAGE) return { text: source, cut: false }; // fewer units, so fewer characters
  const all = Array.from(source);
  return all.length > MAX_CHAT_PAGE ? { text: all.slice(0, MAX_CHAT_PAGE).join(""), cut: true } : { text: source, cut: false };
}

/** The page's title: its first H1; the front matter's `title:` only without one; else the file's name. */
export function pageTitle(source: string, path: string): string {
  const fm = /^---\r?\n([\s\S]*?)\r?\n---[ \t]*(?:\r?\n|$)/.exec(source);
  const body = fm ? source.slice(fm[0].length) : source;
  const h1 = /^#[ \t]+(.+?)[ \t]*#*[ \t]*$/m.exec(body)?.[1]?.trim();
  if (h1) return h1;
  const t = fm ? /^title:[ \t]*(.+?)[ \t]*$/m.exec(fm[1])?.[1]?.trim().replace(/^(['"])(.*)\1$/, "$2") : "";
  if (t) return t;
  const name = path.split("/").pop() ?? path;
  return name.replace(/\.[^.]*$/, "") || name;
}

/** The turns that are sent: the oldest go first until the questions and answers together are at most 96,000 characters. */
export function trimHistory<T extends AgentTurn>(turns: readonly T[]): T[] {
  const keep = turns.filter((t) => t.question.trim() && t.answer.trim());
  let size = keep.reduce((n, t) => n + chars(t.question) + chars(t.answer), 0);
  while (keep.length && size > MAX_CHAT_HISTORY) {
    const t = keep.shift()!;
    size -= chars(t.question) + chars(t.answer);
  }
  return keep;
}

/**
 * The editor of this window, as the box's modes see it (phases 2e and 2f): the page's text as it is now (the draft), the
 * selection, the cursor, the way to put text in as one undo step, and a way to hear when the text or the selection changes.
 */
export type EditorTarget = {
  path: string;
  source(): string;
  /** The editor's selection in UTF-16 units; null when there is none. */
  selection(): { start: number; end: number } | null;
  /** The cursor's offset (the end of the selection when there is one); without it the selection's end, else the top. */
  cursor?(): number;
  replace(range: { start: number; end: number }, text: string): void;
  /** Selects the range and scrolls it into view, as Find does; nothing changes (phase 2g, behaviour 87). */
  select?(range: { start: number; end: number }): void;
  subscribe(fn: () => void): () => void;
};

/** Ask answers a question; Edit changes the selection, the section or the page; Insert puts new text at the cursor's line. */
export type ChatMode = "ask" | "edit" | "insert";
/** What an Ask is about, or an Edit changes: the selection, the section at the cursor, or the whole page. */
export type Scope = "selection" | "section" | "page";

const editors = new WeakMap<Document, { target: EditorTarget | null; subs: Set<() => void>; mode: ChatMode; agent: string }>();
const editorSlot = (doc: Document) => {
  let s = editors.get(doc);
  if (!s) editors.set(doc, (s = { target: null, subs: new Set(), mode: "ask", agent: "" }));
  return s;
};

/** The editor of this window says it is there. Returns the way to say it is gone. Only one editor is shown at a time: the last one wins. */
export function registerEditor(doc: Document, target: EditorTarget): () => void {
  const slot = editorSlot(doc);
  slot.target = target;
  slot.subs.forEach((fn) => fn());
  return () => {
    if (slot.target !== target) return;
    slot.target = null;
    slot.mode = "ask"; // the page has no place in an editor now: only Ask is left
    slot.subs.forEach((fn) => fn());
  };
}

/** A new conversation's secret: 32 lower-case hex characters, from the system's random numbers. */
function newMarker(): string {
  const bytes = new Uint8Array(16);
  const c = (globalThis as { crypto?: Crypto }).crypto;
  if (c?.getRandomValues) c.getRandomValues(bytes);
  else for (let i = 0; i < bytes.length; i++) bytes[i] = Math.floor(Math.random() * 256);
  return Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
}

const words = (s: string): number => s.trim().split(/\s+/).filter(Boolean).length;
const NOT_EDITABLE = "Open the page in the editor to edit it";
const MODES: { mode: ChatMode; label: string; key: string }[] = [
  { mode: "ask", label: "Ask", key: "1" }, { mode: "edit", label: "Edit", key: "2" }, { mode: "insert", label: "Insert", key: "3" },
];
const wordsLabel = (text: string): string => { const n = words(text); return `${n} ${n === 1 ? "word" : "words"}`; };

/** What the panel follows: the path of the page shown in the window (or being edited), "" or null for none. */
export type PageFollower = {
  current(): string | null;
  /** Calls fn when the page shown changes; returns the way to stop. */
  subscribe(fn: () => void): () => void;
};

export type ChatOptions = {
  doc: Document;
  host: AgentHost;
  session: AgentSession;
  pages?: PageFollower;
};

export type Chat = {
  /** The box with its chip and Send: the bottom of the panel. */
  el: HTMLElement;
  /** Whether the request is a turn of the conversation. */
  isTurn(e: AgentEntry): boolean;
  /** Try Again for a turn: the question again, with the earlier turns and the page as they are now. */
  retry(e: AgentEntry): void;
  /** Starts again with no earlier turns: stops a turn that runs and takes the thread away. */
  newConversation(): void;
  /** Whether there is anything to start again from: an earlier turn, or a turn in the thread. */
  hasConversation(): boolean;
  /** Tells the box which agents are set up (null: not known yet); with none the box is hidden, with several the agent can be chosen (behaviour 89). */
  setAgents(list: readonly AgentInfo[] | null): void;
  focus(): void;
  hasFocus(): boolean;
  /** Called when the thread's turns or the conversation changed. */
  onChange(fn: () => void): void;
  destroy(): void;
};

export function createChat(o: ChatOptions): Chat {
  const { doc, host, session } = o;
  const root = el("div", "zen-chat");
  const context = el("div", "zen-chat-context");
  const chip = el("button", "zen-chat-chip");
  chip.type = "button";
  chip.setAttribute("aria-pressed", "true");
  const chipLabel = el("span", "zen-chat-chip-label");
  const chipMark = el("span", "zen-chat-chip-mark", "×");
  chipMark.setAttribute("aria-hidden", "true");
  chip.append(chipLabel, chipMark);
  // The menu of the chip: the selection, the section or the page, by name (phase 2f).
  const caret = el("button", "zen-chat-chip-menu", "▾");
  caret.type = "button";
  caret.setAttribute("aria-haspopup", "menu");
  caret.setAttribute("aria-label", "Choose what the agent works on");
  caret.title = "Choose what the agent works on";
  // The agent the next message goes to, on the right of the row (behaviour 89): a menu with several agents, plain text with one.
  const agentBtn = el("button", "zen-chat-agent");
  agentBtn.type = "button";
  agentBtn.setAttribute("aria-haspopup", "menu");
  const agentName = el("span", "zen-chat-agent-name");
  context.append(chip, caret, agentBtn, agentName);
  const noteEl = el("p", "zen-chat-note");
  noteEl.id = `zen-chat-note-${Math.random().toString(36).slice(2, 8)}`;
  const row = el("div", "zen-chat-row");
  const box = el("textarea", "zen-newpage-name zen-chat-box");
  box.rows = 1;
  box.placeholder = "Ask about this page…";
  box.setAttribute("aria-label", "Ask the agent");
  box.setAttribute("aria-describedby", noteEl.id);
  box.spellcheck = true;
  row.append(box);
  // The mode: Ask, Edit, Insert (the plugin kit's choice: radios in labels), beside Send.
  const controls = el("div", "zen-chat-controls");
  const modes = el("div", "zen-chat-modes");
  modes.setAttribute("role", "radiogroup");
  modes.setAttribute("aria-label", "What the message does");
  const radioName = `zen-chat-mode-${Math.random().toString(36).slice(2, 8)}`;
  const radios = new Map<ChatMode, HTMLInputElement>();
  for (const m of MODES) {
    const label = el("label", "zen-choice zen-chat-mode");
    const input = el("input");
    input.type = "radio";
    input.name = radioName;
    input.value = m.mode;
    input.title = keyLabel(`${m.label} (⌘${m.key})`);
    label.append(input, el("span", "", m.label));
    radios.set(m.mode, input);
    modes.append(label);
  }
  const sendBtn = el("button", "primary zen-chat-send", "Send");
  sendBtn.type = "button";
  sendBtn.dataset.action = "chat-send";
  const stopBtn = el("button", "zen-chat-stop", "Stop");
  stopBtn.type = "button";
  stopBtn.dataset.action = "chat-stop";
  stopBtn.hidden = true;
  controls.append(modes, sendBtn, stopBtn);
  // Why Edit and Insert are off, with the way out: in the reader the page has no place in the editor's text.
  const editNote = el("div", "zen-chat-edit-note");
  const editHint = el("p", "zen-chat-edit-hint", NOT_EDITABLE);
  const openBtn = el("button", "ghost zen-chat-open-editor", "Open in Editor");
  openBtn.type = "button";
  openBtn.dataset.action = "chat-open-editor";
  editNote.append(editHint, openBtn);
  root.append(context, noteEl, row, controls, editNote);

  /** A kept turn, and the page it saw: null when the Page chip was off. */
  type Kept = AgentTurn & { seen: string | null };
  const turns: Kept[] = []; // the kept turns: only finished, successful ones
  let marker = newMarker(); // the conversation's secret: the data markers of every turn come from it (behaviour 83)
  const recorded = new WeakSet<AgentEntry>();
  const drafts = new Map<string, string>(); // the editor's unsaved text, by path (page:draft)
  const changed: (() => void)[] = [];
  let path: string | null = null;
  let title = "";
  let source: string | null = null; // the page's text as last read; null while it is not known
  let chipOn = true; // the Page chip: on by default
  let active: AgentEntry | null = null; // the turn that waits or runs
  let preparing = false; // a question is being made ready (the page is read)
  let gen = 0; // the conversation's number: New Conversation starts another
  let loadSeq = 0;
  let destroyed = false;
  const slot = editorSlot(doc);
  let agents: readonly AgentInfo[] | null = null; // the agents of config.yml, once the panel has told
  let mode: ChatMode = slot.mode; // kept for the window: a new panel starts as the last one was left
  let override: { scope: Scope; sig: string } | null = null; // the target the user chose; the cursor or selection moving ends it
  let editor: EditorTarget | null = editorSlot(doc).target;
  let offEditor: (() => void) | null = null;

  const fire = () => changed.forEach((fn) => fn());
  const over = (e: AgentEntry) => e.status === "done" || e.status === "failed" || e.status === "cancelled";
  const busy = () => preparing || (active !== null && !over(active));

  // ---- the box

  function autosize(): void {
    const lines = Math.max(1, box.value.split("\n").length);
    box.rows = 1; // measure from one line
    let n = lines;
    const view = doc.defaultView;
    const style = view?.getComputedStyle(box);
    const line = Number.parseFloat(style?.lineHeight ?? "") || 0;
    if (box.scrollHeight > 0 && line > 0) {
      const pad = (Number.parseFloat(style?.paddingTop ?? "") || 0) + (Number.parseFloat(style?.paddingBottom ?? "") || 0);
      n = Math.max(lines, Math.ceil((box.scrollHeight - pad) / line - 0.01)); // a long line that wraps takes more than one
    }
    box.rows = Math.min(CHAT_MAX_LINES, n);
    box.style.overflowY = n > CHAT_MAX_LINES ? "auto" : "hidden";
  }

  const question = () => box.value.trim();
  const tooLong = () => chars(question()) > MAX_CHAT_QUESTION;

  /** A part of the page that a message can be about: its text, where it is in the editor, and its lines. */
  type Part = { text: string; range: { start: number; end: number }; from: number; to: number };
  type Places = { src: string; cursor: number; sig: string; line: number; selection: Part | null; section: (Part & { title: string }) | null; page: Part; pageName: string };

  /** What the cursor and the selection point at now, in the editor's draft. Null without an editor. */
  function places(): Places | null {
    if (!editor) return null;
    const src = editor.source();
    const sel = editor.selection();
    const lines = (start: number, end: number) => ({ from: lineOf(src, start), to: lineOf(src, Math.max(start, end - 1)) });
    let selection: Part | null = null;
    if (sel) {
      const start = Math.max(0, Math.min(sel.start, sel.end));
      const end = Math.min(src.length, Math.max(sel.start, sel.end));
      const text = src.slice(start, end);
      if (text.trim()) selection = { text, range: { start, end }, ...lines(start, end) };
    }
    const cursor = Math.max(0, Math.min(src.length, editor.cursor?.() ?? sel?.end ?? 0));
    const sec = sectionAt(src, cursor);
    const section = sec.title === "" ? null : { text: src.slice(sec.start, sec.end), range: { start: sec.start, end: sec.end }, from: sec.from, to: sec.to, title: sec.title };
    const sig = `${selection ? `${selection.range.start}-${selection.range.end}` : ""}:${cursor}`;
    return {
      src, cursor, sig, line: lineOf(src, cursor), selection, section,
      page: { text: src, range: { start: 0, end: src.length }, from: 1, to: lineOf(src, src.length) },
      pageName: pageTitle(src, editor.path),
    };
  }
  /** The parts the chip can name now, narrowest first. */
  const scopes = (p: Places): Scope[] => [...(p.selection ? ["selection" as const] : []), ...(p.section ? ["section" as const] : []), "page"];
  /** The target: the one the user chose while the cursor and the selection stayed, else the narrowest there is. */
  function scopeOf(p: Places): Scope {
    const list = scopes(p);
    if (override && override.sig === p.sig && list.includes(override.scope)) return override.scope;
    return list[0];
  }
  const partOf = (p: Places, scope: Scope): Part => (scope === "selection" ? p.selection! : scope === "section" ? p.section! : p.page);
  const scopeLabel = (p: Places, scope: Scope): string =>
    scope === "selection" ? `Selection: ${wordsLabel(p.selection!.text)}` : scope === "section" ? `Section: ${p.section!.title}` : `Page: ${p.pageName}`;

  /** What an empty Ask explains: the page, the section or the selection by the chip; null when the chip leaves it out. */
  function explains(): Scope | null {
    if (editor) {
      const p = places()!;
      return chipOn ? scopeOf(p) : null;
    }
    return chipOn && path && source !== null ? "page" : null;
  }
  const canSend = () => {
    if (question() === "" && !(mode === "ask" && explains())) return false;
    return !tooLong() && !busy();
  };

  const placeholder: Record<ChatMode, string> = {
    ask: "Ask about this page…",
    edit: "Say how to change the page, the section or the selection…",
    insert: "Say what to add at the cursor…",
  };

  function refresh(): void {
    const running = busy();
    if (!editor && mode !== "ask") { mode = "ask"; slot.mode = "ask"; }
    sendBtn.disabled = !canSend();
    sendBtn.hidden = running;
    stopBtn.hidden = !running;
    for (const [m, r] of Array.from(radios)) {
      r.checked = m === mode;
      r.disabled = m !== "ask" && !editor;
    }
    // The reader can only ask: no modes, and the button says what it does (behaviour 72).
    modes.hidden = !editor;
    sendBtn.textContent = editor ? "Send" : "Ask";
    box.placeholder = placeholder[mode];
    const showHint = !editor && Boolean(path) && source !== null;
    editNote.hidden = !showHint;
    openBtn.hidden = !host.openEditor;
    const n = chars(question());
    const parts: string[] = [];
    const p = places();
    if (p && mode === "edit") {
      const scope = scopeOf(p);
      if (scope !== "selection" && chars(partOf(p, scope).text) > MAX_CHAT_PAGE) parts.push(`This ${scope} is longer than ${group(MAX_CHAT_PAGE)} characters: select the part to edit.`);
    } else if (mode === "ask" && chipOn) {
      const text = p ? partOf(p, scopeOf(p)).text : source;
      if (text !== null && (p || (path && source !== null)) && chars(text) > MAX_CHAT_PAGE) parts.push(`Only the first ${group(MAX_CHAT_PAGE)} characters are sent.`);
    }
    if (n > MAX_CHAT_QUESTION) parts.push(`The question has ${group(n)} characters; the most Zenmark sends is ${group(MAX_CHAT_QUESTION)}.`);
    noteEl.textContent = parts.join(" ");
    noteEl.hidden = parts.length === 0;
    drawChip(p);
    drawAgent();
  }

  /** The agent the next message goes to: the one chosen for this window if it is still in config.yml, else the default. */
  function currentAgent(): AgentInfo | null {
    const list = agents ?? [];
    return list.find((a) => a.id === slot.agent) ?? list.find((a) => a.default) ?? list[0] ?? null;
  }
  /** The id the host gets: "" is the default one, resolved in Go. */
  function agentArg(): string {
    const a = currentAgent();
    return a && !a.default && a.id === slot.agent ? a.id : "";
  }
  function drawAgent(): void {
    const a = currentAgent();
    const several = (agents?.length ?? 0) > 1;
    agentBtn.hidden = !a || !several;
    agentName.hidden = !a || several;
    if (a) {
      agentBtn.textContent = `${a.id} ▾`;
      agentBtn.setAttribute("aria-label", `Agent: ${a.id}`);
      agentBtn.title = "Choose the agent the next message goes to";
      agentName.textContent = a.id;
      agentName.title = "The agent the next message goes to";
    }
    context.hidden = context.hidden && agentBtn.hidden && agentName.hidden;
  }

  function drawChip(p: Places | null): void {
    chip.classList.remove("is-off");
    if (p) {
      // With the editor the chip says what the agent works on, and a click widens it: selection, section, page, and round.
      context.hidden = false;
      chip.hidden = false;
      chip.removeAttribute("aria-pressed");
      if (mode === "insert") {
        chip.disabled = true;
        caret.hidden = true;
        chipLabel.textContent = `At line ${p.line}`;
        chipMark.textContent = "";
        chip.title = "The new text goes after this line. The section it is in is sent with it.";
        return;
      }
      const scope = scopeOf(p);
      const list = scopes(p);
      const off = mode === "ask" && !chipOn;
      chipLabel.textContent = scopeLabel(p, scope);
      caret.hidden = false;
      chip.disabled = list.length < 2 && mode === "edit";
      chip.classList.toggle("is-off", off);
      chip.setAttribute("aria-pressed", String(!off));
      chipMark.textContent = mode === "ask" && list.length < 2 ? (off ? "+" : "×") : "";
      if (off) chip.title = "The page is left out. Click to send it with each question.";
      else if (list.length < 2) chip.title = mode === "ask" ? "The page is sent with each question. Click to leave it out." : "The whole page is changed.";
      else chip.title = scope === "page" ? "Click to narrow it down again." : "Click to widen it.";
      return;
    }
    caret.hidden = true;
    chip.disabled = false;
    const show = Boolean(path) && source !== null;
    chip.hidden = !show;
    context.hidden = !show;
    chipLabel.textContent = `Page: ${title}`;
    chip.setAttribute("aria-pressed", String(chipOn));
    chipMark.textContent = chipOn ? "×" : "+";
    chip.classList.toggle("is-off", !chipOn);
    chip.title = chipOn ? "The page is sent with each question. Click to leave it out." : "The page is left out. Click to send it with each question.";
  }

  function setMode(m: ChatMode): void {
    if (m !== "ask" && !editor) return;
    mode = m;
    slot.mode = m;
    refresh();
  }
  const choose = (scope: Scope): void => {
    const p = places();
    if (!p || !scopes(p).includes(scope)) return;
    override = { scope, sig: p.sig };
    chipOn = true;
    refresh();
  };

  box.addEventListener("input", () => { autosize(); refresh(); });
  box.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.shiftKey && !e.altKey && !e.isComposing) {
      e.preventDefault(); // never a new line: ⇧↩ is the new line
      void send();
    } else if (e.key === "Escape" && !e.metaKey && !e.ctrlKey && !e.altKey && !e.shiftKey && box.value !== "") {
      e.preventDefault(); // empties the box; with it empty, Esc closes the panel
      e.stopPropagation();
      box.value = "";
      autosize();
      refresh();
    }
  });
  // ⌘1, ⌘2 and ⌘3 choose the mode (the radios have the same by mouse and keys).
  root.addEventListener("keydown", (e) => {
    if (!e.metaKey || e.ctrlKey || e.altKey || e.shiftKey) return;
    const m = MODES.find((x) => x.key === e.key);
    if (!m || (m.mode !== "ask" && !editor)) return;
    e.preventDefault();
    e.stopPropagation();
    setMode(m.mode);
  });
  for (const [m, r] of Array.from(radios)) r.addEventListener("click", () => { if (!r.disabled) setMode(m); });
  sendBtn.addEventListener("click", () => void send());
  stopBtn.addEventListener("click", () => {
    if (active && !over(active)) session.cancel(active);
  });
  chip.addEventListener("click", () => {
    const p = places();
    if (!p) { // the reader: the page is sent, or left out
      chipOn = !chipOn;
      refresh();
      return;
    }
    if (mode === "insert") return;
    const list = scopes(p);
    if (mode === "ask" && (!chipOn || list.length < 2)) { // nothing wider to go to: the chip is for sending the page or not
      chipOn = !chipOn;
      refresh();
      return;
    }
    const next = list[(list.indexOf(scopeOf(p)) + 1) % list.length];
    override = { scope: next, sig: p.sig };
    refresh();
  });
  agentBtn.addEventListener("click", () => {
    const cur = currentAgent();
    const r = agentBtn.getBoundingClientRect();
    const entries: MenuEntry[] = (agents ?? []).map((a) => ({
      label: a.default ? `${a.id} (default)` : a.id,
      run: () => { slot.agent = a.default ? "" : a.id; refresh(); },
    }));
    const m = openMenu({ doc, entries, x: r.left, y: r.bottom, returnFocus: agentBtn, label: "Agent" });
    // The same menu, with the agents as a choice of one: radios, the current one checked.
    m.el.querySelectorAll<HTMLElement>(".zen-menu-item").forEach((item, i) => {
      item.setAttribute("role", "menuitemradio");
      const a = agents![i];
      item.setAttribute("aria-checked", String(a.id === cur?.id));
      if (a.id === cur?.id) item.focus();
    });
  });
  caret.addEventListener("click", () => {
    const p = places();
    if (!p) return;
    const r = caret.getBoundingClientRect();
    const entries: MenuEntry[] = [
      p.selection
        ? { label: scopeLabel(p, "selection"), run: () => choose("selection") }
        : { label: "Selection", run() {}, disabled: true, tip: "Select some text in the editor first" },
      ...(p.section ? [{ label: scopeLabel(p, "section"), run: () => choose("section") }] : []),
      { label: scopeLabel(p, "page"), run: () => choose("page") },
      ...(mode === "ask" && chipOn ? ["separator" as const, { label: "Leave out the page", run: () => { chipOn = false; refresh(); } }] : []),
    ];
    openMenu({ doc, entries, x: r.left, y: r.bottom, returnFocus: caret, label: "What the agent works on" });
  });
  openBtn.addEventListener("click", () => {
    if (path && host.openEditor) void host.openEditor(path).catch((err) => showStatus(doc, message(err), { error: true }));
  });

  // The editor of this window: it comes and goes, and tells when its text or selection changes.
  function followEditor(): void {
    offEditor?.();
    editor = editorSlot(doc).target;
    offEditor = editor ? editor.subscribe(() => {
      if (editor && path && editor.path === path && source !== null) use(path, editor.source()); // the title follows the typing
      refresh();
    }) : null;
    refresh();
  }
  const slotSubs = editorSlot(doc).subs;
  slotSubs.add(followEditor);

  // ---- the page

  async function read(p: string): Promise<string> {
    if (editor && editor.path === p) return editor.source(); // the editor of this window has the text as it is now
    const draft = drafts.get(p);
    if (draft !== undefined) return draft;
    return host.source!(p);
  }

  function use(p: string, text: string): void {
    source = text;
    title = pageTitle(text, p);
  }

  async function load(p: string): Promise<void> {
    const seq = ++loadSeq;
    try {
      const text = await read(p);
      if (destroyed || seq !== loadSeq || p !== path) return;
      use(p, text);
    } catch {
      if (destroyed || seq !== loadSeq || p !== path) return;
      source = null; // not a page (or not readable): no chip
    }
    refresh();
  }

  function follow(): void {
    const next = o.pages?.current() || null;
    if (next === path) return;
    path = next;
    source = null;
    title = "";
    loadSeq++;
    refresh();
    if (path && host.source) void load(path);
  }
  const offPages = o.pages?.subscribe(follow);
  const offChanged = host.on?.("page:changed", ({ path: p }) => { if (p === path && host.source) void load(p); });
  const offDraft = host.on?.("page:draft", ({ path: p, content }) => {
    if (content === null) drafts.delete(p);
    else drafts.set(p, content);
    if (p !== path) return;
    if (content !== null) { loadSeq++; use(p, content); refresh(); }
    else void load(p);
  });
  follow();
  followEditor();

  // ---- sending

  /** The words of an empty Ask. */
  const explain = (scope: Scope | null): string => `Explain this ${scope === "selection" ? "selection" : scope === "section" ? "section" : "page"}.`;

  async function build(q: string): Promise<AgentRequest> {
    const req: AgentRequest = { action: "chat", title: "", text: "", question: q || explain(explains()) };
    const p = places();
    if (p) {
      if (chipOn) { // what the chip names, from the editor's draft as it is now
        req.title = p.pageName;
        req.page = cutPage(partOf(p, scopeOf(p)).text).text;
      }
    } else if (chipOn && path && host.source) {
      let text: string;
      try {
        text = await read(path);
      } catch {
        throw new Error("The page could not be read, so nothing was sent. Leave the page out with its chip to ask without it.");
      }
      if (destroyed) throw new Error("");
      use(path, text); // the chip shows what was sent
      req.title = title;
      req.page = cutPage(text).text;
    }
    req.marker = marker;
    const history = historyOf();
    if (history.length) req.history = history;
    return req;
  }

  /**
   * The earlier turns as they are sent (behaviour 81): each carries the page it saw only when that is not the page of the turn
   * before it, and a turn asked without the page says so; the engine works the changes out from them.
   */
  function historyOf(): AgentTurn[] {
    let last: string | null = null;
    return trimHistory(turns).map(({ question, answer, seen }): AgentTurn => {
      if (seen === null) return { question, answer, nopage: true };
      const t: AgentTurn = { question, answer };
      if (seen !== last) t.page = seen;
      last = seen;
      return t;
    });
  }

  function start(q: string): void {
    preparing = true;
    const mine = gen;
    refresh();
    build(q).then((req) => {
      preparing = false;
      if (destroyed || mine !== gen) return refresh(); // New Conversation came in between
      active = session.ask(req, { where: "reader", path: editor?.path ?? path ?? "", text: "" }, agentArg());
      refresh();
      fire();
    }, (err) => {
      preparing = false;
      if (!destroyed && mine === gen) {
        if (box.value === "") { box.value = q; autosize(); }
        showStatus(doc, message(err), { error: true });
      }
      refresh();
    });
  }

  /** What an edit or an insert puts back in: the editor's own way, as one undo step. */
  function origin(ed: EditorTarget, text: string, range: { start: number; end: number }, whole: boolean): AgentOrigin {
    return {
      where: "editor", path: ed.path, text, range,
      ...(whole ? { whole: true } : {}),
      source: () => ed.source(),
      replace: (r, t) => ed.replace(r, t),
      ...(ed.select ? { select: (r: { start: number; end: number }) => ed.select!(r) } : {}),
    };
  }
  /** An edit or an insert reads the earlier turns' words only (its target goes in full, the page only through a question), and the conversation's markers. */
  function withHistory(req: AgentRequest): AgentRequest {
    const history = trimHistory(turns).map(({ question, answer }) => ({ question, answer }));
    if (history.length) req.history = history;
    req.marker = marker;
    return req;
  }

  /** An edit: the target is captured here, as it is when Send is pressed, from the editor's draft. Not a turn of the conversation. */
  function startEdit(q: string): void {
    const p = places();
    if (!p || !editor) return;
    const scope = scopeOf(p);
    const part = partOf(p, scope);
    const req: AgentRequest = { action: "edit", title: p.pageName, text: part.text, instruction: q, target: scope, path: editor.path, page: p.src };
    if (scope === "page") req.whole = true;
    else { req.from = part.from; req.to = part.to; }
    active = session.ask(withHistory(req), origin(editor, part.text, part.range, scope === "page"), agentArg());
    refresh();
    fire();
  }

  /** An insert: after the cursor's line; the section it is in goes as context. Not a turn either. */
  function startInsert(q: string): void {
    const p = places();
    if (!p || !editor) return;
    const req: AgentRequest = { action: "insert", title: p.pageName, text: p.section ? p.section.text : cutPage(p.src).text, instruction: q, line: p.line, path: editor.path, page: p.src };
    const start = lineStart(p.src, p.line);
    const end = lineEnd(p.src, p.line);
    active = session.ask(withHistory(req), origin(editor, p.src.slice(start, end), { start, end }, false), agentArg());
    refresh();
    fire();
  }

  async function send(): Promise<void> {
    if (!canSend()) return;
    const q = question();
    box.value = "";
    autosize();
    if (mode === "edit" && editor) startEdit(q);
    else if (mode === "insert" && editor) startInsert(q);
    else start(q);
  }

  const offSession = session.subscribe((e, change) => {
    if (e && e.request.action === "chat" && change === "status") {
      if (e.status === "done" && !recorded.has(e)) {
        const answer = session.answer(e);
        if (answer !== null && e.request.question) {
          recorded.add(e);
          turns.push({ question: e.request.question, answer, seen: e.request.page ?? null });
        }
      }
    }
    if (active && (!session.entries().includes(active) || over(active))) active = null;
    refresh();
    fire();
  });

  return {
    el: root,
    isTurn: (e) => e.request.action === "chat",
    retry(e) {
      if (busy() || !e.request.question) return;
      start(e.request.question);
    },
    newConversation() {
      for (const e of session.entries()) if (e.request.action === "chat" && !over(e)) session.cancel(e);
      turns.length = 0;
      marker = newMarker(); // the next conversation has markers of its own
      active = null;
      gen++;
      session.clear("chat");
      refresh();
      fire();
    },
    hasConversation: () => turns.length > 0 || session.entries().some((e) => e.request.action === "chat"),
    setAgents(list) {
      agents = list;
      if (list && list.length > 0 && !list.some((a) => a.id === slot.agent)) slot.agent = ""; // the chosen agent left config.yml: the default again
      root.hidden = list?.length === 0;
      refresh();
    },
    focus: () => { if (!root.hidden) box.focus(); },
    hasFocus: () => root.contains(doc.activeElement),
    onChange: (fn) => { changed.push(fn); },
    destroy() {
      if (destroyed) return;
      destroyed = true;
      offPages?.();
      offChanged?.();
      offDraft?.();
      offEditor?.();
      slotSubs.delete(followEditor);
      offSession();
      turns.length = 0;
      drafts.clear();
    },
  };
}
