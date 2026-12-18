// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { DEV_KEY, developerEnabled } from "./developer";
import { appearanceSection, createSettingsFrame, developerSection, type SettingsItem, type SettingsSection, type SettingsView } from "./settings";
import { storedTheme, THEME_KEY } from "./theme";

beforeEach(() => {
  localStorage.clear();
  document.body.replaceChildren();
  delete document.documentElement.dataset.theme;
});
afterEach(() => vi.unstubAllGlobals());

const settle = async () => { for (let i = 0; i < 6; i++) await new Promise((r) => setTimeout(r, 0)); };
const key = (el: Element, k: string) => el.dispatchEvent(new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true }));
const rows = (v: SettingsView, id: string) => Array.from(v.el.querySelectorAll<HTMLElement>(`.zen-settings-panel[data-section="${id}"] [role=option]`));
const detail = (v: SettingsView, id: string) => v.el.querySelector<HTMLElement>(`.zen-settings-panel[data-section="${id}"] .zen-settings-detail`)!;
const tab = (v: SettingsView, id: string) => v.el.querySelector<HTMLButtonElement>(`.zen-settings-section[data-section="${id}"]`)!;

function listSection(id: string, labels: string[], extra: Partial<SettingsSection> = {}): SettingsSection {
  return {
    id, label: id,
    items: () => labels.map((l, i): SettingsItem => ({ id: l.toLowerCase(), label: l, note: i === 1 ? "Off" : undefined, disabled: l === "Gamma" })),
    render: (item, right) => { right.append(Object.assign(document.createElement("p"), { className: "body", textContent: `about ${item.id}` })); },
    ...extra,
  };
}
function frame(...sections: SettingsSection[]): SettingsView {
  const v = createSettingsFrame(sections);
  document.body.append(v.el);
  v.show();
  return v;
}

// ---- 2: the frame

test("a section heading stands over the items, outside the options, and not over an empty list", async () => {
  const v = frame(listSection("things", ["Alpha", "Beta"], { heading: "Group" }), listSection("none", [], { heading: "Group", empty: "Nothing." }), listSection("plain", ["Alpha"]));
  await settle();
  const head = (id: string) => v.el.querySelector<HTMLElement>(`.zen-settings-panel[data-section="${id}"] .zen-settings-list-heading`);
  expect(head("things")!.textContent).toBe("Group");
  expect(head("things")!.getAttribute("role")).toBe("presentation");
  expect(head("things")!.nextElementSibling).toBe(rows(v, "things")[0]);
  expect(rows(v, "things")).toHaveLength(2); // the heading is not an option
  expect(head("none")).toBeNull();
  expect(head("plain")).toBeNull();
  rows(v, "things")[1].click();
  expect(head("things")!.textContent).toBe("Group"); // kept when the selection changes
});

const grouped = (label: string, group: string, id = label.toLowerCase()): SettingsItem => ({ id, label, group });
const headings = (v: SettingsView, id: string) => Array.from(v.el.querySelectorAll<HTMLElement>(`.zen-settings-panel[data-section="${id}"] .zen-settings-list-heading`));
const head = (v: SettingsView, id: string, name: string) => headings(v, id).find((h) => h.textContent!.startsWith(`${name} (`))!;
const shown = (v: SettingsView, id: string) => rows(v, id).filter((r) => !r.closest("[hidden]")).map((r) => r.dataset.item);
const GROUPED = () => [grouped("Alpha", "One"), grouped("Beta", "One"), grouped("Gamma", "Two"), grouped("Delta", "Two"), { id: "eps", label: "Eps", group: "Three" }];
const groupedFrame = (items: () => SettingsItem[] = GROUPED, extra: Partial<SettingsSection> = {}) => frame({ id: "g", label: "g", items, render: () => {}, ...extra });

