// Every click on an anchor in the page is intercepted: the webview never navigates.
import { hasFeature } from "../host";
import type { Ctx } from "../shell/types";

const SCHEME = /^[a-z][a-z0-9+.-]*:/i;
const OPENABLE = /^(https?|mailto):/i;

export function handleLinkClick(e: MouseEvent, ctx: Ctx): void {
  // A glossary page's New Term… button (a layout button, not a link): the host asks for the term.
  const add = (e.target as Element | null)?.closest?.<HTMLElement>('[data-zen-action="new-term"]');
  if (add) {
    e.preventDefault();
    if (hasFeature(ctx.api, "editor") && ctx.newTerm) ctx.newTerm(add.getAttribute("data-folder") ?? "");
    return;
  }
  const a = (e.target as Element | null)?.closest?.("a");
  if (!a) return;
  e.preventDefault();
  // Layout chrome (e.g. the docs layout's "Edit this page") asks for an action.
  if (a.getAttribute("data-zen-action") === "edit") {
    if (!hasFeature(ctx.api, "editor")) return; // a read-only app has nothing to edit with
    const { path } = ctx.store.get();
    if (path) void ctx.api.openEditor(path).catch((err) => console.error(`zen: could not edit ${path}`, err));
    return;
  }
  const kind = a.getAttribute("data-zen-link");
  const href = a.getAttribute("href") ?? "";
  // A download link (a file of the folder, served by /_ws/): the app shows the file in Finder, it never navigates.
  if (a.hasAttribute("download") && href.startsWith("/_ws/")) {
    const path = workspacePath(href);
    if (path !== null && typeof ctx.api.revealInFinder === "function") {
      void ctx.api.revealInFinder(path).catch((err) => console.error(`zen: could not reveal ${path}`, err));
    }
    return;
  }
  if (kind === "broken") return;
  if (kind === "internal") {
    ctx.navigate(a.getAttribute("data-path") ?? "", a.getAttribute("data-anchor") ?? "");
    return;
  }
  if (kind === "external" || SCHEME.test(href)) {
    if (OPENABLE.test(href)) void ctx.api.openExternal(href).catch((err) => console.error("zen: openExternal failed", err));
    return;
  }
  if (href.startsWith("#") && href.length > 1) ctx.navigate(ctx.store.get().path, decodeURIComponent(href.slice(1)));
}

/** The workspace path of a "/_ws/<path>?v=…" URL, or null when it is not a clean path inside the folder. */
function workspacePath(href: string): string | null {
  const rest = href.slice("/_ws/".length).split(/[?#]/, 1)[0];
  if (rest === "") return null;
  try {
    const parts = rest.split("/").map(decodeURIComponent);
    if (parts.some((p) => p === "" || p === "." || p === ".." || p.includes("\\"))) return null;
    return parts.join("/");
  } catch {
    return null; // a bad escape
  }
}
