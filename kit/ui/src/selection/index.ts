// ui/selection-menu: select text in a page or in the editor, right-click, and act on it: copy it as a quote, add the word
// to the dictionary, make it a glossary term, find it elsewhere. Nothing appears on its own: the menu opens on the
// system's context-menu gestures (right-click or ⌃-click on the selection, ⇧F10, the context-menu key) and on
// Edit › Selection Actions… (⇧⌘A). A word that spelling marks needs no selection first: the same gestures on it select
// it and open the menu. Otherwise, without a selection, outside it, or with ⇧ held, the system's own menu opens.
import "./selection.css";
import { hasFeature, type AgentInfo, type AgentRequest, type KitHost } from "../host";
import type { MenuHandle } from "../nav/menu";
import { SEARCH_OPEN } from "../nav/search";
import { copyText } from "../shell/clipboard";
import { quote, selectionEntries, shortText, type SelectionActions, type SelectionContext, type SelectionInfo } from "./entries";
import { agentSession, askQuestion, EDIT_WORDS, OPEN_AGENT_SETTINGS, type AgentOrigin } from "./ask";
import { registerEditor, type EditorTarget } from "./chat";
import { openSelectionMenu } from "./menu";
import { hideStatus, showStatus } from "./status";

export { selectionEntries, quote, shortText, isOneWord, canBeTerm, type SelectionActions, type SelectionContext } from "./entries";
export type { SelectionInfo } from "./entries";
export { agentSession, AGENT_BUTTON, AGENT_PANEL, confirmAgentUse, createAgentPanel, MAX_AGENT_TEXT, OPEN_AGENT_SETTINGS, type AgentOrigin, type AgentPanel, type AgentSession } from "./ask";
export { registerEditor, type EditorTarget, type PageFollower } from "./chat";

/** How long the menu waits for selectionInfo: the items that need it stay disabled when it is later. */
export const SELECTION_WAIT = 300;

export type SelectionMenuOptions = {
  doc: Document;
  host: KitHost;
  where: "reader" | "editor";
  /** The reader's article, or the editor's textarea. */
  target: HTMLElement;
  /** The page the text is in. */
  page(): { path: string; title: string };
  /** False for one page opened alone: no folder, so only My Dictionary, the clipboard group and Find. Default true. */
  folder?: boolean | (() => boolean);
  /** Reader: shows a page (Open Term). */
  navigate?(path: string): void;
  /** Ctx.newTerm: the New Term dialog, with the text and the glossary to start with. */
  newTerm?(folder: string, term?: string): void;
  /** Find on This Page: the page's own find bar, started with the text. */
  find?(text: string): void;
  /** Editor: removes the range as one undo step (after the text was copied). */
  cut?(range: { start: number; end: number }): void;
  /** Editor: draws the range as selected while the menu has the focus (a textarea without it shows no selection); null: stop. */
  paint?(range: { start: number; end: number } | null): void;
  /** Editor: the misspelt word drawn at (x, y) in client pixels. */
  wordAt?(x: number, y: number): { start: number; end: number } | null;
  /** Editor: the misspelt word with the caret inside it or at its edge, and where its end is, in client pixels. */
  wordAtCaret?(caret: number): { start: number; end: number; x: number; y: number } | null;
  /** Editor: replaces the range with the text as one undo step (an agent's answer, by a click on Replace). Without it Replace is not offered. */
  replace?(range: { start: number; end: number }, text: string): void;
  /** Whether this window is the one in front (for the menu event); default document.hasFocus(). */
  hasFocus?(): boolean;
};

export type SelectionMenu = {
  /** Opens the menu under the end of the selection, or of the misspelt word at the caret (Edit › Selection Actions…); false when there is neither. */
  open(): boolean;
  destroy(): void;
};

type Captured = {
  ctx: SelectionContext;
  /** Puts the selection back where it was. */
  restore(): void;
  /** Whether a pointer at (x, y) is on the selection; the editor can tell only on a misspelt word, and says yes elsewhere. */
  hit(x: number, y: number, target: EventTarget | null): boolean;
  /** Where the end of the selection is, in client pixels. */
  end(): { x: number; y: number };
};

// What is not the page's text: its chrome, controls, frames.
const EXCLUDED = "[data-zen-ui], input, textarea, select, button, iframe, object, embed, [contenteditable=''], [contenteditable='true']";
const excluded = (n: EventTarget | Node | null): boolean => {
  const node = n as Node | null;
  const elem = node && (node.nodeType === 1 ? (node as Element) : node.parentElement);
  return !!elem?.closest?.(EXCLUDED);
};