test("group headings are disclosure buttons that carry the number of rows", async () => {
  const v = groupedFrame(() => [...GROUPED(), { id: "zeta", label: "Zeta", group: "Four" }]);
  await settle();
  expect(headings(v, "g").map((h) => h.textContent)).toEqual(["One (2)", "Two (2)", "Three (1)", "Four (1)"]);
  for (const h of headings(v, "g")) {
    expect(h.getAttribute("role") === "button" || h.tagName === "BUTTON").toBe(true);
    const body = v.el.querySelector<HTMLElement>(`#${h.getAttribute("aria-controls")}`)!;
    expect(body.getAttribute("role")).toBe("listbox");
    expect(body.getAttribute("aria-label")).toBe(h.textContent!.replace(/ \(\d+\)$/, ""));
  }
  expect(rows(v, "g")).toHaveLength(6);
  // a row without a group carries on the last one
  const w = groupedFrame(() => [...GROUPED(), { id: "zeta", label: "Zeta" }]);
  await settle();
  expect(w.el.querySelectorAll(".zen-settings-list-heading")[2].textContent).toBe("Three (2)");
  // a listbox holds only options and groups: no button inside one
  expect(v.el.querySelector('[role=listbox] button, [role=listbox] .zen-settings-list-heading')).toBeNull();
});

test("groups start folded except the one holding the selected item", async () => {
  const v = groupedFrame();
  await settle();
  expect(head(v, "g", "One").getAttribute("aria-expanded")).toBe("true");
  expect(head(v, "g", "Two").getAttribute("aria-expanded")).toBe("false");
  expect(head(v, "g", "Three").getAttribute("aria-expanded")).toBe("false");
  expect(shown(v, "g")).toEqual(["alpha", "beta"]);
  expect(rows(v, "g").find((r) => r.dataset.item === "gamma")!.closest("[hidden]")).not.toBeNull();
});

test("a click, Enter or Space on a heading folds and opens the group", async () => {
  const v = groupedFrame();
  await settle();
  head(v, "g", "Two").click();
  expect(shown(v, "g")).toEqual(["alpha", "beta", "gamma", "delta"]);
  expect(head(v, "g", "Two").getAttribute("aria-expanded")).toBe("true");
  head(v, "g", "Two").focus();
  key(head(v, "g", "Two"), "Enter");
  expect(shown(v, "g")).toEqual(["alpha", "beta"]);
  key(head(v, "g", "Two"), " ");
  expect(shown(v, "g")).toEqual(["alpha", "beta", "gamma", "delta"]);
  expect(rows(v, "g")[0].getAttribute("aria-selected")).toBe("true"); // folding and opening never select
});

test("left and right on a heading fold and open it", async () => {
  const v = groupedFrame();
  await settle();
  const two = head(v, "g", "Two");
  two.focus();
  key(two, "ArrowRight");
  expect(two.getAttribute("aria-expanded")).toBe("true");
  key(two, "ArrowRight");
  expect(two.getAttribute("aria-expanded")).toBe("true");
  key(two, "ArrowLeft");
  expect(two.getAttribute("aria-expanded")).toBe("false");
  expect(document.activeElement).toBe(two);
});

test("the arrow keys skip folded rows and stop at headings", async () => {
  const v = groupedFrame();
  await settle();
  const r = (id: string) => rows(v, "g").find((x) => x.dataset.item === id)!;
  r("alpha").focus();
  key(r("alpha"), "ArrowDown");
  expect(document.activeElement).toBe(r("beta"));
  key(r("beta"), "ArrowDown");
  expect(document.activeElement).toBe(head(v, "g", "Two")); // Gamma and Delta are folded
  expect(r("beta").getAttribute("aria-selected")).toBe("true"); // a heading is not selected
  key(head(v, "g", "Two"), "ArrowDown");
  expect(document.activeElement).toBe(head(v, "g", "Three"));
  key(head(v, "g", "Three"), "ArrowUp");
  key(head(v, "g", "Two"), "ArrowUp");
  expect(document.activeElement).toBe(r("beta"));
  head(v, "g", "Two").click(); // open it: its rows take part
  key(r("beta"), "ArrowDown");
  key(head(v, "g", "Two"), "ArrowDown");
  expect(document.activeElement).toBe(r("gamma"));
  expect(r("gamma").getAttribute("aria-selected")).toBe("true");
});

test("folding the group of the selected item keeps the selection and moves focus to the heading", async () => {
  const v = groupedFrame();
  await settle();
  const alpha = rows(v, "g")[0];
  alpha.focus();
  head(v, "g", "One").click();
  expect(alpha.getAttribute("aria-selected")).toBe("true");
  expect(detail(v, "g").textContent).toContain("Alpha");
  expect(document.activeElement).toBe(head(v, "g", "One"));
  // the list keeps one tab stop: the heading of the folded group
  expect(head(v, "g", "One").tabIndex).toBe(0);
  expect(rows(v, "g").every((x) => x.tabIndex === -1)).toBe(true);
});

