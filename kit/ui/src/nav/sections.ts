// The section being read (ui/heading-rail): the last heading whose top is above a line 25% down the reading area;
// above the first heading it is the first. Watching the scroll costs one update per animation frame, from tops that
// are measured once and again when the pane or its content resizes or changes.

/** The fraction of the reading area's height where the "being read" line sits. */
const LINE = 0.25;

/** The id of the last heading whose top (relative to the reading area's top) is at or above `line`; the first when none is; "" with no headings. */
export function currentSection(tops: { id: string; top: number }[], line: number): string {
  if (!tops.length) return "";
  let at = tops[0].id;
  for (const t of tops) if (t.top <= line) at = t.id;
  return at;
}

/**
 * Reports the current heading id of `ids` (told at once, then on each change) while `main` scrolls. Ids that are
 * not in `main` are skipped. Returns the stop function.
 */
export function trackSections(main: HTMLElement, ids: string[], onChange: (id: string) => void): () => void {
  let tops: { id: string; top: number }[] = [];
  let dirty = true;
  let frame = false;
  let stopped = false;
  let last = "";

  const measure = () => {
    const byId = new Map<string, HTMLElement>();
    for (const n of Array.from(main.querySelectorAll<HTMLElement>("[id]"))) if (!byId.has(n.id)) byId.set(n.id, n);
    const base = main.getBoundingClientRect().top - main.scrollTop;
    tops = [];
    for (const id of ids) {
      const n = byId.get(id);
      if (n) tops.push({ id, top: n.getBoundingClientRect().top - base });
    }
    dirty = false;
  };
  const report = () => {
    if (dirty) measure();
    const at = currentSection(tops.map((t) => ({ id: t.id, top: t.top - main.scrollTop })), main.clientHeight * LINE);
    if (at && at !== last) {
      last = at;
      onChange(at);
    }
  };
  const schedule = () => {
    if (frame || stopped) return;
    frame = true;
    requestAnimationFrame(() => {
      frame = false;
      if (!stopped) report();
    });
  };
  const invalidate = () => { dirty = true; schedule(); };

  main.addEventListener("scroll", schedule, { passive: true });
  const ro = typeof ResizeObserver === "function" ? new ResizeObserver(invalidate) : null;
  ro?.observe(main);
  for (const c of Array.from(main.children)) ro?.observe(c);
  const mo = typeof MutationObserver === "function" ? new MutationObserver(invalidate) : null;
  mo?.observe(main, { childList: true, subtree: true });
  report();

  return () => {
    stopped = true;
    main.removeEventListener("scroll", schedule);
    ro?.disconnect();
    mo?.disconnect();
  };
}
