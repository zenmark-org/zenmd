// Cooking timers. Go wrote each :timer[..] as <span class="zt-timer" data-seconds="1200">20 min</span>, and
// marked a page with durations in a list with an "auto" wrapper: on a recipe the durations in the Method
// steps become the same buttons. Each page has one controller: its timers, the tray, the chime, and storage
// under "page-<hash>": {version: 1, page, timers: [{id, label, seconds, end | left, done, at}]}.
// Time is counted from the clock. Everything is set with textContent; nothing is parsed as HTML.
const MAX_TIMERS = 10;
const DAY = 86400;
const TICK = 250;

// ---- durations: the same rules as duration.go ----
const NUMBER = String.raw`(?:\d+\s+and\s+a\s+half|\d+\s+\d\/\d|\d\/\d|\d+(?:[.,]\d+)?(?:[ \u00a0]?[¼½¾⅓⅔⅛])?|[¼½¾⅓⅔⅛])`;
const UNIT = "(?:hours?|hrs?|h|minutes?|mins?|m|seconds?|secs?|s)";
const JOIN = "(?:-|–|—|to|or)";
const PART = String.raw`(half\s+(?:an?\s+)?hour|(?:a\s+)?quarter\s+(?:of\s+an\s+)?hour|an\s+hour|a\s+minute)|(${NUMBER})\s*(${UNIT})`;
const HALF = /^\s+and\s+a\s+half/i;
const GAP = /^\s*,?\s*(?:and\s+)?$/i;
const JOINED = new RegExp(String.raw`^\s*${JOIN}\s*$`, "i");
const LOW = new RegExp(String.raw`(${NUMBER})\s*${JOIN}\s*$`, "i");
const BETWEEN = new RegExp(String.raw`between\s+(${NUMBER})\s+and\s+$`, "i");
const FRACTIONS = { "¼": 0.25, "½": 0.5, "¾": 0.75, "⅓": 1 / 3, "⅔": 2 / 3, "⅛": 0.125 };
const SIZES = { h: 3600, m: 60, s: 1 };

/** A number of the grammar; "1,500" is unclear (null). */
function numberOf(text) {
  let s = text;
  let add = 0;
  const last = s.slice(-1);
  if (FRACTIONS[last]) {
    add = FRACTIONS[last];
    s = s.slice(0, -1);
  }
  let f = s.split(/\s+/).filter(Boolean);
  if (f.length && f[f.length - 1].toLowerCase() === "half") {
    add = 0.5;
    f = f.slice(0, 1);
  } else if (f.length && f[f.length - 1].includes("/")) {
    const [a, b] = f.pop().split("/").map(Number);
    if (!b) return null;
    add = a / b;
  }
  if (!f.length) return add || null;
  const whole = f[0].replace(",", ".");
  if (/\.\d{3}$/.test(whole)) return null;
  return Number(whole) + add;
}

const startsWord = (text, i) => !/[\p{L}\p{N}.,/-]$/u.test(text.slice(0, i));
const startsNumber = (text, i) => startsWord(text, i) || text[i - 1] === "-";

