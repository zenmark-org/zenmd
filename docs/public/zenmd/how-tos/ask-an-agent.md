# Ask an agent about selected text

Zenmark can hand the text you select, or a question about the page you are reading, to an agent and show its answer in a panel beside the page. An agent is either a command-line program you have installed, such as Claude Code, or a model server running on this Mac, such as `mlx_lm.server`, Ollama or LM Studio. Zenmark keeps no key and does not talk to a provider itself: it starts the program you name in `config.yml`, or asks the server, sends the text, and shows what comes back.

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
    mlx:
      endpoint: http://127.0.0.1:8080
      model: mlx-community/Qwen3-4B-4bit
    ollama:
      endpoint: http://localhost:11434
      model: llama3.2
```

Each command has an id and exactly one of `preset`, `run` or `endpoint`. See [Configuration](../reference/configuration.md) for every rule.

- `preset: claude` starts Claude Code in print mode with its tools, MCP servers, slash commands and session saving turned off, and reads its answer as it streams. It answers when you are signed in to Claude Code; if you are not, the failure message says so.
- `run` is the program and its arguments. It is started directly, never through a shell, and must print its answer as plain text on standard output. A program that is not an absolute path is looked up in the usual places for command-line tools. Settings › Agents shows the full path that was found, or says that it was not.
- `env` lists the names of environment variables the program may see. The program gets only a small set (`HOME`, `USER`, `TMPDIR`, `LANG` and a `PATH`) and the variables you list; it never gets the rest of Zenmark's environment.

A custom command may have tools of its own, such as reading files or running commands. Zenmark cannot prevent that, so only use a program you trust. The agent may also pass the text to its provider.

## A model server on this Mac

`endpoint` is the address of a server on this Mac that speaks the OpenAI chat API (`/v1/chat/completions`). Start the server yourself, then name its address:

```sh
mlx_lm.server --model mlx-community/Qwen3-4B-4bit      # listens on http://127.0.0.1:8080
ollama serve                                           # listens on http://localhost:11434
```

- `endpoint` is `http://` with the host `localhost`, `127.0.0.1` or `[::1]`, a port, and no path other than an optional `/v1`. Any other address is ignored with a warning that names the rule: Zenmark sends text to this Mac only. It also checks, when it connects, that the address the host resolves to is a loopback address, uses no proxy (not even one set in the environment) and does not follow redirects.
- `model` is the model to ask for, sent as you write it. Leave it out to use the one the server was started with. LM Studio and `llama-server` work the same way; Ollama needs the model's name.
- `env` does not go with `endpoint`: nothing is started, so there is no environment, and no key is sent.

Settings › Agents shows the address and model, and checks whether the server answers: "Server answering", or "No server at …" with how to start one. If the server is not running when you ask, the request fails with the same advice and offers **Try Again**. `zenmd ask --list` shows the same check.

The first use asks as for a program, showing the address, the model and the exact text, and saying that the text goes to a server on this Mac. The permission is for the id, the address and the model; changing either asks again.

## Ask

1. Select text in a page or in the editor, then right-click it, or choose **Edit › Selection Actions…** (Shift+Cmd+A).
2. Choose **Explain**, **Fix…**, **Edit…** (in the editor only) or **Ask…**. **Ask…** and **Edit…** open a small dialog for your question or your instruction.
3. The first time you use an agent, a dialog shows its command and the exact text that will be sent, and says that the agent may pass it to its provider. Choose **Allow** to continue, or **Cancel** to send nothing. The permission is remembered for that command; if you change the program, its arguments or its `env` list, Zenmark asks again.
4. The **Agent panel** opens beside the page, and your selection keeps the focus. Each request is a block, newest first: the action and the agent (such as "Fix · claude"), your selected text cut to three lines (**Show More** shows all of it), the question for **Ask…**, and the answer as it arrives. **Stop** ends the agent and any program it started.

The panel has a button in the top bar, a speech bubble between Print and the Inspector. **View › Agent Panel** (Option+Cmd+A) and that button open and close it, and so do the × in its header and Esc inside it. Closing it stops nothing: a request goes on, and a dot on the button tells you when an answer is ready or a request failed. The panel stays open while you use Settings, Export or the Inspector. Drag its inner edge, or use the left and right arrow keys on it, to change its width (280 to 560 pixels; it is remembered). The page never gets narrower than 400 pixels, so in a very narrow window the panel takes the page's place until you close it. **Clear** in its header removes the requests that are over.

At most 8,000 characters are sent. A longer selection is refused with a message that says so; select less.

### Ask about the page

The bottom of the panel has a box, "Ask about this page…". Press Return to send, Shift+Return for a new line; the box grows up to eight lines and then scrolls, and it keeps what you typed when the panel closes. Send is off while the box is empty or a request runs, and **Stop** takes its place.

Above the box is the **Page chip**, "Page: *title*". It follows the page shown in the window, or the page you are editing, and is on by default: each question then sends the page's markdown source as it is at that moment, with unsaved changes from the editor, together with its title and your question. Click the chip, or its ×, to leave the page out of the questions you ask next; click it again to put it back. The page's path and its folder are never sent. A page over 48,000 characters is cut there, and the chip says "Only the first 48,000 characters are sent". A question is at most 4,000 characters.

