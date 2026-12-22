// Settings › Agents (ui/selection-menu, phase 2): the agents of config.yml are the items on the left, the selected one's
// command, whether its program was found and its actions on the right (the Settings frame, as Checks and Layouts).
// Zenmark runs an agent the user has installed; nothing here talks to a model. Everything goes in through textContent.
import { AGENT_NOT_ALLOWED, button, confirmAgentUse, copyText, el, reloadSettings, type AgentInfo, type AgentOutput, type AgentRequest, type SettingsItem, type SettingsSection } from "@zenmd/kit";

/** The calls the section makes: a slice of the app's Api, so a test can give just these. */
export type AgentsApi = {
  agents(): Promise<AgentInfo[]>;
  allowAgent(id: string): Promise<void>;
  forgetAgent(id: string): Promise<void>;
  setDefaultAgent(id: string): Promise<void>;
  agentPrompt(r: AgentRequest): Promise<string>;
  askAgent(agent: string, r: AgentRequest): Promise<string>;
  cancelAgent(id: string): Promise<void>;
  openConfig(which: "global" | "workspace"): Promise<void>;
  on(event: "agent:output", fn: (e: AgentOutput) => void): () => void;
};

/** What Test sends: a fixed, harmless request, so trying an agent never needs a page. */
export const TEST_REQUEST: AgentRequest = {
  action: "ask",
  title: "Settings",
  text: "Zenmark is checking that this agent answers.",
  question: "Reply with one short sentence to show that you work.",
};

const SAMPLE = `agents:
  default: claude
  commands:
    claude:
      preset: claude
    local:
      run: [/path/to/agent, --stdin]
      env: [MY_AGENT_HOME]
    mlx:
      endpoint: http://127.0.0.1:8080
      model: mlx-community/Qwen3-4B-4bit
      max_tokens: 8192`;