function parts(text) {
  const all = [];
  for (const m of text.matchAll(new RegExp(PART, "gi"))) {
    const p = { start: m.index, end: m.index + m[0].length, bare: false, ranged: false };
    const glued = all.length > 0 && all[all.length - 1].end === p.start; // the 30 of 1h30m
    if (!glued && !startsNumber(text, p.start)) continue;
    if (/^\p{L}/u.test(text.slice(p.end))) continue;
    let n;
    if (m[1]) {
      const w = m[1].toLowerCase();
      p.size = 3600;
      if (w.endsWith("minute")) [p.size, n] = [60, 1];
      else if (w.startsWith("half")) n = 0.5;
      else n = w.includes("quarter") ? 0.25 : 1;
    } else {
      n = numberOf(m[2]);
      if (n === null) continue;
      const u = m[3].toLowerCase();
      p.size = SIZES[u[0]];
      p.bare = u === "m" || u === "s"; // "200 m" is not a duration; "1h30m" is
    }
    const half = HALF.exec(text.slice(p.end));
    if (half) {
      p.end += half[0].length;
      n += 0.5;
    }
    p.seconds = n * p.size;
    p.head = p.size;
    all.push(p);
  }
  const out = [];
  for (let i = 0; i < all.length; i++) {
    const p = all[i];
    while (i + 1 < all.length) {
      const q = all[i + 1];
      if (q.size >= p.size || !GAP.test(text.slice(p.end, q.start))) break;
      p.end = q.end;
      p.seconds += q.seconds;
      p.size = q.size;
      p.bare = false;
      i++;
    }
    if (/^\p{Nd}/u.test(text.slice(p.end)) || p.bare) continue;
    out.push(p);
  }
  return out;
}

/** Every duration of 1 second to 24 hours in text, a range at its low end: [{start, end, seconds, range}]. */
export function findDurations(text) {
  const out = [];
  for (const p of parts(text)) {
    const prev = out[out.length - 1];
    if (prev && !prev.ranged && prev.seconds < p.seconds && JOINED.test(text.slice(prev.end, p.start))) {
      prev.end = p.end;
      prev.ranged = true;
      continue;
    }
    const before = text.slice(0, p.start);
    const m = BETWEEN.exec(before) ?? LOW.exec(before);
    if (m) {
      const at = m.index + m[0].indexOf(m[1]);
      const low = startsWord(text, at) ? numberOf(m[1]) : null;
      if (low > 0 && low * p.head < p.seconds) Object.assign(p, { start: at, seconds: low * p.head, ranged: true });
    }
    out.push(p);
  }
  return out
    .map((p) => ({ start: p.start, end: p.end, seconds: Math.round(p.seconds), range: p.ranged }))
    .filter((s) => s.seconds > 0 && s.seconds <= DAY);
}

// ---- small helpers ----
function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text) e.textContent = text;
  return e;
}

function button(cls, text) {
  const b = el("button", `${cls} zen-btn zen-btn-quiet`, text);
  b.type = "button";
  return b;
}

function clockIcon() {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  for (const [k, v] of Object.entries({ viewBox: "0 0 16 16", width: "13", height: "13", fill: "none", stroke: "currentColor", "stroke-width": "1.5", "aria-hidden": "true", class: "zt-icon" })) svg.setAttribute(k, v);
  const c = document.createElementNS(ns, "circle");
  for (const [k, v] of Object.entries({ cx: "8", cy: "8", r: "6.25" })) c.setAttribute(k, v);
  const hands = document.createElementNS(ns, "path");
  hands.setAttribute("d", "M8 4.5V8l2.5 1.5");
  svg.append(c, hands);
  return svg;
}

/** "19:58", or "1:05:00" from an hour on. */
function clock(seconds) {
  const s = Math.max(0, Math.ceil(seconds));
  const two = (n) => String(n).padStart(2, "0");
  return s >= 3600 ? `${Math.floor(s / 3600)}:${two(Math.floor(s / 60) % 60)}:${two(s % 60)}` : `${Math.floor(s / 60)}:${two(s % 60)}`;
}

/** At most n characters, cut between words where it can be. */
function cut(text, n) {
  const chars = Array.from(text);
  if (chars.length <= n) return text;
  const head = chars.slice(0, n - 1).join("");
  const space = head.lastIndexOf(" ");
  return `${(space > n / 2 ? head.slice(0, space) : head).replace(/[\s,;:.]+$/, "")}…`;
}

/** A storage key for a page path: keys hold only letters, digits, . _ and -. The entry names its page too. */
export function storageKey(path) {
  let h = 0x811c9dc5;
  for (let i = 0; i < path.length; i++) h = Math.imul(h ^ path.charCodeAt(i), 0x01000193);
  return `page-${(h >>> 0).toString(36)}`;
}

