// :::bom — the Table | Cards switch over the two views Go rendered. The choice is kept per page in
// ctx.storage under "view-<hash of the path>". Everything is set with textContent.
const VIEWS = [["table", "Table"], ["cards", "Cards"]];

let groups = 0; // a radio group of its own for each block

/** A storage key for a page path: keys hold only letters, digits, . _ and -. */
function keyOf(path) {
  let h = 0x811c9dc5;
  for (const c of path) h = Math.imul(h ^ c.codePointAt(0), 0x01000193) >>> 0;
  return `view-${h.toString(16)}`;
}

function el(tag, className, text) {
  const e = document.createElement(tag);
  if (className) e.className = className;
  if (text) e.textContent = text;
  return e;
}

async function mount(root, ctx) {
  const zb = root.querySelector(".zb.zb-switchable");
  if (!zb) return;
  const original = zb.classList.contains("zb-view-cards") ? "cards" : "table";
  const show = (view) => {
    for (const [v] of VIEWS) zb.classList.toggle(`zb-view-${v}`, v === view);
  };

  const bar = el("div", "zen-block zb-bar");
  const head = bar.appendChild(el("div", "zen-block-head"));
  head.append(el("span", "", "Parts"));
  const choices = head.appendChild(el("span", "zb-switch"));
  choices.setAttribute("role", "radiogroup");
  choices.setAttribute("aria-label", "View of the parts");
  const name = `zb-view-${++groups}`;
  const radios = VIEWS.map(([value, text]) => {
    const label = choices.appendChild(el("label", "zen-choice"));
    const input = label.appendChild(el("input"));
    Object.assign(input, { type: "radio", name, value, checked: value === original });
    label.append(el("span", "", text));
    return input;
  });
  zb.prepend(bar);

  const key = keyOf(ctx.page.path);
  let chosen = false;
  choices.addEventListener("change", (e) => {
    chosen = true;
    show(e.target.value);
    ctx.storage.set(key, e.target.value).catch(() => console.warn("bom: could not keep the view"));
  });
  const cleanUp = () => {
    bar.remove();
    show(original);
  };

  let kept = null;
  try {
    kept = await ctx.storage.get(key);
  } catch {
    console.warn("bom: could not read the view");
  }
  // A choice made while the store answered wins.
  const radio = radios.find((r) => r.value === kept);
  if (radio && !chosen) {
    radio.checked = true;
    show(radio.value);
  }
  return cleanUp;
}

export default { mount };
