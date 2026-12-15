// Cleans an SVG file before steps puts it into the page. It follows cleanSvg of ../../lini/assets/lini.js
// (the two copies are checked to agree on the shared rules by svgclean.test.ts); what differs is that a file
// is not compiled by us, so its <style> elements go (CSS in an inline SVG would style the whole page) and an
// <image> may keep a data:image href (the radio embeds a photo that way). With opts.keepStyle (the figure of the
// lini tool, which the caller puts in a shadow root) the <style> elements stay, with their @import and every
// url() that is not a #fragment removed.
export const MAX_ELEMENTS = 50000;

const DROP = new Set(["script", "foreignobject", "iframe", "object", "embed", "style"]);
const ANIMATE = new Set(["animate", "set", "animatetransform", "animatemotion"]);
const DATA_IMAGE = /^data:image\/(?:png|jpeg|gif|webp)[;,]/i;

const isLocalRef = (v) => typeof v === "string" && v.trim().startsWith("#");

/**
 * The CSS of a kept <style> without what could fetch: @import rules and url(), image-set() and src() that are not
 * a #fragment. A style with a backslash (a CSS escape could spell any of them) is dropped whole: returns null.
 */
export function cleanCss(css) {
  if (css.includes("\\")) return null;
  return css
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/@import\b[^;{}]*(;|(?=\}))/gi, "")
    .replace(/(?:-webkit-)?image-set\s*\((?:[^()"']|"[^"]*"|'[^']*')*\)/gi, "")
    .replace(/\burl\s*\(\s*(?:"([^"]*)"|'([^']*)'|([^)"']*))\s*\)/gi, (m, a, b, c) => ((a ?? b ?? c ?? "").trim().startsWith("#") ? m : ""))
    .replace(/@import\b[^;{}]*/gi, "")
    .replace(/\burl\s*\((?!\s*["']?#)[\s\S]*$/i, ""); // an unterminated url( runs to the end of the style
}

/**
 * Parses SVG text as XML and removes everything that could run or fetch: scripts, foreignObject, frames,
 * style elements, event attributes, and links that leave the file (an <image> may keep a data:image
 * png, jpeg, gif or webp). Returns the svg root; throws when the text is not SVG or has too many elements.
 */
export function cleanSvgText(text, doc = document, opts = { keepStyle: false }) {
  const keepStyle = !!(opts && opts.keepStyle);
  const Parser = (doc.defaultView && doc.defaultView.DOMParser) || globalThis.DOMParser;
  const parsed = new Parser().parseFromString(String(text), "image/svg+xml");
  const root = parsed.documentElement;
  if (!root || root.localName.toLowerCase() === "parsererror" || parsed.getElementsByTagName("parsererror").length > 0) {
    throw new Error("the file is not valid SVG");
  }
  if (root.localName !== "svg") throw new Error("the file is not an SVG");
  const all = [root, ...root.querySelectorAll("*")];
  if (all.length > MAX_ELEMENTS) throw new Error(`the file has more than ${MAX_ELEMENTS} elements`);
  for (const el of all) {
    if (el !== root && !root.contains(el)) continue; // already removed with a parent
    const name = el.localName.toLowerCase();
    if (el !== root && name === "style" && keepStyle) {
      const css = cleanCss(el.textContent || "");
      if (css === null) { el.remove(); continue; }
      el.textContent = css;
      continue;
    }
    if (el !== root && DROP.has(name)) { el.remove(); continue; }
    if (el !== root && ANIMATE.has(name)) {
      const target = (el.getAttribute("attributeName") || "").toLowerCase();
      if (target === "href" || target === "xlink:href" || target.endsWith(":href")) { el.remove(); continue; }
    }
    for (const a of [...el.attributes]) {
      const an = a.name.toLowerCase();
      if (an.startsWith("on")) el.removeAttribute(a.name);
      else if (an === "href" || an === "xlink:href" || a.localName === "href") {
        const keep = isLocalRef(a.value) || (name === "image" && DATA_IMAGE.test(a.value.trim()));
        if (!keep) el.removeAttribute(a.name);
      }
    }
    if (el !== root && name === "use" && ![...el.attributes].some((a) => a.localName === "href")) el.remove();
  }
  return root;
}