// ---- the chime: a short sine tone three times. The context is made by a click, so nothing plays unasked. ----
let audio = null;

function unlockAudio() {
  const Ctx = globalThis.AudioContext ?? globalThis.webkitAudioContext;
  if (!Ctx) return;
  try {
    audio ??= new Ctx();
    void audio.resume?.()?.catch?.(() => {});
  } catch {
    audio = null;
  }
}

function chime() {
  if (!audio) return [];
  const tones = [];
  try {
    for (let i = 0; i < 3; i++) {
      const at = audio.currentTime + i * 0.6;
      const osc = audio.createOscillator();
      const gain = audio.createGain();
      osc.type = "sine";
      osc.frequency.value = 880;
      gain.gain.setValueAtTime(0, at);
      gain.gain.linearRampToValueAtTime(0.25, at + 0.02);
      gain.gain.linearRampToValueAtTime(0, at + 0.35);
      osc.connect(gain);
      gain.connect(audio.destination);
      osc.start(at);
      osc.stop(at + 0.36);
      tones.push(osc);
    }
  } catch {
    console.warn("timer: could not play the chime");
  }
  return tones;
}

// ---- one controller for each page that is shown ----
const controllers = new Map();

const isDone = (t) => t.done === true;
const isRunning = (t) => !isDone(t) && t.end !== undefined;
const secondsLeft = (t) => (isDone(t) ? 0 : t.end !== undefined ? (t.end - Date.now()) / 1000 : t.left);

/** A stored entry as a timer, or null when it is not one or is over 24 h old. */
function restore(e) {
  if (!e || typeof e.id !== "string" || typeof e.label !== "string" || !(e.seconds > 0 && e.seconds <= DAY)) return null;
  const t = { id: e.id, label: e.label, seconds: e.seconds };
  if (Number.isFinite(e.end)) {
    if (Date.now() - e.end > DAY * 1000 || e.end - Date.now() > DAY * 1000) return null;
    t.end = e.end;
    if (e.done === true || e.end <= Date.now()) t.done = true; // it ran out while away: no chime
  } else if (e.left > 0 && e.left <= DAY && Number.isFinite(e.at) && Date.now() - e.at <= DAY * 1000) {
    t.left = e.left;
    t.at = e.at;
  } else return null;
  return t;
}

