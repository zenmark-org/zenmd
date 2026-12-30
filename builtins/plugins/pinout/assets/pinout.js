// :::pinout — Go draws the module and its pins as an SVG, then the same pins as a table; data-i pairs a pin
// with its row. This script marks the drawing for the figure view (plugins/diagrams), lights a pin and its row
// together on hover and focus, and puts the pins in Tab order: Enter on a pin moves focus to its row. The
// listeners are on the pins themselves, so they keep working while the figure view has moved the svg away.

/** Wires one block; returns the clean-up. */
function mount(el) {
  const holder = el.querySelector(".zen-pinout-drawing");
  if (!holder) return undefined;
  const pins = Array.from(holder.querySelectorAll("g[data-i]"));
  const rows = new Map(Array.from(el.querySelectorAll("tbody tr[data-i]"), (r) => [r.getAttribute("data-i"), r]));
  const offs = [];
  const on = (target, type, fn) => {
    target.addEventListener(type, fn);
    offs.push(() => target.removeEventListener(type, fn));
  };
  const set = (target, name, value) => {
    target.setAttribute(name, value);
    offs.push(() => target.removeAttribute(name));
  };

  set(holder, "data-zen-zoomable", "");
  for (const pin of pins) {
    const row = rows.get(pin.getAttribute("data-i"));
    const pair = row ? [pin, row] : [pin];
    const hover = new Set();
    const focus = new Set();
    const paint = () => {
      for (const t of pair) t.toggleAttribute("data-lit", hover.size + focus.size > 0);
    };
    for (const t of pair) {
      on(t, "pointerenter", () => { hover.add(t); paint(); });
      on(t, "pointerleave", () => { hover.delete(t); paint(); });
      on(t, "focus", () => { focus.add(t); paint(); });
      on(t, "blur", () => { focus.delete(t); paint(); });
    }
    offs.push(() => { for (const t of pair) t.removeAttribute("data-lit"); });
    set(pin, "tabindex", "0");
    if (!row) continue;
    set(pin, "role", "button");
    set(row, "tabindex", "-1");
    on(pin, "keydown", (e) => {
      if (e.key !== "Enter" || e.metaKey || e.ctrlKey || e.altKey) return;
      if (pin.closest(".zen-zoom")) return; // in the view over the window the table is behind it
      e.preventDefault();
      row.focus();
    });
  }
  return () => { for (const off of offs.splice(0)) off(); };
}

export default { mount };
