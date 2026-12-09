// @vitest-environment happy-dom
import { beforeEach, describe, expect, test, vi } from "vitest";
import { createUpdatesSection, UPDATE_DOT_DESCRIPTION, type UpdatesApi, type UpdateStatus } from "./updates";

const BASE: UpdateStatus = {
  current: "0.9.0", latest: "", state: "idle", notes: "", date: "", error: "", why: "", checkedAt: "", progress: 0, note: "", updated: "", updatedNotes: "",
  prefs: { check: "daily", download: "auto", install: "on-quit" },
};

function fakeApi(first: Partial<UpdateStatus> = {}) {
  let status: UpdateStatus = { ...BASE, ...first };
  const listeners = new Set<(s: UpdateStatus) => void>();
  const calls: string[] = [];
  const api: UpdatesApi = {
    updateStatus: async () => { calls.push("status"); return status; },
    checkForUpdates: async () => { calls.push("check"); return status; },
    downloadUpdate: async () => { calls.push("download"); },
    restartToUpdate: async () => { calls.push("restart"); },
    openReleasePage: async () => { calls.push("page"); },
    setUpdatePrefs: async (p) => { calls.push(`prefs ${p.check}/${p.download}/${p.install}`); status = { ...status, prefs: p }; return status; },
    on: (_e, fn) => { listeners.add(fn); return () => { listeners.delete(fn); }; },
  };
  return { api, calls, push: (s: Partial<UpdateStatus>) => { status = { ...status, ...s }; listeners.forEach((f) => f(status)); }, listeners };
}

const settle = async () => { for (let i = 0; i < 6; i++) await new Promise((r) => setTimeout(r, 0)); };
beforeEach(() => document.body.replaceChildren());

async function open(first: Partial<UpdateStatus> = {}, item = "version") {
  const f = fakeApi(first);
  const section = createUpdatesSection({ api: f.api });
  const items = await section.items!();
  const right = document.createElement("div");
  document.body.append(right);
  const done = section.render!(items.find((i) => i.id === item)!, right);
  await settle();
  return { f, section, items, right, done, buttons: () => Array.from(right.querySelectorAll("button")).map((b) => b.textContent) };
}

describe("the section", () => {
  test("it has two items in the Settings frame and no custom layout", async () => {
    const { section, items } = await open();
    expect(section.id).toBe("updates");
    expect(section.label).toBe("Updates");
    expect(items.map((i) => i.label)).toEqual(["This version", "Automatic updates"]);
    expect(section.el).toBeUndefined();
  });

  test("an idle section shows the version and a Check now button that checks", async () => {
    const { f, right, buttons } = await open();
    expect(right.textContent).toContain("0.9.0");
    expect(buttons()).toEqual(["Check now"]);
    right.querySelector<HTMLButtonElement>("button")!.click();
    await settle();
    expect(f.calls).toContain("check");
  });

  test("checking shows the progress line and disables the button", async () => {
    const { right } = await open({ state: "checking" });
    expect(right.textContent).toContain("Checking…");
    expect(right.querySelector<HTMLButtonElement>("button")?.disabled ?? true).toBe(true);
  });

  test("up to date, with the last check", async () => {
    const { right } = await open({ state: "up-to-date", checkedAt: "2026-12-09T09:00:00Z" });
    expect(right.textContent).toContain("up to date");
    expect(right.textContent).toContain("Last checked");
  });

  test("an error uses the error style and the plain text of the status", async () => {
    const { right } = await open({ state: "error", error: "The update could not be checked." });
    const e = right.querySelector(".zen-buildsite-error");
    expect(e?.textContent).toBe("The update could not be checked.");
    expect(e?.getAttribute("role")).toBe("alert");
  });

  test("available with Ask shows Download and starts it", async () => {
    const { f, right, buttons } = await open({ state: "available", latest: "0.9.1", date: "2026-12-20", notes: "Fixes." });
    expect(right.textContent).toContain("0.9.1");
    expect(buttons()).toContain("Download");
    right.querySelectorAll("button").forEach((b) => { if (b.textContent === "Download") b.click(); });
    await settle();
    expect(f.calls).toContain("download");
  });

  test("downloading shows progress", async () => {
    const { right } = await open({ state: "downloading", latest: "0.9.1", progress: 40 });
    expect(right.textContent).toContain("Downloading");
    expect(right.querySelector("[role=progressbar]")?.getAttribute("aria-valuenow")).toBe("40");
  });

  test("a build that cannot install says why and offers Download…", async () => {
    const { f, right, buttons } = await open({ state: "cannot-install", why: "dev build", latest: "0.9.1" });
    expect(right.textContent).toContain("dev build");
    expect(buttons()).toContain("Download…");
    expect(buttons()).not.toContain("Restart now");
    right.querySelectorAll("button").forEach((b) => { if (b.textContent === "Download…") b.click(); });
    await settle();
    expect(f.calls).toContain("page");
  });

  test("a note from the last install and the version updated to show once", async () => {
    const { right } = await open({ note: "The update could not be installed.", updated: "0.9.0", updatedNotes: "Better." });
    expect(right.textContent).toContain("The update could not be installed.");
    expect(right.textContent).toContain("Updated to 0.9.0");
    expect(right.textContent).toContain("Better.");
  });

  test("notes are text, not markup", async () => {
    const { right } = await open({ state: "ready", latest: "0.9.1", notes: "<img src=x onerror=alert(1)> **bold**" });
    expect(right.querySelector("img")).toBeNull();
    expect(right.textContent).toContain("<img src=x");
  });
});

