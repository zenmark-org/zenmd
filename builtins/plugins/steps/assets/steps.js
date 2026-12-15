// :::steps — shows how something is built, one part at a time. Go renders a numbered list of steps (the
// part names in a <code>, then the caption) and the figure after it. Once the figure is drawn (data-drawn,
// or an inline svg) this script finds each step's parts by their data-id (Lini) or id (mermaid, inline
// svg), hides the parts of later steps and builds the controls. Part names are compared as attribute
// values and never become selectors. Text is set with textContent; the caption's nodes (already sanitised
// by the page pipeline) are cloned, never parsed again. Animations are the Web Animations API.
import { cleanSvgText } from "./svgclean.js";

const MAX_NAMES = 200; // part names read from one step
const MAX_NAME_LENGTH = 100;
const BUDGET = 2000; // ms: the longest a step takes to appear
const SPEEDS = { slow: 1.5, normal: 1, fast: 0.6 };
const SHAPES = new Set(["path", "line", "polyline", "polygon"]);
const remembered = new Map(); // "<page>#<n>" -> the step shown, so a re-render keeps it
const REMEMBER_MAX = 200;
const MAX_FILE_BYTES = 5 * 1024 * 1024; // an SVG file bigger than this stays an image
const MAX_GROUPS = 500; // step groups of one file

const factor = (speed) => SPEEDS[speed] ?? 1;

/** True when motion should be reduced: the page's option is On, or the system asks for it (the plugin can't import the kit). */
function reduced(doc = document) {
  if (doc.documentElement && doc.documentElement.dataset.reduceMotion === "on") return true;
  const w = doc.defaultView;
  return !!(w && typeof w.matchMedia === "function" && w.matchMedia("(prefers-reduced-motion: reduce)").matches);
}

const keyOf = (el) => {
  const v = el.getAttribute("data-id");
  return (v !== null ? v : el.getAttribute("id") || "").toLowerCase();
};

/**
 * The elements of root whose data-id (else id) equals a name, or starts with it for `prefix*`, ignoring case.
 * Names are only compared with attribute values, so quotes and brackets in them do nothing.
 */
export function matchParts(root, names) {
  const exact = new Set();
  const prefixes = [];
  for (const raw of names) {
    const n = String(raw).trim().toLowerCase();
    if (n === "") continue;
    if (n.endsWith("*")) prefixes.push(n.slice(0, -1));
    else exact.add(n);
  }
  const out = [];
  for (const el of root.querySelectorAll("[data-id], [id]")) {
    const k = keyOf(el);
    if (k === "") continue;
    if (exact.has(k) || prefixes.some((p) => k.startsWith(p))) out.push(el);
  }
  return out;
}

/**
 * The parts of every step: { parts: Element[][], missing: string[][] }. A part named by two steps belongs
 * to the first. A name that matches nothing in the figure is listed in missing.
 */
export function plan(steps, root) {
  const taken = new Set();
  const parts = [];
  const missing = [];
  for (const s of steps) {
    const ids = s.ids || s.IDs || [];
    const mine = [];
    const lost = [];
    for (const name of ids) {
      const found = matchParts(root, [name]);
      if (found.length === 0) lost.push(name);
      for (const el of found) if (!taken.has(el)) { taken.add(el); mine.push(el); }
    }
    parts.push(mine);
    missing.push(lost);
  }
  return { parts, missing };
}

const isStepGroup = (el) =>
  el.hasAttribute("data-step") || (el.getAttribute("class") || "").split(/\s+/).includes("step");

/**
 * The step groups of an SVG, in document order: a <g> with the class `step` or a data-step attribute (one
 * inside another step group is part of it). The caption is its first child <title>, else its aria-label,
 * else "Step N". Returns [{ el, caption }].
 */
export function stepGroups(svg) {
  const out = [];
  const seen = new Set();
  for (const el of svg.querySelectorAll("g")) {
    if (!isStepGroup(el)) continue;
    let nested = false;
    for (let p = el.parentElement; p && p !== svg; p = p.parentElement) if (seen.has(p)) { nested = true; break; }
    if (nested) continue;
    seen.add(el);
    let caption = "";
    for (const c of el.children) {
      if (c.localName === "title") { caption = (c.textContent || "").replace(/\s+/g, " ").trim(); break; }
    }
    if (!caption) caption = (el.getAttribute("aria-label") || "").replace(/\s+/g, " ").trim();
    out.push({ el, caption: caption || `Step ${out.length + 1}` });
  }
  return out;
}

