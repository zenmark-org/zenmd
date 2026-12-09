// spec.js: the "spec" page layout's script. Two things the template cannot do: the Copy Prompt button, and the
// links from depends-on ids to their spec pages (a template has no way to check an id, so it prints text and
// this makes a link only of an id that is safe). Plain browser JavaScript; text is set with textContent only.
const ID_RE = /^[a-z0-9][a-z0-9._/-]*$/;
const COPY = "Copy Prompt";
const COPIED = "Copied";
const REFUSED = "Can't copy here";
const RESET_MS = 2000;

/** A path of safe characters: no "..", no empty segment, no trailing slash. */
const safePath = (id) => ID_RE.test(id) && !id.includes("..") && !id.includes("//") && !id.endsWith("/");

/** The folder the specs are in: the option, with the default when it is missing or not a safe relative path. */
function rootOf(attrs) {
  const r = String((attrs && attrs.root) || "").replace(/^\/+|\/+$/g, "");
  return r !== "" && safePath(r) ? r : "specs";
}

function linkDeps(host, root) {
  const doc = host.ownerDocument;
  for (const li of host.querySelectorAll(".zl-spec-dep")) {
    const id = li.textContent.trim();
    if (!safePath(id)) continue; // not an id of a spec: stays text
    const a = doc.createElement("a");
    a.setAttribute("data-zen-link", "internal");
    a.setAttribute("data-path", `${root}/${id}/spec.md`);
    a.setAttribute("href", "#");
    a.textContent = id;
    li.replaceChildren(a);
  }
}

const squash = (s) => s.replace(/\s+/g, " ").trim();

/** One list as lines: "- " or "1. " markers, a nested list indented by two spaces. */
function listLines(list, depth) {
  const lines = [];
  const pad = "  ".repeat(depth);
  let n = 0;
  for (const li of list.children) {
    if (li.tagName !== "LI") continue;
    n++;
    const mark = list.tagName === "OL" ? `${n}. ` : "- ";
    const own = [];
    const nested = [];
    for (const c of li.childNodes) {
      if (c.nodeType === 1 && (c.tagName === "UL" || c.tagName === "OL")) nested.push(c);
      else if (c.nodeType === 1 && c.tagName === "INPUT") own.push(c.checked ? "[x]" : "[ ]");
      else own.push(c.textContent);
    }
    lines.push(pad + mark + squash(own.join(" ")));
    for (const sub of nested) lines.push(...listLines(sub, depth + 1));
  }
  return lines;
}

/** The text blocks of a node, each a string; they are joined by blank lines. */
function blocks(el, out) {
  for (const n of el.childNodes) {
    if (n.nodeType === 3) {
      const s = squash(n.textContent);
      if (s) out.push(s);
      continue;
    }
    if (n.nodeType !== 1) continue;
    switch (n.tagName) {
      case "UL":
      case "OL":
        out.push(listLines(n, 0).join("\n"));
        break;
      case "PRE":
        out.push(n.textContent.replace(/\n+$/, ""));
        break;
      case "BLOCKQUOTE": // the quote marks go; what was quoted stays
      case "DIV":
      case "SECTION":
      case "ARTICLE":
        blocks(n, out);
        break;
      case "TABLE":
        for (const tr of n.querySelectorAll("tr")) {
          out.push(Array.from(tr.children, (c) => squash(c.textContent)).join(" | "));
        }
        break;
      case "HR":
      case "SCRIPT":
      case "STYLE":
        break;
      default: {
        const s = squash(n.textContent);
        if (s) out.push(s);
      }
    }
  }
}

/** The first h2 named exactly Prompt, or null. */
function promptHeading(host) {
  for (const h of host.querySelectorAll("h2")) if (h.textContent.trim() === "Prompt") return h;
  return null;
}

/** The plain text of the Prompt section: its heading to the next h2, or the end. */
function promptText(h2) {
  const parts = [squash(h2.textContent)];
  const tmp = h2.ownerDocument.createElement("div");
  for (let n = h2.nextElementSibling; n && n.tagName !== "H2"; n = n.nextElementSibling) tmp.appendChild(n.cloneNode(true));
  blocks(tmp, parts);
  return parts.join("\n\n").trim();
}

function addButton(host, ctx) {
  const head = host.querySelector(".zl-spec-head");
  const h2 = promptHeading(host);
  if (!head || !h2) return () => {};
  const doc = host.ownerDocument;
  const actions = doc.createElement("div");
  actions.className = "zl-spec-actions";
  const btn = doc.createElement("button");
  btn.type = "button";
  btn.className = "zen-btn zl-spec-copy";
  btn.textContent = COPY;
  const live = doc.createElement("span");
  live.className = "zl-spec-live";
  live.setAttribute("role", "status");
  live.setAttribute("aria-live", "polite");
  actions.append(btn, live);
  head.appendChild(actions);

  let timer = 0;
  const say = (label) => {
    btn.textContent = label;
    live.textContent = label;
    clearTimeout(timer);
    timer = setTimeout(() => {
      btn.textContent = COPY;
      live.textContent = "";
    }, RESET_MS);
  };
  btn.addEventListener("click", async () => {
    try {
      const section = promptHeading(host) || h2; // read only the page's own section, and only now
      const clip = doc.defaultView && doc.defaultView.navigator.clipboard;
      if (!clip || typeof clip.writeText !== "function") throw new Error("no clipboard");
      await clip.writeText(`Spec: ${ctx.page.path}\n\n${promptText(section)}`);
      say(COPIED);
    } catch {
      say(REFUSED);
    }
  });
  return () => {
    clearTimeout(timer);
    actions.remove();
  };
}

export default {
  mount(host, ctx) {
    if (ctx.kind !== "layout") return;
    linkDeps(host, rootOf(ctx.attrs));
    return addButton(host, ctx);
  },
};