/** The folder's path as one word for a shell: in single quotes, a quote inside becoming '\'' (nothing else is special in them). */
const shellQuote = (s: string): string => `'${s.replace(/'/g, `'\\''`)}'`;

/** The command that adds Zenmark's MCP server for the folder to Claude Code (behaviour 37). */
export const setupCommand = (folder: string): string => `claude mcp add zenmark -- zenmd mcp ${shellQuote(folder)}`;

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

export function createAgentsSection(o: { api: AgentsApi; canOpenConfig: () => boolean; /** The open folder's path, "" for none (or one page on its own). */ folder?: () => string }): SettingsSection {
  const { api } = o;
  let list: AgentInfo[] = [];
  let failure = "";
  let picked = "";
  /** What each agent's status line says, kept while the right column is drawn again. */
  const notes = new Map<string, string>();
  let running: { id: string; stop(): void } | null = null;
  let statusEl: { id: string; el: HTMLElement } | null = null;

  const say = (id: string, text: string) => {
    notes.set(id, text);
    if (statusEl?.id === id && statusEl.el.isConnected) statusEl.el.textContent = text;
  };

  /** Asks the agent the test request; the first use asks the same question as the menu does. */
  async function test(a: AgentInfo, done: () => void): Promise<void> {
    const early: AgentOutput[] = [];
    let id = "";
    let text = "";
    let over = false;
    const off = api.on("agent:output", (e) => {
      if (id === "") return void early.push(e);
      handle(e);
    });
    const finish = () => { over = true; off(); running = null; done(); };
    function handle(e: AgentOutput): void {
      if (e.id !== id || over) return;
      text += e.text;
      if (!e.done) return say(a.id, text);
      if (e.error) say(a.id, `Failed: ${e.error}`);
      else say(a.id, text.trim() ? text : "The agent printed nothing.");
      finish();
    }
    const start = async (): Promise<boolean> => {
      try {
        id = await api.askAgent(a.id, TEST_REQUEST);
        return true;
      } catch (err) {
        if (!message(err).includes(AGENT_NOT_ALLOWED)) { say(a.id, `Failed: ${message(err)}`); return false; }
        const yes = await confirmAgentUse({ doc: document, host: api, agent: a.id, request: TEST_REQUEST });
        if (!yes) { say(a.id, "This agent is not allowed, so nothing was sent."); return false; }
        try {
          await api.allowAgent(a.id);
          id = await api.askAgent(a.id, TEST_REQUEST);
          return true;
        } catch (err2) {
          say(a.id, `Failed: ${message(err2)}`);
          return false;
        }
      }
    };
    running = { id: a.id, stop: () => { if (id) void api.cancelAgent(id).catch(() => {}); off(); } };
    say(a.id, "Asking…");
    if (!(await start())) { off(); running = null; done(); return; }
    for (const e of early.splice(0)) handle(e);
  }

  /**
   * The Connect row (behaviour 37): "Let an agent read this folder", with the setup command for the open folder and a Copy
   * button. It is in the right column of every agent and of the empty state, under a heading as the Markdown section has.
   */
  function connectRow(): HTMLElement {
    const row = el("div", "zen-agent-connect");
    row.append(el("h4", "zen-plugin-section", "Let an agent read this folder"));
    const folder = o.folder?.() ?? "";
    if (!folder) {
      row.append(el("p", "zen-settings-hint", "Open a folder to get the command that lets an agent read it."));
      return row;
    }
    const command = setupCommand(folder);
    const status = el("p", "zen-settings-status");
    status.setAttribute("role", "status");
    const actions = el("div", "zen-settings-actions");
    const copy = button("Copy", () => void copyText(document, command).then((ok) => { status.textContent = ok ? "Copied" : "Could not copy to the clipboard"; }));
    copy.dataset.action = "copy-setup";
    actions.append(copy);
    row.append(
      el("p", "zen-settings-hint", "Claude Code and other agents can read this folder's pages, search it and see its problems, and read the text you share with them, through zenmd mcp. Run this once in a terminal:"),
      el("p", "zen-agent-command", command),
      actions,
      status,
    );
    return row;
  }

  return {
    id: "agents", label: "Agents",
    items: async () => {
      failure = "";
      try {
        list = (await api.agents()).slice().sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
      } catch (err) {
        list = [];
        failure = `The agents could not be read: ${message(err)}`;
        return [];
      }
      return list.map((a): SettingsItem => ({ id: a.id, label: a.id, note: a.default ? "Default" : !a.found ? (a.kind === "endpoint" ? "No server" : "Not found") : undefined }));
    },
    empty: () => failure || "No agents",
    emptyDetail(right) {
      right.append(
        el("p", "zen-addon-summary", "An agent is a command-line program you have installed, such as Claude Code, or a model server running on this Mac, such as mlx_lm.server or Ollama. Zenmark asks it about the text you select; it does not talk to a model itself."),
        el("p", "zen-settings-hint", "Add one under agents: in config.yml, then come back here. For example:"),
        Object.assign(el("pre", "zen-settings-file-preview"), { textContent: SAMPLE }),
      );
      if (o.canOpenConfig()) {
        const status = el("p", "zen-settings-status");
        status.setAttribute("role", "status");
        const actions = el("div", "zen-settings-actions");
        const open = button("Open config.yml", () => void api.openConfig("global").catch((err) => { status.textContent = `Could not open config.yml: ${message(err)}`; }));
        open.dataset.action = "config";
        actions.append(open);
        right.append(actions, status);
      }
      right.append(connectRow());
    },
    current: () => picked || list[0]?.id,
    onPick: (it) => { picked = it.id; },
    render(item, right) {
      const a = list.find((x) => x.id === item.id);
      if (!a) return;
      const status = el("p", "zen-settings-status");
      status.setAttribute("role", "status");
      status.textContent = notes.get(a.id) ?? "";
      statusEl = { id: a.id, el: status };
      const reload = (el0: Element) => reloadSettings(el0);
      const actions = el("div", "zen-settings-actions");
      const add = (action: string, label: string, run: (b: HTMLButtonElement) => void, disabled: boolean): void => {
        const b = button(label, () => run(b));
        b.dataset.action = action;
        b.disabled = disabled;
        actions.append(b);
      };
      const busy = running !== null;
      add("default", "Use as Default", (b) => {
        api.setDefaultAgent(a.id).then(() => reload(b), (err) => say(a.id, `Could not save: ${message(err)}`));
      }, a.default);
      add("test", "Test", (b) => {
        b.disabled = true;
        void test(a, () => { if (b.isConnected) b.disabled = false; });
      }, !a.found || busy);
      add("forget", "Forget Permission", (b) => {
        api.forgetAgent(a.id).then(() => {
          say(a.id, "Permission forgotten: this agent will be asked again before it gets any text.");
          reload(b);
        }, (err) => say(a.id, `Could not forget: ${message(err)}`));
      }, !a.allowed);
      if (o.canOpenConfig()) add("config", "Open config.yml", () => void api.openConfig("global").catch((err) => say(a.id, `Could not open config.yml: ${message(err)}`)), false);

      if (a.kind === "endpoint") {
        const where = a.endpoint ?? a.command;
        right.append(
          el("p", "zen-agent-command", a.endpoint ? [a.endpoint, a.model ? `model ${a.model}` : "", a.maxTokens ? `up to ${a.maxTokens} tokens` : ""].filter(Boolean).join(" · ") : a.command),
          el("p", "zen-settings-hint", a.found ? "Server answering" : `No server at ${where}. Start it, for example with mlx_lm.server, and try again.`),
          el("p", "zen-settings-hint", "A model server on this Mac: Zenmark sends it the text over a local connection only, and nothing is started. Without a model, the server uses the one it was started with."),
          el("p", "zen-settings-hint", "Zenmark asks once for each address and model, and again if either changes."),
          actions,
          status,
          connectRow(),
        );
        return () => { if (statusEl?.el === status) statusEl = null; };
      }
      right.append(
        el("p", "zen-agent-command", a.command),
        el("p", "zen-settings-hint", a.found ? "Found" : "Not found. Install it, or give its full path in config.yml."),
        el("p", "zen-settings-hint", a.preset
          ? "A preset: Zenmark starts it with its tools turned off."
          : "A command of your own: it may have tools of its own, which Zenmark cannot prevent. Only use one you trust."),
        el("p", "zen-settings-hint", "The agent may pass the text it is sent to its provider. Zenmark asks once for each command, and again if it changes."),
        actions,
        status,
        connectRow(),
      );
      return () => { if (statusEl?.el === status) statusEl = null; };
    },
    destroy() { running?.stop(); },
  };
}
