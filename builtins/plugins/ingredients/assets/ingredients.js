// :::ingredients — the servings control and the "I have it" boxes over the list Go rendered — and
// :::shopping-list, the folder's list. Go marked each amount
// (<span class="zi-amount" data-amount="2" data-to="3" data-kind="metric" data-sep="comma">) and
// described each line (<div class="zi-data" data-lines="[{i, n, u, lo, hi, c, w}]">, engine/recipes Data).
// Kept in ctx.storage:
//   page-<hash>  {version: 1, page, servings}; Back writes null
//   have-<hash>  {version: 1, page, have: ["<block>:<line>"]}; Clear ticks writes null
//   list         {version: 1, recipes: [{page, title, lines: [{t, i, n, u, lo, hi, c, w, b}]}], dropped}
//   group        "item" | "recipe"
//   list-page    the last page that showed the list
// Everything is set with textContent; nothing is parsed as HTML.
const MAX = 999;
const EVENT = "zen:ingredients-servings";
const CHANGED = "zen:shopping-changed";
const MAX_LINES = 1000;
const FRACTIONS = [[0, ""], [1 / 8, "⅛"], [1 / 4, "¼"], [1 / 3, "⅓"], [1 / 2, "½"], [2 / 3, "⅔"], [3 / 4, "¾"], [1, ""]];

/** An amount as a cook writes it: decimals for metric units, the nearest common fraction for the rest. */
export function formatAmount(n, metric, comma) {
  if (metric) {
    const digits = n >= 100 ? 0 : n >= 10 ? 1 : 2;
    const text = String(Number(Math.max(n, 0.01).toFixed(digits)));
    return comma ? text.replace(".", ",") : text;
  }
  if (n >= 10) {
    const half = Math.round(n * 2) / 2;
    return `${Math.floor(half)}${half % 1 ? "½" : ""}`;
  }
  let whole = Math.floor(n);
  let best = FRACTIONS[0];
  for (const f of FRACTIONS) if (Math.abs(n - whole - f[0]) < Math.abs(n - whole - best[0])) best = f;
  if (best[0] === 1) whole += 1;
  if (whole === 0 && best[1] === "") return "⅛";
  return `${whole || ""}${best[1]}`;
}

const valid = (n) => Number.isInteger(n) && n >= 1 && n <= MAX;

/** A storage key for a page path: keys hold only letters, digits, . _ and -. The entry names its page too. */
function keyOf(path, prefix = "page") {
  let h = 0x811c9dc5;
  for (let i = 0; i < path.length; i++) h = Math.imul(h ^ path.charCodeAt(i), 0x01000193);
  return `${prefix}-${(h >>> 0).toString(36)}`;
}

function el(tag, cls, text) {
  const e = document.createElement(tag);
  e.className = cls;
  if (text) e.textContent = text;
  return e;
}

function button(text, label, quiet) {
  const b = el("button", `zi-control zen-btn${quiet ? " zen-btn-quiet" : ""}`, text);
  b.type = "button";
  if (label) b.setAttribute("aria-label", label);
  return b;
}

// ---- the shopping list: what it keeps and how like items add up (engine/recipes Merge) ----

const UNITS = {
  mg: ["mass", 0.001], g: ["mass", 1], kg: ["mass", 1000],
  ml: ["volume", 1], cl: ["volume", 10], dl: ["volume", 100], l: ["volume", 1000],
  tsp: ["spoon", 1], tbsp: ["spoon", 3], oz: ["pound", 1], lb: ["pound", 16],
  cup: ["cup", 1], pint: ["pint", 1], quart: ["quart", 1], "fl oz": ["fl oz", 1], "": ["count", 1],
};
const unitOf = (u) => (Object.hasOwn(UNITS, u) ? UNITS[u] : [u, 1]);
const str = (x) => (typeof x === "string" ? x : "");
const positive = (x) => (typeof x === "number" && Number.isFinite(x) && x > 0 ? x : 0);

/** A stored line, or null when it is not one. */
function cleanLine(l) {
  if (!l || typeof l.t !== "string") return null;
  return { t: l.t, i: str(l.i), n: str(l.n), u: str(l.u), lo: positive(l.lo), hi: positive(l.hi), c: l.c === true, w: l.w === true, b: l.b === true };
}

