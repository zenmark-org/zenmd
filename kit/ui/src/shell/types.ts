import type { KitHost, Page, Workspace } from "../host";

export type AppState = {
  workspace: Workspace | null; path: string; anchor: string;
  /** "edit" only in an editor window (ui/editor-window); the main window always reads. */
  mode: "read" | "edit";
  page?: Page;       // set by ui/page after a load
  dirty?: boolean;   // set by ui/editor
  /** Short labels plugins put after a page's title in the sidebar (ctx.badge), by page path. */
  badges?: Record<string, string>;
};
export type Store = { get(): AppState; set(p: Partial<AppState>): void; subscribe(fn: (s: AppState) => void): () => void };
export type Slots = { nav: HTMLElement; breadcrumb: HTMLElement; actions: HTMLElement; main: HTMLElement };
export type Ctx = {
  api: KitHost; store: Store; navigate(path: string, anchor?: string): void;
  /** The product's name: the suffix of the window title ("Page — Zenmark"). */
  brand: string;
  /** Shows the New Page dialog for a new page in `folder` ("" or ending in "/"); the sidebar menu's New Page Here… is left out without it. */
  newPage?(folder: string): void;
  /** Shows the Add Section dialog for the open folder; the sidebar menu of the home page has Add Section… only with it. */
  addSection?(): void;
  /** Shows the New Term dialog for a glossary folder ("" for the top level); the glossary page's button and the sidebar menu's New Term… are left out without it.
   * With `term` (the selection menu's New Glossary Term…) the dialog starts with that text and offers the other glossaries. */
  newTerm?(folder: string, term?: string): void;
  /** Shows an image of the open folder over the window in the image view (ui/image-zoom); the Files view opens images with it. */
  zoomImage?(src: string, alt: string): void;
  /** Shows the page's Find bar with query, at its nth match, once the page on screen is the one asked for (ui/folder-search). */
  findOnPage?(query: string, nth: number, o: { case: boolean; word: boolean }): void;
};
/** The features an app can have (kit/assembly's catalog, in its order). `reader`, `nav` and `editor` are mounted as features; the others are gated where they act. */
export const FEATURE_IDS = ["reader", "nav", "find", "editor", "inspector", "print", "export", "newsite", "developer", "updates", "agents"] as const;
export type FeatureId = (typeof FEATURE_IDS)[number];
export type Feature = { id: FeatureId; mount(slots: Slots, ctx: Ctx): () => void }; // returns unmount
