// The platform the app runs on, and the shortcut labels that follow it (packaging/windows, phase 2).
// Labels are written once, in the Mac's glyphs ("⇧⌘B", "Settings ⌘,"), and keyLabel turns them into
// "Ctrl+Shift+B" on Windows and Linux. The platform comes from the host (`host.platform`), set once when
// the shell starts; there are no user-agent checks. The keys themselves already accept Ctrl or ⌘ (keys.ts).

export type Platform = "darwin" | "windows" | "linux";

let current: Platform = "darwin";

/** Sets the platform for every label made after it (the shell calls it with `host.platform` before mounting). */
export function setPlatform(p: Platform | undefined): void {
  current = p === "windows" || p === "linux" ? p : "darwin";
}

/** The platform labels are made for. */
export function platform(): Platform {
  return current;
}

/** Whether the primary modifier is Ctrl (Windows, Linux) rather than ⌘. */
export function usesCtrl(p: Platform = current): boolean {
  return p !== "darwin";
}

const names: Record<string, string> = { "⌃": "Ctrl", "⌥": "Alt", "⇧": "Shift", "⌘": "Ctrl" };
// The order Windows writes modifiers in.
const order = ["Ctrl", "Alt", "Shift"];
// One shortcut: modifier glyphs, then one key (a character or a named key).
const shortcut = /[⌃⌥⇧⌘]+(?:[A-Za-z0-9,.\\[\]=+\-−/;']|F\d{1,2}|Esc|Space|Tab|Enter)/g;

/** One Mac shortcut ("⌥⌘I") as the platform writes it ("Ctrl+Alt+I" on Windows). */
function one(mac: string): string {
  const mods = new Set<string>();
  let i = 0;
  while (i < mac.length && names[mac[i]!]) {
    mods.add(names[mac[i]!]!);
    i++;
  }
  let key = mac.slice(i);
  if (key === "−") key = "-";
  if (key.length === 1) key = key.toUpperCase();
  return [...order.filter((m) => mods.has(m)), key].join("+");
}

/**
 * The text with every Mac shortcut in it written for the platform: "Export ⇧⌘B" stays as it is on macOS and becomes
 * "Export Ctrl+Shift+B" on Windows and Linux; "Split view (⌘⇧P)" becomes "Split view (Ctrl+Shift+P)".
 */
export function keyLabel(text: string, p: Platform = current): string {
  if (!usesCtrl(p)) return text;
  return text.replace(shortcut, one);
}