Your questions and the answers to them form one conversation: each new question also sends the earlier ones, oldest dropped first once they pass 96,000 characters together, so you can ask a follow-up. A question that failed or was stopped is not kept, and **Try Again** asks it again. **New Conversation** in the header, or Cmd+N while the focus is in the panel, starts again with nothing remembered. The conversation lives in memory for this window only: it is never written to disk, never logged, and closing the window forgets it.

The turns show in the panel's column: your question, then the answer as it arrives, with **Copy**. **Explain**, **Fix…** and **Ask…** from the selection menu stay separate blocks: they are not part of the conversation and do not read it. **Clear** removes those finished blocks and leaves the conversation; **New Conversation** removes the conversation.

A command-line agent gets one prompt, with the earlier turns written out under "Conversation so far" and the page and the turns marked as data that the agent is told not to take orders from. A model server gets the earlier turns as chat messages, and the page and the markers in the newest one. No agent keeps a session of its own. The first-use dialog shows the whole prompt, the page included.

### Edit with your own instruction

**Edit…** is Fix… with your own words: "tidy the headings", "make this a table". It is in the selection menu of the editor, after Fix…, and in the box. Nothing else is new: the same permission, the same Stop, and nothing is written to the file until you save with Cmd+S.

- From the selection menu, the selected text is changed. **Edit…** opens a dialog for the instruction.
- From the box, press the **Edit** button beside Send. The chip then says what will change: "Selection: 12 words" when text is selected in the editor, otherwise "Page: *title*", the whole page as the editor has it now, unsaved changes included. What is selected is captured when you send. The button is for the next message only, and the earlier turns of the conversation go with it as context, but the edit is not added to them.
- In the reader the button is off, with "Open the page in the editor to edit it" and **Open in Editor**.

The agent is told to reply with the new text only, keeping your markdown; the selection or the page is marked as data it must not take orders from. A selection is at most 8,000 characters. A whole page is at most 48,000 characters and is never cut: a longer page is refused with "This page is longer than 48,000 characters: select the part to edit." Before the answer is offered, a leading `<think>…</think>` section is removed, and an answer that is one code fence and nothing else is replaced by what is inside the fence.

For a whole page, **Replace Page (12 lines changed)** says how much changes (the lines added plus the lines removed), and the button reads **No changes**, off, when the new text is the same. It puts the new text in place of the page as one edit that **Undo** takes back, and is off, with "The text has changed", if the page changed after you sent the request.

### Thinking

A model that reasons first writes a `<think>…</think>` section. For any answer, Zenmark shows it folded above the answer as **Thinking** (**Thinking…** while it still streams); open it to read it. It is left out of **Copy** and **Replace**.

When a request is done:

- **Copy** copies the answer.
- In the editor, **Replace** puts the answer in place of the selected text, as one edit that **Undo** takes back. It is off, with a note, if the text at that place has changed since you selected it. **Explain** never replaces. For an edit of the whole page it reads **Replace Page**.
- In the reader, **Open in Editor** opens the page so that you can make the change.

An answer that did not finish is never offered to Replace: a request that failed, was cancelled, was cut at the size limit or stopped because the agent was silent for two minutes shows its message instead, with **Try Again**. One request runs at a time; the others wait, and say so.

## Check and manage agents

Settings › Agents lists the agents of `config.yml` on the left. The right shows the command (or the server's address and model), whether its program was found (or whether the server answers), and four buttons:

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

The text comes from standard input and the answer is printed on standard output. `explain` and `fix`, as a single word, are the two actions; `edit` followed by an instruction is the third; any other words are a question.

`zenmd ask edit` prints the new text, cleaned as described above, and never writes a file: redirect the output. With `--page <file.md>` it changes that file's whole text (at most 48,000 characters, never cut) and standard input is not read.

```sh
cat draft.md | zenmd ask edit "tidy the headings" > tidy.md
zenmd ask edit "add a one-line summary" --page notes.md > notes.new.md
```

With `--page <file.md>` the question is asked with that page as its context, under the same limits as the box (the first 48,000 characters, a question of at most 4,000), and standard input is not read. Without `--page` nothing but the question and the text on standard input is sent. The command line has no conversation: each call stands alone.

```sh
zenmd ask "Which claims need a source?" --page docs/guide.md --title "Guide"
zenmd ask "Summarise this page" --page notes.md --agent mlx
```

 A failure prints its message on standard error and exits with 1, and nothing is written to standard output. The first use of an agent asks for permission in the terminal and remembers a yes; without a terminal it fails unless you give `--yes`, which sends once without remembering. See the [command-line reference](../reference/cli.md).

## What stays on your Mac

- The agent runs in a fresh, empty folder that is removed afterwards, so it is not started in your project.
- The text is written to the agent's standard input, never into its arguments, and is marked as data that the agent is told not to follow instructions from.
- A model server gets the text over a connection to a loopback address only, with no proxy, no redirect and no `Authorization` header.
- What you select, ask or get back, and the page and the conversation, are never written to Zenmark's log; only sizes and whether a request worked.
- Closing the window, **Cancel** and quitting stop the agent and the programs it started.
- The permission is kept in `agents-allowed.json` beside `config.yml`, readable only by you.