const collapse = (s: string) => s.trim().replace(/\s+/g, " ");
const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

const mounted = new WeakMap<HTMLElement, SelectionMenu>();

export function mountSelectionMenu(o: SelectionMenuOptions): SelectionMenu {
  mounted.get(o.target)?.destroy(); // one menu per target: a second mount takes over
  const { doc, host } = o;
  const editor = o.where === "editor";
  const ta = editor ? (o.target as HTMLTextAreaElement) : null;
  let menu: MenuHandle | null = null;
  let destroyed = false;

  /** The text that is selected now, in this page or this editor; null when there is none the menu is for. */
  function capture(): Captured | null {
    if (ta) {
      const [start, end] = [ta.selectionStart, ta.selectionEnd];
      const dir = ta.selectionDirection;
      if (start === end) return null;
      const text = ta.value.slice(start, end);
      if (!text.trim()) return null;
      const page = o.page();
      return {
        ctx: { text, path: page.path, title: page.title, where: "editor", range: { start, end } },
        restore() {
          ta.focus({ preventScroll: true });
          ta.setSelectionRange(start, end, dir);
        },
        // The textarea cannot say what is under the pointer, but the marks can: a misspelt word outside the selection is not on it.
        hit(x, y) {
          const word = canAddWords() ? o.wordAt?.(x, y) : null;
          return !word || (word.start < end && word.end > start);
        },
        end() {
          const r = ta.getBoundingClientRect();
          const cs = doc.defaultView?.getComputedStyle(ta);
          const lh = parseFloat(cs?.lineHeight ?? "") || 20;
          const ch = (parseFloat(cs?.fontSize ?? "") || 13) * 0.6;
          const before = ta.value.slice(0, end);
          const line = before.split("\n").length - 1;
          const col = end - (before.lastIndexOf("\n") + 1);
          const x = r.left + (parseFloat(cs?.paddingLeft ?? "") || 8) + col * ch - ta.scrollLeft;
          const y = r.top + (parseFloat(cs?.paddingTop ?? "") || 8) + (line + 1) * lh - ta.scrollTop;
          return { x: Math.min(Math.max(x, r.left), Math.max(r.left, r.right - 8)), y: Math.min(Math.max(y, r.top + lh), Math.max(r.top + lh, r.bottom - 4)) };
        },
      };
    }
    const sel = doc.getSelection();
    if (!sel || sel.rangeCount === 0 || sel.isCollapsed) return null;
    const range = sel.getRangeAt(0);
    if (!o.target.contains(range.commonAncestorContainer)) return null;
    if (excluded(range.startContainer) || excluded(range.endContainer)) return null;
    const text = sel.toString();
    if (!text.trim()) return null;
    const saved = range.cloneRange();
    const page = o.page();
    return {
      ctx: { text, path: page.path, title: page.title, where: "reader" },
      restore() {
        // The page may have been drawn again meanwhile: then there is no selection to put back.
        if (!saved.commonAncestorContainer.isConnected) return;
        const s = doc.getSelection();
        s?.removeAllRanges();
        s?.addRange(saved.cloneRange());
      },
      hit(x, y, target) {
        const rects = Array.from(saved.getClientRects?.() ?? []);
        if (rects.length) return rects.some((r) => x >= r.left - 1 && x <= r.right + 1 && y >= r.top - 1 && y <= r.bottom + 1);
        return target instanceof Node && saved.intersectsNode(target); // no layout (a test): the pointer's element is in the selection
      },
      end() {
        const rects = Array.from(saved.getClientRects?.() ?? []);
        const last = rects[rects.length - 1];
        if (last) return { x: last.right, y: last.bottom };
        const r = o.target.getBoundingClientRect();
        return { x: r.left + 24, y: r.top + 24 };
      },
    };
  }

  /** Whether the menu can add a word at all: only then does a marked word open it without a selection. */
  const canAddWords = () => hasFeature(host, "editor") && !!host.addWord && !!host.selectionInfo;

  /** Selects the misspelt word the pointer is on and captures it; null when there is none, and the selection is left as it was. */
  function captureMarked(e: MouseEvent): Captured | null {
    if (!canAddWords()) return null;
    if (ta) {
      const word = o.wordAt?.(e.clientX, e.clientY);
      if (!word) return null;
      ta.focus({ preventScroll: true });
      ta.setSelectionRange(word.start, word.end);
      return capture();
    }
    const at = e.target as Node | null;
    const mark = (at?.nodeType === 1 ? (at as Element) : at?.parentElement)?.closest("mark.zen-lint[data-zen-word]");
    // Text that is not the whole word (edited since, or split by inline markup over several marks) is left to the system.
    if (!mark || !o.target.contains(mark) || excluded(mark) || mark.textContent !== mark.getAttribute("data-zen-word")) return null;
    const range = doc.createRange();
    range.selectNodeContents(mark);
    const sel = doc.getSelection();
    sel?.removeAllRanges();
    sel?.addRange(range);
    return capture();
  }

  /** Cut without an owner's cut: through the editing command, so undo has it, else straight in the textarea. */
  function removeRange({ start, end }: { start: number; end: number }): void {
    if (!ta || start >= end) return;
    ta.focus();
    ta.setSelectionRange(start, end);
    let ok = false;
    try { ok = typeof doc.execCommand === "function" && doc.execCommand("delete"); } catch { ok = false; }
    if (!ok) {
      ta.setRangeText("", start, end, "end");
      ta.dispatchEvent(new Event("input", { bubbles: true }));
    }
  }

  function close(): void {
    menu?.close();
    menu = null;
  }

  function actions(c: Captured): SelectionActions {
    const text = c.ctx.text;
    const word = text.trim();
    const failed = (err: unknown) => showStatus(doc, message(err), { error: true });
    const copy = (what: string, then?: () => void) =>
      void copyText(doc, what).then((ok) => (ok ? then?.() : showStatus(doc, "Could not copy to the clipboard", { error: true })));
    return {
      folder: typeof o.folder === "function" ? o.folder() : o.folder ?? true,
      cut: editor ? () => {
        const range = c.ctx.range!;
        if (ta!.value.slice(range.start, range.end) !== text) return showStatus(doc, "The text has changed", { error: true });
        copy(text, () => (o.cut ?? removeRange)(range));
      } : undefined,
      copy: () => copy(text),
      copyQuote: () => copy(quote(c.ctx)),
      addWord: (global) => {
        const w = word;
        void host.addWord!(w, global).then(() => {
          const where = global ? "my" : "this folder's";
          showStatus(doc, `Added “${shortText(w)}” to ${where} dictionary`, host.removeWord ? {
            action: { label: "Undo", run: () => void host.removeWord!(w, global).catch(failed) },
          } : {});
        }, failed);
      },
      openTerm: editor ? (host.openEditor ? (path) => void host.openEditor(path).catch(failed) : undefined) : o.navigate ? (path) => o.navigate!(path) : undefined,
      newTerm: o.newTerm ? (folder) => o.newTerm!(folder, collapse(text)) : undefined,
      findOnPage: o.find ? () => o.find!(collapse(text)) : undefined,
      searchFolder: editor ? undefined : () => doc.dispatchEvent(new CustomEvent(SEARCH_OPEN, { detail: { query: collapse(text) } })),
      explain: () => askAgent(c, { action: "explain" }),
      fix: () => askAgent(c, { action: "fix" }),
      edit: editor ? () => void askQuestion(doc, text, EDIT_WORDS).then((q) => { if (q) askAgent(c, { action: "edit", instruction: q }); }) : undefined,
      ask: () => void askQuestion(doc, text).then((q) => { if (q) askAgent(c, { action: "ask", question: q }); }),
      share: host.shareSelection ? () => {
        const { path, title } = c.ctx;
        void host.shareSelection!(path, title, text).then(() => {
          showStatus(doc, "Shared with agents", {
            action: { label: "Stop Sharing", run: () => void host.shareSelection!(path, "", "").catch(failed) },
          });
        }, failed);
      } : undefined,
      setUpAgent: () => {
        const handled = !doc.dispatchEvent(new CustomEvent(OPEN_AGENT_SETTINGS, { detail: { section: "agents" }, cancelable: true }));
        if (!handled) showStatus(doc, "Add an agent under agents: in config.yml, then choose it in Settings › Agents.");
      },
    };
  }

  /** Asks an agent about the captured text. The text and range are the ones captured: the live selection is never read again. */
  function askAgent(c: Captured, r: Omit<AgentRequest, "title" | "text">): void {
    const origin: AgentOrigin = editor
      ? { where: "editor", path: c.ctx.path, text: c.ctx.text, range: c.ctx.range, source: () => ta!.value, replace: o.replace ?? ((range, text) => replaceRange(range, text)), select: (range) => selectRange(ta!, range) }
      : { where: "reader", path: c.ctx.path, text: c.ctx.text, openEditor: host.openEditor ? () => void host.openEditor!(c.ctx.path).catch((err) => showStatus(doc, message(err), { error: true })) : undefined };
    agentSession(doc, host).ask({ ...r, title: c.ctx.title, text: c.ctx.text }, origin);
  }

  /** The editor's own replacement without an owner's: through the editing command, so undo has it. */
  function replaceRange({ start, end }: { start: number; end: number }, text: string): void {
    if (!ta) return;
    ta.focus();
    ta.setSelectionRange(start, end);
    let ok = false;
    try { ok = typeof doc.execCommand === "function" && doc.execCommand("insertText", false, text); } catch { ok = false; }
    if (!ok) {
      ta.setRangeText(text, start, end, "end");
      ta.dispatchEvent(new Event("input", { bubbles: true }));
    }
  }

  /** Selects the range in the editor and scrolls it into view (the editor's own selection, as Find does); nothing is changed. */
  function selectRange(area: HTMLTextAreaElement, { start, end }: { start: number; end: number }): void {
    area.focus();
    area.setSelectionRange(start, end);
    const line = area.value.slice(0, start).split("\n").length;
    const lh = Number.parseFloat(doc.defaultView?.getComputedStyle(area).lineHeight ?? "") || 20;
    if (area.clientHeight > 0) {
      const top = (line - 1) * lh;
      if (top < area.scrollTop || top > area.scrollTop + area.clientHeight - lh) area.scrollTop = Math.max(0, top - area.clientHeight / 3);
    }
  }

  function editorTarget(area: HTMLTextAreaElement, opts: SelectionMenuOptions): EditorTarget {
    return {
      get path() { return opts.page().path; },
      source: () => area.value,
      selection: () => (area.selectionStart === area.selectionEnd ? null : { start: area.selectionStart, end: area.selectionEnd }),
      cursor: () => area.selectionEnd,
      replace: (range, text) => (opts.replace ?? replaceRange)(range, text),
      select: (range) => selectRange(area, range),
      subscribe(fn) {
        const events = ["select", "keyup", "mouseup", "input", "focus", "blur"];
        for (const ev of events) area.addEventListener(ev, fn);
        doc.addEventListener("selectionchange", fn);
        return () => {
          for (const ev of events) area.removeEventListener(ev, fn);
          doc.removeEventListener("selectionchange", fn);
        };
      },
    };
  }

  function open(c: Captured, x: number, y: number): void {
    close();
    const act = actions(c);
    let info: SelectionInfo | null = null;
    const wantAgents = hasFeature(host, "agents") && !!host.askAgent && !!host.agents;
    act.agents = wantAgents ? null : undefined;
    const redraw = () => handle.setEntries(selectionEntries(c.ctx, host, info, act));
    let waiting = !!host.selectionInfo || wantAgents;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const active = doc.activeElement as HTMLElement | null;
    const returnFocus = active && active !== doc.body && active.isConnected ? active : null;
    const handle = openSelectionMenu({
      doc, x, y, entries: selectionEntries(c.ctx, host, info, act), returnFocus,
      onClose: (restored) => {
        waiting = false;
        clearTimeout(timer);
        if (menu === handle) menu = null;
        o.paint?.(null);
        // The page's selection is still there after a click outside, a scroll or a blur. The editor's shows only with the
        // focus, so it gets it back; a click outside then moves the focus and the selection as it likes.
        if (restored || (editor && !destroyed)) c.restore();
      },
    });
    menu = handle;
    if (editor) o.paint?.(c.ctx.range!);
    // WebKit drops the page's selection each time the focus leaves a menu item, and when an item is pressed.
    else handle.el.addEventListener("focusin", () => c.restore());
    handle.el.addEventListener("mousedown", (e) => e.preventDefault());
    if (host.selectionInfo || wantAgents) timer = setTimeout(() => { waiting = false; }, SELECTION_WAIT);
    host.selectionInfo?.(c.ctx.path, c.ctx.text).then((answer) => {
      if (!waiting) return; // late, or the menu is gone: what is disabled stays so
      info = answer;
      redraw();
    }, () => { /* the items that need the answer stay disabled */ });
    if (wantAgents) {
      host.agents!().then((list: AgentInfo[]) => {
        if (!waiting) return;
        act.agents = list;
        redraw();
      }, () => { /* the three items stay disabled */ });
    }
  }

  /**
   * Where the selection is, as values to compare; null when there is none the menu is for. macOS WebKit selects the word
   * under the pointer on a right-click or ⌃-click outside the selection, between the press and contextmenu, so what
   * contextmenu finds says nothing: the press must have found the selection already as it is then.
   */
  const marker = (): unknown[] | null => {
    if (ta) return ta.selectionStart === ta.selectionEnd ? null : [ta.selectionStart, ta.selectionEnd];
    const sel = doc.getSelection();
    if (!sel || sel.rangeCount === 0 || sel.isCollapsed) return null;
    const r = sel.getRangeAt(0);
    return o.target.contains(r.commonAncestorContainer) ? [r.startContainer, r.startOffset, r.endContainer, r.endOffset] : null;
  };
  /** The selection at the press that starts a context menu; undefined when there was no such press since the last use. */
  let pressed: { before: unknown[] | null } | undefined;
  const onPress = (e: MouseEvent) => {
    const menuPress = e.button === 2 || (e.button === 0 && e.ctrlKey);
    pressed = menuPress ? { before: marker() } : undefined; // any other press forgets an old one
  };
  doc.addEventListener("mousedown", onPress, true);
  doc.addEventListener("pointerdown", onPress, true);
  // A contextmenu that did not reach the target (or was stopped on the way) still uses the press up.
  const onContextDone = () => { pressed = undefined; };
  doc.addEventListener("contextmenu", onContextDone);

  const onContext = (e: MouseEvent) => {
    const press = pressed;
    pressed = undefined;
    if (e.shiftKey || e.defaultPrevented) return; // ⇧ asks for the system's menu: Look Up, spelling, Services
    let made = false; // the press made the selection (or moved it): it is not the user's
    if (press) {
      const now = marker();
      made = !(press.before && now && press.before.length === now.length && press.before.every((v, i) => v === now[i]));
    }
    let c = made ? null : capture();
    if (c && ((!editor && excluded(e.target)) || !c.hit(e.clientX, e.clientY, e.target))) c = null;
    // Without a selection of the user's under the pointer only a misspelt word opens the menu; anything else gets the
    // system's menu, with its spelling and Look Up.
    c ??= captureMarked(e);
    if (!c) return;
    e.preventDefault();
    open(c, e.clientX, e.clientY);
  };
  o.target.addEventListener("contextmenu", onContext);

  /** Selects the misspelt word at the editor's caret (there is no selection) and captures it, to open the menu at it. */
  function captureAtCaret(): Captured | null {
    if (!ta || ta.selectionStart !== ta.selectionEnd || !canAddWords()) return null;
    const word = o.wordAtCaret?.(ta.selectionStart);
    if (!word) return null;
    ta.focus({ preventScroll: true });
    ta.setSelectionRange(word.start, word.end);
    const c = capture();
    return c && { ...c, end: () => ({ x: word.x, y: word.y }) };
  }

  const openAtEnd = (): boolean => {
    const c = capture() ?? captureAtCaret();
    if (!c) return false;
    const at = c.end();
    open(c, at.x, at.y);
    return true;
  };
  const onKey = (e: KeyboardEvent) => {
    const menuKey = e.key === "ContextMenu" || (e.key === "F10" && e.shiftKey && !e.ctrlKey && !e.metaKey && !e.altKey);
    if (!menuKey || e.defaultPrevented) return;
    if (ta ? doc.activeElement !== ta : !(e.target instanceof Node && o.target.contains(e.target)) && !o.target.contains(doc.activeElement)) return;
    if (openAtEnd()) e.preventDefault();
  };
  doc.addEventListener("keydown", onKey);
  const offEvent = host.on("menu:selection-actions", () => {
    if (!(o.hasFocus ? o.hasFocus() : doc.hasFocus())) return;
    openAtEnd();
  });

  const handle: SelectionMenu = {
    open: openAtEnd,
    destroy() {
      destroyed = true;
      if (mounted.get(o.target) === handle) mounted.delete(o.target);
      o.target.removeEventListener("contextmenu", onContext);
      doc.removeEventListener("keydown", onKey);
      doc.removeEventListener("mousedown", onPress, true);
      doc.removeEventListener("pointerdown", onPress, true);
      doc.removeEventListener("contextmenu", onContextDone);
      offEvent();
      close();
      hideStatus(doc);
    },
  };
  mounted.set(o.target, handle);
  // The editor tells the Agent panel's box what it has: the draft, the selection and the way to put text in, so that its Edit
  // toggle can edit the page or the selection (phase 2e). Without a replace of its own the editing command is used.
  const offEditor = ta ? registerEditor(doc, editorTarget(ta, o)) : undefined;
  const destroy = handle.destroy;
  handle.destroy = () => { offEditor?.(); destroy(); };
  return handle;
}