test("choosing an item by open() opens its group", async () => {
  const v = groupedFrame();
  await settle();
  v.open("g", "eps");
  await settle();
  expect(head(v, "g", "Three").getAttribute("aria-expanded")).toBe("true");
  expect(shown(v, "g")).toContain("eps");
  expect(rows(v, "g").find((r) => r.dataset.item === "eps")!.getAttribute("aria-selected")).toBe("true");
});

test("which groups are open is kept while the frame lives, across redraws and section changes", async () => {
  const v = groupedFrame(GROUPED, {});
  await settle();
  head(v, "g", "Two").click();
  head(v, "g", "One").click();
  const again = () => v.show();
  again();
  await settle();
  expect(head(v, "g", "One").getAttribute("aria-expanded")).toBe("false");
  expect(head(v, "g", "Two").getAttribute("aria-expanded")).toBe("true");
  v.open("g");
  await settle();
  expect(head(v, "g", "One").getAttribute("aria-expanded")).toBe("false");
  expect(head(v, "g", "Two").getAttribute("aria-expanded")).toBe("true");
});

test("a list without groups is unchanged", async () => {
  const v = frame(listSection("plain", ["Alpha", "Beta"], { heading: "Group" }));
  await settle();
  const list = v.el.querySelector<HTMLElement>('.zen-settings-panel[data-section="plain"] .zen-settings-list')!;
  expect(list.getAttribute("role")).toBe("listbox");
  expect(list.querySelector("button")).toBeNull();
  expect(Array.from(list.children).map((c) => c.getAttribute("role"))).toEqual(["presentation", "option", "option"]);
  expect(rows(v, "plain").map((r) => r.closest("[hidden]"))).toEqual([null, null]);
});

test("rows before the first group sit outside any group and stay shown", async () => {
  const v = groupedFrame(() => [{ id: "all", label: "All" }, ...GROUPED()]);
  await settle();
  expect(shown(v, "g")[0]).toBe("all");
  expect(headings(v, "g").map((h) => h.textContent)).toEqual(["One (2)", "Two (2)", "Three (1)"]);
});

test("two-column frame", async () => {
  const v = frame(listSection("things", ["Alpha", "Beta", "Gamma", "Delta"]), { id: "old", label: "Old", el: Object.assign(document.createElement("p"), { textContent: "legacy" }) });
  await settle();
  // the section list and its panel: a listbox on the left, the detail on the right
  const panel = v.el.querySelector<HTMLElement>('.zen-settings-panel[data-section="things"]')!;
  const list = panel.querySelector<HTMLElement>("[role=listbox]")!;
  expect(list.getAttribute("aria-label")).toBe("things");
  expect(panel.querySelector(".zen-settings-cols")!.firstElementChild).toBe(list);
  expect(list.nextElementSibling).toBe(detail(v, "things"));
  expect(rows(v, "things").map((r) => r.querySelector(".zen-settings-item-label")!.textContent)).toEqual(["Alpha", "Beta", "Gamma", "Delta"]);
  expect(rows(v, "things")[1].querySelector(".zen-settings-item-note")!.textContent).toBe("Off");
  expect(rows(v, "things")[2].getAttribute("aria-disabled")).toBe("true");
  // the first item is selected; the right column has its title as h3 and its content
  expect(rows(v, "things")[0].getAttribute("aria-selected")).toBe("true");
  expect(rows(v, "things")[1].getAttribute("aria-selected")).toBe("false");
  expect(detail(v, "things").querySelector("h3")!.textContent).toBe("Alpha");
  expect(detail(v, "things").textContent).toContain("about alpha");
  // click selects; a disabled row does not
  rows(v, "things")[3].click();
  expect(detail(v, "things").querySelector("h3")!.textContent).toBe("Delta");
  expect(detail(v, "things").textContent).not.toContain("about alpha");
  rows(v, "things")[2].click();
  expect(detail(v, "things").querySelector("h3")!.textContent).toBe("Delta");
  // arrows move through the enabled rows, selecting and focusing; Home/End; Enter selects
  rows(v, "things")[0].focus();
  key(list, "ArrowDown");
  expect(document.activeElement).toBe(rows(v, "things")[1]);
  expect(rows(v, "things")[1].getAttribute("aria-selected")).toBe("true");
  key(list, "ArrowDown"); // skips the disabled Gamma
  expect(document.activeElement).toBe(rows(v, "things")[3]);
  key(list, "ArrowDown"); // stops at the end
  expect(document.activeElement).toBe(rows(v, "things")[3]);
  key(list, "Home");
  expect(document.activeElement).toBe(rows(v, "things")[0]);
  key(list, "End");
  expect(document.activeElement).toBe(rows(v, "things")[3]);
  key(list, "ArrowUp");
  key(list, "Enter");
  expect(detail(v, "things").querySelector("h3")!.textContent).toBe("Beta");
  // roving tab stop
  expect(rows(v, "things").map((r) => r.tabIndex)).toEqual([-1, 0, -1, -1]);
  // old sections give their element, shown in the right column under the section title
  tab(v, "old").click();
  const old = v.el.querySelector<HTMLElement>('.zen-settings-panel[data-section="old"]')!;
  expect(old.querySelector("h2")!.textContent).toBe("Old");
  expect(old.textContent).toContain("legacy");
  expect(old.querySelector("[role=listbox]")).toBeNull();
});