async function readList(ctx) {
  const v = await ctx.storage.get("list");
  const recipes = v?.version === 1 && Array.isArray(v.recipes) ? v.recipes : [];
  return {
    version: 1,
    recipes: recipes.filter((r) => r && typeof r.page === "string" && Array.isArray(r.lines))
      .map((r) => ({ page: r.page, title: str(r.title), lines: r.lines.map(cleanLine).filter(Boolean) })),
    dropped: Array.isArray(v?.dropped) ? v.dropped.map(str) : [],
  };
}

let groupNames = 0; // a radio group of its own for each list block

// Changes to the list run one after the other, so that none is lost.
let queue = Promise.resolve();
function changeList(ctx, change) {
  const run = queue.then(async () => {
    const list = await readList(ctx);
    change(list);
    // Without what merging noted on the lines.
    list.recipes = list.recipes.filter((r) => r.lines.length > 0).map((r) => ({ ...r, lines: r.lines.map(cleanLine) }));
    await ctx.storage.set("list", list);
    document.dispatchEvent(new CustomEvent(CHANGED));
    return list;
  });
  queue = run.then(() => {}, () => {});
  return run;
}

/** Puts a recipe's lines on the list in place of what it had, keeping at most MAX_LINES. */
function putRecipe(list, page, title, lines) {
  const before = list.recipes.find((r) => r.page === page);
  const bought = new Set(before?.lines.filter((l) => l.b).map((l) => l.t));
  list.recipes = list.recipes.filter((r) => r.page !== page);
  list.recipes.push({ page, title, lines: lines.slice(0, MAX_LINES).map((l) => ({ ...l, b: bought.has(l.t) })) });
  list.dropped = [];
  let total = list.recipes.reduce((n, r) => n + r.lines.length, 0);
  while (total > MAX_LINES) {
    const oldest = list.recipes.shift();
    total -= oldest.lines.length;
    list.dropped.push(oldest.title);
  }
}

function isPlural(name) {
  return name.toLowerCase().split(/\s+/).some((w) => {
    const x = w.replace(/[,;:.]+$/, "");
    return x.length > 2 && x.endsWith("s") && !x.endsWith("ss") && !x.endsWith("us");
  });
}

/** One line of the list for the stored lines of a group. */
function sum(g) {
  const first = g[0];
  const out = { text: first.t, from: [...new Set(g.map((l) => l.from))], bought: g.every((l) => l.b), lines: g };
  if (g.length === 1 || !first.lo) return out;
  let lo = 0, hi = 0, unit = first.u, same = true, ranged = false, comma = false;
  for (const l of g) {
    const size = unitOf(l.u)[1];
    lo += l.lo * size;
    hi += Math.max(l.lo, l.hi) * size;
    same = same && l.u === unit;
    ranged = ranged || l.hi > 0;
    comma = comma || l.c;
  }
  const whole = (n) => Math.abs(lo / n - Math.round(lo / n)) < 1e-6;
  if (!same) {
    const family = unitOf(unit)[0];
    if (family === "mass") unit = hi < 1 ? "mg" : "g";
    else if (family === "volume") unit = "ml";
    else if (family === "spoon") unit = whole(3) ? "tbsp" : "tsp";
    else if (family === "pound") unit = whole(16) ? "lb" : "oz";
  }
  const size = unitOf(unit)[1];
  lo /= size;
  hi /= size;
  if ((unit === "g" || unit === "ml") && lo >= 1000) {
    unit = unit === "g" ? "kg" : "l";
    lo /= 1000;
    hi /= 1000;
  }
  const family = unitOf(unit)[0];
  const metric = family === "mass" || family === "volume";
  const many = Math.max(lo, ranged ? hi : 0) > 1 + 1e-6;
  const name = (g.find((l) => isPlural(l.n) === many) ?? first).n;
  const word = many && (unit === "cup" || unit === "pint" || unit === "quart") ? `${unit}s` : unit;
  const amount = formatAmount(lo, metric, comma) + (ranged ? `–${formatAmount(hi, metric, comma)}` : "");
  out.text = [amount, word, name].filter(Boolean).join(" ");
  return out;
}

