// The selection menu is the sidebar's context menu (nav/menu.ts): its look, keyboard, placing and dismissal. This only
// gives it the name the accessibility tree reads.
import { openMenu, type MenuEntry, type MenuHandle } from "../nav/menu";

export type SelectionMenuOptions = {
  doc: Document;
  entries: MenuEntry[];
  x: number;
  y: number;
  /** Takes the focus back when the menu closes by Esc, Tab or a choice. */
  returnFocus?: HTMLElement | null;
  /** restored: closed by a choice, Esc or Tab; false: a click outside, a blur, a scroll or a resize. */
  onClose?(restored?: boolean): void;
};

/** The menu's accessible name. */
export const MENU_LABEL = "Selection";

export function openSelectionMenu(o: SelectionMenuOptions): MenuHandle {
  return openMenu({ ...o, label: MENU_LABEL });
}