test("two-column frame: the selected item is remembered per section for the session", async () => {
  const v = frame(listSection("a", ["Alpha", "Beta"]), listSection("b", ["One", "Two"]));
  await settle();
  rows(v, "a")[1].click();
  tab(v, "b").click();
  await settle();
  rows(v, "b")[1].click();
  tab(v, "a").click();
  await settle();
  v.show(); // the page is shown again: lists re-read, selection kept
  await settle();
  expect(rows(v, "a").map((r) => r.getAttribute("aria-selected"))).toEqual(["false", "true"]);
  expect(rows(v, "b").map((r) => r.getAttribute("aria-selected"))).toEqual(["false", "true"]);
  expect(detail(v, "a").querySelector("h3")!.textContent).toBe("Beta");
});

test("two-column frame: stacks below 720 px, an empty list shows its empty text, a section can say which item is current", async () => {
  let fire: (w: number) => void = () => {};
  vi.stubGlobal("ResizeObserver", class { constructor(cb: (e: unknown[]) => void) { fire = (w) => cb([{ contentRect: { width: w } }]); } observe() {} disconnect() {} });
  const picked: string[] = [];
  const v = frame(
    listSection("empty", [], { empty: "Nothing here." }),
    listSection("cur", ["Alpha", "Beta"], { current: () => "beta", onPick: (i) => picked.push(i.id) }),
  );
  await settle();
  expect(v.el.classList.contains("zen-settings-narrow")).toBe(false);
  fire(700);
  expect(v.el.classList.contains("zen-settings-narrow")).toBe(true);
  fire(721);
  expect(v.el.classList.contains("zen-settings-narrow")).toBe(false);
  // the empty text is in the left column, where the items would be, like every section; the right column is empty
  const emptyList = v.el.querySelector<HTMLElement>('[data-section="empty"] [role=listbox]')!;
  expect(emptyList.querySelector(".zen-settings-empty")!.textContent).toBe("Nothing here.");
  expect(detail(v, "empty").textContent).toBe("");
  expect(rows(v, "empty")).toHaveLength(0);
  tab(v, "cur").click();
  await settle();
  expect(rows(v, "cur").map((r) => r.getAttribute("aria-selected"))).toEqual(["false", "true"]); // current() wins over "first"
  expect(picked).toEqual([]); // not picked by the frame itself
  rows(v, "cur")[0].click();
  expect(picked).toEqual(["alpha"]);
});

test("two-column frame: open() selects a section and an item; a section's content can ask the frame to read again; text is never HTML", async () => {
  let names = ["<b>x</b>", "y"];
  const v = frame(listSection("a", ["Alpha"]), {
    id: "b", label: "b",
    items: () => names.map((n) => ({ id: n, label: n })),
    render: (item, right) => {
      const b = document.createElement("button");
      b.textContent = "go";
      b.addEventListener("click", () => { names = ["y", "z"]; b.dispatchEvent(new CustomEvent("zen-settings-reload", { bubbles: true, detail: {} })); });
      right.append(b);
      void item;
    },
  });
  await settle();
  v.open("b", "y");
  await settle();
  expect(tab(v, "b").getAttribute("aria-current")).toBe("true");
  expect(rows(v, "b")[1].getAttribute("aria-selected")).toBe("true");
  expect(rows(v, "b")[0].querySelector("b")).toBeNull();
  detail(v, "b").querySelector("button")!.click();
  await settle();
  expect(rows(v, "b").map((r) => r.dataset.item)).toEqual(["y", "z"]);
  expect(rows(v, "b")[0].getAttribute("aria-selected")).toBe("true"); // the selection stays
});

