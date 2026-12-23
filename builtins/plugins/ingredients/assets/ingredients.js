// :::ingredients — the servings control over the list Go rendered. Go marked each amount:
// <span class="zi-amount" data-amount="2" data-to="3" data-kind="metric" data-sep="comma">.
// The choice is kept in ctx.storage under "page-<hash>": {version: 1, page, servings}; Back writes null.
// Everything is set with textContent; nothing is parsed as HTML.
const MAX = 999;
const EVENT = "zen:ingredients-servings";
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
function keyOf(path) {
  let h = 0x811c9dc5;
  for (let i = 0; i < path.length; i++) h = Math.imul(h ^ path.charCodeAt(i), 0x01000193);
  return `page-${(h >>> 0).toString(36)}`;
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

async function mount(root, ctx) {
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
  let touched = false; // a click before the stored value is read wins over it
  let dead = false;
  const show = (n) => {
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
