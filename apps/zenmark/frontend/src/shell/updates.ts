// Settings › Updates (app/updates): the "updates" feature's section of the Settings frame. Two items in the
// left column: "This version" (the version, where the update is, its notes and the action of the moment) and
// "Automatic updates" (how often to check, whether to download and when to install, as three segments). The
// section takes the updates api and gives a SettingsSection, so registering it is one line; it also tells
// whoever draws the Settings view button when an update is ready (the dot, `UPDATE_DOT_DESCRIPTION`).
// All text goes in through textContent: the notes of a release are never markup.
import { button, el, type SettingsItem, type SettingsSection } from "@zenmd/kit";

export type UpdateState = "idle" | "checking" | "up-to-date" | "available" | "downloading" | "ready" | "error" | "cannot-install";

export type UpdatePrefs = { check: "daily" | "weekly" | "off"; download: "auto" | "ask"; install: "on-quit" | "ask" };

export type UpdateStatus = {
  current: string;
  latest: string;
  state: UpdateState;
  notes: string;
  date: string;
  error: string;
  /** For cannot-install: "dev build", "not signed", "run from a disk image" or "folder not writable". */
  why: string;
  checkedAt: string;
  /** Percent, while downloading. */
  progress: number;
  /** A message to show once (a failed install, or "Drag Zenmark to Applications…"). */
  note: string;
  /** Set once after an update: the version the app was updated to, and its notes. */
  updated: string;
  updatedNotes: string;
  prefs: UpdatePrefs;
};

/** The part of the api this section needs (Wails service, feature "updates"). */
export type UpdatesApi = {
  updateStatus(): Promise<UpdateStatus>;
  checkForUpdates(): Promise<UpdateStatus>;
  downloadUpdate(): Promise<void>;
  restartToUpdate(): Promise<void>;
  openReleasePage(): Promise<void>;
  setUpdatePrefs(p: UpdatePrefs): Promise<UpdateStatus>;
  on(event: "updates:changed", fn: (s: UpdateStatus) => void): () => void;
};

/** The accessible description of the dot on the Settings view button while an update is ready. */
export const UPDATE_DOT_DESCRIPTION = "Update ready";

export type UpdatesSection = SettingsSection & {
  /** True while an update is ready to install (the dot). */
  ready(): boolean;
  /** Called whenever "ready" changes. */
  onReady(fn: (ready: boolean) => void): void;
  /** Reads the status once at start-up, so the dot is right before Settings is opened. */
  start(): Promise<void>;
};

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));
const DEFAULT_PREFS: UpdatePrefs = { check: "daily", download: "auto", install: "on-quit" };

/** A group of radio buttons with the arrow keys: the same `zen-settings-segment` as the other sections. */
function segment<T extends string>(label: string, options: { value: T; label: string }[], get: () => T, set: (v: T) => void): HTMLElement {
  const group = el("div", "zen-settings-segment");
  group.setAttribute("role", "radiogroup");
  group.setAttribute("aria-label", label);
  const radios = options.map((o) => {
    const b = el("button", "zen-settings-segment-option", o.label);
    b.type = "button";
    b.setAttribute("role", "radio");
    b.addEventListener("click", () => { set(o.value); sync(); });
    return b;
  });
  function sync(): void {
    options.forEach((o, i) => {
      const on = o.value === get();
      radios[i].setAttribute("aria-checked", String(on));
      radios[i].tabIndex = on ? 0 : -1;
    });
  }
  group.addEventListener("keydown", (e) => {
    const step = ({ ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 } as Record<string, number>)[e.key];
    if (step === undefined) return;
    e.preventDefault();
    e.stopPropagation();
    const at = Math.max(0, options.findIndex((o) => o.value === get()));
    const next = Math.min(options.length - 1, Math.max(0, at + step));
    set(options[next].value);
    sync();
    radios[next].focus();
  });
  group.append(...radios);
  sync();
  return group;
}

