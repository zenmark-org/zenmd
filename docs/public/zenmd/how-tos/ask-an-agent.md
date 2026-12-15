# Ask an agent about selected text

Zenmark can hand the text you select to a command-line agent that you have installed, such as Claude Code, and show its answer in a panel beside the page. Zenmark does not talk to a model itself and keeps no key: it starts the program you name in `config.yml`, sends it the text, and shows what it prints.

Nothing is sent until you have allowed that agent, and nothing is changed in a page until you press **Replace**.

## Set up an agent

Agents are a setting of this Mac, so they go in the global `config.yml` in Zenmark's settings folder (Settings › Configuration opens it). A `.zenmd.yml` in a folder cannot set them: the key is ignored with a warning, so opening a folder never decides what is run.

```yaml
agents:
  default: claude
  commands:
    claude:
      preset: claude
    local:
      run: [/opt/homebrew/bin/my-agent, --stdin]
      env: [MY_AGENT_HOME]
```

Each command has an id and either a `preset` or a `run` list. See [Configuration](../reference/configuration.md) for every rule.

- `preset: claude` starts Claude Code in print mode with its tools, MCP servers, slash commands and session saving turned off, and reads its answer as it streams. It answers when you are signed in to Claude Code; if you are not, the failure message says so.
- `run` is the program and its arguments. It is started directly, never through a shell, and must print its answer as plain text on standard output. A program that is not an absolute path is looked up in the usual places for command-line tools. Settings › Agents shows the full path that was found, or says that it was not.
- `env` lists the names of environment variables the program may see. The program gets only a small set (`HOME`, `USER`, `TMPDIR`, `LANG` and a `PATH`) and the variables you list; it never gets the rest of Zenmark's environment.

A custom command may have tools of its own, such as reading files or running commands. Zenmark cannot prevent that, so only use a program you trust. The agent may also pass the text to its provider.

## Ask

1. Select text in a page or in the editor, then right-click it, or choose **Edit › Selection Actions…** (Shift+Cmd+A).
2. Choose **Explain**, **Fix…** or **Ask…**. **Ask…** opens a small dialog for your question.
3. The first time you use an agent, a dialog shows its command and the exact text that will be sent, and says that the agent may pass it to its provider. Choose **Allow** to continue, or **Cancel** to send nothing. The permission is remembered for that command; if you change the program, its arguments or its `env` list, Zenmark asks again.
4. The **Agent panel** opens beside the page, and your selection keeps the focus. Each request is a block, newest first: the action and the agent (such as "Fix · claude"), your selected text cut to three lines (**Show More** shows all of it), the question for **Ask…**, and the answer as it arrives. **Stop** ends the agent and any program it started.

The panel has a button in the top bar, a speech bubble between Print and the Inspector. **View › Agent Panel** (Option+Cmd+A) and that button open and close it, and so do the × in its header and Esc inside it. Closing it stops nothing: a request goes on, and a dot on the button tells you when an answer is ready or a request failed. The panel stays open while you use Settings, Export or the Inspector. Drag its inner edge, or use the left and right arrow keys on it, to change its width (280 to 560 pixels; it is remembered). The page never gets narrower than 480 pixels, so in a very narrow window the panel takes the page's place until you close it. **Clear** in its header removes the requests that are over.

At most 8,000 characters are sent. A longer selection is refused with a message that says so; select less.

When a request is done:

- **Copy** copies the answer.
- In the editor, **Replace** puts the answer in place of the selected text, as one edit that **Undo** takes back. It is off, with a note, if the text at that place has changed since you selected it. **Explain** never replaces.
- In the reader, **Open in Editor** opens the page so that you can make the change.

An answer that did not finish is never offered to Replace: a request that failed, was cancelled, was cut at the size limit or stopped because the agent was silent for two minutes shows its message instead, with **Try Again**. One request runs at a time; the others wait, and say so.

## Check and manage agents

Settings › Agents lists the agents of `config.yml` on the left. The right shows the command, whether its program was found, and four buttons:

- **Use as Default** writes `agents.default` in `config.yml`, keeping the file's comments.
- **Test** asks the agent a fixed question and shows its answer. It needs the permission too.
- **Forget Permission** makes Zenmark ask again.
- **Open config.yml** opens the file in the editor.

With no agent set up, **Set Up an Agent…** in the selection menu and in the Agent panel opens this page, which shows an example.

## From the command line

`zenmd ask` runs the same agents and the same permission:

```sh
zenmd ask --list
cat notes.txt | zenmd ask explain
cat draft.txt | zenmd ask fix --title "My draft"
cat draft.txt | zenmd ask "Which claim needs a source?" --agent local
```

The text comes from standard input and the answer is printed on standard output. `explain` and `fix`, as a single word, are the two actions; any other words are a question. A failure prints its message on standard error and exits with 1, and nothing is written to standard output. The first use of an agent asks for permission in the terminal and remembers a yes; without a terminal it fails unless you give `--yes`, which sends once without remembering. See the [command-line reference](../reference/cli.md).

## What stays on your Mac

- The agent runs in a fresh, empty folder that is removed afterwards, so it is not started in your project.
- The text is written to the agent's standard input, never into its arguments, and is marked as data that the agent is told not to follow instructions from.
- What you select, ask or get back is never written to Zenmark's log; only sizes and whether a request worked.
- Closing the window, **Cancel** and quitting stop the agent and the programs it started.
- The permission is kept in `agents-allowed.json` beside `config.yml`, readable only by you.
