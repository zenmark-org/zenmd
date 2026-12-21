// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { AGENT_NOT_ALLOWED, createSettingsFrame, type AgentInfo, type AgentOutput, type AgentRequest, type SettingsView } from "@zenmd/kit";
import { createAgentsSection, setupCommand, type AgentsApi } from "./agents";

const CLAUDE: AgentInfo = { id: "claude", command: "/opt/homebrew/bin/claude -p --restricted --tools", found: true, default: true, allowed: true, preset: true, kind: "preset" };
const LOCAL: AgentInfo = { id: "local", command: "/opt/my-agent --stdin (env: MY_AGENT_HOME)", found: true, default: false, allowed: false, preset: false, kind: "run" };
const GONE: AgentInfo = { id: "gone", command: "/nowhere/agent", found: false, default: false, allowed: false, preset: false, kind: "run" };
const MLX: AgentInfo = { id: "mlx", command: "http://127.0.0.1:8080 (model qwen)", found: true, default: false, allowed: false, preset: false, kind: "endpoint", endpoint: "http://127.0.0.1:8080", model: "qwen", maxTokens: 8192 };
const DOWN: AgentInfo = { id: "down", command: "http://localhost:11434", found: false, default: false, allowed: false, preset: false, kind: "endpoint", endpoint: "http://localhost:11434", model: "", maxTokens: 4096 };

let list: AgentInfo[];
let listeners: Set<(e: AgentOutput) => void>;
let asked: [string, AgentRequest][];
let api: AgentsApi & { fail: Error | null };
let views: SettingsView[] = [];

beforeEach(() => {
  list = [CLAUDE, LOCAL, GONE].map((a) => ({ ...a }));
  listeners = new Set();
  asked = [];
  const a: AgentsApi & { fail: Error | null } = {
    fail: null,
    async agents() {
      if (a.fail) throw a.fail;
      return list.map((x) => ({ ...x }));
    },
    async allowAgent(id) { list.find((x) => x.id === id)!.allowed = true; },
    async forgetAgent(id) { list.find((x) => x.id === id)!.allowed = false; },
    async setDefaultAgent(id) { for (const x of list) x.default = x.id === id; },
    async agentPrompt(r) { return `PROMPT: ${r.text}`; },
    async askAgent(id, r) {
      asked.push([id, r]);
      if (!list.find((x) => x.id === id)!.allowed) throw new Error(AGENT_NOT_ALLOWED);
      return "run1";
    },
    async cancelAgent() {},
    openConfig: vi.fn(async () => undefined),
    on: (_e: "agent:output", fn: (e: AgentOutput) => void) => { listeners.add(fn); return () => listeners.delete(fn); },
  };
  api = a;
});
afterEach(() => { views.forEach((v) => v.destroy()); views = []; document.body.replaceChildren(); });

const settle = async () => { for (let i = 0; i < 8; i++) await new Promise((r) => setTimeout(r, 0)); };
async function make(o: { editor?: boolean; folder?: string } = {}) {
  const s = createSettingsFrame([createAgentsSection({ api, canOpenConfig: () => o.editor ?? true, folder: () => o.folder ?? "" })]);
  views.push(s);
  document.body.append(s.el);
  s.show();
  s.el.querySelector<HTMLButtonElement>('.zen-settings-section[data-section="agents"]')!.click();
  await settle();
  return s;
}
const panel = (s: SettingsView) => s.el.querySelector<HTMLElement>('.zen-settings-panel[data-section="agents"]')!;
const rows = (s: SettingsView) => Array.from(panel(s).querySelectorAll<HTMLElement>("[role=option]"));
const detail = (s: SettingsView) => panel(s).querySelector<HTMLElement>(".zen-settings-detail")!;
const button = (s: SettingsView, action: string) => detail(s).querySelector<HTMLButtonElement>(`button[data-action="${action}"]`);
const status = (s: SettingsView) => detail(s).querySelector<HTMLElement>(".zen-settings-status")!;
const emit = (text: string, done = false, error = "") => listeners.forEach((fn) => fn({ id: "run1", text, done, error }));

