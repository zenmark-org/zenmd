// A conversation about the open page (ui/selection-menu, phase 2d): the box at the bottom of the Agent panel, the Page chip,
// and the earlier turns that each new question sends. The turns themselves are requests of the panel's session (so the queue,
// the first-use dialog, Stop and the streaming are the ones the menu's requests have), with the action "chat".
//
// The conversation lives in this object, in memory, for this window only: it is never written to disk, never logged, and
// closing the window forgets it. Menu requests (Explain, Fix…, Ask…) do not read it and do not join it.
import type { AgentRequest, AgentTurn } from "../host";
import { el } from "../shell/dom";
import type { AgentEntry, AgentHost, AgentOrigin, AgentSession } from "./ask";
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
export function trimHistory(turns: readonly AgentTurn[]): AgentTurn[] {
  const keep = turns.filter((t) => t.question.trim() && t.answer.trim());
  let size = keep.reduce((n, t) => n + chars(t.question) + chars(t.answer), 0);
  while (keep.length && size > MAX_CHAT_HISTORY) {
    const t = keep.shift()!;
    size -= chars(t.question) + chars(t.answer);
  }
  return keep;
}

/**
 * The editor of this window, as the box's Edit toggle sees it (phase 2e): the page's text as it is now (the draft), the
 * selection, the way to put text in as one undo step, and a way to hear when the text or the selection changes.
 */
export type EditorTarget = {
  path: string;
  source(): string;
  /** The editor's selection in UTF-16 units; null when there is none. */
  selection(): { start: number; end: number } | null;
  replace(range: { start: number; end: number }, text: string): void;
  subscribe(fn: () => void): () => void;
};

const editors = new WeakMap<Document, { target: EditorTarget | null; subs: Set<() => void> }>();
const editorSlot = (doc: Document) => {
  let s = editors.get(doc);
  if (!s) editors.set(doc, (s = { target: null, subs: new Set() }));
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
    slot.subs.forEach((fn) => fn());
  };
}