describe("TestReadyState", () => {
  test("ready shows the title, the notes and Restart now", async () => {
    const { f, right, buttons } = await open({ state: "ready", latest: "0.9.1", notes: "Fixes and more." });
    expect(right.textContent).toContain("Zenmark 0.9.1 is ready");
    expect(right.textContent).toContain("Fixes and more.");
    expect(buttons()).toContain("Restart now");
    right.querySelectorAll("button").forEach((b) => { if (b.textContent === "Restart now") b.click(); });
    await settle();
    expect(f.calls).toContain("restart");
  });

  test("the list item carries the mark and the dot state follows the status", async () => {
    const f = fakeApi({ state: "ready", latest: "0.9.1" });
    const section = createUpdatesSection({ api: f.api });
    const seen: boolean[] = [];
    section.onReady((r) => seen.push(r));
    const items = await section.items!();
    await settle();
    expect(items[0].note).toBe("Update ready");
    expect(section.ready()).toBe(true);
    expect(UPDATE_DOT_DESCRIPTION).toBe("Update ready");
    expect(seen.at(-1)).toBe(true);
    f.push({ state: "up-to-date" });
    expect(section.ready()).toBe(false);
    expect(seen.at(-1)).toBe(false);
    f.push({ state: "ready" });
    expect(section.ready()).toBe(true);
    section.destroy!();
    expect(f.listeners.size).toBe(0);
  });

  test("the section is live: a status event redraws it", async () => {
    const { f, right, buttons } = await open({ state: "downloading", latest: "0.9.1", progress: 10 });
    f.push({ state: "ready" });
    await settle();
    expect(buttons()).toContain("Restart now");
    expect(right.textContent).toContain("is ready");
  });

  test("the first status read at start-up lets the dot show without the section open", async () => {
    const f = fakeApi({ state: "ready", latest: "0.9.1" });
    const section = createUpdatesSection({ api: f.api });
    const seen: boolean[] = [];
    section.onReady((r) => seen.push(r));
    await section.start();
    expect(seen).toEqual([true]);
  });
});

describe("Automatic updates", () => {
  test("three groups of choices, in the segment style, that save", async () => {
    const { f, right } = await open({}, "automatic");
    const groups = Array.from(right.querySelectorAll<HTMLElement>(".zen-settings-segment"));
    expect(groups.map((g) => g.getAttribute("aria-label"))).toEqual(["Check", "Download", "Install"]);
    const options = (g: HTMLElement) => Array.from(g.querySelectorAll("button")).map((b) => b.textContent);
    expect(options(groups[0])).toEqual(["Daily", "Weekly", "Off"]);
    expect(options(groups[1])).toEqual(["Automatically", "Ask"]);
    expect(options(groups[2])).toEqual(["When I quit", "Ask"]);
    expect(groups[0].querySelector("[aria-checked=true]")?.textContent).toBe("Daily");
    groups[0].querySelectorAll("button")[2].click();
    await settle();
    expect(f.calls).toContain("prefs off/auto/on-quit");
    right.querySelectorAll<HTMLElement>(".zen-settings-segment")[1].querySelectorAll("button")[1].click();
    await settle();
    expect(f.calls).toContain("prefs off/ask/on-quit");
  });

  test("the radio buttons are keyboard reachable with arrows", async () => {
    const { f, right } = await open({}, "automatic");
    const g = right.querySelector<HTMLElement>(".zen-settings-segment")!;
    expect(g.getAttribute("role")).toBe("radiogroup");
    const checked = g.querySelector<HTMLElement>("[aria-checked=true]")!;
    expect(checked.tabIndex).toBe(0);
    g.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }));
    await settle();
    expect(f.calls).toContain("prefs weekly/auto/on-quit");
  });

  test("a failed save shows the error style", async () => {
    const f = fakeApi();
    f.api.setUpdatePrefs = async () => { throw new Error("read-only file"); };
    const section = createUpdatesSection({ api: f.api });
    const items = await section.items!();
    const right = document.createElement("div");
    document.body.append(right);
    section.render!(items[1], right);
    right.querySelectorAll<HTMLElement>(".zen-settings-segment")[0].querySelectorAll("button")[1].click();
    await settle();
    expect(right.querySelector(".zen-buildsite-error")?.textContent).toContain("read-only file");
  });
});

describe("when the service fails", () => {
  test("the list says so and the section does not throw", async () => {
    const f = fakeApi();
    f.api.updateStatus = async () => { throw new Error("this app is built without updates"); };
    const section = createUpdatesSection({ api: f.api });
    const items = await section.items!();
    expect(items.length).toBe(2);
    const right = document.createElement("div");
    document.body.append(right);
    section.render!(items[0], right);
    await settle();
    expect(right.textContent).toContain("this app is built without updates");
    vi.fn();
  });
});
