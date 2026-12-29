// "To check" of New from Photo or File… (ui/import-window): what the agent was unsure of and what the page lacks, each
// with a fix in place where there is one. A fixed or OK'd item only counts as checked. Saving is never blocked.
import type { ImportCheck } from "../api";
import { button, el } from "@zenmd/kit";

export type ChecksActions = {
  apply(check: ImportCheck, value: string): void;
  addSection(check: ImportCheck): void;
  show(check: ImportCheck): void;
  rename(check: ImportCheck): void;
};

export type Checks = {
  el: HTMLElement;
  list: HTMLElement;
  /** The checks of a new draft. */
  reset(checks: ImportCheck[]): void;
  /** The checks of the edited text: what is gone is checked. */
  update(checks: ImportCheck[]): void;
  /** Marks one as checked. */
  done(check: ImportCheck): void;
  open(): number;
};

const key = (c: ImportCheck) => `${c.kind}\n${c.text}`;

export function createChecks(id: number, actions: ChecksActions): Checks {
  const root = el("div", "zen-import-checks");
  const head = el("h3", "zen-panel-heading zen-import-checkhead");
  head.id = `zen-import-check-${id}`;
  head.setAttribute("aria-live", "polite");
  const list = el("ul", "zen-import-check");
  list.tabIndex = 0;
  list.setAttribute("aria-labelledby", head.id);
  const count = el("p", "zen-newpage-hint zen-import-checked");
  root.append(head, list, count);

  type Item = { check: ImportCheck; li: HTMLElement; done: boolean; gone: boolean };
  let items = new Map<string, Item>();

  function make(check: ImportCheck): Item {
    const li = el("li", "zen-problem");
    li.dataset.severity = "warning";
    const fixes = el("span", "zen-import-fixes");
    const item: Item = { check, li, done: false, gone: false };
    const act = (label: string, run: () => void, quiet = false) => {
      const b = button(label, run, { className: quiet ? "zen-btn zen-btn-quiet" : "zen-btn" });
      fixes.append(b);
      return b;
    };
    const ok = () => act("OK", () => { item.done = true; draw(); list.focus(); }, true);
    if (check.kind === "field") {
      const input = el("input", "zen-field");
      input.type = "text";
      input.value = check.value;
      input.setAttribute("aria-label", check.field);
      input.autocomplete = "off";
      fixes.append(input);
      const apply = act("Apply", () => { if (input.value.trim()) actions.apply(check, input.value.trim()); });
      input.addEventListener("keydown", (e) => {
        if (e.key === "Enter" && !e.metaKey) apply.click();
      });
    } else if (check.kind === "section") {
      act("Add section", () => actions.addSection(check));
    } else {
      if (check.kind === "unsure" && check.quote) act("Show", () => actions.show(check));
      if (check.kind === "name") act("Rename", () => actions.rename(check));
      ok();
    }
    li.append(el("span", "zen-problem-dot"), el("span", "zen-import-checktext", check.text), fixes);
    return item;
  }

  function draw(): void {
    const all = Array.from(items.values());
    const open = all.filter((i) => !i.done && !i.gone);
    for (const i of all) if (!open.includes(i)) i.li.remove();
    open.forEach((i, at) => {
      if (list.children[at] !== i.li) list.insertBefore(i.li, list.children[at] ?? null);
    });
    head.textContent = open.length > 0 ? `${open.length} to check` : "Nothing to check";
    list.hidden = open.length === 0;
    const checked = all.length - open.length;
    count.textContent = `${checked} checked`;
    count.hidden = checked === 0;
  }

  return {
    el: root,
    list,
    open: () => Array.from(items.values()).filter((i) => !i.done && !i.gone).length,
    reset(checks) {
      list.replaceChildren();
      items = new Map(checks.map((c) => [key(c), make(c)]));
      draw();
    },
    update(checks) {
      const now = new Set(checks.map(key));
      items.forEach((i, k) => { i.gone = !now.has(k); });
      for (const c of checks) if (!items.has(key(c))) items.set(key(c), make(c));
      draw();
    },
    done(check) {
      const item = items.get(key(check));
      if (item) item.done = true;
      draw();
    },
  };
}
