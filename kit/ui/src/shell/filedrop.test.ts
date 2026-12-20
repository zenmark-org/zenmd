// @vitest-environment happy-dom
// Dropping a folder or file on the window (app/file-drop): the root is the drop target and shows "Drop to open".
import { afterEach, expect, test } from "vitest";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { DROP_ACTIVE_CLASS, DROP_TARGET_ATTR, installFileDrop } from "./filedrop";

const css = readFileSync(resolve(__dirname, "filedrop.css"), "utf8");
afterEach(() => { document.body.innerHTML = ""; });

test("installFileDrop sets the attribute and adds one hidden label; uninstall removes both", () => {
  expect(DROP_TARGET_ATTR).toBe("data-file-drop-target");
  expect(DROP_ACTIVE_CLASS).toBe("file-drop-target-active");
  const root = document.createElement("div");
  document.body.append(root);
  const off = installFileDrop(root);
  expect(root.hasAttribute(DROP_TARGET_ATTR)).toBe(true);
  const labels = root.querySelectorAll(".zen-file-drop");
  expect(labels.length).toBe(1);
  expect(labels[0].textContent).toBe("Drop to open");
  expect(labels[0].getAttribute("aria-hidden")).toBe("true");
  off();
  expect(root.hasAttribute(DROP_TARGET_ATTR)).toBe(false);
  expect(root.querySelector(".zen-file-drop")).toBeNull();
});

const rule = (sel: string) => css.match(new RegExp(`${sel.replace(/[.\-]/g, "\\$&")}\\s*\\{[^}]*\\}`))?.[0] ?? "";

test("the label shows only under the active class, with tokens only and no transition", () => {
  expect(rule(".zen-file-drop")).toMatch(/display:\s*none/);
  expect(rule(".zen-file-drop")).toMatch(/pointer-events:\s*none/);
  expect(rule(".file-drop-target-active > .zen-file-drop")).toMatch(/display:\s*(flex|block)/);
  expect(css).not.toMatch(/#[0-9a-fA-F]{3,8}\b|rgb\(|hsl\(/);
  expect(css).not.toMatch(/transition|animation/);
});
