// :::menu-planner — the filter and the ticks over the cards Go rendered, the menu beside them, and
// Save or Copy as markdown. Kept in ctx.storage:
//   pick-<hash>  {version: 1, page, week, servings, title, picks: [{path, title, course, day, meal}]};
//                Clear writes null
// Everything is set with textContent; nothing is parsed as HTML. The page text is the one
// engine/recipes writes (Menu.Markdown); ../testdata/menu.json holds the two together.
import addToMenu from "./addtomenu.js"; // :::add-to-menu, the other block of this plugin

const COURSES = ["Breakfast", "Starter", "Soup", "Main", "Side", "Dessert", "Drink", "Snack"];
const DAYS = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];
const MEALS = ["Breakfast", "Lunch", "Dinner"];
const MENU_DIR = "menus";
const MAX_PICKS = 100;
const MAX_TITLE = 200;

let groups = 0; // a radio group of its own for each planner

/** A storage key for a page path: keys hold only letters, digits, . _ and -. The entry names its page too. */
function keyOf(path) {
  let h = 0x811c9dc5;
  for (let i = 0; i < path.length; i++) h = Math.imul(h ^ path.charCodeAt(i), 0x01000193);
  return `pick-${(h >>> 0).toString(36)}`;
}

function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text) e.textContent = text;
  return e;
}

function button(text, kind, label) {
  const b = el("button", `zen-btn${kind ? ` zen-btn-${kind}` : ""}`, text);
  b.type = "button";
  if (label) b.setAttribute("aria-label", label);
  return b;
}

function input(type, label, cls = "zen-field") {
  const e = el("input", cls);
  e.type = type;
  if (label) e.setAttribute("aria-label", label);
  return e;
}

function select(options, value, label, key) {
  const s = el("select", "zen-field");
  s.setAttribute("aria-label", label);
  s.dataset.k = key;
  for (const o of options) {
    const e = el("option", "", o);
    e.value = o;
    s.append(e);
  }
  s.value = value;
  return s;
}

const servingsOf = (v) => {
  const n = Number(v);
  return Number.isInteger(n) && n >= 1 && n <= 999 ? n : 0;
};

// ---- the page text (engine/recipes Menu.Markdown) ----