function createController(ctx) {
  const path = ctx.page.path;
  const key = storageKey(path);
  const timers = new Map();
  const views = new Set();
  const tones = new Map();
  const rows = new Map();
  let sound = true;
  let interval = 0;
  let dead = false;
  let tray = null;
  let list = null;
  let observer = null;
  let pane = null;

  const live = el("div", "zt-live");
  live.setAttribute("role", "status");
  live.setAttribute("aria-live", "polite");
  document.body.append(live);
  const say = (text) => { live.textContent = text; };

  const loaded = (async () => {
    try {
      const v = await ctx.storage.get(key);
      if (dead || v?.version !== 1 || v.page !== path || !Array.isArray(v.timers)) return;
      for (const e of v.timers) {
        if (timers.size >= MAX_TIMERS) break;
        const t = restore(e);
        if (t && !timers.has(t.id)) timers.set(t.id, t);
      }
      render();
    } catch {
      console.warn("timer: could not read the stored timers");
    }
  })();

  let saving = loaded;
  function save() {
    saving = saving.then(async () => {
      const all = Array.from(timers.values(), (t) => ({ ...t }));
      try {
        await ctx.storage.set(key, all.length ? { version: 1, page: path, timers: all } : null);
      } catch (err) {
        say(`Could not save the timers: ${err.message}`);
      }
    });
  }

  function hush(id) {
    for (const osc of tones.get(id) ?? []) {
      try { osc.stop(); } catch { /* already stopped */ }
    }
    tones.delete(id);
  }

  function tick() {
    let ended = false;
    for (const t of timers.values()) {
      if (!isRunning(t) || secondsLeft(t) > 0) continue;
      t.done = true;
      ended = true;
      if (sound) tones.set(t.id, chime());
      say(`${t.label}: done`);
    }
    if (ended) save();
    render();
  }

  function setTicking() {
    const running = Array.from(timers.values()).some(isRunning);
    if (running && !interval) interval = setInterval(tick, TICK);
    else if (!running && interval) {
      clearInterval(interval);
      interval = 0;
    }
  }

  // ---- what the reader does ----
  function start(id, label, seconds) {
    if (timers.size >= MAX_TIMERS) {
      say(`${MAX_TIMERS} timers at once is the most. Reset or dismiss one first.`);
      return;
    }
    if (sound) unlockAudio();
    timers.set(id, { id, label, seconds, end: Date.now() + seconds * 1000 });
    save();
    render();
  }

  function toggle(id) {
    const t = timers.get(id);
    if (!t) return;
    if (isDone(t)) return drop(id);
    if (sound) unlockAudio();
    if (isRunning(t)) {
      t.left = Math.max(0.001, secondsLeft(t));
      t.at = Date.now();
      delete t.end;
    } else {
      t.end = Date.now() + t.left * 1000;
      delete t.left;
      delete t.at;
    }
    save();
    render();
  }

  /** Reset and Dismiss: the timer goes, its chime stops, and focus stays near. */
  function drop(id) {
    const focused = document.activeElement;
    const inTray = rows.get(id)?.li.contains(focused);
    hush(id);
    timers.delete(id);
    save();
    render();
    if (inTray) {
      const next = tray?.querySelector("button:not([hidden])") ?? Array.from(views).find((v) => v.id === id)?.main;
      next?.focus();
    }
  }

  // ---- drawing ----
  /** The tray sits at the bottom right of the page's pane, so it never covers the panel beside it. */
  function place() {
    if (!tray) return;
    const r = pane?.getBoundingClientRect();
    if (!r || !r.width) return;
    tray.style.right = `${Math.max(0, window.innerWidth - r.right) + 16}px`;
    tray.style.bottom = `${Math.max(0, window.innerHeight - r.bottom) + 16}px`;
  }

  function showTray() {
    tray = el("div", "zt-tray zen-block");
    tray.setAttribute("role", "region");
    tray.setAttribute("aria-label", "Timers");
    list = el("ul", "zt-list zen-block-body");
    tray.append(el("div", "zen-block-head", "Timers"), list);
    document.body.append(tray);
    window.addEventListener("resize", place);
    if (pane && globalThis.ResizeObserver) {
      observer = new ResizeObserver(place);
      observer.observe(pane);
    }
    place();
  }

  function hideTray() {
    tray?.remove();
    tray = list = null;
    rows.clear();
    observer?.disconnect();
    observer = null;
    window.removeEventListener("resize", place);
  }

  function row(t) {
    const li = el("li", "zt-entry");
    li.dataset.ztId = t.id;
    const left = el("span", "zt-left");
    const pause = button("zt-toggle");
    const reset = button("zt-reset");
    pause.addEventListener("click", () => toggle(t.id));
    reset.addEventListener("click", () => drop(t.id));
    li.append(el("span", "zt-label", t.label), left, pause, reset);
    return { li, left, pause, reset };
  }

  /** Writes only what changed: a control the reader is on must not be replaced under them. */
  const write = (e, text) => { if (e.textContent !== text) e.textContent = text; };

  function controls(t, pause, reset) {
    pause.hidden = !t || isDone(t);
    reset.hidden = !t;
    if (!t) return;
    const word = isRunning(t) ? "Pause" : "Resume";
    write(pause, word);
    pause.setAttribute("aria-label", `${word} ${t.label}`);
    const end = isDone(t) ? "Dismiss" : "Reset";
    write(reset, end);
    reset.setAttribute("aria-label", `${end} ${t.label}`);
  }

  function drawView(v) {
    const t = timers.get(v.id);
    const focused = document.activeElement;
    const time = !t ? "" : isDone(t) ? "Done" : clock(secondsLeft(t));
    v.text.hidden = !!t;
    write(v.time, time);
    const primary = !!t && isRunning(t);
    v.main.classList.toggle("zen-btn-primary", primary);
    v.main.classList.toggle("zen-btn-quiet", !primary);
    v.main.classList.toggle("zt-done", !!t && isDone(t));
    const what = v.label === v.text.textContent ? v.label : `${v.text.textContent}, ${v.label}`;
    v.main.setAttribute("aria-label", !t ? `Start timer: ${what}${v.range ? ` (starts at ${clock(v.seconds)})` : ""}`
      : isDone(t) ? `Dismiss ${t.label}: done` : `${isRunning(t) ? "Pause" : "Resume"} ${t.label}: ${time} left`);
    controls(t, v.pause, v.reset);
    if ((focused === v.pause && v.pause.hidden) || (focused === v.reset && v.reset.hidden)) v.main.focus();
  }

  function render() {
    if (dead) return;
    for (const v of views) drawView(v);
    if (timers.size === 0) {
      hideTray();
    } else {
      if (!tray) showTray();
      for (const [id, r] of rows) {
        if (!timers.has(id)) {
          r.li.remove();
          rows.delete(id);
        }
      }
      for (const t of timers.values()) {
        let r = rows.get(t.id);
        if (!r) {
          r = row(t);
          rows.set(t.id, r);
          list.append(r.li);
        }
        write(r.left, isDone(t) ? "Done" : clock(secondsLeft(t)));
        r.li.classList.toggle("zt-done", isDone(t));
        const focused = document.activeElement;
        controls(t, r.pause, r.reset);
        if (focused === r.pause && r.pause.hidden) r.reset.focus(); // it ran out under the reader
      }
    }
    setTicking();
  }

  const onKey = (e) => {
    if (e.key !== "Escape" || e.defaultPrevented || document.querySelector(".zen-zoom:not([hidden]), dialog[open]")) return;
    const done = Array.from(timers.values()).filter(isDone);
    if (!done.length) return;
    const near = document.activeElement?.closest?.("[data-zt-id]")?.dataset.ztId;
    e.preventDefault();
    drop((done.find((t) => t.id === near) ?? done[done.length - 1]).id);
  };
  const onShow = () => { if (timers.size) tick(); };
  document.addEventListener("keydown", onKey);
  document.addEventListener("visibilitychange", onShow);

  return {
    users: 0,
    /** A timer's button in the text. holder gets the controls; returns the view. */
    add(holder, { kind, label, seconds, text, range }) {
      const base = `${kind}|${seconds}|${label}`;
      const taken = new Set(Array.from(views, (v) => v.id));
      let n = 0;
      while (taken.has(`${base}|${n}`)) n++;
      const id = `${base}|${n}`;
      const main = button("zt-main");
      const shown = el("span", "zt-text", text);
      const time = el("span", "zt-time");
      main.append(clockIcon(), shown, time);
      const pause = button("zt-side zt-toggle");
      const reset = button("zt-side zt-reset");
      holder.dataset.ztId = id;
      holder.replaceChildren(main, pause, reset);
      const view = { id, label, seconds, range, main, text: shown, time, pause, reset };
      main.addEventListener("click", () => (timers.has(id) ? toggle(id) : start(id, label, seconds)));
      pause.addEventListener("click", () => toggle(id));
      reset.addEventListener("click", () => drop(id));
      views.add(view);
      drawView(view);
      return view;
    },
    remove(view) { views.delete(view); },
    setSound(on) { if (!on) sound = false; },
    setPane(e) { pane ??= e; place(); },
    render,
    destroy() {
      dead = true;
      clearInterval(interval);
      for (const id of Array.from(tones.keys())) hush(id);
      hideTray();
      live.remove();
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("visibilitychange", onShow);
    },
  };
}

