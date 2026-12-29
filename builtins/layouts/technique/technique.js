// technique.js: the "technique" page layout's script. A common mistake that starts with bold words has them as
// its box's title. CSS cannot tell that from bold words in the middle of a sentence (:first-child skips text),
// so this marks them. Without the script the words are bold in their line. Only a class is added.
const TITLE = "zl-technique-title";

/** The first thing in node that is not white space or a comment. */
const first = (node) => Array.from(node.childNodes).find((n) => n.nodeType === 1 || (n.nodeType === 3 && n.textContent.trim() !== ""));

export default {
  mount(host, ctx) {
    if (ctx.kind !== "layout") return;
    const marked = [];
    for (const li of host.querySelectorAll(".zl-technique-mistakes > ul > li")) {
      let lead = first(li);
      if (lead?.nodeName === "P") lead = first(lead); // a list with blank lines between its items
      if (lead?.nodeName !== "STRONG") continue;
      lead.classList.add(TITLE);
      marked.push(lead);
    }
    return () => marked.forEach((e) => e.classList.remove(TITLE));
  },
};