// ---- 3: appearance

test("appearance items", async () => {
  const extra = Object.assign(document.createElement("div"), { className: "extra", textContent: "Left / Right" });
  extra.setAttribute("aria-label", "Navigation");
  const v = frame(appearanceSection(() => document, [extra]));
  await settle();
  expect(rows(v, "appearance").map((r) => r.querySelector(".zen-settings-item-label")!.textContent)).toEqual(["Theme", "Navigation"]);
  expect(rows(v, "appearance")[0].getAttribute("aria-selected")).toBe("true");
  expect(detail(v, "appearance").querySelector("h3")!.textContent).toBe("Theme");
  const preview = () => detail(v, "appearance").querySelector<HTMLElement>(".zen-theme-preview")!;
  const radios = () => Array.from(detail(v, "appearance").querySelectorAll<HTMLElement>('[role="radiogroup"] [role=radio]'));
  expect(radios().map((r) => r.textContent)).toEqual(["System", "Light", "Dark"]);
  expect(radios()[0].getAttribute("aria-checked")).toBe("true");
  expect(preview().dataset.theme).toBe("system");
  expect(preview().querySelector("h4, .zen-theme-preview-title")).not.toBeNull();
  expect(preview().querySelector("a")).not.toBeNull();
  expect(preview().querySelector("code")).not.toBeNull();
  expect(preview().querySelector("p")).not.toBeNull();
  expect(detail(v, "appearance").querySelector(".extra")).toBeNull(); // Navigation is its own item
  // choosing a theme applies it, remembers it, and the preview follows
  radios()[2].click();
  expect(document.documentElement.dataset.theme).toBe("dark");
  expect(localStorage.getItem(THEME_KEY)).toBe("dark");
  expect(preview().dataset.theme).toBe("dark");
  expect(radios()[2].getAttribute("aria-checked")).toBe("true");
  // the arrow keys move through the radios
  radios()[2].focus();
  key(radios()[2].parentElement!, "ArrowLeft");
  key(radios()[1].parentElement!, "ArrowLeft");
  expect(storedTheme()).toBe("system");
  expect(document.documentElement.dataset.theme).toBeUndefined();
  expect(preview().dataset.theme).toBe("system");
  // the second item is the extra row
  rows(v, "appearance")[1].click();
  expect(detail(v, "appearance").querySelector("h3")!.textContent).toBe("Navigation");
  expect(detail(v, "appearance").querySelector(".extra")).toBe(extra);
  expect(detail(v, "appearance").querySelector(".zen-theme-preview")).toBeNull();
  // showing the page again reads the stored theme (another window changed it)
  rows(v, "appearance")[0].click();
  localStorage.setItem(THEME_KEY, "light");
  v.show();
  await settle();
  expect(radios()[1].getAttribute("aria-checked")).toBe("true");
  expect(preview().dataset.theme).toBe("light");
});

test("appearance items: only Theme without extra rows; an unlabelled row is named by its title", async () => {
  const alone = frame(appearanceSection(() => document));
  await settle();
  expect(rows(alone, "appearance").map((r) => r.querySelector(".zen-settings-item-label")!.textContent)).toEqual(["Theme"]);
  document.body.replaceChildren();
  const titled = document.createElement("div");
  titled.innerHTML = '<span class="zen-navside-title">Sidebar</span>';
  const v = frame(appearanceSection(() => document, [titled]));
  await settle();
  expect(rows(v, "appearance").map((r) => r.querySelector(".zen-settings-item-label")!.textContent)).toEqual(["Theme", "Sidebar"]);
});

test("the frame says which section shows, for the footer's Export state", async () => {
  const v = frame(listSection("a", ["One"]), listSection("export", ["Website"]));
  await settle();
  const seen: string[] = [];
  v.el.addEventListener("zen-settings-section", (e) => seen.push((e as CustomEvent<{ section: string }>).detail.section));
  expect(v.current()).toBe("a");
  tab(v, "export").click();
  expect(v.current()).toBe("export");
  v.open("a");
  expect(seen).toEqual(["export", "a"]);
});

// ---- 8: developer

