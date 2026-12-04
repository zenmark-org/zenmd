// @vitest-environment happy-dom
import { afterEach, expect, test } from "vitest";
import { createSettingsFrame, FOLDER_ONLY_TIP, type SettingsView } from "@zenmd/kit";
import { createChecksSection, type CheckInfo, type ChecksApi } from "./checks";

const ALL: CheckInfo[] = [
  { id: "spelling", name: "Spelling and style", summary: "Vale's alerts.", global: null, folder: null, on: true },
  { id: "structure", name: "Page structure", summary: "Sections a page template or layout needs.", global: null, folder: null, on: true },
  { id: "links", name: "Links and images", summary: "Targets missing from the folder.", global: null, folder: null, on: true },
  { id: "lini", name: "Lini figures", summary: "The lini tool's errors and warnings.", global: null, folder: null, on: true },
];

/** A stub of the two api calls that keeps the values the way the engine does. */
function stub(list: CheckInfo[] = ALL) {
  const checks = list.map((c) => ({ ...c }));
  const calls: [string, string, boolean][] = [];
  let fail: Error | null = null;
  const api: ChecksApi = {
    async checks() { return checks.map((c) => ({ ...c })); },
    async setCheck(id, which, on) {
      calls.push([id, which, on]);
      if (fail) { const e = fail; fail = null; throw e; }
      const c = checks.find((x) => x.id === id)!;
      if (which === "global") c.global = on; else c.folder = on;
      c.on = c.folder ?? c.global ?? true;
    },
  };
  return { api, calls, checks, failNext: (e: Error) => { fail = e; } };
}

let views: SettingsView[] = [];
afterEach(() => { views.forEach((v) => v.destroy()); views = []; document.body.replaceChildren(); });

const settle = async () => { for (let i = 0; i < 8; i++) await new Promise((r) => setTimeout(r, 0)); };
async function make(api: ChecksApi, o: { folder?: boolean; write?: boolean } = {}) {
  const s = createSettingsFrame([createChecksSection({ api, hasFolder: () => o.folder ?? true, canWrite: () => o.write ?? true })]);
  views.push(s);
  document.body.append(s.el);
  s.show();
  s.el.querySelector<HTMLButtonElement>('.zen-settings-section[data-section="checks"]')!.click();
  await settle();
  return s;
}
const panel = (s: SettingsView) => s.el.querySelector<HTMLElement>('.zen-settings-panel[data-section="checks"]')!;
const rows = (s: SettingsView) => Array.from(panel(s).querySelectorAll<HTMLElement>("[role=option]"));
const row = (s: SettingsView, id: string) => panel(s).querySelector<HTMLElement>(`[role=option][data-item="${id}"]`)!;
const detail = (s: SettingsView) => panel(s).querySelector<HTMLElement>(".zen-settings-detail")!;
const note = (r: HTMLElement) => r.querySelector(".zen-settings-item-note")?.textContent ?? "";
const box = (s: SettingsView, which: "global" | "workspace") => detail(s).querySelector<HTMLInputElement>(`input[type=checkbox][data-which="${which}"]`)!;

test("lists the checks", async () => {
  const s = await make(stub().api);
  expect(s.el.querySelector('.zen-settings-section[data-section="checks"]')!.textContent).toBe("Checks");
  expect(rows(s).map((r) => [r.dataset.item, r.querySelector(".zen-settings-item-label")!.textContent, note(r)])).toEqual([
    ["spelling", "Spelling and style", ""], ["structure", "Page structure", ""], ["links", "Links and images", ""], ["lini", "Lini figures", ""],
  ]);
  expect(row(s, "spelling").getAttribute("aria-selected")).toBe("true");
  // the right column: name, a sentence, an example line, two switches, which one applies
  expect(detail(s).querySelector("h3")!.textContent).toBe("Spelling and style");
  expect(detail(s).textContent).toContain("Vale's alerts.");
  expect(detail(s).querySelector(".zen-check-example")!.textContent).not.toBe("");
  expect(box(s, "global").checked).toBe(true);
  expect(box(s, "workspace").checked).toBe(true);
  expect(detail(s).textContent).toContain("All folders");
  expect(detail(s).textContent).toContain("This folder");
});

