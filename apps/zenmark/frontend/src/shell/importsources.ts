// The left column of New from Photo or File… (ui/import-window): every chosen file as a card with a thumbnail, its
// name and its role. Cards are kept and updated in place, so that a choice does not lose the keyboard's place.
import type { ImportSource } from "../api";
import { button, el } from "@zenmd/kit";

export type SourcesActions = {
  onRole(id: number, value: string): void;
  onRemove(id: number): void;
  onAdd(): void;
  onZoom(img: HTMLImageElement): void;
};

/** A source's role as the value of its choice: "recipe", "dish", "step3" or "none". */
export const roleValue = (s: { role: string; step: number }) => (s.role === "" ? "none" : s.role === "step" ? `step${s.step}` : s.role);
export const roleOf = (value: string) =>
  value.startsWith("step") ? { role: "step", step: Number(value.slice(4)) } : { role: value === "none" ? "" : value, step: 0 };

export type Sources = {
  el: HTMLElement;
  /** steps is how many the choices offer. */
  draw(files: ImportSource[], steps: number, locked: boolean): void;
  /** Where the pictures cut out of the file id are listed. */
  cuts(id: number): HTMLElement | undefined;
  say(note: string): void;
};

/** Replaces the options only when they differ. */
export function setOptions(pick: HTMLSelectElement, list: { value: string; label: string; disabled?: boolean }[], value: string): void {
  const key = list.map((o) => `${o.value}:${o.label}:${o.disabled ? 1 : 0}`).join("|");
  if (pick.dataset.options !== key) {
    pick.dataset.options = key;
    pick.replaceChildren(...list.map((o) => {
      const option = el("option", "", o.label);
      option.value = o.value;
      option.disabled = o.disabled === true;
      return option;
    }));
  }
  pick.value = value;
}

export function createSources(actions: SourcesActions): Sources {
  const root = el("div", "zen-import-sources");
  const head = el("h3", "zen-panel-heading", "Sources");
  const list = el("ul", "zen-import-list");
  list.setAttribute("aria-label", "Sources");
  const add = button("Add files…", () => actions.onAdd(), { className: "zen-btn zen-import-add" });
  const hint = el("p", "zen-newpage-hint", "Or drop them here. Only Recipe sources are sent to the agent.");
  const note = el("p", "zen-newpage-hint zen-import-note");
  note.setAttribute("aria-live", "polite");
  note.hidden = true;
  root.append(head, list, add, hint, note);

  type Card = { li: HTMLElement; pick: HTMLSelectElement; cuts: HTMLElement; remove: HTMLButtonElement };
  const cards = new Map<number, Card>();

  function make(s: ImportSource): Card {
    const li = el("li", "zen-import-source-card");
    li.dataset.id = String(s.id);
    let thumb: HTMLElement;
    if (s.kind === "text") {
      thumb = el("pre", "zen-import-preview", s.preview);
    } else {
      const img = el("img");
      img.src = s.photo;
      img.alt = s.name;
      img.dataset.zenNozoom = "";
      thumb = button(`Open ${s.name} large`, () => actions.onZoom(img), { className: "zen-import-thumb", text: "" });
      thumb.append(img);
    }
    const name = el("span", "zen-import-name", s.name);
    name.title = s.name;
    const remove = button(`Remove ${s.name}`, () => actions.onRemove(s.id), { className: "zen-btn zen-btn-quiet zen-import-remove", text: "×" });
    const row = el("div", "zen-import-namerow");
    row.append(name, remove);
    const pick = el("select", "zen-field zen-import-role");
    pick.setAttribute("aria-label", `Role of ${s.name}`);
    pick.addEventListener("change", () => actions.onRole(s.id, pick.value));
    const cuts = el("ul", "zen-import-pictures");
    cuts.setAttribute("aria-label", `Pictures in ${s.name}`);
    li.append(thumb, row, pick, cuts);
    return { li, pick, cuts, remove };
  }

  return {
    el: root,
    cuts: (id) => cards.get(id)?.cuts,
    say(text) {
      note.textContent = text;
      note.hidden = text === "";
    },
    draw(files, steps, locked) {
      const hasText = files.some((f) => f.kind === "text");
      for (const [id, card] of Array.from(cards)) {
        if (files.some((f) => f.id === id)) continue;
        card.li.remove();
        cards.delete(id);
      }
      files.forEach((s, i) => {
        let card = cards.get(s.id);
        if (!card) cards.set(s.id, (card = make(s)));
        if (list.children[i] !== card.li) list.insertBefore(card.li, list.children[i] ?? null);
        const count = Math.max(steps, s.role === "step" ? s.step : 0);
        setOptions(card.pick, s.kind === "text" ? [{ value: "recipe", label: "Recipe" }] : [
          { value: "recipe", label: "Recipe", disabled: hasText },
          { value: "dish", label: "Dish photo" },
          ...Array.from({ length: count }, (_, n) => ({ value: `step${n + 1}`, label: `Step ${n + 1}` })),
          { value: "none", label: "Not used" },
        ], roleValue(s));
        card.pick.disabled = locked || s.kind === "text";
        card.remove.disabled = locked;
      });
      add.disabled = locked;
    },
  };
}