test("developer section", async () => {
  const openConsole = vi.fn();
  const v = frame(developerSection({ openConsole }));
  await settle();
  expect(rows(v, "developer").map((r) => r.textContent)).toEqual(["Console"]);
  const d = detail(v, "developer");
  const box = d.querySelector<HTMLInputElement>("input[type=checkbox]")!;
  expect(d.textContent).toContain("Show Console in the Inspector");
  expect(d.textContent).not.toContain("Show developer tab");
  expect(d.querySelector("p")!.textContent!.length).toBeGreaterThan(10); // one line on what the Console shows
  const open = Array.from(d.querySelectorAll("button")).find((b) => b.textContent!.includes("Open Console"))!;
  expect(open.title).toContain("⌥⌘J");
  // off: nothing to open
  expect(box.checked).toBe(false);
  expect(open.disabled).toBe(true);
  box.checked = true;
  box.dispatchEvent(new Event("change"));
  expect(developerEnabled()).toBe(true);
  expect(localStorage.getItem(DEV_KEY)).not.toBeNull(); // the same storage key
  expect(open.disabled).toBe(false);
  open.click();
  expect(openConsole).toHaveBeenCalledTimes(1);
  box.checked = false;
  box.dispatchEvent(new Event("change"));
  expect(developerEnabled()).toBe(false);
  expect(open.disabled).toBe(true);
  // the page reads the setting again when shown
  localStorage.setItem(DEV_KEY, "1");
  v.show();
  await settle();
  expect(detail(v, "developer").querySelector<HTMLInputElement>("input[type=checkbox]")!.checked).toBe(true);
});

// ---- one heading per group, however the rows come

test("rows of one group that are not next to each other go under one heading, in order", async () => {
  const items = () => [grouped("Alpha", "One"), grouped("Gamma", "Two"), grouped("Beta", "One"), grouped("Delta", "Two"), grouped("Eps", "One")];
  const v = groupedFrame(items);
  await settle();
  expect(headings(v, "g").map((h) => h.textContent)).toEqual(["One (3)", "Two (2)"]);
  expect(rows(v, "g").map((r) => r.dataset.item)).toEqual(["alpha", "beta", "eps", "gamma", "delta"]);
  expect(shown(v, "g")).toEqual(["alpha", "beta", "eps"]); // One holds the selection: open; Two folded
  // keyboard order follows the page
  const r = (id: string) => rows(v, "g").find((x) => x.dataset.item === id)!;
  r("eps").focus();
  key(r("eps"), "ArrowDown");
  expect(document.activeElement).toBe(head(v, "g", "Two"));
  head(v, "g", "Two").click();
  expect(shown(v, "g")).toEqual(["alpha", "beta", "eps", "gamma", "delta"]);
  key(head(v, "g", "Two"), "ArrowDown");
  expect(document.activeElement).toBe(r("gamma"));
  // folding One hides all three of its rows
  head(v, "g", "One").click();
  expect(shown(v, "g")).toEqual(["gamma", "delta"]);
});

test("rows before the first group stay on top, and rows without a group join the group before them", async () => {
  const v = groupedFrame(() => [{ id: "all", label: "All" }, grouped("Alpha", "One"), grouped("Gamma", "Two"), { id: "loose", label: "Loose" }, grouped("Beta", "One")]);
  await settle();
  expect(rows(v, "g").map((r) => r.dataset.item)).toEqual(["all", "alpha", "beta", "gamma", "loose"]);
  expect(headings(v, "g").map((h) => h.textContent)).toEqual(["One (2)", "Two (2)"]);
  expect(rows(v, "g")[0].closest(".zen-settings-group")!.previousElementSibling!.classList.contains("zen-settings-list-heading")).toBe(false);
});

test("the first enabled item is chosen from the grouped order", async () => {
  const v = groupedFrame(() => [grouped("Gamma", "Two"), grouped("Alpha", "One"), grouped("Delta", "Two")]);
  await settle();
  expect(rows(v, "g")[0].dataset.item).toBe("gamma");
  expect(rows(v, "g")[0].getAttribute("aria-selected")).toBe("true");
});

test("a group heading's name and count are separate spans, the text is unchanged", async () => {
  const v = groupedFrame();
  await settle();
  const h = head(v, "g", "One");
  expect(h.textContent).toBe("One (2)");
  expect(h.querySelector(".zen-settings-group-name")!.textContent).toBe("One");
  expect(h.querySelector(".zen-settings-group-count")!.textContent).toBe("(2)");
});
