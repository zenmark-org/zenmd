// @vitest-environment happy-dom
// The sidebar's error mark: a page with structure errors (never warnings or suggestions) is marked in both views.
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { createFakeApi } from "../../../../apps/zenmark/frontend/src/api/fake";
import type { NavNode, Workspace } from "../host";
import { createStore } from "../shell/store";
import type { Ctx, Slots } from "../shell/types";
import { item } from "./fixtures";
import { navFeature } from "./index";
import { renderTree } from "./tree";

const p = (title: string, path: string, children: NavNode[] = []): NavNode => ({ title, path, kind: "page", children });
const ws = (): Workspace => ({ root: "/docs", name: "docs", home: "README.md", tree: [p("Home", "README.md", [p("Alpha", "guides/alpha.md"), p("Beta", "guides/beta.md")])] });
let unmount: (() => void) | undefined;
afterEach(() => { unmount?.(); unmount = undefined; });
beforeEach(() => { localStorage.clear(); document.body.replaceChildren(); });
const tick = async () => { for (let i = 0; i < 4; i++) await Promise.resolve(); };
const marks = (host: HTMLElement) => Array.from(host.querySelectorAll<HTMLElement>(".zen-nav-problem")).map((m) => m.closest<HTMLElement>("[role=treeitem]")!.dataset.path);

function mount(api: ReturnType<typeof createFakeApi>, store = createStore({ workspace: ws(), path: "README.md" })) {
  const ctx: Ctx = { api, store, brand: "Zenmark", navigate: (path) => store.set({ path }), newPage: () => {} };
  const slot = () => document.body.appendChild(document.createElement("div"));
  const slots: Slots = { nav: slot(), breadcrumb: slot(), actions: slot(), main: slot() };
  unmount = navFeature.mount(slots, ctx);
  return { nav: slots.nav, store };
}

test("renderTree marks the pages in `problems`, with a text label", () => {
  const host = document.body.appendChild(document.createElement("div"));
  renderTree(host, [p("A", "a.md"), p("B", "b.md")], { current: "", onOpen() {}, onToggle() {}, expanded: new Set(), problems: new Set(["b.md"]) });
  expect(marks(host)).toEqual(["b.md"]);
  const m = host.querySelector<HTMLElement>(".zen-nav-problem")!;
  expect(m.textContent).toBe("!");
  expect(m.getAttribute("role")).toBe("img");
  expect(m.getAttribute("aria-label")).toBe("Structure errors");
  expect(m.title).toMatch(/Problems/);
});

test("the Pages view marks what the engine lists as having structure errors", async () => {
  const api = createFakeApi() as ReturnType<typeof createFakeApi> & { structureErrors: ReturnType<typeof vi.fn> };
  api.structureErrors = vi.fn(() => Promise.resolve(["guides/beta.md"]));
  const { nav } = mount(api);
  await tick();
  expect(api.structureErrors).toHaveBeenCalledTimes(1);
  expect(marks(nav)).toEqual(["guides/beta.md"]);
  expect(item(nav, "guides/alpha.md").querySelector(".zen-nav-problem")).toBeNull();
});

test("the mark is asked for again when the folder changes, and goes when the errors do", async () => {
  const api = createFakeApi() as ReturnType<typeof createFakeApi> & { structureErrors: ReturnType<typeof vi.fn> };
  api.structureErrors = vi.fn().mockResolvedValueOnce(["guides/beta.md"]).mockResolvedValue([]);
  const { nav, store } = mount(api);
  await tick();
  expect(marks(nav)).toEqual(["guides/beta.md"]);
  store.set({ workspace: { ...ws() } });
  await tick();
  expect(api.structureErrors).toHaveBeenCalledTimes(2);
  expect(marks(nav)).toEqual([]);
});

test("a failing or missing structureErrors leaves the tree unmarked", async () => {
  const api = createFakeApi() as unknown as { structureErrors?: unknown };
  delete api.structureErrors;
  const { nav } = mount(api as ReturnType<typeof createFakeApi>);
  await tick();
  expect(marks(nav)).toEqual([]);
  unmount?.(); document.body.replaceChildren();
  const bad = createFakeApi() as ReturnType<typeof createFakeApi> & { structureErrors: unknown };
  bad.structureErrors = () => Promise.reject(new Error("no"));
  const m = mount(bad);
  await tick();
  expect(marks(m.nav)).toEqual([]);
});
