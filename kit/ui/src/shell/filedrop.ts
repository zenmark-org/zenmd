// Dropping a folder or a markdown file on the window opens it (app/file-drop). The Wails runtime sends a file drop to
// Go only over an element with data-file-drop-target, and adds file-drop-target-active to it while a file drag hovers.
import "./filedrop.css";

export const DROP_TARGET_ATTR = "data-file-drop-target";
export const DROP_ACTIVE_CLASS = "file-drop-target-active";

/** Marks root as the window's file drop target and adds the "Drop to open" state; returns an uninstall. */
export function installFileDrop(root: HTMLElement): () => void {
  root.setAttribute(DROP_TARGET_ATTR, "");
  const layer = document.createElement("div");
  layer.className = "zen-file-drop";
  layer.setAttribute("aria-hidden", "true");
  const label = document.createElement("span");
  label.textContent = "Drop to open";
  layer.append(label);
  root.append(layer);
  return () => {
    root.removeAttribute(DROP_TARGET_ATTR);
    root.classList.remove(DROP_ACTIVE_CLASS);
    layer.remove();
  };
}
