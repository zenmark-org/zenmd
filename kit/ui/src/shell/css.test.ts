import { expect, test } from "vitest";
import { readFileSync } from "node:fs";

const shellCss = readFileSync(new URL("../styles/shell.css", import.meta.url), "utf8");

// UI consistency (docs/wiki/UI.md): empty states in the panel are the panel's own (.zen-panel-empty), never restyled per tab.
test("the Console has no empty-state padding of its own", () => {
  expect(shellCss).not.toMatch(/\.zen-dev-empty|\.zen-console-hint/);
});

// The top bar's icons stay at the right edge whatever else is hidden (Settings hides the breadcrumb, which used to
// push them there): the group pushes itself right.
test("the top bar's action group is right-aligned on its own", () => {
  const rule = shellCss.match(/\.zen-top-actions\s*\{[^}]*\}/)?.[0] ?? "";
  expect(rule).toMatch(/margin-left:\s*auto/);
});

// Settings list headings: one prominent style for every kind (button or plain), the count quiet, rows under a folding group indented.
const settingsCss = readFileSync(new URL("./settings.css", import.meta.url), "utf8");
const ruleOf = (sel: string) => settingsCss.match(new RegExp(`^${sel.replace(/[.\\[\]()]/g, "\\$&")}\\s*\\{[^}]*\\}`, "m"))?.[0] ?? "";

test("the Settings list heading is 600 13px in --fg, for both kinds", () => {
  const rule = ruleOf(".zen-settings-list-heading");
  expect(rule).toMatch(/font:\s*600 13px\/1\.4 var\(--font-ui\)/);
  expect(rule).toMatch(/color:\s*var\(--fg\)/);
  expect(settingsCss).not.toMatch(/\.zen-settings-list-heading\s*\{[^}]*11px/);
});

test("the group count is quiet", () => {
  const rule = ruleOf(".zen-settings-group-count");
  expect(rule).toMatch(/font-weight:\s*400/);
  expect(rule).toMatch(/color:\s*var\(--fg-muted\)/);
});

test("groups have space above, none above the first; the button heading hovers like a row", () => {
  expect(settingsCss).toMatch(/margin-top:\s*var\(--space-2\)/);
  expect(settingsCss).toMatch(/:first-child/);
  expect(ruleOf("button.zen-settings-list-heading:hover")).toMatch(/background:\s*var\(--btn-bg\)/);
});

test("rows in a folding group are indented with padding, not margin", () => {
  const rule = settingsCss.split("}").map((r) => r.trim()).find((r) => /\.zen-settings-list-heading \+ \.zen-settings-group\s+\.zen-settings-item\s*\{/.test(r)) ?? "";
  expect(rule).toMatch(/padding-left:/);
  expect(rule).not.toMatch(/margin/);
});