/** { dur, stagger } for a step of n parts: one part takes about 0.8 s and a step never more than 2 s. */
export function timing(n, speed = "normal") {
  const f = factor(speed);
  const dur = Math.min(800 * f, BUDGET);
  const stagger = n > 1 ? Math.min(80 * f, (BUDGET - dur) / (n - 1)) : 0;
  return { dur, stagger };
}

/** The state of a figure's steps: the parts of each step, the step shown (-1 before the first show) and what runs. */
export function createState(parts) {
  return { parts, current: -1, anims: [], saved: new Map(), speed: "normal" };
}

function hide(state, el) {
  if (!state.saved.has(el)) state.saved.set(el, el.style.display);
  el.style.display = "none";
  el.setAttribute("data-zen-step-hidden", "");
}

function reveal(state, el) {
  if (!state.saved.has(el)) return;
  const was = state.saved.get(el);
  state.saved.delete(el);
  if (was) el.style.display = was;
  else el.style.removeProperty("display");
  if (el.getAttribute("style") === "") el.removeAttribute("style");
  el.removeAttribute("data-zen-step-hidden");
}

function cancelAll(state) {
  for (const a of state.anims) {
    try { a.cancel(); } catch { /* already gone */ }
  }
  state.anims = [];
}

/** Stops everything and puts every part back as the figure drew it. */
export function restore(state) {
  cancelAll(state);
  for (const el of [...state.saved.keys()]) reveal(state, el);
  state.current = -1;
}

const paint = (el, prop) => {
  let v = "";
  try {
    const cs = el.ownerDocument.defaultView.getComputedStyle(el);
    v = cs && cs[prop] ? String(cs[prop]) : "";
  } catch { /* no computed style */ }
  return v || el.getAttribute(prop) || "";
};

function isLine(el) {
  const tag = el.localName.toLowerCase();
  if (!SHAPES.has(tag)) return false;
  const stroke = paint(el, "stroke");
  if (stroke === "" || stroke === "none") return false;
  return tag === "line" || paint(el, "fill") === "none";
}

/** The lines to draw along their length: the element itself, or a group made only of lines. [] means fade. */
function linesOf(el) {
  if (SHAPES.has(el.localName.toLowerCase())) return isLine(el) ? [el] : [];
  const shapes = [...el.querySelectorAll("path, line, polyline, polygon")];
  return shapes.length > 0 && shapes.every(isLine) ? shapes : [];
}

function lengthOf(el) {
  try {
    const n = typeof el.getTotalLength === "function" ? el.getTotalLength() : 0;
    return Number.isFinite(n) && n > 0 ? n : 0;
  } catch {
    return 0;
  }
}

function animateIn(state, el, delay, dur) {
  if (typeof el.animate !== "function") return [];
  const out = [];
  const lines = linesOf(el);
  const lens = lines.map(lengthOf);
  if (lines.length > 0 && lens.every((n) => n > 0)) {
    lines.forEach((line, i) => {
      if (typeof line.animate !== "function") return;
      const len = lens[i];
      out.push(line.animate(
        [{ strokeDasharray: `${len}`, strokeDashoffset: len }, { strokeDasharray: `${len}`, strokeDashoffset: 0 }],
        { duration: dur, delay, easing: "ease-out", fill: "backwards" },
      ));
    });
    return out;
  }
  out.push(el.animate(
    [{ opacity: 0, translate: "0 4px" }, { opacity: 1, translate: "0 0" }],
    { duration: dur, delay, easing: "ease-out", fill: "backwards" },
  ));
  return out;
}

/**
 * Shows step `target` (0-based): its parts and every earlier step's, the later ones hidden. With
 * opts.animate (and not opts.reduced) one step forward draws or fades its parts in, one step back fades
 * them out; any other move shows the target state at once. Returns the animations started.
 */