function acquire(ctx) {
  let c = controllers.get(ctx.page.path);
  if (!c) {
    c = createController(ctx);
    controllers.set(ctx.page.path, c);
  }
  c.users++;
  return c;
}

function release(path, c) {
  if (--c.users > 0) return;
  c.destroy();
  if (controllers.get(path) === c) controllers.delete(path);
}

const paneOf = (e) => e.closest(".zen-page")?.parentElement ?? null;

// ---- durations found in a recipe's Method ----
const SKIP = "a, code, pre, button, .zt-timer, [data-zen-plugin]";

/** "Step 3: Add the lentils": the step's number in its list and its first words, at most 40 characters. */
function stepLabel(li) {
  const list = li.parentElement;
  const first = Number(list.getAttribute("start") ?? 1);
  const n = first + Array.from(list.children).filter((c) => c.tagName === "LI").indexOf(li);
  const copy = li.cloneNode(true);
  for (const x of copy.querySelectorAll("ul, ol, pre, .zt-side")) x.remove();
  return cut(`Step ${n}: ${copy.textContent.replace(/\s+/g, " ").trim()}`, 40);
}

/** The text nodes of a step itself that may hold a duration. */
function textsOf(li) {
  const out = [];
  const walk = (node) => {
    for (const c of node.childNodes) {
      if (c.nodeType === 3) out.push(c);
      else if (c.nodeType === 1 && !c.matches(SKIP) && !c.matches("li")) walk(c);
    }
  };
  walk(li);
  return out;
}