const plain = (s) => s.replace(/[\s\u0085]+/g, " ").replace(/\p{Cc}/gu, "").trim();
const escapeText = (s) => plain(s).replace(/[\\`*_[\]<>&#~{}$]/g, "\\$&");
const segment = (s) => encodeURIComponent(s).replace(/[!'()*]/g, (c) => `%${c.charCodeAt(0).toString(16).toUpperCase()}`);
// From MENU_DIR, one folder below the root.
const linkTo = (path) => (path.startsWith(`${MENU_DIR}/`) ? path.slice(MENU_DIR.length + 1).split("/") : ["..", ...path.split("/")]).map(segment).join("/");

function today() {
  const d = new Date();
  const two = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`;
}

function markdown({ title, servings, week, picks }) {
  const date = today();
  const line = (course, p) => `- **${course}:** [${escapeText(p.title)}](${linkTo(p.path)})\n`;
  let out = `---\n${servings ? `servings: ${servings}\n` : ""}date: ${date}\n---\n# ${escapeText(plain(title) || `Menu for ${date}`)}\n\n## Courses\n\n`;
  if (!week) {
    out += `${picks.map((p) => line(p.course, p)).join("")}\n`;
  } else {
    for (const day of DAYS) {
      const lines = MEALS.flatMap((meal) => picks.filter((p) => p.day === day && p.meal === meal).map((p) => line(meal, p)));
      if (lines.length) out += `### ${day}\n\n${lines.join("")}\n`;
    }
  }
  return `${out}## Shopping list\n\n:::shopping-list{from=page}\n:::\n\n## Ahead of time\n\n- [ ] What to buy or cook the day before\n`;
}

// ---- mounting ----

async function mount(root, ctx) {
  if (root.querySelector(".zm-add")) return addToMenu.mount(root, ctx);
  const planner = root.querySelector(".zm-planner");
  const picker = planner?.querySelector(".zm-picker");
  if (!picker) return;
  const usual = servingsOf(planner.dataset.servings);
  let readonly = planner.dataset.readonly === "true";
  const page = ctx.page.path;
  const key = keyOf(page);
  const added = []; // what the clean-up takes away

  // The cards, each with its tick.
  const cards = new Map();
  for (const card of picker.querySelectorAll(".zm-card")) {
    const { path = "", title = "", course = "", search = "" } = card.dataset;
    const label = el("label", "zen-choice zm-tick");
    const box = input("checkbox", `Add to menu: ${title}`, "zm-box");
    const content = Array.from(card.childNodes);
    label.append(box, ...content);
    card.append(label);
    cards.set(path, { card, label, box, content, path, title, course, search });
  }

  // The filter.
  const filter = input("search", "Filter recipes");
  filter.placeholder = "Filter by title, tag or diet";
  const none = el("p", "zm-empty", "No recipes match.");
  none.setAttribute("role", "status");
  none.hidden = true;
  if (cards.size) {
    picker.prepend(filter, none);
    added.push(filter, none);
  }
  filter.addEventListener("input", () => {
    const words = filter.value.toLowerCase().split(/\s+/).filter(Boolean);
    let shown = 0;
    for (const c of cards.values()) {
      c.card.hidden = !words.every((w) => c.search.includes(w));
      if (!c.card.hidden) shown++;
    }
    for (const g of picker.querySelectorAll(".zm-group")) g.hidden = !g.querySelector(".zm-card:not([hidden])");
    none.hidden = shown > 0;
  });

  // The menu.
  const menu = el("div", "zen-block zm-menu");
  const head = el("div", "zen-block-head", "Menu");
  const status = el("span", "zen-block-status");
  status.setAttribute("aria-live", "polite");
  head.append(status);
  const body = el("div", "zen-block-body");
  const kinds = el("div", "zm-kinds");
  kinds.setAttribute("role", "radiogroup");
  kinds.setAttribute("aria-label", "Menu of");
  const group = `zm-kind-${++groups}`;
  const radios = [["meal", "Meal"], ["week", "Week"]].map(([value, text]) => {
    const label = el("label", "zen-choice");
    const radio = input("radio", "", "");
    radio.name = group;
    radio.value = value;
    label.append(radio, el("span", "", text));
    kinds.append(label);
    return radio;
  });
  const field = (text, control) => {
    const label = el("label", "zm-field");
    label.append(el("span", "", text), control);
    return label;
  };
  const servings = input("number", "Servings");
  servings.min = "1";
  servings.max = "999";
  const title = input("text", "Title");
  title.maxLength = MAX_TITLE;
  title.placeholder = `Menu for ${today()}`;
  const list = el("ol", "zm-picks");
  const empty = el("p", "zm-empty", "Tick recipes to start a menu.");
  const gone = el("p", "zm-gone");
  gone.setAttribute("role", "status");
  gone.hidden = true;
  const note = el("p", "zm-note");
  note.setAttribute("role", "alert");
  note.hidden = true;
  body.append(kinds, gone, empty, list, field("Servings", servings), field("Title", title), note);
  const bar = el("div", "zen-block-bar");
  const save = button("Save as menu page", "primary");
  const copy = button("Copy as markdown", "quiet");
  const clear = button("Clear", "quiet");
  const said = el("span", "zm-said");
  said.setAttribute("role", "status");
  bar.append(save, copy, clear, said);
  menu.append(head, body, bar);
  picker.parentElement.append(menu); // beside the picker, or below it
  added.push(menu);

  let state = { week: false, servings: 0, title: "", picks: [] };
  let dead = false;
  let saving = false;
  let touched = false; // a change made before the stored pick is read wins over it

  const problem = (text) => {
    note.textContent = text;
    note.hidden = !text;
  };
  const keep = async (value) => {
    try {
      await ctx.storage.set(key, value);
    } catch (err) {
      problem(`Could not keep the menu: ${err.message}`);
    }
  };
  const changed = () => {
    touched = true;
    said.replaceChildren();
    problem("");
    void keep({ version: 1, page, ...state });
  };
  const lost = (titles) => {
    if (!titles.length) return;
    gone.textContent = `${titles.join(", ")} ${titles.length === 1 ? "is" : "are"} no longer in the folder and ${titles.length === 1 ? "was" : "were"} taken off.`;
    gone.hidden = false;
  };

  const freeDay = (meal) => DAYS.find((d) => !state.picks.some((p) => p.day === d && p.meal === meal)) ?? DAYS[0];
  const newPick = (c) => {
    const course = COURSES.includes(c.course) ? c.course : "Main";
    const meal = course === "Breakfast" ? "Breakfast" : "Dinner";
    return { path: c.path, title: c.title, course, day: freeDay(meal), meal };
  };
  const take = (path) => {
    state.picks = state.picks.filter((p) => p.path !== path);
    changed();
    draw();
  };

  const row = (p, i) => {
    const li = el("li", "zm-pick");
    li.append(el("span", "zm-pick-title", p.title));
    const controls = el("div", "zm-controls");
    const choose = (name, options, label) => {
      const s = select(options, p[name], `${label} of ${p.title}`, `${name} ${p.path}`);
      s.addEventListener("change", () => {
        p[name] = s.value;
        changed();
      });
      controls.append(s);
    };
    if (state.week) {
      choose("day", DAYS, "Day");
      choose("meal", MEALS, "Meal");
    } else {
      choose("course", COURSES, "Course");
    }
    const act = (text, label, k, disabled, fn) => {
      const b = button(text, "quiet", `${label} ${p.title}`);
      b.dataset.k = `${k} ${p.path}`;
      b.disabled = disabled;
      b.addEventListener("click", fn);
      controls.append(b);
    };
    const move = (by) => () => {
      state.picks.splice(i + by, 0, ...state.picks.splice(i, 1));
      changed();
      draw();
    };
    act("↑", "Move up", "up", i === 0, move(-1));
    act("↓", "Move down", "down", i === state.picks.length - 1, move(1));
    act("Remove", "Remove", "remove", false, () => take(p.path));
    li.append(controls);
    return li;
  };

  const draw = () => {
    const at = menu.contains(document.activeElement) ? document.activeElement.dataset.k : undefined;
    list.replaceChildren(...state.picks.map(row));
    const n = state.picks.length;
    status.textContent = n ? `${n} ${n === 1 ? "recipe" : "recipes"}` : "";
    empty.hidden = n > 0;
    for (const r of radios) r.checked = (r.value === "week") === state.week;
    const picked = new Set(state.picks.map((p) => p.path));
    for (const c of cards.values()) c.box.checked = picked.has(c.path);
    servings.value = String(state.servings || usual || "");
    title.value = state.title;
    save.hidden = readonly;
    save.disabled = saving || !n;
    copy.disabled = !n;
    clear.disabled = !n && !state.title && !state.servings;
    if (at) {
      const same = Array.from(list.querySelectorAll("[data-k]")).find((e) => e.dataset.k === at && !e.disabled);
      (same ?? list.querySelector("[data-k]:not(:disabled)") ?? radios.find((r) => r.checked)).focus();
    }
  };

  for (const c of cards.values()) {
    c.box.addEventListener("change", () => {
      if (!c.box.checked) return take(c.path);
      if (state.picks.length >= MAX_PICKS) {
        c.box.checked = false;
        problem(`A menu holds at most ${MAX_PICKS} recipes.`);
        return;
      }
      state.picks.push(newPick(c));
      changed();
      draw();
    });
  }
  for (const r of radios) {
    r.addEventListener("change", () => {
      state.week = r.value === "week";
      changed();
      draw();
    });
  }
  const what = () => ({ ...state, title: title.value, servings: servingsOf(servings.value) || usual });
  servings.addEventListener("change", () => {
    const n = servingsOf(servings.value);
    state.servings = n === usual ? 0 : n;
    changed();
    draw();
  });
  title.addEventListener("input", () => {
    state.title = title.value;
    changed();
    clear.disabled = false;
  });
  clear.addEventListener("click", () => {
    state = { week: false, servings: 0, title: "", picks: [] };
    touched = true;
    said.replaceChildren();
    problem("");
    gone.hidden = true;
    void keep(null);
    draw();
    radios[0].focus();
  });
  copy.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(markdown(what()));
      said.textContent = "Copied";
    } catch {
      said.textContent = "Could not copy";
    }
  });
  save.addEventListener("click", async () => {
    if (saving) return;
    saving = true;
    save.disabled = true;
    said.textContent = "Saving…";
    problem("");
    const m = what();
    try {
      const answer = await ctx.invoke({
        op: "save", title: m.title, servings: m.servings, week: m.week,
        picks: m.picks.map((p) => ({ path: p.path, course: m.week ? `${p.day} ${p.meal}` : p.course })),
      });
      if (dead) return;
      said.replaceChildren();
      if (Array.isArray(answer?.gone)) {
        lost(state.picks.filter((p) => answer.gone.includes(p.path)).map((p) => p.title));
        state.picks = state.picks.filter((p) => !answer.gone.includes(p.path));
        void keep({ version: 1, page, ...state });
      } else if (typeof answer?.path === "string") {
        const link = el("a", "", answer.path);
        link.href = "#";
        link.dataset.zenLink = "internal";
        link.dataset.path = answer.path;
        said.append("Saved as ", link);
        ctx.navigate(answer.path);
      }
    } catch (err) {
      if (dead) return;
      said.replaceChildren();
      // A website has no app behind it: copy the page instead.
      if (err.message === "runs in the zen app only") readonly = true;
      else problem(`Could not save: ${err.message}`);
    } finally {
      saving = false;
      if (!dead) draw();
    }
  });

  draw();

  try {
    const v = await ctx.storage.get(key);
    if (!dead && !touched && v?.version === 1 && v.page === page && Array.isArray(v.picks)) {
      state = { week: v.week === true, servings: servingsOf(v.servings), title: typeof v.title === "string" ? v.title.slice(0, MAX_TITLE) : "", picks: [] };
      const missing = [];
      for (const p of v.picks.slice(0, MAX_PICKS)) {
        if (typeof p?.path !== "string" || state.picks.some((x) => x.path === p.path)) continue;
        const c = cards.get(p.path);
        if (!c) {
          missing.push(typeof p.title === "string" ? p.title : p.path);
          continue;
        }
        const d = newPick(c);
        state.picks.push({
          ...d,
          course: COURSES.includes(p.course) ? p.course : d.course,
          day: DAYS.includes(p.day) ? p.day : d.day,
          meal: MEALS.includes(p.meal) ? p.meal : d.meal,
        });
      }
      if (missing.length) {
        lost(missing);
        void keep({ version: 1, page, ...state });
      }
      draw();
    }
  } catch {
    console.warn("menu-planner: could not read the kept menu");
  }

  return () => {
    dead = true;
    for (const c of cards.values()) {
      c.label.remove();
      c.card.append(...c.content);
      c.card.hidden = false;
    }
    for (const g of picker.querySelectorAll(".zm-group")) g.hidden = false;
    for (const e of added) e.remove();
  };
}

export default { mount };