export function show(state, target, opts = {}) {
  const last = state.parts.length - 1;
  if (last < 0) return [];
  const to = Math.max(0, Math.min(last, target));
  cancelAll(state);
  const prev = state.current;
  const animate = !!opts.animate && !opts.reduced && prev >= 0;
  const forward = animate && to === prev + 1;
  const back = animate && to === prev - 1;
  const started = [];
  state.parts.forEach((els, i) => {
    for (const el of els) {
      if (i > to && !(back && i === prev)) hide(state, el);
      else reveal(state, el);
    }
  });
  if (forward) {
    const els = state.parts[to];
    const { dur, stagger } = timing(els.length, state.speed);
    els.forEach((el, k) => started.push(...animateIn(state, el, k * stagger, dur)));
  } else if (back) {
    for (const el of state.parts[prev]) {
      if (typeof el.animate !== "function") { hide(state, el); continue; }
      const a = el.animate([{ opacity: 1 }, { opacity: 0 }], { duration: 200, easing: "ease-in", fill: "forwards" });
      a.onfinish = () => {
        if (!state.anims.includes(a)) return;
        try { a.cancel(); } catch { /* done */ }
        hide(state, el);
      };
      started.push(a);
    }
  }
  state.anims = started;
  state.current = to;
  return started;
}

// ---- the page ----

let uid = 0;

function h(tag, props, ...kids) {
  const e = document.createElement(tag);
  for (const k of Object.keys(props || {})) {
    if (k === "class") e.className = props[k];
    else if (k === "text") e.textContent = props[k];
    else e.setAttribute(k, props[k]);
  }
  for (const c of kids) if (c) e.append(c);
  return e;
}

/** The steps of the rendered list: { ids, nodes } (the caption's nodes after the <code>), at most 200 names each. */
function readList(ol) {
  const steps = [];
  for (const li of ol.querySelectorAll(":scope > li")) {
    const first = li.firstElementChild;
    const code = first && first.localName === "code" && li.firstChild === first ? first : null;
    const ids = code
      ? (code.textContent || "").split(",").map((s) => s.trim().slice(0, MAX_NAME_LENGTH)).filter(Boolean).slice(0, MAX_NAMES)
      : [];
    const nodes = [];
    let past = !code;
    for (const n of li.childNodes) {
      if (!past) { past = n === code; continue; }
      nodes.push(n);
    }
    while (nodes.length && nodes[0].nodeType === 3 && (nodes[0].textContent || "").trim() === "") nodes.shift();
    steps.push({ ids, nodes });
  }
  return steps;
}

const STATIC_SVG = /^data:image\/svg\+xml(;[^,]*)?,/i;

/** The <img> of a figure the lini tool drew at build time (an SVG as a data: URL), or null. */
function staticImage(fig) {
  const img = fig.querySelector(".zen-lini-static > img");
  const src = img && img.getAttribute("src");
  return src && STATIC_SVG.test(src.trim()) ? img : null;
}

/** The SVG text of a data:image/svg+xml URL, base64 or percent-encoded. */
function svgOfDataUrl(url) {
  const comma = url.indexOf(",");
  const head = url.slice(0, comma);
  const body = url.slice(comma + 1);
  if (/;base64/i.test(head)) {
    const bin = atob(body.replace(/\s+/g, ""));
    const bytes = Uint8Array.from(bin, (c) => c.charCodeAt(0));
    return new TextDecoder().decode(bytes);
  }
  return decodeURIComponent(body);
}

// What the figure needs of steps.css inside its shadow root (the page's styles do not reach it).
const SHADOW_CSS =
  "svg{display:block;max-width:100%;height:auto;margin:0 auto}" +
  "@media print{[data-zen-step-hidden]{display:inline !important}}";

/**
 * A static Lini figure: reads the SVG out of the image, cleans it (its <style> kept, without @import and outside
 * url()) and puts it in a shadow root on a holder placed after the image, which is hidden. The page's styles do
 * not reach the figure and its style does not reach the page. Returns { root, undo } or throws. No zoom mark is
 * put on the holder: the figure view cannot reach into a shadow root, so such a figure has no Expand (it never
 * half works).
 */
