// :::openapi: the reference is plain HTML from Go (details, tables, code). This script adds a filter, Expand all and
// Collapse all, a Copy button on each path and example, and opens the operation named by the URL's fragment. It touches
// only its own block, sets text with textContent and never sends a request.

const BULK = new WeakSet(); // blocks being opened or closed all at once: their toggles do not rewrite the fragment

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

/** The text of an element, as a plain string. */
export function textOf(el) {
  return (el.textContent || "").replace(/\s+/g, " ").trim();
}

const rowsOf = (root) => Array.from(root.querySelectorAll("li.zo-op"));
const opRows = (root) => rowsOf(root).filter((r) => !r.classList.contains("zo-schemarow"));

/** Hides the operations that do not match every word of q (method, path or summary) and the tag groups left empty. Returns how many show. */
export function filterOps(root, q) {
  const words = q.toLowerCase().split(/\s+/).filter(Boolean);
  let n = 0;
  for (const row of opRows(root)) {
    const s = row.querySelector("summary");
    const hay = textOf(s || row).toLowerCase();
    const ok = words.every((w) => hay.includes(w));
    row.hidden = !ok;
    if (ok) n++;
  }
  for (const g of Array.from(root.querySelectorAll(".zo-tag"))) {
    g.hidden = !Array.from(g.querySelectorAll("li.zo-op")).some((r) => !r.hidden);
  }
  return n;
}

/** Opens every details element of a block; returns what was open before, for restoreOpen. */
export function openAll(root) {
  const was = [];
  for (const d of Array.from(root.querySelectorAll("details"))) {
    was.push([d, d.hasAttribute("open")]);
    d.open = true;
  }
  return was;
}

export function restoreOpen(was) {
  for (const [d, open] of was) d.open = open;
}

function setAll(root, open) {
  BULK.add(root);
  for (const d of Array.from(root.querySelectorAll("li.zo-op > details"))) d.open = open;
  setTimeout(() => BULK.delete(root), 0);
}

function copyButton(label, getText) {
  const b = h("button", { type: "button", class: "zen-btn zen-btn-quiet zo-copy", "aria-label": "Copy " + label, text: "Copy" });
  b.addEventListener("click", async (e) => {
    e.preventDefault();
    e.stopPropagation();
    try {
      await navigator.clipboard.writeText(getText());
      b.textContent = "Copied";
      setTimeout(() => (b.textContent = "Copy"), 1500);
    } catch {
      b.textContent = "Copy";
    }
  });
  return b;
}

/** Opens the operation (or schema) the fragment names, and every details around it. */
function openFragment(root) {
  const id = decodeURIComponent((location.hash || "").slice(1));
  if (!id) return;
  const el = Array.from(root.querySelectorAll("[id]")).find((e) => e.id === id);
  if (!el) return;
  BULK.add(root);
  for (let n = el; n && n !== root; n = n.parentElement) if (n.tagName === "DETAILS") n.open = true;
  const own = el.querySelector(":scope > details");
  if (own) own.open = true;
  setTimeout(() => BULK.delete(root), 0);
  if (typeof el.scrollIntoView === "function") el.scrollIntoView({ block: "start" });
}

function mountBlock(wrapper) {
  const root = wrapper.querySelector(".zo") || wrapper;
  const ref = root.querySelector(".zo-ref");
  if (!ref || root.querySelector(".zo-bar")) return;
  const ops = opRows(root);

  if (ops.length > 0) {
    const id = "zo-filter-" + Math.random().toString(36).slice(2, 8);
    const input = h("input", { type: "search", id, class: "zen-field zo-filter", placeholder: "Filter by path, method or summary", autocomplete: "off" });
    const label = h("label", { for: id, text: "Filter by path, method or summary" });
    const status = h("span", { class: "zen-block-status", role: "status", "aria-live": "polite" });
    const expand = h("button", { type: "button", class: "zen-btn zen-btn-quiet", text: "Expand all" });
    const collapse = h("button", { type: "button", class: "zen-btn zen-btn-quiet", text: "Collapse all" });
    const bar = h("div", { class: "zo-bar" }, label, input, expand, collapse, status);
    ref.insertBefore(bar, ref.firstChild);
    const apply = () => {
      const q = input.value.trim();
      const n = filterOps(root, q);
      status.textContent = q === "" ? "" : n === 0 ? "No operations match" : `${n} of ${ops.length} operations`;
    };
    input.addEventListener("input", apply);
    input.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && input.value !== "") {
        e.preventDefault();
        input.value = "";
        apply();
      }
    });
    expand.addEventListener("click", () => setAll(root, true));
    collapse.addEventListener("click", () => setAll(root, false));
  }

  for (const row of root.querySelectorAll(".zo-pathrow")) {
    const code = row.querySelector("code");
    if (code) row.append(copyButton("path", () => textOf(code)));
  }
  for (const ex of root.querySelectorAll(".zo-example")) {
    const head = ex.querySelector(".zo-exhead");
    const code = ex.querySelector("pre code");
    if (head && code) head.append(copyButton("example", () => code.textContent || ""));
  }

  root.addEventListener(
    "toggle",
    (e) => {
      const d = e.target;
      if (BULK.has(root) || !(d instanceof Element) || d.tagName !== "DETAILS" || !d.open) return;
      const li = d.parentElement;
      if (li && li.id && li.classList.contains("zo-op")) {
        try {
          history.replaceState(null, "", "#" + encodeURIComponent(li.id));
        } catch {
          /* a page without a history: no fragment */
        }
      }
    },
    true,
  );

  let was = null;
  window.addEventListener("beforeprint", () => { if (!was) was = openAll(root); });
  window.addEventListener("afterprint", () => { if (was) restoreOpen(was); was = null; });
  window.addEventListener("hashchange", () => openFragment(root));
  openFragment(root);
}

export default {
  async mount(wrapper) {
    mountBlock(wrapper);
  },
};