// Behaviour 30: the agents are the items on the left; the right has the command, whether it was found, and the actions.
test("lists the agents on the left, with the default marked and a missing program noted", async () => {
  const s = await make();
  expect(s.el.querySelector('.zen-settings-section[data-section="agents"]')!.textContent).toBe("Agents");
  expect(rows(s).map((r) => [r.dataset.item, r.querySelector(".zen-settings-item-note")?.textContent ?? ""])).toEqual([
    ["claude", "Default"], ["gone", "Not found"], ["local", ""],
  ]);
  expect(detail(s).querySelector("h3")!.textContent).toBe("claude");
});

test("the right column: the command, found or not, and the four actions", async () => {
  const s = await make();
  expect(detail(s).textContent).toContain("/opt/homebrew/bin/claude -p --restricted");
  expect(detail(s).textContent).toContain("Found");
  expect(button(s, "default")!.textContent).toBe("Use as Default");
  expect(button(s, "default")!.disabled).toBe(true); // it is the default already
  expect(button(s, "test")!.textContent).toBe("Test");
  expect(button(s, "forget")!.textContent).toBe("Forget Permission");
  expect(button(s, "forget")!.disabled).toBe(false);
  expect(button(s, "config")!.textContent).toBe("Open config.yml");
  rows(s).find((r) => r.dataset.item === "gone")!.click();
  expect(detail(s).textContent).toContain("Not found");
  expect(button(s, "test")!.disabled).toBe(true);
  expect(button(s, "forget")!.disabled).toBe(true); // nothing was allowed
  rows(s).find((r) => r.dataset.item === "local")!.click();
  expect(detail(s).textContent).toMatch(/tools of its own/); // a custom command: Zenmark cannot prevent it
  expect(button(s, "default")!.disabled).toBe(false);
});

test("Use as Default makes it the default and the list shows it", async () => {
  const s = await make();
  rows(s).find((r) => r.dataset.item === "local")!.click();
  button(s, "default")!.click();
  await settle();
  expect(list.map((a) => [a.id, a.default])).toEqual([["claude", false], ["local", true], ["gone", false]]);
  expect(rows(s).find((r) => r.dataset.item === "local")!.textContent).toContain("Default");
  expect(rows(s).find((r) => r.dataset.item === "local")!.getAttribute("aria-selected")).toBe("true");
});

test("Forget Permission forgets it", async () => {
  const s = await make();
  button(s, "forget")!.click();
  await settle();
  expect(list[0].allowed).toBe(false);
  expect(button(s, "forget")!.disabled).toBe(true);
  expect(status(s).textContent).toContain("asked again");
});

test("Test sends a fixed sentence and shows the answer", async () => {
  const s = await make();
  button(s, "test")!.click();
  await settle();
  expect(asked).toHaveLength(1);
  expect(asked[0][0]).toBe("claude");
  expect(asked[0][1].action).toBe("ask");
  expect(asked[0][1].text.length).toBeGreaterThan(0);
  emit("Ready");
  emit(" to go", true);
  await settle();
  expect(status(s).textContent).toContain("Ready to go");
  expect(status(s).getAttribute("role")).toBe("status");
  expect(button(s, "test")!.disabled).toBe(false);
});

test("a failed Test shows the message", async () => {
  const s = await make();
  button(s, "test")!.click();
  await settle();
  emit("", true, "Error: not signed in");
  await settle();
  expect(status(s).textContent).toContain("Error: not signed in");
});

test("Test needs the permission too: the dialog shows what is sent, and Cancel sends nothing", async () => {
  const s = await make();
  rows(s).find((r) => r.dataset.item === "local")!.click();
  button(s, "test")!.click();
  await settle();
  const d = document.querySelector<HTMLElement>(".zen-confirm")!;
  expect(d).not.toBeNull();
  expect(d.textContent).toContain("/opt/my-agent --stdin");
  expect(d.querySelector(".zen-agent-sent")!.textContent).toMatch(/^PROMPT: /);
  expect(document.activeElement?.textContent).toBe("Cancel");
  Array.from(d.querySelectorAll("button")).find((b) => b.textContent === "Cancel")!.click();
  await settle();
  expect(list[1].allowed).toBe(false);
  expect(asked).toHaveLength(1); // the refused try only
  expect(status(s).textContent).toContain("not allowed");
});