export function createUpdatesSection(opts: { api: UpdatesApi }): UpdatesSection {
  const { api } = opts;
  let status: UpdateStatus | null = null;
  let failure = "";
  let prefsError = "";
  const sticky = { note: "", updated: "", updatedNotes: "" };
  const painters = new Set<() => void>();
  const readyWatchers: ((r: boolean) => void)[] = [];
  let wasReady = false;

  function take(s: UpdateStatus): void {
    if (s.note) sticky.note = s.note;
    if (s.updated) { sticky.updated = s.updated; sticky.updatedNotes = s.updatedNotes; }
    status = s;
    failure = "";
    const now = s.state === "ready";
    if (now !== wasReady) {
      wasReady = now;
      readyWatchers.forEach((f) => f(now));
    }
  }

  async function read(): Promise<void> {
    try {
      take(await api.updateStatus());
    } catch (err) {
      status = null;
      failure = message(err);
    }
  }

  const off = api.on("updates:changed", (s) => { take(s); painters.forEach((p) => p()); });

  // ---- This version

  function lastChecked(s: UpdateStatus): string {
    const t = Date.parse(s.checkedAt);
    return Number.isNaN(t) || new Date(t).getFullYear() < 2000 ? "" : `Last checked ${new Date(t).toLocaleString()}`;
  }

  function stateLine(s: UpdateStatus): HTMLElement | null {
    const text = (t: string) => el("p", "zen-settings-hint", t);
    switch (s.state) {
      case "idle": return text("Zenmark has not looked for an update yet.");
      case "up-to-date": return text("Zenmark is up to date.");
      case "available": return text(`Zenmark ${s.latest} is available${s.date ? ` (${s.date})` : ""}.`);
      case "ready": return el("p", "zen-settings-status", `Zenmark ${s.latest} is ready`);
      case "cannot-install": return text(`Zenmark ${s.latest} is available, but this copy cannot update itself (${s.why}).`);
      default: return null;
    }
  }

  function progressBox(label: string, percent?: number): HTMLElement {
    const box = el("div", "zen-buildsite-progress");
    if (percent !== undefined) {
      const bar = el("div", "zen-buildsite-bar");
      bar.setAttribute("role", "progressbar");
      bar.setAttribute("aria-label", label);
      bar.setAttribute("aria-valuemin", "0");
      bar.setAttribute("aria-valuemax", "100");
      bar.setAttribute("aria-valuenow", String(percent));
      const fill = el("div", "zen-buildsite-bar-fill");
      fill.style.width = `${percent}%`;
      bar.append(fill);
      box.append(bar);
    }
    box.append(el("p", "zen-buildsite-progress-text", label));
    return box;
  }

  function renderVersion(right: HTMLElement): () => void {
    const body = el("div", "zen-updates-version");
    right.append(body);
    let busy = false;
    let actionError = "";

    async function act(fn: () => Promise<unknown>): Promise<void> {
      busy = true;
      actionError = "";
      paint();
      try {
        await fn();
      } catch (err) {
        actionError = message(err);
      }
      busy = false;
      await read();
      paint();
    }

    function paint(): void {
      const focus = (document.activeElement as HTMLElement | null)?.dataset?.action;
      body.replaceChildren();
      if (!status) {
        body.append(el("p", "zen-buildsite-error", failure || "Updates are not available."));
        (body.lastChild as HTMLElement).setAttribute("role", "alert");
        return;
      }
      const s = status;
      const checking = busy || s.state === "checking";
      body.append(el("p", "zen-settings-hint", `Zenmark ${s.current}`));
      if (checking) body.append(progressBox("Checking…"));
      else if (s.state === "downloading") body.append(progressBox(`Downloading Zenmark ${s.latest}…`, s.progress));
      else {
        const line = stateLine(s);
        if (line) body.append(line);
      }
      const err = actionError || (s.state === "error" ? s.error : "");
      if (err) {
        const p = el("p", "zen-buildsite-error", err);
        p.setAttribute("role", "alert");
        body.append(p);
      }
      const checked = lastChecked(s);
      if (checked) body.append(el("p", "zen-settings-hint", checked));
      if (sticky.note) body.append(el("p", "zen-settings-status", sticky.note));
      if (sticky.updated) {
        body.append(el("p", "zen-settings-status", `Updated to ${sticky.updated}`));
        if (sticky.updatedNotes) body.append(el("p", "zen-updates-notes", sticky.updatedNotes));
      }
      if (s.notes && ["available", "ready", "downloading", "cannot-install"].includes(s.state)) body.append(el("p", "zen-updates-notes", s.notes));

      const actions = el("div", "zen-settings-actions");
      const add = (label: string, action: string, run: () => Promise<unknown>, primary = false, disabled = false): void => {
        const b = button(label, () => void act(run), { className: primary ? "zen-btn zen-btn-primary" : "zen-btn" });
        b.dataset.action = action;
        b.disabled = disabled;
        actions.append(b);
      };
      if (s.state === "ready") add("Restart now", "restart", () => api.restartToUpdate(), true, busy);
      else {
        if (s.state === "available") add("Download", "download", () => api.downloadUpdate(), true, busy);
        if (s.state === "cannot-install") add("Download…", "page", () => api.openReleasePage(), true, busy);
        add("Check now", "check", async () => { sticky.note = ""; sticky.updated = ""; await api.checkForUpdates(); }, false, checking || s.state === "downloading");
      }
      body.append(actions);
      if (focus) body.querySelector<HTMLElement>(`[data-action="${focus}"]`)?.focus();
    }

    painters.add(paint);
    paint();
    return () => { painters.delete(paint); };
  }

  // ---- Automatic updates

  function row(label: string, control: HTMLElement, def: string): HTMLElement {
    const r = el("div", "zen-a11y-row");
    r.append(el("span", "zen-a11y-label", label), control, el("span", "zen-a11y-default", `Default: ${def}`));
    return r;
  }

  function renderAutomatic(right: HTMLElement): () => void {
    let prefs: UpdatePrefs = { ...(status?.prefs ?? DEFAULT_PREFS) };
    const err = el("p", "zen-buildsite-error");
    err.setAttribute("role", "alert");
    function save(next: UpdatePrefs): void {
      const before = prefs;
      prefs = next;
      prefsError = "";
      err.textContent = "";
      void api.setUpdatePrefs(next).then(
        (s) => take(s),
        (e) => { prefs = before; prefsError = `Could not save: ${message(e)}`; err.textContent = prefsError; },
      );
    }
    right.append(
      row("Check", segment("Check", [{ value: "daily", label: "Daily" }, { value: "weekly", label: "Weekly" }, { value: "off", label: "Off" }], () => prefs.check, (v) => save({ ...prefs, check: v })), "Daily"),
      row("Download", segment("Download", [{ value: "auto", label: "Automatically" }, { value: "ask", label: "Ask" }], () => prefs.download, (v) => save({ ...prefs, download: v })), "Automatically"),
      row("Install", segment("Install", [{ value: "on-quit", label: "When I quit" }, { value: "ask", label: "Ask" }], () => prefs.install, (v) => save({ ...prefs, install: v })), "When I quit"),
      el("p", "zen-settings-hint", "These settings are for this Mac. With Check off, Zenmark never contacts the update server unless you choose Check now."),
      err,
    );
    return () => {};
  }

  return {
    id: "updates",
    label: "Updates",
    async items(): Promise<SettingsItem[]> {
      await read();
      return [
        { id: "version", label: "This version", note: status?.state === "ready" ? UPDATE_DOT_DESCRIPTION : undefined },
        { id: "automatic", label: "Automatic updates" },
      ];
    },
    render(item, right) {
      return item.id === "automatic" ? renderAutomatic(right) : renderVersion(right);
    },
    show() { void read().then(() => painters.forEach((p) => p())); },
    destroy() { off(); painters.clear(); readyWatchers.length = 0; },
    ready: () => status?.state === "ready",
    onReady(fn) { readyWatchers.push(fn); },
    async start() { await read(); },
  };
}
