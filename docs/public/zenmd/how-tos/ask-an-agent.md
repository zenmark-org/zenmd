# Ask an agent about selected text

To let an agent you run yourself read the folder instead, see [Let an agent read a folder](let-an-agent-read-a-folder.md).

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
      max_tokens: 8192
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
- `max_tokens` is the most tokens the model may write, thinking included (256 to 131072, 8192 when you leave it out). A reasoning model, such as Qwen3, thinks before it answers and can use all of its tokens on that. Then the answer fails with "The model used its 8192 tokens thinking and stopped before it answered. Raise max_tokens for this agent in config.yml, or ask for less." Raise `max_tokens` for that agent. `zenmd ask` sends the same limit. An answer that has text when it reaches the limit is kept as it is.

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

### Ask, Edit or Insert

Beside Send, three choices say what the message does: **Ask** (Cmd+1), **Edit** (Cmd+2) and **Insert** (Cmd+3). The choice is yours and is kept for the window; the words you type never decide it, so "edit this page" in Ask is a question. In the reader only Ask is there, and Edit and Insert say "Open the page in the editor to edit it" with **Open in Editor**.

Above the box, the chip names what the agent works on. It follows the cursor: the selection when text is selected ("Selection: 42 words"), else the **section** the cursor is in ("Section: Install", from its heading to the next heading of the same or a higher level; the text before the first heading is "Top of page"), else the page ("Page: Home"). Click the chip to widen it one step, and again to go round; moving the cursor starts again from the narrowest. The arrow beside it opens a menu of the three, by name. In Ask, the menu also has **Leave out the page**.

- **Ask** sends the question with the part the chip names, and the earlier turns of the conversation. With the box empty, Send asks "Explain this page.", "Explain this section." or "Explain this selection."
- **Edit** changes the part the chip names, as the editor has it now, unsaved changes included. What is named is captured when you send. The answer's button reads **Replace**, **Replace Section** or **Replace Page (12 lines changed)** and puts the new text in place as one edit that **Undo** takes back. It is off, with "The text has changed", if the text changed after you sent the request.
- **Insert** writes new text for the line of the cursor ("At line 12"). The section the cursor is in goes with it as context. **Insert at Line 12** puts the answer after that line, on lines of its own, as one edit that **Undo** takes back; it is off, with "The text has changed", if that line changed.

Edit and Insert send the earlier turns as context but are not added to the conversation. A selection is at most 8,000 characters; a section or a page is at most 48,000 and is never cut: a longer one is refused with "This page is longer than 48,000 characters: select the part to edit." An instruction is at most 4,000 characters. Before the answer is offered, a leading `<think>…</think>` section is removed, and an answer that is one code fence and nothing else is replaced by what is inside the fence.

**Edit…** in the editor's selection menu is Fix… with your own words: "tidy the headings", "make this a table". It asks for the instruction in a dialog and changes the selected text.

#### What the agent is told about the page

For Edit and Insert, the agent also gets the syntax of the Zenmark blocks the page can use: for each enabled plugin, what it is for and an example, at most 12,000 characters (past that, only the names of the rest), and the folder's pages (title and path) so that it can write links that exist. It also gets the problems the page has now, so that it does not repeat them. The path of the page is never sent. The first-use dialog shows all of it.

#### New problems

When an Edit or Insert answer is complete, Zenmark checks the page with the answer in place, in the background, and shows under the answer what it would change: "Checking…", then for example "1 new problem: line 14: …" or "2 problems fixed", and nothing when nothing changes. It informs you; **Replace** is never held back by it. A check that fails shows nothing.

### Answers in markdown, and the lines an edit changes

A finished answer to a question (Explain, Ask… and the box) is shown as a formatted page: headings, lists, code and the page's own blocks, such as a `lini` figure, in the panel's text size. While it streams it is plain text. Links to pages of the folder open the page; other links ask "Open in your browser?" first. **Copy** copies the markdown. If the answer cannot be rendered, the plain text stays.

An Edit shows what it changes before you press **Replace**: a header such as "Lines 12–18: 3 removed, 4 added" (or "Section Install, lines 12–18", or "Whole page"), then the lines, each with its number, "−" for a removed line (struck through) and "+" for an added one; unchanged lines are folded into a button such as "… 8 unchanged lines". **Preview** beside Copy shows the new text rendered instead. The range in the header is a button: it selects those lines in the editor and scrolls them into view without changing anything, and it is off, with "The text has changed", once the text is no longer where the request found it. An Insert says "Adds 6 lines at line 11", shows the new text rendered, and has a **Source** toggle.

### The page is sent once

A conversation sends the page once, at its first question, and the same page is not sent again: a later question carries only the lines that changed ("The page changed: lines 12–14 are now: …", at most 8,000 characters). When the page changes by more than half, or it is another page, the question starts again from the new page in full. This keeps the start of every question the same, which agents and model servers reuse (Claude Code's prompt cache, the prompt caches of mlx_lm.server and Ollama), so a long page is not read again each time. The markers that set the page and the earlier turns apart from your question are made once per conversation, and **New Conversation** makes new ones. If an agent repeats a marker line in its answer, the line is removed from the answer, as it streams, and from what Copy, Replace and Insert give.

### Thinking

A model that reasons first writes a `<think>…</think>` section. For any answer, Zenmark shows it folded above the answer as **Thinking** (**Thinking…** while it still streams); open it to read it. It is left out of **Copy** and **Replace**.

When a request is done:

- **Copy** copies the answer.
- In the editor, **Replace** puts the answer in place of the selected text, as one edit that **Undo** takes back. It is off, with a note, if the text at that place has changed since you selected it. **Explain** never replaces. For an edit of a section it reads **Replace Section**, of the whole page **Replace Page**, and for an insert **Insert at Line n**.
- In the reader, **Open in Editor** opens the page so that you can make the change.

An answer that did not finish is never offered to Replace: a request that failed, was cancelled, was cut at the size limit or stopped because the agent was silent for two minutes shows its message instead, with **Try Again**. One request runs at a time; the others wait, and say so.

## Make a page from a photo or a file

**File › New from Photo or File…** (and `zenmd import`) hands a photo or a text file to the same agent and turns the answer into a page you check before it is saved. See [Import a recipe from a photo or a file](import-a-recipe.md). A photo has its own permission: an agent you allowed to receive text asks once more before its first photo.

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
zenmd ask edit "Make it a list" --page guide.md --section Install
zenmd ask edit "Tidy these" --page guide.md --lines 10-20
zenmd ask insert "Add a note about macOS" --page guide.md --line 12
zenmd plugins guide docs --page docs/guide.md
```

`ask edit --section` (a heading's title) and `--lines a-b` change one part of the page and print the new text of that part; `ask insert --line n` prints the text that goes after line n, then the problems it would add on standard error. Both use the page's plugin guide and the folder's facts, as the panel does, and neither writes the file: redirect the output. With `--diff` they print the change as a unified diff of the page (`--- a/guide.md`, `+++ b/guide.md`) instead of the whole new page, so `zenmd ask edit "Tidy the headings" --page guide.md --diff | git apply` works; nothing is printed when nothing changes. `zenmd plugins guide` prints the syntax guide an agent gets for a folder, or for one page with `--page`.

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