function wrapMethod(recipe, c, undo) {
  for (const li of recipe.querySelectorAll(".zl-recipe-method li")) {
    let label = "";
    for (const node of textsOf(li)) {
      const text = node.textContent;
      const found = findDurations(text);
      if (!found.length) continue;
      label ||= stepLabel(li);
      const made = [];
      let at = 0;
      const holders = found.map((d) => {
        if (d.start > at) made.push(document.createTextNode(text.slice(at, d.start)));
        const holder = el("span", "zt-timer");
        made.push(holder);
        at = d.end;
        return [holder, d];
      });
      if (at < text.length) made.push(document.createTextNode(text.slice(at)));
      node.replaceWith(...made);
      const views = holders.map(([holder, d]) => c.add(holder, { kind: "f", label, seconds: d.seconds, text: text.slice(d.start, d.end), range: d.range }));
      undo.push(() => {
        for (const v of views) c.remove(v);
        made[0].before(node);
        for (const m of made) m.remove();
      });
    }
  }
}

function mount(root, ctx) {
  const undo = [];
  const auto = ctx.name === "auto";
  const host = auto ? root.closest(".zl-recipe") : root.querySelector(".zt-timer");
  if (!host) return;
  const seconds = auto ? 0 : Number(host.dataset.seconds);
  if (!auto && !(seconds > 0 && seconds <= DAY)) return;
  const path = ctx.page.path;
  const c = acquire(ctx);
  c.setSound((auto ? root.querySelector(".zt-config") : host)?.dataset.sound !== "off");
  c.setPane(paneOf(root));
  if (auto) {
    wrapMethod(host, c, undo);
  } else {
    const original = Array.from(host.childNodes);
    const text = host.textContent.trim();
    const view = c.add(host, { kind: "w", label: host.dataset.label || text, seconds, text, range: false });
    undo.push(() => {
      c.remove(view);
      delete host.dataset.ztId;
      host.replaceChildren(...original);
    });
  }
  c.render();
  return () => {
    for (const u of undo.reverse()) u();
    release(path, c);
  };
}

export default { mount };