test("Allow in the Test dialog remembers the agent and then sends", async () => {
  const s = await make();
  rows(s).find((r) => r.dataset.item === "local")!.click();
  button(s, "test")!.click();
  await settle();
  Array.from(document.querySelectorAll<HTMLButtonElement>(".zen-confirm button")).find((b) => b.textContent === "Allow")!.click();
  await settle();
  expect(list[1].allowed).toBe(true);
  expect(asked.map((a) => a[0])).toEqual(["local", "local"]);
  emit("fine", true);
  await settle();
  expect(status(s).textContent).toContain("fine");
});

test("Open config.yml opens the global settings file in the editor; without the editor there is no such button", async () => {
  const s = await make();
  button(s, "config")!.click();
  await settle();
  expect(api.openConfig).toHaveBeenCalledWith("global");
  views.forEach((v) => v.destroy());
  views = [];
  document.body.replaceChildren();
  const t = await make({ editor: false });
  expect(button(t, "config")).toBeNull();
});

test("an answer with markup is shown as text", async () => {
  const s = await make();
  button(s, "test")!.click();
  await settle();
  emit("<img src=x onerror=alert(1)>", true);
  await settle();
  expect(detail(s).querySelector("img")).toBeNull();
  expect(status(s).textContent).toContain("<img src=x onerror=alert(1)>");
});

// Behaviour 31: no agent set up. The left column says "No agents"; the right explains how to add one.
test("with no agent the left column says No agents and the right explains how to add one", async () => {
  list = [];
  const s = await make();
  expect(rows(s)).toHaveLength(0);
  expect(panel(s).querySelector(".zen-settings-list .zen-settings-empty")!.textContent).toBe("No agents");
  const right = detail(s);
  expect(right.textContent).toContain("config.yml");
  expect(right.textContent).toContain("preset: claude");
  expect(right.textContent).toContain("run:");
  expect(right.querySelector("pre")).not.toBeNull();
  expect(right.querySelector('button[data-action="config"]')!.textContent).toBe("Open config.yml");
});

test("when the agents cannot be read the left column says why", async () => {
  api.fail = new Error("the settings could not be read");
  const s = await make();
  expect(panel(s).querySelector(".zen-settings-list .zen-settings-empty")!.textContent).toContain("could not be read");
});

// Behaviour 52: an agent that is a model server shows its address and model, and whether the server answers.
test("a model server: its address and model, and Server answering", async () => {
  list = [CLAUDE, MLX].map((a) => ({ ...a }));
  const s = await make();
  rows(s).find((r) => r.dataset.item === "mlx")!.click();
  const text = detail(s).textContent!;
  expect(text).toContain("http://127.0.0.1:8080");
  expect(text).toContain("qwen");
  expect(text).toContain("Server answering");
  expect(text).not.toContain("Found");
  expect(text).toMatch(/server on this Mac/);
  expect(text).not.toMatch(/tools of its own/);
  expect(button(s, "test")!.disabled).toBe(false);
  expect(rows(s).find((r) => r.dataset.item === "mlx")!.querySelector(".zen-settings-item-note")?.textContent ?? "").toBe("");
});

test("a model server that does not answer says where it looked and how to start one; Test is off", async () => {
  list = [CLAUDE, DOWN].map((a) => ({ ...a }));
  const s = await make();
  const row = rows(s).find((r) => r.dataset.item === "down")!;
  expect(row.querySelector(".zen-settings-item-note")!.textContent).toBe("No server");
  row.click();
  const text = detail(s).textContent!;
  expect(text).toContain("No server at http://localhost:11434");
  expect(text).toMatch(/mlx_lm\.server/);
  expect(text).not.toContain("Server answering");
  expect(button(s, "test")!.disabled).toBe(true);
  expect(detail(s).querySelector("p.zen-agent-command")!.textContent).toBe("http://localhost:11434 · up to 4096 tokens");
});

test("Test on a model server sends the fixed sentence as for any agent", async () => {
  list = [CLAUDE, MLX].map((a) => ({ ...a }));
  const s = await make();
  rows(s).find((r) => r.dataset.item === "mlx")!.click();
  button(s, "test")!.click();
  await settle();
  expect(asked.map(([id]) => id)).toContain("mlx");
});