const words = (s: string): number => s.trim().split(/\s+/).filter(Boolean).length;
const NOT_EDITABLE = "Open the page in the editor to edit it";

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
  /** The agent the turns go to; "" is the default one. */
  agent?: () => string;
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
  /** Tells the box how many agents are set up (null: not known yet); with none the box is hidden. */
  setAgents(n: number | null): void;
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
  context.append(chip);
  const noteEl = el("p", "zen-chat-note");
  noteEl.id = `zen-chat-note-${Math.random().toString(36).slice(2, 8)}`;
  const row = el("div", "zen-chat-row");
  const box = el("textarea", "zen-newpage-name zen-chat-box");
  box.rows = 1;
  box.placeholder = "Ask about this page…";
  box.setAttribute("aria-label", "Ask the agent");
  box.setAttribute("aria-describedby", noteEl.id);
  box.spellcheck = true;
  const editBtn = el("button", "zen-chat-edit", "Edit");
  editBtn.type = "button";
  editBtn.dataset.action = "chat-edit";
  editBtn.setAttribute("aria-pressed", "false");
  const sendBtn = el("button", "primary zen-chat-send", "Send");
  sendBtn.type = "button";
  sendBtn.dataset.action = "chat-send";
  const stopBtn = el("button", "zen-chat-stop", "Stop");
  stopBtn.type = "button";
  stopBtn.dataset.action = "chat-stop";
  stopBtn.hidden = true;
  row.append(box, editBtn, sendBtn, stopBtn);
  // Why Edit is off, with the way out: in the reader the page has no place in the editor's text.
  const editNote = el("div", "zen-chat-edit-note");
  const editHint = el("p", "zen-chat-edit-hint", NOT_EDITABLE);
  const openBtn = el("button", "ghost zen-chat-open-editor", "Open in Editor");
  openBtn.type = "button";
  openBtn.dataset.action = "chat-open-editor";
  editNote.append(editHint, openBtn);
  root.append(context, noteEl, row, editNote);

  const turns: AgentTurn[] = []; // the kept turns: only finished, successful ones
  const recorded = new WeakSet<AgentEntry>();
  const drafts = new Map<string, string>(); // the editor's unsaved text, by path (page:draft)
  const changed: (() => void)[] = [];
  let path: string | null = null;
  let title = "";
  let source: string | null = null; // the page's text as last read; null while it is not known
  let chipOn = true; // the Page chip: on by default
  let active: AgentEntry | null = null; // the turn that waits or runs
  let preparing = false; // a question is being made ready (the page is read)
  let pageCut = false; // the page is over the limit
  let gen = 0; // the conversation's number: New Conversation starts another
  let loadSeq = 0;
  let destroyed = false;
  let editing = false; // the Edit toggle: the next message edits the page or the selection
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
  const canSend = () => question() !== "" && !tooLong() && !busy();

  /** What an edit changes now: the editor's selection when it has one with text in it, else the whole page. */
  function aim(): { text: string; range: { start: number; end: number }; whole: boolean } | null {
    if (!editor) return null;
    const src = editor.source();
    const sel = editor.selection();
    if (sel) {
      const start = Math.max(0, Math.min(sel.start, sel.end));
      const end = Math.min(src.length, Math.max(sel.start, sel.end));
      const text = src.slice(start, end);
      if (text.trim()) return { text, range: { start, end }, whole: false };
    }
    return { text: src, range: { start: 0, end: src.length }, whole: true };
  }

  function refresh(): void {
    const running = busy();
    if (!editor) editing = false;
    sendBtn.disabled = !canSend();
    sendBtn.hidden = running;
    stopBtn.hidden = !running;
    editBtn.disabled = !editor;
    editBtn.setAttribute("aria-pressed", String(editing));
    box.placeholder = editing ? "Say how to change the page or the selection…" : "Ask about this page…";
    editBtn.title = !editor ? NOT_EDITABLE : editing ? "The next message changes the page or the selection. Click to ask a question instead." : "Make the next message an edit of the page or the selection";
    const showHint = !editor && Boolean(path) && source !== null;
    editNote.hidden = !showHint;
    openBtn.hidden = !host.openEditor;
    const n = chars(question());
    const parts: string[] = [];
    const target = editing ? aim() : null;
    if (!editing && chipOn && path && source !== null && pageCut) parts.push(`Only the first ${group(MAX_CHAT_PAGE)} characters are sent.`);
    if (target?.whole && chars(target.text) > MAX_CHAT_PAGE) parts.push(`This page is longer than ${group(MAX_CHAT_PAGE)} characters: select the part to edit.`);
    if (n > MAX_CHAT_QUESTION) parts.push(`The question has ${group(n)} characters; the most Zenmark sends is ${group(MAX_CHAT_QUESTION)}.`);
    noteEl.textContent = parts.join(" ");
    noteEl.hidden = parts.length === 0;
    drawChip();
  }

  function drawChip(): void {
    const target = editing ? aim() : null;
    if (target && editor) {
      // An edit says what it will change: the selection or the page. It is not for leaving out.
      const n = words(target.text);
      chip.hidden = false;
      context.hidden = false;
      chip.disabled = true;
      chipLabel.textContent = target.whole ? `Page: ${pageTitle(target.text, editor.path)}` : `Selection: ${n} ${n === 1 ? "word" : "words"}`;
      chipMark.textContent = "";
      chip.title = target.whole ? "The whole page is changed. Select part of it to change only that." : "Only the selection is changed.";
      chip.classList.remove("is-off");
      return;
    }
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
  sendBtn.addEventListener("click", () => void send());
  stopBtn.addEventListener("click", () => {
    if (active && !over(active)) session.cancel(active);
  });
  chip.addEventListener("click", () => {
    if (editing) return; // an edit's chip only says what it changes
    chipOn = !chipOn;
    refresh();
  });
  editBtn.addEventListener("click", () => {
    if (!editor) return;
    editing = !editing;
    refresh();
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
    pageCut = cutPage(text).cut;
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

  async function build(q: string): Promise<AgentRequest> {
    const req: AgentRequest = { action: "chat", title: "", text: "", question: q };
    if (chipOn && path && host.source) {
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
    const history = trimHistory(turns);
    if (history.length) req.history = history;
    return req;
  }

  function start(q: string): void {
    preparing = true;
    const mine = gen;
    refresh();
    build(q).then((req) => {
      preparing = false;
      if (destroyed || mine !== gen) return refresh(); // New Conversation came in between
      active = session.ask(req, { where: "reader", path: "", text: "" }, o.agent?.() ?? "");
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

  /** An edit: the target is captured here, as it is when Send is pressed, from the editor's draft. Not a turn of the conversation. */
  function startEdit(q: string): void {
    const t = aim();
    if (!t || !editor) return;
    const req: AgentRequest = { action: "edit", title: pageTitle(editor.source(), editor.path), text: t.text, instruction: q };
    if (t.whole) req.whole = true;
    const history = trimHistory(turns);
    if (history.length) req.history = history;
    const ed = editor;
    const origin: AgentOrigin = {
      where: "editor", path: ed.path, text: t.text, range: t.range,
      ...(t.whole ? { whole: true } : {}),
      source: () => ed.source(),
      replace: (range, text) => ed.replace(range, text),
    };
    editing = false; // the toggle is for this message only
    active = session.ask(req, origin, o.agent?.() ?? "");
    refresh();
    fire();
  }

  async function send(): Promise<void> {
    if (!canSend()) return;
    const q = question();
    box.value = "";
    autosize();
    if (editing && editor) startEdit(q);
    else start(q);
  }

  const offSession = session.subscribe((e, change) => {
    if (e && e.request.action === "chat" && change === "status") {
      if (e.status === "done" && !recorded.has(e)) {
        const answer = session.answer(e);
        if (answer !== null && e.request.question) {
          recorded.add(e);
          turns.push({ question: e.request.question, answer });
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
      active = null;
      gen++;
      session.clear("chat");
      refresh();
      fire();
    },
    hasConversation: () => turns.length > 0 || session.entries().some((e) => e.request.action === "chat"),
    setAgents(n) { root.hidden = n === 0; },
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