function inlineStatic(fig, img) {
  const doc = fig.ownerDocument;
  const svgRoot = cleanSvgText(svgOfDataUrl(img.getAttribute("src").trim()), doc, { keepStyle: true });
  const holder = doc.createElement("div");
  holder.className = "zen-steps-svg";
  holder.setAttribute("role", "img");
  const title = svgRoot.querySelector("title");
  holder.setAttribute("aria-label", img.getAttribute("alt") || (title && title.textContent.trim()) || "Figure");
  const root = holder.attachShadow({ mode: "open" });
  const own = doc.createElement("style");
  own.textContent = SHADOW_CSS;
  root.append(own, doc.importNode(svgRoot, true));
  img.after(holder);
  const wasHidden = img.hasAttribute("hidden");
  img.setAttribute("hidden", "");
  return {
    root,
    undo() {
      holder.remove();
      if (!wasHidden) img.removeAttribute("hidden");
    },
  };
}

/** The figure is drawn: a [data-drawn] placeholder holds its svg, or there is an inline svg and nothing waiting to be drawn. */
function drawn(fig) {
  if (staticImage(fig)) return true;
  if (fig.querySelector("[data-drawn] svg")) return true;
  return !fig.querySelector(".zen-lini, .zen-diagram, [data-zen-pending]") && !!fig.querySelector("svg");
}

function startOf(attrs, n) {
  const s = String(attrs.start ?? "").trim().toLowerCase();
  if (s === "last") return n - 1;
  const k = Number.parseInt(s, 10);
  return Number.isInteger(k) && k >= 1 ? Math.min(k, n) - 1 : 0;
}

function remember(key, i) {
  remembered.delete(key);
  remembered.set(key, i);
  if (remembered.size > REMEMBER_MAX) remembered.delete(remembered.keys().next().value);
}