// Behaviour 91: the limit is shown with the address and model.
test("a model server shows its token limit", async () => {
  list = [CLAUDE, MLX, DOWN].map((a) => ({ ...a }));
  const s = await make();
  rows(s).find((r) => r.dataset.item === "mlx")!.click();
  expect(detail(s).querySelector(".zen-agent-command")!.textContent).toBe("http://127.0.0.1:8080 · model qwen · up to 8192 tokens");
  rows(s).find((r) => r.dataset.item === "down")!.click();
  expect(detail(s).querySelector(".zen-agent-command")!.textContent).toBe("http://localhost:11434 · up to 4096 tokens");
});

// ---- the Connect row (behaviour 37): let an agent read this folder

const connect = (s: SettingsView) => detail(s).querySelector<HTMLElement>(".zen-agent-connect");
let copied: string[];
beforeEach(() => {
  copied = [];
  Object.defineProperty(navigator, "clipboard", { value: { writeText: async (t: string) => { copied.push(t); } }, configurable: true });
});

const BASE = "claude mcp add zenmark -- zenmd mcp ";

// Row 24
test("the setup command quotes the folder's path for a shell: spaces, quotes and the characters a shell reads", () => {
  expect(setupCommand("/Users/me/Docs")).toBe(BASE + "'/Users/me/Docs'");
  expect(setupCommand("/Users/me/My Docs")).toBe(BASE + "'/Users/me/My Docs'");
  expect(setupCommand("/tmp/it's")).toBe(BASE + "'/tmp/it'\\''s'");
  expect(setupCommand("/tmp/''")).toBe(BASE + "'/tmp/'\\'''\\'''");
  expect(setupCommand('/tmp/a "b" $HOME `x` \\ ;&|')).toBe(BASE + "'/tmp/a \"b\" $HOME `x` \\ ;&|'");
  expect(setupCommand("/tmp/é 文档")).toBe(BASE + "'/tmp/é 文档'");
});

test("the row names the folder's command and has a Copy button that copies exactly it", async () => {
  const s = await make({ folder: "/Users/me/My Docs's" });
  const row = connect(s)!;
  expect(row.querySelector("h4")!.textContent).toBe("Let an agent read this folder");
  const command = row.querySelector<HTMLElement>(".zen-agent-command")!;
  expect(command.textContent).toBe(BASE + "'/Users/me/My Docs'\\''s'");
  const copy = row.querySelector<HTMLButtonElement>('button[data-action="copy-setup"]')!;
  expect(copy.textContent).toBe("Copy");
  copy.click();
  await settle();
  expect(copied).toEqual([command.textContent]);
  expect(row.querySelector('[role="status"]')!.textContent).toBe("Copied");
});

test("the row is in the right column of every agent, and when there are none", async () => {
  const s = await make({ folder: "/Users/me/Docs" });
  rows(s).find((r) => r.dataset.item === "local")!.click();
  expect(connect(s)!.textContent).toContain("zenmd mcp '/Users/me/Docs'");
  list = [];
  const s2 = await make({ folder: "/Users/me/Docs" });
  expect(panel(s2).textContent).toContain("No agents");
  expect(panel(s2).querySelector(".zen-agent-connect")!.textContent).toContain("zenmd mcp '/Users/me/Docs'");
});

test("with no folder open the row says so and has no command and no Copy", async () => {
  const s = await make({ folder: "" });
  const row = connect(s)!;
  expect(row.textContent).toContain("Open a folder");
  expect(row.querySelector(".zen-agent-command")).toBeNull();
  expect(row.querySelector("button")).toBeNull();
  expect(row.textContent).not.toContain("claude mcp add");
});

test("a failed copy says so", async () => {
  Object.defineProperty(navigator, "clipboard", { value: { writeText: async () => { throw new Error("denied"); } }, configurable: true });
  const s = await make({ folder: "/Users/me/Docs" });
  const orig = document.execCommand;
  document.execCommand = () => false;
  connect(s)!.querySelector<HTMLButtonElement>('button[data-action="copy-setup"]')!.click();
  await settle();
  document.execCommand = orig;
  expect(connect(s)!.querySelector('[role="status"]')!.textContent).toBe("Could not copy to the clipboard");
});