/** The lines of the recipes, added up by item and family of units, in the order the items appear. */
function mergeLines(recipes) {
  const groups = [];
  const at = new Map();
  for (const r of recipes) {
    for (const line of r.lines) {
      const l = Object.assign(line, { from: r.title, page: r.page });
      const key = `${l.i}|${l.lo ? unitOf(l.u)[0] : "-"}`;
      let g = l.w ? undefined : at.get(key);
      if (!g) {
        g = [];
        groups.push(g);
        if (!l.w) at.set(key, g);
      }
      g.push(l);
    }
  }
  return groups.map(sum);
}

// ---- a recipe: "I have it" and Add missing ----

/** The blocks of a page share its ticks and add their lines together: page path → {have, blocks}. */
const pages = new Map();

/** What a list item says, without the lists under it. */
function textOf(li) {
  const copy = li.cloneNode(true);
  for (const e of copy.querySelectorAll("ul, ol, .zi-have")) e.remove();
  return copy.textContent.replace(/\s+/g, " ").trim();
}

function mountHave(root, ctx, scale) {
  const list = root.querySelector(".zi-list");
  const items = Array.from(list?.querySelectorAll("li") ?? []);
  if (!items.length) return;
  const data = root.querySelector(".zi-data");
  let described = [];
  try {
    described = JSON.parse(data?.dataset.lines ?? "[]");
  } catch {
    console.warn("ingredients: could not read the lines");
  }
  if (!Array.isArray(described) || described.length !== items.length) described = [];
  const listPage = data?.dataset.list ?? "";

  const page = ctx.page.path;
  const key = keyOf(page, "have");
  const shared = pages.get(page) ?? { have: new Set(), blocks: new Set() };
  pages.set(page, shared);
  const index = Array.from(document.querySelectorAll('[data-zen-name="ingredients"]')).indexOf(root);

  const lines = items.map((li, i) => {
    const text = textOf(li);
    const label = el("label", "zi-have zen-choice");
    const box = document.createElement("input");
    box.type = "checkbox";
    box.setAttribute("aria-label", `I have it: ${text}`);
    label.append(box);
    (li.firstElementChild?.tagName === "P" ? li.firstElementChild : li).prepend(label);
    return { li, label, box, id: `${index}:${text}`, data: described[i] };
  });

  const actions = el("div", "zi-actions");
  const add = button("Add missing to shopping list", "", true);
  const open = button("Open list", "", true);
  const clear = button("Clear ticks", "", true);
  const dot = el("span", "zi-dot", "·");
  const said = el("span", "zi-sr");
  said.setAttribute("role", "status");
  const note = el("p", "zi-note");
  note.setAttribute("role", "alert");
  note.hidden = true;
  actions.append(add, dot, open, clear, said, note);
  list.after(actions);
  let dead = false;
  let other = ""; // a list page seen before, when the folder has none named shopping-list.md

  const idle = () => {
    add.textContent = "Add missing to shopping list";
    open.hidden = dot.hidden = true;
    said.textContent = "";
  };
  const draw = () => {
    for (const l of lines) {
      l.box.checked = shared.have.has(l.id);
      l.li.classList.toggle("zi-had", l.box.checked);
    }
    clear.hidden = shared.have.size === 0;
  };
  const block = { index, lines, draw, idle };
  shared.blocks.add(block);
  const fail = (err) => {
    note.textContent = `Could not save: ${err.message}`;
    note.hidden = false;
  };
  const changed = async () => {
    for (const b of shared.blocks) {
      b.draw();
      b.idle();
    }
    try {
      await ctx.storage.set(key, shared.have.size ? { version: 1, page, have: [...shared.have] } : null);
      note.hidden = true;
    } catch (err) {
      fail(err);
    }
  };
  for (const l of lines) {
    l.box.addEventListener("change", () => {
      if (l.box.checked) shared.have.add(l.id);
      else shared.have.delete(l.id);
      void changed();
    });
  }
  clear.addEventListener("click", () => {
    add.focus();
    shared.have.clear();
    void changed();
  });
  add.addEventListener("click", async () => {
    const missing = [];
    for (const b of [...shared.blocks].sort((x, y) => x.index - y.index)) {
      for (const l of b.lines) {
        if (shared.have.has(l.id)) continue;
        const t = textOf(l.li);
        const d = l.data ?? { i: t.toLowerCase(), n: t, w: true };
        const k = scale();
        missing.push({ t, i: str(d.i), n: str(d.n), u: str(d.u), lo: positive(d.lo) * k, hi: positive(d.hi) * k, c: d.c === true, w: d.w === true });
      }
    }
    try {
      await changeList(ctx, (v) => putRecipe(v, page, ctx.page.title, missing));
      note.hidden = true;
      add.textContent = `Added ${missing.length}`;
      said.textContent = `${missing.length} lines are on the shopping list`;
      open.hidden = dot.hidden = !(listPage || other);
    } catch (err) {
      fail(err);
    }
  });
  open.addEventListener("click", () => ctx.navigate(listPage || other));
  idle();
  draw();

  void (async () => {
    try {
      const v = await ctx.storage.get(key);
      const seen = await ctx.storage.get("list-page");
      if (dead) return;
      other = str(seen);
      if (v?.version === 1 && v.page === page && Array.isArray(v.have)) for (const id of v.have) if (typeof id === "string") shared.have.add(id);
      for (const b of shared.blocks) b.draw();
    } catch {
      console.warn("ingredients: could not read the ticks");
    }
  })();

  return () => {
    dead = true;
    shared.blocks.delete(block);
    if (!shared.blocks.size) pages.delete(page);
    for (const l of lines) {
      l.label.remove();
      l.li.classList.remove("zi-had");
    }
    actions.remove();
  };
}

