// Settings › Checks (ui/check-settings): one item per check of this build (Spelling and style, Page structure,
// Links and images, Lini figures) in the Settings frame, with a note "Off" when the open folder has it off. The right
// column has what it finds, an example line as Problems shows it, and two switches: All folders (config.yml) and
// This folder (.zenmd.yml). The switches are the rows Settings › Reader uses for the dialects. Every text goes in
// through textContent. The shell registers the section after Reader, where the reader feature is in the build.
import { el, FOLDER_ONLY_TIP, reloadSettings, type SettingsItem, type SettingsSection } from "@zenmd/kit";

/** One check as the api reports it (engine/session CheckInfo). */
export type CheckInfo = { id: string; name: string; summary: string; global: boolean | null; folder: boolean | null; on: boolean };

/** The two api calls the section uses. */
export type ChecksApi = {
  checks(): Promise<CheckInfo[]>;
  setCheck(id: string, which: "global" | "workspace", on: boolean): Promise<void>;
};

/** A line as Problems shows a problem of the check. */
const EXAMPLES: Record<string, string> = {
  spelling: "Line 3, column 5 · Vale.Spelling · Did you really mean 'teh'?",
  structure: "Line 1 · template how-to · Missing section 'Steps'",
  links: "Link: Gone page · Broken link: missing.md is not in this folder",
  lini: "Page · plugin \"lini\": 3:7: expected '{' (P001)",
};

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

export function createChecksSection(opts: {
  api: ChecksApi;
  /** A folder is open (not one file on its own, not none). */
  hasFolder(): boolean;
  /** The app can write settings (it has the editor). */
  canWrite(): boolean;
}): SettingsSection {
  const { api } = opts;
  let checks: CheckInfo[] = [];
  let failure = "";
  let picked = "";

  const applies = (c: CheckInfo): string => {
    const word = (v: boolean) => (v ? "on" : "off");
    if (c.folder !== null) return `This folder turns it ${word(c.folder)}.`;
    if (c.global !== null) return `All folders turn it ${word(c.global)}.`;
    return "Nothing turns it off: it is on.";
  };

  return {
    id: "checks", label: "Checks",
    items: async (): Promise<SettingsItem[]> => {
      failure = "";
      try {
        checks = await api.checks();
      } catch (err) {
        checks = [];
        failure = `Could not read the checks: ${message(err)}`;
        return [];
      }
      return checks.map((c) => ({ id: c.id, label: c.name, note: c.on ? undefined : "Off" }));
    },
    empty: () => failure || "No checks in this build",
    current: () => picked || checks[0]?.id,
    onPick: (it) => { picked = it.id; },
    show() { /* the frame reads the items again each time the section is shown */ },
    render(item, right) {
      const c = checks.find((x) => x.id === item.id);
      if (!c) return;
      const canWrite = opts.canWrite();
      const folder = opts.hasFolder();
      const status = el("p", "zen-settings-status");
      status.setAttribute("role", "status");

      const row = (which: "global" | "workspace", label: string, value: boolean, disabled: boolean, tip: string): HTMLElement => {
        const wrap = el("label", "zen-settings-check");
        const box = el("input");
        box.type = "checkbox";
        box.dataset.check = c.id;
        box.dataset.which = which;
        box.checked = value;
        box.disabled = disabled;
        if (tip) box.title = tip;
        box.addEventListener("change", () => {
          const want = box.checked;
          status.textContent = "";
          api.setCheck(c.id, which, want).then(() => reloadSettings(box), (err) => {
            box.checked = !want;
            status.textContent = `Could not save ${c.name}: ${message(err)}`;
          });
        });
        wrap.append(box, document.createTextNode(` ${label}`));
        return wrap;
      };

      const reason = !canWrite ? "This app is read-only, so the settings files cannot be changed." : "";
      right.append(
        el("p", "zen-addon-summary", c.summary),
        el("h4", "zen-plugin-section", "Example"),
        el("p", "zen-check-example", EXAMPLES[c.id] ?? ""),
        row("global", "All folders", c.global ?? true, !canWrite, ""),
        row("workspace", "This folder", c.folder ?? c.global ?? true, !canWrite || !folder, !folder ? FOLDER_ONLY_TIP : ""),
        status,
        el("p", "zen-settings-hint", applies(c)),
        el("p", "zen-settings-hint", reason || "All folders is saved in config.yml and This folder in its .zenmd.yml; the folder's value wins."),
      );
    },
  };
}