function build(frame, fig, ol, ctx, wrapper, groups, partsRoot = fig) {
  const doc = frame.ownerDocument;
  const list = ol ? readList(ol) : groups.map((g) => ({ ids: [], nodes: [doc.createTextNode(g.caption)] }));
  if (list.length === 0) return null;
  const { parts, missing } = ol ? plan(list, partsRoot) : { parts: groups.map((g) => [g.el]), missing: [] };
  missing.forEach((names, i) => {
    for (const n of names) console.warn(`steps: step ${i + 1} names "${n}", which is not in the figure`);
  });
  const attrs = ctx.attrs || {};
  const speed = SPEEDS[attrs.speed] ? attrs.speed : "normal";
  const n = list.length;
  const state = createState(parts);
  state.speed = speed;
  const nth = Array.from(doc.querySelectorAll('[data-zen-plugin="steps"]')).indexOf(wrapper);
  const memory = `${ctx.page ? ctx.page.path : ""}#${nth}`;
  let now = remembered.has(memory) ? Math.min(remembered.get(memory), n - 1) : startOf(attrs, n);

  const base = `zs${++uid}`;
  const mk = (cls, label, text) => {
    const b = h("button", { type: "button", class: `zen-btn zen-btn-quiet ${cls}`, "aria-label": label, text });
    return b;
  };
  const bFirst = mk("zen-steps-first", "First step", "«");
  const bBack = mk("zen-steps-back", "Previous step", "‹");
  const bPlay = mk("zen-steps-play", "Play", "▶");
  const bNext = mk("zen-steps-next", "Next step", "›");
  const bLast = mk("zen-steps-last", "Last step", "»");
  const slider = h("input", { type: "range", class: "zen-field zen-steps-slider", min: "1", max: String(n), step: "1", value: "1", "aria-label": "Step", id: `${base}-s` });
  const label = h("div", { class: "zen-steps-label zen-block-status", "aria-live": "polite" });
  const bar = h("div", { class: "zen-steps-bar" }, bFirst, bBack, bPlay, bNext, bLast, slider);
  const controls = h("div", { class: "zen-steps-controls" }, bar, label);
  controls.tabIndex = -1;
  frame.append(controls);
  frame.classList.add("zen-steps-js");

  const captionText = (i) => list[i].nodes.map((x) => x.textContent || "").join("").replace(/\s+/g, " ").trim();
  function paintControls() {
    label.replaceChildren();
    label.append(`Step ${now + 1} of ${n}`);
    if (list[now].nodes.length > 0) {
      label.append(" · ");
      list[now].nodes.forEach((node, i) => {
        const copy = node.cloneNode(true);
        if (i === 0 && copy.nodeType === 3) copy.textContent = (copy.textContent || "").trimStart();
        label.append(copy);
      });
    }
    slider.value = String(now + 1);
    const cap = captionText(now);
    slider.setAttribute("aria-valuetext", `Step ${now + 1} of ${n}${cap ? ", " + cap : ""}`);
    bFirst.disabled = bBack.disabled = now === 0;
    bNext.disabled = bLast.disabled = now === n - 1;
  }

  let timer = 0;
  let playing = false;
  let dead = false;
  const gap = () => 2000 * factor(speed);
  function setPlaying(on) {
    if (on === playing) return;
    playing = on;
    clearTimeout(timer);
    bPlay.textContent = on ? "❚❚" : "▶";
    bPlay.setAttribute("aria-label", on ? "Pause" : "Play");
    if (on) schedule();
  }
  function schedule() {
    clearTimeout(timer);
    timer = setTimeout(() => {
      if (!playing || dead) return;
      if (now >= n - 1) { setPlaying(false); return; }
      go(now + 1, true);
      if (now >= n - 1) setPlaying(false);
      else schedule();
    }, gap());
  }
  function go(i, animate) {
    const to = Math.max(0, Math.min(n - 1, i));
    show(state, to, { animate, reduced: reduced(doc) });
    now = to;
    remember(memory, to);
    paintControls();
  }
  /** A move by the reader: stops play, animates one step, jumps otherwise. */
  function user(i) {
    setPlaying(false);
    go(i, Math.abs(i - now) === 1);
  }
  bFirst.addEventListener("click", () => user(0));
  bBack.addEventListener("click", () => user(now - 1));
  bNext.addEventListener("click", () => user(now + 1));
  bLast.addEventListener("click", () => user(n - 1));
  slider.addEventListener("input", () => user((Number.parseInt(slider.value, 10) || 1) - 1));
  function togglePlay() {
    if (playing) { setPlaying(false); return; }
    if (now >= n - 1) go(0, false);
    setPlaying(true);
  }
  bPlay.addEventListener("click", togglePlay);

  controls.addEventListener("keydown", (e) => {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === "ArrowLeft") user(now - 1);
    else if (e.key === "ArrowRight") user(now + 1);
    else if (e.key === "Home") user(0);
    else if (e.key === "End") user(n - 1);
    else if (e.key === " " || e.key === "Spacebar") togglePlay();
    else return;
    e.preventDefault();
  });
  // A button would click on the Space's key-up: the key already played or paused.
  controls.addEventListener("keyup", (e) => {
    if (e.key === " " || e.key === "Spacebar") e.preventDefault();
  });
  // The figure takes the arrows when it has focus; the figure view handles (and cancels) them when it pans.
  const onFigureKey = (e) => {
    if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
    if (e.key === "ArrowLeft") user(now - 1);
    else if (e.key === "ArrowRight") user(now + 1);
    else return;
    e.preventDefault();
  };
  fig.addEventListener("keydown", onFigureKey);
  // The figure view's Expand shows the controls under the figure in the full window, and gives them back on close.
  const onExpand = (e) => { if (e.detail && e.detail.extra) e.detail.extra.append(controls); };
  const onCollapse = () => { if (!dead) frame.append(controls); };
  fig.addEventListener("zen:figure-expand", onExpand);
  fig.addEventListener("zen:figure-collapse", onCollapse);

  const onHidden = () => { if (doc.hidden) setPlaying(false); };
  doc.addEventListener("visibilitychange", onHidden);
  let seen = null;
  let started = false;
  const wantsPlay = "play" in attrs && attrs.play !== "false";
  const begin = () => {
    if (started || !wantsPlay || dead) return;
    started = true;
    if (n > 1 && now < n - 1) setPlaying(true);
  };
  const IO = doc.defaultView && doc.defaultView.IntersectionObserver;
  if (typeof IO === "function") {
    seen = new IO((entries) => {
      const e = entries[entries.length - 1];
      if (!e) return;
      if (e.isIntersecting) begin();
      else setPlaying(false);
    });
    seen.observe(fig);
  } else {
    begin();
  }

  go(now, false);

  return () => {
    dead = true;
    setPlaying(false);
    clearTimeout(timer);
    if (seen) seen.disconnect();
    doc.removeEventListener("visibilitychange", onHidden);
    fig.removeEventListener("keydown", onFigureKey);
    fig.removeEventListener("zen:figure-expand", onExpand);
    fig.removeEventListener("zen:figure-collapse", onCollapse);
    restore(state);
    controls.remove();
    frame.classList.remove("zen-steps-js");
  };
}