// ---- :::shopping-list ----

async function mountList(root, ctx) {
  const box = root.querySelector(".zi-shop");
  if (!box || ctx.attrs.from === "page") return;
  const original = Array.from(box.childNodes);

  const head = el("div", "zen-block-head", "Shopping list");
  const status = el("span", "zen-block-status");
  status.setAttribute("aria-live", "polite");
  head.append(status);
  const body = el("div", "zen-block-body");
  const groups = el("div", "zs-group");
  groups.setAttribute("role", "radiogroup");
  groups.setAttribute("aria-label", "Group by");
  groups.append(el("span", "zs-group-name", "Group by"));
  const name = `zs-group-${++groupNames}`;
  const radios = [["item", "Item"], ["recipe", "Recipe"]].map(([value, text]) => {
    const label = el("label", "zen-choice");
    const input = document.createElement("input");
    input.type = "radio";
    input.name = name;
    input.value = value;
    label.append(input, el("span", "", text));
    groups.append(label);
    return input;
  });
  const shown = el("div", "zs-lines");
  const note = el("p", "zi-note");
  note.setAttribute("role", "alert");
  note.hidden = true;
  body.append(groups, shown, note);
  const bar = el("div", "zen-block-bar");
  const action = (text, quiet) => {
    const b = button(text, "", quiet);
    bar.append(b);
    return b;
  };
  const copy = action("Copy", true);
  const print = action("Print", true);
  const clearBought = action("Clear bought", true);
  const clearAll = action("Clear all", true);
  const ask = el("span", "zs-ask", "Clear the whole list?");
  bar.append(ask);
  const yes = action("Yes, clear", false);
  const no = action("Cancel", true);
  const said = el("span", "zs-said");
  said.setAttribute("role", "status");
  bar.append(said);
  box.classList.add("zen-block");
  box.replaceChildren(head, body, bar);

  let list = { version: 1, recipes: [], dropped: [] };
  let group = "item";
  let dead = false;
  let marked = [];

  const fail = (err) => {
    note.textContent = `Could not save: ${err.message}`;
    note.hidden = false;
  };
  const confirming = (on) => {
    ask.hidden = yes.hidden = no.hidden = !on;
    clearAll.hidden = on;
  };
  const change = async (fn) => {
    said.textContent = "";
    try {
      await changeList(ctx, fn);
      note.hidden = true;
    } catch (err) {
      fail(err);
    }
  };
  /** The lines shown: merged over every recipe, or each recipe's own. */
  const sections = () => (group === "recipe"
    ? list.recipes.map((r) => ({ title: r.title, rows: r.lines.map((l) => sum([Object.assign(l, { from: r.title, page: r.page })])) }))
    : [{ title: "", rows: mergeLines(list.recipes) }]);

  const row = (r, k) => {
    const li = el("li", `zs-line${r.bought ? " zs-bought" : ""}`);
    const label = el("label", "zen-choice");
    const input = document.createElement("input");
    input.type = "checkbox";
    input.checked = r.bought;
    input.dataset.k = `bought ${k}`;
    label.append(input, el("span", "zs-text", r.text));
    const remove = button("Remove", `Remove ${r.text}`, true);
    remove.classList.add("zs-remove");
    remove.dataset.k = `remove ${k}`;
    // The stored lines are read again for a change, so they are named by recipe and text.
    const ids = new Set(r.lines.map((l) => `${l.page}\n${l.t}`));
    const each = (v, fn) => {
      for (const x of v.recipes) x.lines = x.lines.filter((l) => !ids.has(`${x.page}\n${l.t}`) || fn(l));
    };
    input.addEventListener("change", () => void change((v) => each(v, (l) => { l.b = input.checked; return true; })));
    remove.addEventListener("click", () => void change((v) => each(v, () => false)));
    li.append(label);
    if (group === "item") li.append(el("small", "zs-from", r.from.join(", ")));
    li.append(remove);
    return li;
  };

  const draw = () => {
    const active = box.contains(document.activeElement) ? document.activeElement : null;
    const at = active?.dataset.k;
    const parts = [];
    let total = 0, bought = 0;
    for (const [n, s] of sections().entries()) {
      if (!s.rows.length) continue;
      if (s.title) parts.push(el("div", "zs-recipe", s.title));
      const ul = el("ul", "zs-list");
      ul.append(...s.rows.map((r, i) => row(r, `${n}.${i}`)));
      parts.push(ul);
      total += s.rows.length;
      bought += s.rows.filter((r) => r.bought).length;
    }
    if (!total) parts.push(el("p", "zs-empty", "Nothing on the list. Use Add missing to shopping list in a recipe."));
    if (list.dropped.length) parts.push(el("p", "zs-empty", `${list.dropped.join(", ")} was taken off: the list holds at most 1,000 lines.`));
    shown.replaceChildren(...parts);
    status.textContent = total ? `${total - bought} to buy` : "";
    for (const r of radios) r.checked = r.value === group;
    copy.disabled = print.disabled = total === bought;
    clearBought.disabled = bought === 0;
    clearAll.disabled = total === 0;
    if (!total) confirming(false);
    if (at) {
      const next = shown.querySelector(`[data-k="${at}"]`) ?? shown.querySelector("[data-k]") ?? radios.find((r) => r.checked);
      next.focus();
    }
  };

  const reload = async () => {
    try {
      const v = await readList(ctx);
      if (dead) return;
      list = v;
      draw();
    } catch (err) {
      note.textContent = `Could not read the list: ${err.message}`;
      note.hidden = false;
    }
  };

  for (const r of radios) {
    r.addEventListener("change", async () => {
      group = r.value;
      draw();
      try {
        await ctx.storage.set("group", group);
      } catch (err) {
        fail(err);
      }
    });
  }
  copy.addEventListener("click", async () => {
    const text = sections().flatMap((s) => s.rows).filter((r) => !r.bought).map((r) => r.text).join("\n");
    try {
      await navigator.clipboard.writeText(text);
      said.textContent = "Copied";
    } catch {
      said.textContent = "Could not copy";
    }
  });
  const unmark = () => {
    for (const e of marked) e.classList.remove("zs-noprint");
    marked = [];
  };
  // Print: everything beside the block, up to the body, is left off the paper.
  print.addEventListener("click", () => {
    unmark();
    for (let e = root; e && e !== document.body && e.parentElement; e = e.parentElement) {
      for (const sibling of e.parentElement.children) {
        if (sibling !== e) marked.push(sibling);
      }
    }
    for (const e of marked) e.classList.add("zs-noprint");
    // The app's web view has no window.print(); its menu prints the page, which is now the list.
    if (window._wails) said.textContent = "Choose File › Print Page (⌘P) to print the list.";
    else window.print();
  });
  window.addEventListener("afterprint", unmark);
  clearBought.addEventListener("click", () => void change((v) => {
    // In the merged view a line is bought when all its parts are.
    const gone = new Set((group === "recipe" ? v.recipes.flatMap((r) => r.lines).filter((l) => l.b) : mergeLines(v.recipes).filter((r) => r.bought).flatMap((r) => r.lines)));
    for (const r of v.recipes) r.lines = r.lines.filter((l) => !gone.has(l));
    v.dropped = [];
  }));
  clearAll.addEventListener("click", () => {
    confirming(true);
    no.focus();
  });
  no.addEventListener("click", () => {
    confirming(false);
    clearAll.focus();
  });
  yes.addEventListener("click", () => {
    confirming(false);
    radios.find((r) => r.checked)?.focus();
    void change((v) => {
      v.recipes = [];
      v.dropped = [];
    });
  });
  const onChanged = () => void reload();
  document.addEventListener(CHANGED, onChanged);
  confirming(false);

  try {
    const [g] = await Promise.all([ctx.storage.get("group"), ctx.storage.set("list-page", ctx.page.path)]);
    if (g === "recipe") group = g;
  } catch {
    console.warn("ingredients: could not read the list's settings");
  }
  await reload();

  return () => {
    dead = true;
    unmark();
    window.removeEventListener("afterprint", unmark);
    document.removeEventListener(CHANGED, onChanged);
    box.classList.remove("zen-block");
    box.replaceChildren(...original);
  };
}