test("an item says Off when the open folder has it off; names and summaries are text", async () => {
  const st = stub([{ ...ALL[1], name: "<b>S</b>", summary: "<i>x</i>", folder: false, on: false }, { ...ALL[2] }]);
  const s = await make(st.api);
  expect(note(row(s, "structure"))).toBe("Off");
  expect(note(row(s, "links"))).toBe("");
  expect(panel(s).querySelector("b, i")).toBeNull();
  expect(detail(s).textContent).toContain("This folder turns it off");
});

test("no spelling without vale; the empty text is in the left column", async () => {
  const s = await make(stub(ALL.filter((c) => c.id !== "spelling" && c.id !== "lini")).api);
  expect(rows(s).map((r) => r.dataset.item)).toEqual(["structure", "links"]);
  const none = await make(stub([]).api);
  expect(none.el.querySelector("[data-section=checks] [role=listbox]")!.textContent).toBe("No checks in this build");
  const failing = stub();
  failing.api.checks = async () => { throw new Error("<i>down</i>"); };
  const f = await make(failing.api);
  expect(f.el.querySelector("[data-section=checks] [role=listbox]")!.textContent).toContain("Could not read the checks: <i>down</i>");
  expect(f.el.querySelector("[data-section=checks] [role=listbox] i")).toBeNull();
});

test("switches write the right file and apply at once", async () => {
  const st = stub();
  const s = await make(st.api);
  row(s, "links").click();
  await settle();
  box(s, "workspace").click();
  await settle();
  expect(st.calls).toEqual([["links", "workspace", false]]);
  expect(box(s, "workspace").checked).toBe(false);
  expect(row(s, "links").getAttribute("aria-selected")).toBe("true"); // the selection stays
  expect(note(row(s, "links"))).toBe("Off");
  expect(detail(s).textContent).toContain("This folder turns it off");
  box(s, "global").click();
  await settle();
  expect(st.calls.at(-1)).toEqual(["links", "global", false]);
  // the folder's value still applies over the global one
  box(s, "workspace").click();
  await settle();
  expect(st.calls.at(-1)).toEqual(["links", "workspace", true]);
  expect(detail(s).textContent).toContain("This folder turns it on");
  expect(note(row(s, "links"))).toBe("");
  // a refused write puts the switch back and says why
  st.failNext(new Error("could not save .zenmd.yml"));
  box(s, "workspace").click();
  await settle();
  expect(box(s, "workspace").checked).toBe(true);
  expect(detail(s).querySelector("[role=status]")!.textContent).toContain("could not save .zenmd.yml");
});

test("which file applies is said", async () => {
  const s = await make(stub([{ ...ALL[1], global: false, on: false }]).api);
  expect(detail(s).textContent).toContain("All folders turn it off");
  expect(box(s, "global").checked).toBe(false);
  expect(box(s, "workspace").checked).toBe(false); // nothing in the folder: shows what applies
});

test("folder switch disabled without a folder, in a single file, and read-only", async () => {
  const none = await make(stub().api, { folder: false });
  expect(box(none, "workspace").disabled).toBe(true);
  expect(box(none, "workspace").title).toBe(FOLDER_ONLY_TIP);
  expect(box(none, "global").disabled).toBe(false);
  const ro = await make(stub().api, { write: false });
  expect(box(ro, "workspace").disabled).toBe(true);
  expect(box(ro, "global").disabled).toBe(true);
  expect(detail(ro).textContent).toContain("read-only");
});

test("the section is read again when the page is shown", async () => {
  const st = stub();
  const s = await make(st.api);
  st.checks[1].folder = false; st.checks[1].on = false;
  s.show();
  await settle();
  expect(note(row(s, "structure"))).toBe("Off");
});