/** Fetches the image's SVG (same origin, at most 5 MB) and returns the cleaned svg, or throws. */
async function loadSvg(img, doc) {
  const url = img.currentSrc || img.src;
  const base = doc.baseURI || (doc.location && doc.location.href) || "http://localhost/";
  const target = new URL(url, base);
  const here = doc.location ? doc.location.origin : "";
  if (target.origin !== here) throw new Error("the file is not on this page's origin");
  const res = await fetch(target.href, { credentials: "same-origin" });
  if (!res || !res.ok) throw new Error(`the file could not be loaded (${res ? res.status : "no answer"})`);
  const len = Number.parseInt(res.headers && res.headers.get("content-length"), 10);
  if (Number.isFinite(len) && len > MAX_FILE_BYTES) throw new Error("the file is larger than 5 MB");
  const text = await res.text();
  if (text.length > MAX_FILE_BYTES) throw new Error("the file is larger than 5 MB");
  return cleanSvgText(text, doc); // parses as SVG whatever the type said, and throws when it is not
}

/** A block over an SVG file: load it in place of the image, then step through its groups or the list. */
async function mountFile(wrapper, ctx, frame, fig, ol) {
  const doc = frame.ownerDocument;
  const img = fig.querySelector("img");
  if (!img) return () => {};
  let off = null;
  let dead = false;
  try {
    const root = await loadSvg(img, doc);
    if (dead) return () => {};
    const groups = ol ? [] : stepGroups(root);
    if (groups.length > MAX_GROUPS) throw new Error(`the file has more than ${MAX_GROUPS} step groups`);
    const holder = doc.createElement("div");
    holder.className = "zen-steps-svg";
    holder.setAttribute("role", "img");
    const title = root.querySelector("title");
    holder.setAttribute("aria-label", img.getAttribute("alt") || (title && title.textContent.trim()) || "Figure");
    holder.setAttribute("data-zen-zoomable", "");
    holder.append(doc.importNode(root, true));
    const svg = holder.firstElementChild;
    const live = ol ? [] : stepGroups(svg);
    if (!ol && live.length === 0) {
      console.warn('steps: the file has no step groups (<g class="step">); add some, or a list');
      img.replaceWith(holder);
      return () => {};
    }
    img.replaceWith(holder);
    off = build(frame, fig, ol, ctx, wrapper, live);
  } catch (err) {
    console.warn(`steps: ${err && err.message ? err.message : err}`);
  }
  return () => {
    dead = true;
    if (off) off();
    off = null;
  };
}

export default {
  async mount(wrapper, ctx) {
    const frame = wrapper.querySelector(".zen-steps");
    const ol = frame && frame.querySelector(":scope > .zen-steps-list");
    const fig = frame && frame.querySelector(":scope > .zen-steps-figure");
    if (frame && fig && frame.classList.contains("zen-steps-src")) return mountFile(wrapper, ctx, frame, fig, ol);
    if (!frame || !ol || !fig) return () => {};
    let off = null;
    let observer = null;
    let dead = false;
    const stop = () => { if (observer) { observer.disconnect(); observer = null; } };
    const attempt = () => {
      if (dead || off || !drawn(fig)) return;
      stop();
      const img = staticImage(fig);
      if (!img) { off = build(frame, fig, ol, ctx, wrapper); return; }
      let inline;
      try {
        inline = inlineStatic(fig, img);
      } catch (err) {
        console.warn(`steps: ${err && err.message ? err.message : err}`);
        dead = true; // the image and the list stay, as without the script
        return;
      }
      const stopBuild = build(frame, fig, ol, ctx, wrapper, undefined, inline.root);
      off = () => { if (stopBuild) stopBuild(); inline.undo(); };
    };
    attempt();
    if (!off && !dead && typeof MutationObserver === "function") {
      observer = new MutationObserver(attempt);
      observer.observe(fig, { subtree: true, childList: true, attributes: true, attributeFilter: ["data-drawn", "data-zen-pending"] });
    }
    return () => {
      dead = true;
      stop();
      if (off) off();
      off = null;
    };
  },
};