// ---- mounting ----

async function mount(root, ctx) {
  if (ctx.name === "shopping-list") return mountList(root, ctx);
  let scale = () => 1;
  const stopHave = mountHave(root, ctx, () => scale());
  const stopServings = await mountServings(root, ctx, (fn) => { scale = fn; });
  return () => {
    stopServings?.();
    stopHave?.();
  };
}

async function mountServings(root, ctx, onScale) {
  const bar = root.querySelector(".zi-bar");
  const count = bar?.querySelector(".zi-count");
  const base = Number(count?.textContent);
  if (!valid(base)) return;
  const original = Array.from(bar.childNodes);
  const page = ctx.page.path;
  const key = keyOf(page);
  const amounts = Array.from(root.querySelectorAll(".zi-amount"), (e) => ({
    e, text: e.textContent, from: Number(e.dataset.amount), to: Number(e.dataset.to), metric: e.dataset.kind === "metric", comma: e.dataset.sep === "comma",
  })).filter((a) => a.from > 0);

  const fewer = button("−", "Fewer servings");
  const more = button("+", "More servings");
  const back = button(`Back to ${base}`, "", true);
  const note = el("p", "zi-note");
  note.setAttribute("role", "alert");
  note.hidden = true;
  count.setAttribute("aria-live", "polite");
  bar.replaceChildren(bar.querySelector(".zi-label"), fewer, count, more, back, note);

  let servings = base;
  onScale(() => servings / base);
  let touched = false; // a click before the stored value is read wins over it
  let dead = false;
  const show = (n) => {
    if (n !== servings) for (const b of pages.get(page)?.blocks ?? []) b.idle();
    servings = n;
    count.textContent = String(n);
    fewer.disabled = n <= 1;
    more.disabled = n >= MAX;
    back.hidden = n === base;
    for (const a of amounts) {
      const write = (x) => formatAmount((x * n) / base, a.metric, a.comma);
      a.e.textContent = n === base ? a.text : a.to > 0 ? `${write(a.from)}–${write(a.to)}` : write(a.from);
    }
  };
  const pick = async (n) => {
    touched = true;
    show(n);
    document.dispatchEvent(new CustomEvent(EVENT, { detail: { page, servings: n, from: root } }));
    try {
      await ctx.storage.set(key, n === base ? null : { version: 1, page, servings: n });
      note.hidden = true;
    } catch (err) {
      note.textContent = `Could not save: ${err.message}`;
      note.hidden = false;
    }
  };
  const onFewer = () => { if (servings > 1) void pick(servings - 1); };
  const onMore = () => { if (servings < MAX) void pick(servings + 1); };
  const onBack = () => { more.focus(); void pick(base); };
  const onOther = (e) => {
    if (e.detail?.from === root || e.detail?.page !== page || !valid(e.detail.servings)) return;
    touched = true;
    show(e.detail.servings);
  };
  fewer.addEventListener("click", onFewer);
  more.addEventListener("click", onMore);
  back.addEventListener("click", onBack);
  document.addEventListener(EVENT, onOther);
  show(base);

  try {
    const v = await ctx.storage.get(key);
    if (!dead && !touched && v && v.version === 1 && v.page === page && valid(v.servings)) show(v.servings);
  } catch (err) {
    console.warn("ingredients: could not read the stored servings");
  }

  return () => {
    dead = true;
    document.removeEventListener(EVENT, onOther);
    show(base);
    count.removeAttribute("aria-live");
    bar.replaceChildren(...original);
  };
}

export default { mount };
