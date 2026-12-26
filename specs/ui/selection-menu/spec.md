# ui/selection-menu

| | |
|---|---|
| Status | done (phases 1 to 3) |
| Target version | 0.10.0 (phases 1 to 2g), 0.11.0 (phase 3) |
| Branch | `feature/ui-selection-menu` (phase 1), `feature/ui-selection-agents` (phase 2), `feature/ui-agent-panel` (phase 2b), `feature/agents-local-chat` (phases 2c and 2d, one branch: they share files), `feature/agents-edit` (phase 2e), `feature/agents-assist` (phase 2f), `feature/agents-polish` (phase 2g), `feature/cli-mcp` (phase 3) |
| Wave | 83 (phase 1), 84 (phase 2), 84b (phase 2b), 84c (phases 2c and 2d), 84e (phase 2e), 84f (phase 2f), 84g (phase 2g), 85 (phase 3) |
| Depends on | ui/sidebar-menu (the menu), ui/find, ui/folder-search, ui/editor, ui/lint, ui/inspector, ui/settings-layout, kit/features, engine/session |
| Owns | **Phase 1:** `kit/ui/src/selection/{index,entries,menu,selection.css}` (+ tests, new), `engine/session/{selection,dictionary}.go` (+ tests, new), `engine/session/lint.go`, `engine/config/dictionary_edit.go` (+ test, new), `internal/cli/dictionary.go` (+ test, new), `apps/zenmark/selection.go` (+ test, new), `apps/zenmark/frontend/src/shell/newterm.ts` (+ test). **Phase 2:** `engine/agents/**` (new), `internal/cli/ask.go` (+ test, new), `apps/zenmark/agents.go` (+ test, new), `kit/ui/src/selection/ask.ts` (+ test, new), `apps/zenmark/frontend/src/shell/agents.ts` (+ test, new). **Phase 2b:** `kit/ui/src/shell/sidepanel.{ts,css}` (+ test, new), `kit/ui/src/shell/layout.ts` (+ test), `kit/ui/src/shell/icons.ts` (+ test), `kit/ui/src/selection/ask.ts` (+ test), `kit/ui/src/inspector/{index,events}.ts` (+ tests; the Agent tab leaves), `apps/zenmark/frontend/src/shell/shell.ts`, `apps/zenmark/menu.go` and `menustate.go` (+ tests), `docs/public/zenmd/how-tos/ask-an-agent.md`, `examples/demo/features/agents.md`. **Phase 2c:** `engine/agents/endpoint.go` (+ test, new), `engine/agents/{agents,allow,run}.go` (+ tests), `engine/config/agents.go` (+ test), `apps/zenmark/agents.go` (+ test), `internal/cli/ask.go` (+ test), `kit/ui/src/selection/ask.ts` (+ test; the first-use dialog), `apps/zenmark/frontend/src/shell/agents.ts` (+ test), `docs/public/zenmd/how-tos/ask-an-agent.md`, `docs/public/zenmd/reference/configuration.md`. **Phase 2d:** the phase 2c paths, `engine/agents/prompt.go` (+ test), `kit/ui/src/selection/{ask.ts,selection.css}` (+ test), `kit/ui/src/selection/chat.ts` (+ test, new). **Phase 2e:** `engine/agents/prompt.go` (+ test), `kit/ui/src/selection/{ask,chat,entries,index}.ts` (+ tests), `kit/ui/src/selection/selection.css`, `kit/ui/src/selection/changes.ts` (+ test, new), `internal/cli/ask.go` (+ test), `docs/public/zenmd/how-tos/ask-an-agent.md`. **Phase 2f:** `engine/agents/{prompt,guide,facts}.go` (+ tests; `guide.go` and `facts.go` new), `engine/session/assist.go` (+ test, new), `apps/zenmark/agents.go` (+ test), `internal/cli/{ask,plugins}.go` (+ tests), `kit/ui/src/selection/{ask,chat,changes}.ts` (+ tests), `kit/ui/src/selection/section.ts` (+ test, new), `kit/ui/src/selection/selection.css`, `apps/zenmark/frontend/src/shell/agents.ts` (+ test), `docs/public/zenmd/how-tos/ask-an-agent.md`, `examples/demo/features/agents.md`. **Phase 2g:** `engine/agents/{prompt,run,endpoint}.go` (+ tests), `engine/agents/clean.go` (+ test, new), `internal/cli/ask.go` (+ test), `kit/ui/src/selection/{ask,chat,changes}.ts` (+ tests), `kit/ui/src/selection/answer.ts` (+ test, new), `kit/ui/src/selection/selection.css`, `docs/public/zenmd/how-tos/ask-an-agent.md`. **Behaviour 91:** `engine/agents/{endpoint,agents,run}.go`, `engine/config/agents.go`, `apps/zenmark/agents.go`, `internal/cli/ask.go`, `apps/zenmark/frontend/src/shell/agents.ts`, `apps/zenmark/frontend/src/api/fake.ts`, `kit/ui/src/host.ts` (`AgentInfo.maxTokens` only) (+ tests), `docs/public/zenmd/reference/configuration.md`, `docs/public/zenmd/how-tos/ask-an-agent.md`. **Phase 3:** `engine/mcp/**` (new), `internal/cli/mcp.go` (+ test, new), `apps/zenmark/share.go` (+ test, new), `kit/ui/src/selection/{entries,index}.ts` (+ tests; Share with Agents), `apps/zenmark/frontend/src/shell/agents.ts` (+ test; the Connect row), `docs/public/zenmd/how-tos/let-an-agent-read-a-folder.md` (new) |

## Purpose

Select text in a page or in the editor, right-click, and act on it: add the
word to the dictionary, make it a glossary term, find it elsewhere, or ask an
AI agent to explain or fix it. Agents can also read the open folder, and a
selection the user shares, through MCP.

It is built in three phases. Each one is useful alone and merges on its own:

| Phase | What the user gets | Needs an agent or the network |
|---|---|---|
| 1 | The menu, dictionary, glossary term, copy and search | no |
| 2 | Explain, Fix and Ask, through an agent the user already has | yes, only when asked |
| 3 | `zenmd mcp`: other agents read the folder and a shared selection | no (local only) |

## Behaviour

### Phase 1: the menu

1. With text selected in the reader's page or the editor's source, right-click
   or ⌃-click on the selection opens the selection menu at the pointer.
   ⇧F10, the context-menu key and Edit › Selection Actions… (⇧⌘A) open it under the
   end of the selection. Nothing appears on its own when text is selected.
   On a word that spelling marks, the same gestures work without a selection: the word is
   selected and the menu opens for it (in the editor also with the caret in the word, by
   keyboard). This needs a build and host that can add words. A selection under the pointer wins.
2. Otherwise, without a selection, outside it, or with ⇧ held while right-clicking, the
   system's own menu opens as today, with Look Up, spelling and Services.
3. Opening the menu keeps the selection. Closing it returns the focus and the
   selection to where they were. The editor's undo history is not touched.
4. The items, in this order. A separator sits between groups, never at an end
   or twice in a row:

   | Group | Item | Where | Shown when |
   |---|---|---|---|
   | Clipboard | Cut | editor | always |
   | | Copy | both | always |
   | | Paste | editor | always |
   | | Copy as Quote | both | always |
   | Words | Add “word” to This Folder's Dictionary; Add “word” to My Dictionary | both | the selection is one word and spelling marks it |
   | | Open Term “word” | both | a glossary of the folder has the term |
   | | New Glossary Term… | both | the app can edit, the text can be a term, and no glossary has it |
   | Find | Find on This Page | both | the `find` feature |
   | | Search in Folder | reader | a folder is open |
   | Agent (phase 2) | Explain, Fix…, Ask… | both | the `agents` feature |
   | | Share with Agents (phase 3) | both | the `agents` feature |

   Items that a build or host does not have are left out, as in ui/sidebar-menu.
   New Glossary Term… is greyed with the tip "This folder has no glossary page"
   when the folder has none. The dictionary has two items and no submenu, because
   the shared menu has none.
5. The text shown in an item is cut to 24 characters with "…". A selection is
   **one word** when it has no white space after trimming. It **can be a term**
   when it is one line, at most 60 characters, and has a letter or a digit.
6. The menu opens at once. What it has to ask for (is the word marked, is there
   a term) comes from one call, `selectionInfo`. Items that depend on it
   are in place but disabled until it answers. After 300 ms without an answer they stay disabled.
7. Copy as Quote copies the selected text as a markdown quote (`> ` before each
   line) followed by a link to the page, `— [Title](path.md)`.
8. Text from inside controls, the page's chrome (`data-zen-ui`) and plugin
   iframes does not open the menu. Code, tables and blocks do.

### Phase 1: the dictionary

9. `dictionary:` is a list of words in `.zenmd.yml` (this folder) and
   `config.yml` (all folders). The two lists are joined. A value that is not a
   list of words warns, names the file and is ignored.
10. A spelling alert (`Vale.Spelling`, or a check whose name ends in
    `.Spelling`) whose match is in the dictionary is dropped, in the reader,
    the editor, Problems and the Inspector. Other alerts on the word stay.
11. A word in lower case also covers its capitalised form ("widget" covers
    "Widget"). A word with a capital covers that spelling only ("GitHub" does
    not cover "Github"). Letters are compared after Unicode normalisation.
12. Adding a word changes only the `dictionary:` key. Comments, order, line
    endings and the other keys stay byte for byte. A missing `.zenmd.yml` is
    created. Words are kept sorted, and a word already there is not added
    twice. A file that is not valid YAML is left as it is, and the error says so.
13. After a word is added the marks update without reloading the page, in every
    window. A status line says "Added “word” to this folder's dictionary" with Undo.
14. `zenmd dictionary add <word>… [--global]`, `remove <word>… [--global]` and
    `list [--global] [--json]` do the same from the command line.
15. A folder's `.vale.ini` and its vocabularies keep working and are never written.

### Phase 1: the glossary term

16. New Glossary Term… opens the existing New Term dialog with the selected text
    in the field, white space collapsed. With more than one glossary the dialog
    has a Glossary choice. The default is the nearest one above the page's
    folder, else the first by path.
17. Create behaves as New Term… does now: it writes the term's page from the
    template and opens it in the editor. The page the text came from is not changed.
18. A term matches when its title is equal, ignoring case and accents
    (`index.Fold`). Open Term “word” goes to its page in the reader. From the
    editor it opens the term in its own editor window.

### Phase 2: ask an agent

19. Zenmark stores no key and never sends text across the network itself. It runs a
    **command-line agent the user has installed and signed in to**, passes the
    prompt on its standard input and shows what it prints, or (phase 2c) asks a
    **model server running on this Mac** (behaviours 46–53). `agents` is a feature
    (kit/features) that needs `reader` and `inspector`. The App Store build leaves it out.
20. Agents are set in `config.yml` only. `agents:` in a folder's `.zenmd.yml`
    is ignored with a warning, so that opening a folder never decides what is run:

    ```yaml
    agents:
      default: claude
      commands:
        claude: { preset: claude }
        local:  { run: [/opt/homebrew/bin/my-agent, --stdin], env: [MY_AGENT_HOME] }
    mlx:    { endpoint: http://127.0.0.1:8080, model: mlx-community/Qwen3-4B-4bit }   # phase 2c
    ```

21. The `claude` preset runs Claude Code in print mode with no tools, no MCP
    servers and no saved session:
    `claude -p --restricted --tools "" --strict-mcp-config --disable-slash-commands
    --no-session-persistence --output-format stream-json --include-partial-messages --verbose`.
    Its output is read line by line: text deltas are the answer as it comes, and the `result` line
    decides, so `is_error` makes its text the failure's message, never an answer, and a run
    without deltas gives the `result` text. Lines of another type are skipped. An agent
    set with `run:` prints plain text. A program is looked up in `PATH`, then in
    `~/.local/bin`, `/opt/homebrew/bin` and `/usr/local/bin`, because an app
    started from Finder has a short `PATH`.
22. The three actions:

    | Item | What is asked | What can be done with the answer |
    |---|---|---|
    | Explain | what the text means, in the context of the page's title | Copy |
    | Fix… | the text with spelling, grammar and clarity corrected, same meaning, same markdown, and nothing else | Replace (editor), Copy |
    | Ask… | a question the user types | Copy; Replace (editor) |

23. Sent: the selected text, the page's title and the instruction. The rest of
    the page, its path and the folder are not sent (the conversation of phase 2d
    sends the page only when its Page chip is on, behaviour 56). A selection over 8,000
    characters is refused with a message that says the limit.
24. The first time an agent is used, a dialog names the agent and its command,
    shows the exact text that will be sent, and says that the agent may pass it to its
    provider. Cancel is the default. Allow is remembered for that agent and
    command (the program's full path, its arguments and its `env:` names), in one file beside
    `config.yml`, mode 0600, which the app and `zenmd ask` share. Changing the command asks again.
25. Answers are in the **Agent panel** beside the page (behaviours 38–45; phase 2
    first put them in an Inspector tab, which phase 2b replaces). The answer streams in
    as plain text. Closing the window forgets them.
26. Cancel stops the agent and the programs it started. An agent is stopped
    after 120 s without output or at 256 KB of answer. One runs at a time per
    window. A second request waits, and its row says so. A request that failed (the agent
    said so, or its exit code is not 0), was cancelled or was cut at a limit is never
    offered to Replace. What it printed is shown as the message, with Try Again.
27. Replace puts the answer in place of the selection as one undo step. It works
    only while the original text is still at that place. Otherwise the button is
    disabled and says "The text has changed". Nothing is ever replaced without a click.
28. In the reader, Fix… and Ask… offer Copy and Open in Editor, not Replace,
    because a rendered selection has no exact place in the source.
29. `zenmd ask explain|fix [--agent <id>] [--title <text>] [--yes]` reads the
    text on stdin and prints the answer. `zenmd ask "<question>"` asks that
    question. Without a remembered Allow it asks in a terminal, and fails
    without one unless `--yes` is given. `zenmd ask --list` lists the agents
    and whether their program was found.
30. Settings › Agents lists the agents on the left. On the right are the command, whether
    it was found, Use as Default, a Test button that sends a fixed sentence,
    and Forget Permission. Commands are edited in `config.yml` (Open config.yml). With no
    agent set, the left column says "No agents" and the right explains how to add one.
31. With no agent set up, the menu has one item for the group, Set Up an Agent…, which
    opens that section.

### Phase 2b: the agent panel

38. The Agent panel is a **side panel**: a column of the window beside the page, on the
    side away from the sidebar (on the right, or on the left when Settings › Appearance ›
    Navigation puts the sidebar on the right). The page keeps its place and gets narrower;
    nothing covers it.
39. Side panels are not in the view group of Settings, Export and the Inspector. The Agent
    panel stays open while Settings, Export or the Inspector is shown, and none of them
    closes it. At most one side panel is open at a time, so a later side panel replaces it.
40. It opens by itself when a request starts (Explain, Fix…, Ask…), and with its button
    in the top bar, View › Agent Panel or ⌥⌘A. The button is an icon button of the top
    bar's action group, between Print and the Inspector, with `aria-expanded`. The same
    button, the shortcut, the × in the panel's header and Esc inside the panel close it.
    Closing it cancels nothing.
41. While it is closed and a request runs or ends, its button carries the view buttons'
    notice dot (`setNotice`), "Answer ready" or "Agent failed". Opening the panel clears it.
42. Its width is 360 px by default, resizable by dragging its inner edge between 280
    and 560 px, and remembered like the sidebar's. The page never gets narrower than
    400 px: when the window is too narrow for both, the panel gets narrower first, and
    below 280 px it does not open beside the page but replaces it until it is closed.
43. The panel shows this window's requests as one column, oldest at the top and the newest at the bottom beside the box; the thread scrolls to a new request, and follows a streaming answer only while the user is at the bottom. Each
    request is a block: the action and agent ("Fix · claude"), the selected text as a
    quote cut to three lines (the whole text on Show More), the question for Ask…, the
    answer, and its buttons: Stop while it runs; Copy, Replace (behaviours 27, 28) or Open
    in Editor, and Try Again after a failure. A request that waits says so. Older
    requests stay until the window closes, with a Clear button in the header that removes
    the finished ones.
44. With no request yet, the panel says "Ask about this page below, or select text and
    choose Explain, Fix or Ask (⇧⌘A)." With no agent set up, it says so and has Set Up an Agent…,
    which opens Settings › Agents (behaviour 31).
45. The Inspector has no Agent tab any more. The panel is part of the `agents` feature:
    a build without it has no panel, button, menu item or shortcut.

### Phase 2c: a model server on this Mac

46. A third kind of agent, beside `preset:` and `run:`: `endpoint:` is the address of a
    server on this Mac that speaks the OpenAI chat API (`/v1/chat/completions`), such as
    `mlx_lm.server`, Ollama, LM Studio or llama.cpp's `llama-server`. `model:` is optional
    and is sent as given; without it the server uses the model it was started with. An
    agent has exactly one of `preset:`, `run:` and `endpoint:`; `env:` does not go with
    `endpoint:`.
47. **This Mac only.** The address is `http://` with the host `localhost`, `127.0.0.1` or
    `[::1]`, a port, and no path other than an optional `/v1`, no user, query or fragment.
    Anything else is ignored with a warning that names the rule. When connecting, the
    address the host resolves to must be a loopback address, or the request fails. No
    proxy is used (the environment's `HTTP_PROXY` included), and redirects are not followed.
48. The request is a `POST` to `<endpoint>/v1/chat/completions` with
    `{ "model"?, "messages": [{ "role": "user", "content": <the prompt of behaviour 23> }],
    "stream": true }` and no `Authorization` header. The prompt is the same text a program
    gets on stdin, markers included.
49. The answer is read as server-sent events: each `data:` line's
    `choices[0].delta.content` is a piece of the answer as it comes; `data: [DONE]` or a
    `finish_reason` ends it. A server that answers with one JSON object instead of a stream
    is accepted (`choices[0].message.content`). Other lines are skipped.
50. Failures follow behaviour 26, so a failure is never an answer and offers Try Again:
    - nothing listening: "No server answers at http://127.0.0.1:8080. Start it, for
      example with mlx_lm.server, and try again.";
    - a status other than 200: the server's `error.message`, or the first 2000 bytes of
      its body, with the status;
    - a stream that ends without `[DONE]` or a `finish_reason`: "The server stopped before
      the answer was complete.".
    The limits are the same (120 s without output, 256 KB of answer, 4 MB per line).
    Cancel closes the connection.
51. The first use asks as for a program (behaviour 24). The dialog shows the address and
    the model where it shows a command, and says the text goes to a server on this Mac.
    The permission is for the id, the address and the model; changing either asks again.
52. Settings › Agents shows an endpoint agent with its address and model. In place of
    "found" it checks whether the server answers (`GET <endpoint>/v1/models`, 2 s): "Server
    answering", or "No server at …" with how to start one. Test sends the fixed sentence.
    `zenmd ask --list` shows the same check, and `zenmd ask --agent <id>` uses it as any other.
53. `AgentInfo` gains `kind` (`"preset" | "run" | "endpoint"`) and, for an endpoint,
    `endpoint` and `model`; `command` stays the text shown for the other kinds.

### Phase 2d: a conversation in the Agent panel

54. The bottom of the Agent panel has a text box, "Ask about this page…", and Send.
    The box grows with its text up to 8 lines, then scrolls. ↩ sends, ⇧↩ starts a new
    line. Send is disabled while the box is empty or while a request runs (Stop shows
    in its place). The box keeps what was typed when the panel closes and opens.
55. Above the box is the **Page chip**, "Page: <title>", with × to leave the page out
    and a click to put it back. It follows the page shown in the window (or the page
    being edited) and is on by default. With no page open it is absent.
56. What a question sends: the question; with the chip on, the page's title and its
    markdown source, as shown (the editor's draft, unsaved changes included); and the
    earlier turns of the conversation (behaviour 57). The page's path and the folder are
    not sent. The page is marked as data with the markers of behaviour 23. A page over
    48,000 characters is cut there, and the chip says "Only the first 48,000 characters
    are sent". The question is at most 4,000 characters.
57. **Follow-ups remember.** The questions and answers of the box form one
    conversation; each new question also sends the earlier turns, oldest dropped first
    when they pass 96,000 characters together (the chip's page is always sent whole, up
    to its limit, with the newest question). The page is sent once per question, as it is
    then, not once per turn. A failed or cancelled turn is not kept; Try Again sends it
    again.
58. **New Conversation** (a header button, and ⌘N while the focus is in the panel)
    starts again with no earlier turns. Closing the window forgets the conversation. It
    is never written to disk.
59. Turns show in the panel's column as a thread: the question, then the answer
    streaming in, with Copy; Stop while it runs; Try Again after a failure. Explain,
    Fix… and Ask… from the selection menu stay one-off requests (behaviour 22) and show
    as their own blocks; they are not part of the conversation and do not read it.
60. How each kind of agent gets the turns: an `endpoint:` agent gets them as
    `messages` with `user` and `assistant` roles (the page and the markers in the newest
    user message); the `claude` preset and `run:` agents get one prompt with the earlier
    turns written out under a "Conversation so far" heading, inside their own markers,
    as data. No agent keeps a session of its own (`--no-session-persistence` stays).
61. Permission as behaviour 24: an agent not yet allowed asks first, and the dialog
    shows the prompt as it will be sent, the page included (scrolling).
62. `zenmd ask "<question>" --page <file.md>` asks with that page as context, under the
    same limits; without `--page` nothing but the question is sent. The command line has
    no conversation: each call stands alone.
63. Accessibility: the box is a labelled `textarea` ("Ask the agent"); the chip is a
    toggle button with `aria-pressed`; each new answer is announced at its end through
    the panel's live region. Esc in the box empties it if it has text, else closes the
    panel (behaviour 40).

### Phase 2e: Edit…, Fix with your own instruction

64. **Edit…** is a fourth agent action, in the editor only. It works as Fix… (behaviours
    22, 26, 27) with an instruction the user types ("tidy the headings", "make this a
    table"): the answer is the new text, and Replace puts it in place. Nothing else is
    new: no review view, no other permission, and no file is written until the user
    saves (⌘S).
65. **Where.** In the selection menu, Edit… follows Fix… and opens the same small dialog
    as Ask… for the instruction. In the Agent panel, an **Edit** toggle beside Send
    (`aria-pressed`) turns the box's next message into an edit. In the reader the toggle
    is disabled, with "Open the page in the editor to edit it" and Open in Editor.
66. **The target** is what the user sees: the editor's selection when there is one (the
    menu, or the box with text selected), otherwise the whole page being edited. The
    box's chip says which: "Page: <title>" or "Selection: <n> words". The target's text is
    captured when the request is sent.
67. **The prompt** is Fix's rule with the user's instruction: reply with the replacement
    text only, no explanation, no quotes and no code fence, keeping the markdown. The
    target is inside the markers as data. A selection keeps the 8,000-character limit; a
    whole page is at most 48,000 characters and is never cut: a longer page is refused
    with "This page is longer than 48,000 characters: select the part to edit." From the
    box, the earlier turns of the conversation are sent as context (behaviour 57), but an
    edit turn is not added to them.
68. **Cleaning the answer.** Before it is offered to Replace: a leading reasoning section
    (`<think>…</think>`, as Qwen3 and other reasoning models write) is removed, and an answer
    that is one code fence and nothing else is replaced by the fence's content. Nothing
    else is changed.
69. **Replace** is behaviour 27 as it is: one undo step; disabled with "The text has
    changed" when the target is no longer the captured text at that place; never for a
    failed, cancelled or cut answer. For a whole page the button reads "Replace Page" and
    says how much changes: "Replace Page (12 lines changed)", lines added plus removed by
    a line diff (`changes.ts`), or "No changes" (disabled) when the text is the same.
70. `zenmd ask edit "<instruction>"` reads the text on stdin and prints the cleaned
    replacement (behaviour 68), with the same limits; `--page <file.md>` edits that file's
    text and prints the new text. It never writes the file: the user redirects the output.
71. **Reasoning in every answer.** For any answer (Explain, Fix, Ask, the box, Edit), a
    leading `<think>…</think>` section is shown folded as "Thinking" (a `details`
    element, closed) above the answer, and is left out of Copy and Replace. While it is
    still streaming, the fold says "Thinking…".

### Phase 2f: assist with the page (ask, edit, insert)

The goal of the agent features is to help with the text the user already has: explain it,
change it, fix it and add to it, using Zenmark's own blocks. Four examples set the bar:
"Edit this section so it doesn't mention X", "Create a lini step diagram here for X",
"Fix the links and spellings in this page" and "Explain this page". Zenmark puts the facts
the agent needs in the prompt, so this works with any agent, a small local model included;
phase 3 later lets agents with tools look things up themselves.

72. **Three modes.** In the editor, the box has a mode control beside Send, a
    `role="radiogroup"` of three: **Ask** (the answer stays in the panel; behaviour 54),
    **Edit** (the answer replaces the target; behaviours 64–69) and **Insert** (the answer is
    new text put at the cursor). It replaces the phase 2e Edit toggle. The mode is the
    user's choice, never guessed from the wording; it is kept per window and starts as Ask.
    ⌘1, ⌘2 and ⌘3 in the box pick a mode. The reader has no mode control: its button reads
    **Ask** (the editor's reads Send), with "Open the page in the editor to edit it" and Open in Editor (behaviour 65).
73. **The target follows the cursor.** In Edit mode the target is, in this order: the
    editor's selection; else the **section** the cursor is in, from its heading line to the
    line before the next heading of the same or a higher level (`section.ts`; text before
    the first heading is the section "Top of page"; headings inside code fences do not
    count); else the whole page. The chip names it: "Selection: 42 words", "Section:
    Install" or "Page: Home". Clicking the chip widens the target one step (selection →
    section → page) and back; the chip has a menu of the three (`aria-haspopup`). The
    target text and its place are captured at send, as in behaviour 66. In Ask mode the
    same chip decides what is sent as context (behaviour 55); in Insert mode the chip says
    "At line 12" and the section is sent as context.
74. **Insert.** The answer is new markdown and nothing else (the rule of behaviour 67).
    The button reads **Insert at Line 12**: it puts the text at the cursor captured at
    send, on lines of its own (a blank line before and after when the place is not
    already a blank line), as one undo step. It is disabled with "The text has changed"
    when the line at that place is no longer the captured one. The answer is cleaned as in
    behaviour 68.
75. **The syntax guide.** Every Edit and Insert prompt carries a short guide to the blocks
    this page can use: for each plugin switched on for the page (the folder's config and
    the page's frontmatter, built-in and external), its name, its block names, its
    `Help.Summary` and its first `Help.Snippets` (the snippets Settings › Plugins shows),
    then the rule "To add a figure, a diagram, a callout, tabs, steps or another block, use
    these blocks as shown; do not use Mermaid, HTML or another syntax unless the page
    already does." Plugins are listed in a fixed order: those the instruction names first
    ("lini", "steps", "diagram"), then those the target already uses, then the rest. The
    guide is at most 12,000 characters; a plugin that does not fit is listed by name only.
    Ask prompts carry no guide. `zenmd plugins guide [folder] [--page f.md]` prints the
    same guide (behaviour 80).
76. **Facts for a fix.** An Edit prompt also carries, inside the data markers:
    - the target's problems, each with its line and message: the page's warnings (broken
      links, unknown pages, plugin and option warnings), the spelling and style alerts
      (ui/lint, when the build has it) and the Problems list's structure items, only those
      whose lines fall in the target; at most 100;
    - the folder's pages, as `path — title` lines, so a link can point at a page that
      exists; at most 400 pages and 16,000 characters, nearest folders first.
    An Insert prompt carries the page list only. The facts come from one engine call,
    `Session.AssistFacts(path, content, from, to)` (`engine/session/assist.go`), which the
    app and `zenmd ask` both use (CLI first).
77. **A check before accepting.** When an Edit or Insert answer is complete, Zenmark checks
    the page as it would be with the answer in place (`Session.AssistCheck`, the same
    warnings and lint, run on the unsaved text) and lists, under the answer, only the
    problems that are new: "1 new problem: line 14: lini: the figure does not compile". A
    problem the target already had and still has is not listed; one the answer removed is
    counted as "2 problems fixed". Replace and Insert stay enabled: the list informs, it does
    not block. While the check runs, the line says "Checking…"; if it fails, nothing is
    shown.
78. **Prompt order and limits.** Edit and Insert prompts are, in order: the rule, the
    instruction, the syntax guide, the facts, the earlier turns (behaviour 57), then the
    target or the context inside the markers. The whole prompt keeps the limits of
    behaviours 55 and 67; when it would be longer, the page list is cut first, then the
    guide's snippets, never the target. The first-use dialog shows the full prompt, guide
    and facts included.
79. **Explain this page** is Ask mode with the chip on Page and the box empty: Send with an
    empty box in Ask mode sends "Explain this page." (or "Explain this section." /
    "Explain this selection." after the chip). An empty box in Edit or Insert mode keeps
    Send disabled.
80. **CLI.** `zenmd ask edit "<instr>" --page f.md [--section "<heading>" | --lines a-b]`
    edits that part of the page and prints the whole new page; `zenmd ask insert "<instr>"
    --page f.md --line n` prints the whole new page with the text inserted; both carry the
    guide and the facts, print the new-problem list on stderr, and never write the file.
    `zenmd plugins guide [folder] [--page f.md]` prints the syntax guide. A bad heading or
    range exits 2 with "No section \"<heading>\" in f.md" or "Lines a-b are outside f.md".

### Phase 2g: polish (the page once, markdown answers, the lines that change)

Found while using phase 2f with Claude Code and Qwen3 on mlx_lm.server: every message sent the whole page again, answers
showed raw markdown, an edit did not say which lines it changes, and a small model copied the data markers into its
answer. Issue zenmark-org/zenmd#64 (markdown answers) closes with this phase.

81. **The page once per conversation.** A conversation's prompt starts the same way every turn: the rule, then the page
    as it was at the conversation's first message (the base), then the earlier turns. A turn whose page differs from the
    one the previous turn saw carries, with its question, only the change: a line diff of the page since then ("The page
    changed: lines 12–14 are now: …", at most 8,000 characters). When the change would be longer than half the page,
    or the base is no longer the open page (another page, or New Conversation), the turn starts a new base and sends the
    page in full. Edit and Insert turns send their target in full every time (it is what they change), and the page as
    context only through the base and the diffs. Agents reuse a prompt prefix they have seen (Claude Code's prompt
    cache, mlx_lm.server's and Ollama's prompt cache), so an unchanged page is not read again.
82. **Endpoint messages.** For a model server the rule is a `system` message, the base page is the first `user` message
    (with an `assistant` "Understood." after it), and each turn is a `user` message (question, plus the diff of
    behaviour 81) and its `assistant` answer. The newest question is the last message. Only the newest message is new
    from one turn to the next.
83. **Markers per conversation.** The data markers (behaviour 67) are made once per conversation, not per request, so
    the base page's block is the same bytes every turn; a marker that any text of the conversation holds is never
    used (`nextMark`). New Conversation makes new markers.
84. **Echoed markers removed.** A line of an answer that holds a marker of its request (`ZENMARK-DATA-` and its hex), or
    nothing but such a marker and punctuation, is removed as the answer streams (the engine holds back a partial line
    until it can tell), and from what Copy, Replace, Insert and `zenmd ask` give. Nothing else in the answer changes.
    The rule also says, once: "Never repeat the marker lines in your answer."
85. **Answers in markdown.** When an Ask answer (Explain, Ask…, the box) is complete it is shown rendered: the engine
    renders it as it renders a page (`host.preview` at the open page's path, the sanitiser and the page's plugins, so a
    `lini` block is a figure), in a `.zen-page` block at the panel's text size, as Settings › Plugins renders a
    snippet (`mountPage`). While it streams it is plain text. Links to pages of the folder open the page; other links go
    through the usual "Open in your browser?" check. Copy copies the markdown source. If rendering fails, the plain text
    stays. The folded Thinking stays plain text.
86. **The lines that change.** An Edit answer shows the change, not only the new text: a header "Lines 12–18: 3 removed,
    4 added" (or "Section Install, lines 12–18", or "Whole page: …"), then a line diff (`changes.ts`): removed lines
    with "−" and struck through in the quiet text colour, added lines with "+", unchanged lines folded as "… 8 unchanged
    lines" (a button that shows them), with each line's number. A **Preview** toggle beside Copy shows the new text
    rendered (behaviour 85) instead. An Insert answer's header says "Adds 6 lines at line 11", and the answer is shown
    rendered, with a **Source** toggle. Black and white only: the marks are "−", "+" and strike-through, never colour.
87. **Show the lines in the editor.** The header's line range is a button: it selects those lines in the editor and
    scrolls them into view (the editor's own selection, as Find does), without changing anything. It is disabled with
    "The text has changed" when the target no longer matches (behaviour 69).
88. **CLI.** `zenmd ask edit … --diff` prints a unified diff of the page (`--- a/f.md`, `+++ b/f.md`) instead of the whole
    new page, so `zenmd ask edit … --diff | git apply` works; `zenmd ask insert … --diff` the same. Echoed markers are
    removed from everything `zenmd ask` prints.

89. **The agent in the panel.** The box's chip row shows, on its right, the agent the next message goes to: a quiet
    button with the agent's name ("claude ▾", `aria-haspopup="menu"`, "Agent: claude" as its accessible name). Its
    menu lists the agents of `config.yml` as `menuitemradio`s, the default marked "(default)"; choosing one sends this
    window's next messages to it (kept per window, as the mode is), and the default stays as Settings › Agents set it.
    With one agent the name is plain text, with no menu. A chosen agent that leaves `config.yml` falls back to the
    default. The list and the default are read again when the panel opens, when the window gains focus, and when
    `agents:changed` arrives: the app emits it after Use as Default, Allow and Forget in Settings › Agents, so the
    panel follows a new default at once (closes zenmark-org/zenmd#65). Each answer's header keeps naming the agent
    that gave it.

90. **Rendered as it streams.** An Ask answer (behaviour 85) is rendered while it streams, not only at the end. The
    streamed text is split at the last finished block: the last blank line that is outside a code fence (an open
    ```` ``` ```` or `~~~` fence, or an open `:::` container, finishes only at its closing line). Everything before it
    is rendered by the engine (`host.preview`, as behaviour 85) and mounted; the block still being written is shown
    below it as plain text. Renders are throttled to at most one every 250 ms, one at a time; an answer piece that
    arrives while a render runs waits for the next one. A new render replaces the old one only when it is ready, so
    the shown text never blanks. When the answer ends, the whole text is rendered once more (behaviour 85). A plugin
    block (a `lini` figure, a diagram) is therefore rendered only when it is complete. A render that fails keeps the
    last good one and the plain tail; Copy gives the markdown; the folded Thinking stays plain; Edit and Insert views
    (behaviour 86) are unchanged. With `prefers-reduced-motion` nothing animates in any case.
91. **Room to answer.** A model server is asked for at most `max_tokens` tokens: the request body of behaviour 48
    gains `"max_tokens": N`, N being the agent's `max_tokens:` in config.yml (an integer 256–131072; another value
    warns and is ignored; only with `endpoint:`, like `model:`), else 8192. Servers cap an answer that names no
    limit (mlx_lm.server: 512 tokens), and a reasoning model such as Qwen3 can spend all of them thinking. When an
    answer ends with `finish_reason: "length"` and nothing but thinking, the failure is "The model used its N tokens
    thinking and stopped before it answered. Raise max_tokens for this agent in config.yml, or ask for less." in
    place of "The server answered with nothing." (which stays for an empty answer that ended for another reason).
    An answer that has text and ends at the limit is kept as it is. Settings › Agents shows the limit with the
    address and model ("http://127.0.0.1:8080 · model … · up to 8192 tokens"), and `zenmd ask` sends the same limit.

### Phase 3: MCP

32. `zenmd mcp [folder]` is an MCP server on stdin and stdout for one folder.
    The agent starts it. It opens no port, needs no window and runs no plugin scripts.
33. It only reads. The tools:

    | Tool | Arguments | Answer |
    |---|---|---|
    | `list_pages` | `glob?` | path and title of each page |
    | `read_page` | `path` | the page's markdown |
    | `search` | `query`, `case?`, `word?` | matches by page, with line numbers |
    | `check` | `path?` | structure and link problems, as `zenmd check` |
    | `glossary` | `folder?` | terms with their definitions |
    | `selection` | – | the text the user shared last, with its page and title |

34. Paths are relative to the folder. Anything outside it, hidden files and
    files that are not markdown are refused. Answers are capped at 256 KB and say when they were cut.
35. Share with Agents writes the selection, its page and the time to one file in
    Zenmark's own state folder, readable only by the user. The status line says "Shared
    with agents" with Stop Sharing. Sharing again replaces it.
    Zenmark removes it when it quits.
36. `selection` answers only for the folder the server was started for, and only
    for a share less than an hour old. Otherwise it answers that nothing is shared.
37. Settings › Agents has a Connect row, "Let an agent read this folder", with
    the setup command for the open folder and a Copy button.

## Architecture

- **Menu.** `kit/ui/src/selection/` has the feature: `index.ts` listens for
  `contextmenu` and the shortcut, `entries.ts` builds the list from a
  `SelectionContext` and the host (pure, so it is tested without a window), and
  `menu.ts` adapts `openMenu` of `kit/ui/src/nav/menu.ts`. The menu
  component is used as it is, not copied. Items are data, so phases 2 and 3 add
  entries and change no existing one.
- **Selection.** The reader uses the document's `Selection` inside the article.
  The editor uses the textarea's `selectionStart` and `selectionEnd`. Both give a
  `SelectionContext`. The editor's carries the range, which Replace needs.
- **Engine.** `Session.SelectionInfo` answers from the linter's last result, the
  dictionary and `GlossaryFiles.List`. `engine/session/lint.go` drops
  dictionary words after Vale returns, so Vale's own configuration is not
  changed. `engine/config/dictionary_edit.go` edits YAML the way `checkedit.go` does, with a parse-back check.
- **Agents.** `engine/agents` is headless: the config, the prompts, finding the
  program, the process (its own process group, a temporary empty working
  directory, a small environment) and the stream. `zenmd ask` and the app call it. It imports no UI and no Wails.
- **Endpoint.** `engine/agents/endpoint.go` is the HTTP client for behaviours 46–50, with
  the standard library only: an `http.Client` with `Proxy: nil`, `CheckRedirect` that
  refuses, and a `net.Dialer` whose `Control` refuses any address that is not loopback.
  `Ask` chooses the process or the endpoint by the agent's kind; the callers do not change.
- **MCP.** `engine/mcp` is JSON-RPC 2.0, one message per line, with the standard
  library only. It is built on `engine/session`'s readers and `engine/search`. Nothing but
  protocol messages goes to stdout. Logs go to stderr.
- **Data flow.** Menu → host method → `apps/zenmark` (one line each) → engine.
  A word added → config written → `dictionary:changed` → each window lints again.
  An agent's output → `agent:output` events → the Agent panel.
- **Side panel.** `kit/ui/src/shell/sidepanel.ts` is the shared side panel: a header
  (title, extra header buttons, ×), a body, the resize edge, the width memory and the
  narrow-window rule. `Layout.setSidePanel` places it in the frame. The agent code
  fills its body and owns nothing of the frame. A later side panel (an outline, notes)
  reuses it.

## Interfaces

```go
// engine/config
func AddWords(src []byte, words []string) ([]byte, error)    // the dictionary: key only
func RemoveWords(src []byte, words []string) ([]byte, error)
func (c *Config) Dictionary() []string                       // both files, joined and sorted

// engine/session
type SelectionInfo struct {
	Misspelt   bool     `json:"misspelt"`   // one word, marked by spelling
	Term       string   `json:"term"`       // the term's page, "" when there is none
	Glossaries []string `json:"glossaries"` // glossary folders, the nearest to the page first
}
func (s *Session) SelectionInfo(path, text string) (SelectionInfo, error)
func (s *Session) AddWord(word string, global bool) error
func (s *Session) RemoveWord(word string, global bool) error

// engine/agents (phase 2)
type Agent struct {
	ID    string
	Run   []string // program and arguments
	Env   []string // names of extra variables to pass
	Found string   // the program's full path, "" when it is missing
}
type Request struct{ Action, Title, Text, Question string } // Action: explain, fix, ask
const MaxText = 8000
func List(c *config.Config) ([]Agent, error)
func Prompt(r Request) (string, error)
func Ask(ctx context.Context, a Agent, r Request, out io.Writer) error

// engine/mcp (phase 3)
func Serve(ctx context.Context, s *session.Session, shared func() (Shared, bool), in io.Reader, out io.Writer) error
type Shared struct {
	Root, Path, Title, Text string
	At                      time.Time
}

// apps/zenmark (service)
func (z *Zen) SelectionInfo(path, text string) (session.SelectionInfo, error)
func (z *Zen) AddWord(word string, global bool) error
func (z *Zen) RemoveWord(word string, global bool) error
func (z *Zen) Agents() ([]AgentInfo, error)                    // phase 2
func (z *Zen) AllowAgent(id string) error
func (z *Zen) AskAgent(agent string, r agents.Request) (id string, err error)
func (z *Zen) CancelAgent(id string) error
func (z *Zen) ShareSelection(path, title, text string) error   // phase 3; "" stops sharing
```

```ts
// kit/ui/src/selection
export type SelectionContext = {
  text: string; path: string; title: string; where: "reader" | "editor";
  range?: { start: number; end: number }; // the editor's
};
export function selectionEntries(c: SelectionContext, host: KitHost, info: SelectionInfo | null, act: SelectionActions): MenuEntry[];

// KitHost (all optional; an item whose method is missing is left out)
selectionInfo?(path: string, text: string): Promise<SelectionInfo>;
addWord?(word: string, global: boolean): Promise<void>;
removeWord?(word: string, global: boolean): Promise<void>;
askAgent?(agent: string, r: AgentRequest): Promise<string>;
cancelAgent?(id: string): Promise<void>;
shareSelection?(path: string, title: string, text: string): Promise<void>;
// Ctx: the text fills the New Term dialog
newTerm?(folder: string, term?: string): void;
```

```text
zenmd dictionary add <word>… [--global]
zenmd dictionary remove <word>… [--global]
zenmd dictionary list [--global] [--json]
zenmd ask explain|fix|"<question>" [--agent <id>] [--title <text>] [--yes]
zenmd ask --list
zenmd mcp [folder]
```

Events: `dictionary:changed` (phase 1), `agent:output` `{ id, text, done, error }` (phase 2); the page event `zen:agent-panel` (`{ open?: boolean }`, phase 2b, in place of `zen:inspector-agent`). Menu: Edit › Selection Actions…, ⇧⌘A; View › Agent Panel, ⌥⌘A (phase 2b).
Config keys: `dictionary`, `agents`.

Phase 2b, in kit/ui:

```ts
// kit/ui/src/shell/sidepanel.ts
export type SidePanelOptions = {
  id: string;                 // "agent"; the width is remembered per id
  title: string;              // "Agent"
  headerButtons?: HTMLButtonElement[]; // before the ×, e.g. Clear
  onClose(): void;            // the ×, Esc inside the panel
};
export type SidePanel = { el: HTMLElement; body: HTMLElement; width(): number; destroy(): void };
export function createSidePanel(doc: Document, o: SidePanelOptions): SidePanel;

// kit/ui/src/shell/layout.ts, added to Layout
/** Puts a side panel beside the page, on the side away from the sidebar; null removes it. Not in the view group. */
setSidePanel(panel: SidePanel | null): void;

// kit/ui/src/selection/ask.ts: replaces createAgentTab
export function createAgentPanel(o: { doc: Document; host: AgentHost; layout: Pick<Layout, "setSidePanel" | "setNotice"> }):
  { open(): void; close(): void; toggle(): void; isOpen(): boolean; destroy(): void };
export const AGENT_PANEL = "zen:agent-panel"; // detail { open?: boolean }: open, close or toggle
```

## Tests

Written first and committed failing, phase by phase.

| # | Behaviour | Test |
|---|---|---|
| 1 | 1–3, 8 opening, system menu kept, selection and focus restored | `kit/ui/src/selection/index.test.ts` |
| 2 | 4–6 items by place, host and answer; separators; disabled until known | `kit/ui/src/selection/entries.test.ts` |
| 3 | 7 Copy as Quote, with many lines and brackets in the title | `kit/ui/src/selection/entries.test.ts` |
| 4 | 9, 11 both lists joined, case rules, bad values warn | `engine/config/dictionary_edit_test.go: TestDictionary` |
| 5 | 12 only the key changes; refuses broken YAML | `engine/config/dictionary_edit_test.go: TestAddWords, TestRemoveWords, TestAddWordsRefuses` |
| 6 | 10, 13 alerts dropped, others kept, event sent | `engine/session/dictionary_test.go: TestLintDictionary, TestAddWordEvent` |
| 7 | 15 `.vale.ini` and vocabularies untouched | `engine/session/dictionary_test.go: TestValeFilesUntouched` |
| 8 | 14 the command and its exit codes | `internal/cli/dictionary_test.go: TestDictionaryCommand` |
| 9 | 16–18 nearest glossary, existing term, folded match | `engine/session/selection_test.go: TestSelectionInfo` |
| 10 | 16, 17 the dialog is filled and has the choice | `apps/zenmark/frontend/src/shell/newterm.test.ts` |
| 11 | 19, 20 feature needs; a folder's `agents:` is ignored | `engine/agents/agents_test.go: TestFolderCannotSetAgents`, `kit/assembly/assembly_test.go: TestAgentsFeature` |
| 12 | 21 the preset's arguments; lookup order | `engine/agents/agents_test.go: TestClaudePreset, TestFind`, `engine/agents/stream_test.go: TestClaudeStream` |
| 13 | 22, 23 prompts; size limit; only the named fields | `engine/agents/agents_test.go: TestPrompt, TestPromptSendsNoPath` |
| 14 | 26 cancel stops children; silence and size limits; a failure is no answer | `engine/agents/run_test.go: TestCancelKillsGroup, TestLimits, TestFailureIsNotAnAnswer` |
| 15 | 24 permission asked, remembered, asked again after a change | `engine/agents/allow_test.go: TestAllowed`, `apps/zenmark/agents_test.go: TestAllowAgent` |
| 16 | 25, 27, 28, 43 the panel's requests, Replace as one undo, changed text | `kit/ui/src/selection/ask.test.ts` |
| 17 | 29 stdin, `--yes`, no terminal, `--list` | `internal/cli/ask_test.go: TestAskCommand` |
| 18 | 30, 31 Settings › Agents, empty state | `apps/zenmark/frontend/src/shell/agents.test.ts` |
| 19 | 32, 33 handshake, tool list, each tool | `engine/mcp/mcp_test.go: TestHandshake, TestTools` |
| 20 | 34 refused paths; caps | `engine/mcp/mcp_test.go: TestRefusesPaths, TestCapped` |
| 21 | 35, 36 sharing, other folder, expired, removed on quit | `apps/zenmark/share_test.go: TestShareSelection`, `engine/mcp/mcp_test.go: TestSelectionTool` |
| 22 | Security: arguments, environment, working directory | `engine/agents/run_test.go: TestPromptNotInArguments, TestEnvironment, TestEmptyWorkingDir` |
| 23 | Security: nothing selected, asked or answered is logged | `apps/zenmark/selection_test.go: TestSelectionNotLogged` (phase 1), `apps/zenmark/agents_test.go: TestAgentNotLogged` (phase 2) |
| 24 | 37 the setup command quotes the folder's path | `apps/zenmark/frontend/src/shell/agents.test.ts` |
| 25 | 38, 42 the side, the width limits, the remembered width, the narrow window | `kit/ui/src/shell/sidepanel.test.ts`, `kit/ui/src/shell/layout.test.ts` |
| 26 | 39 stays open with Settings, Export and the Inspector; one side panel at a time | `kit/ui/src/shell/layout.test.ts` |
| 27 | 40, 41 opens on a request; button, menu, ⌥⌘A, ×, Esc; closing cancels nothing; the notice | `kit/ui/src/selection/ask.test.ts`, `apps/zenmark/menu_test.go` |
| 28 | 44, 45 empty and no-agent text; no Agent tab; nothing without the feature | `kit/ui/src/selection/ask.test.ts`, `kit/ui/src/inspector/inspector.test.ts` |
| 29 | 46, 47 the `endpoint:` key, one kind per agent, the address rules | `engine/config/agents_test.go: TestAgentEndpoint` |
| 30 | 47 a non-loopback address, a name resolving elsewhere, a proxy, a redirect: refused | `engine/agents/endpoint_test.go: TestEndpointLoopbackOnly, TestEndpointNoProxy, TestEndpointNoRedirect` |
| 31 | 48, 49 the request body, no Authorization; streamed and one-object answers | `engine/agents/endpoint_test.go: TestEndpointRequest, TestEndpointStream, TestEndpointJSON` |
| 32 | 50 nothing listening, an error status, a cut stream, the limits, cancel | `engine/agents/endpoint_test.go: TestEndpointFailures, TestEndpointLimits, TestEndpointCancel` |
| 34 | 54, 55, 63 the box, ↩ and ⇧↩, Send's states, the chip follows the page and toggles | `kit/ui/src/selection/chat.test.ts` |
| 35 | 56 what is sent: the draft, no path, the markers, the 48,000 cut, the question limit | `engine/agents/prompt_test.go: TestChatPrompt`, `kit/ui/src/selection/chat.test.ts` |
| 36 | 57, 58 earlier turns sent, oldest dropped past 96,000, failed turns not kept, New Conversation | `engine/agents/prompt_test.go: TestChatHistory`, `kit/ui/src/selection/chat.test.ts` |
| 37 | 59 the thread; menu requests stay separate | `kit/ui/src/selection/chat.test.ts` |
| 38 | 60 roles for an endpoint, one prompt for the others | `engine/agents/endpoint_test.go: TestEndpointConversation`, `engine/agents/prompt_test.go: TestChatPromptTurns` |
| 39 | 62 `--page` | `internal/cli/ask_test.go: TestAskPage` |
| 40 | 64, 65 Edit… in the menu (editor only) and the box's Edit toggle; disabled in the reader | `kit/ui/src/selection/entries.test.ts`, `kit/ui/src/selection/chat.test.ts` |
| 41 | 66 the target: selection or whole page; the chip says which; captured at send | `kit/ui/src/selection/chat.test.ts`, `kit/ui/src/selection/ask.test.ts` |
| 42 | 67 the edit prompt, the limits, a long page refused, turns sent but not kept | `engine/agents/prompt_test.go: TestEditPrompt`, `kit/ui/src/selection/chat.test.ts` |
| 43 | 68, 71 `<think>` removed and folded; a lone code fence unwrapped; nothing else touched | `kit/ui/src/selection/ask.test.ts`, `engine/agents/prompt_test.go: TestCleanReplacement` |
| 44 | 69 Replace Page as one undo, changed text, failure, the line count, No changes | `kit/ui/src/selection/ask.test.ts`, `kit/ui/src/selection/changes.test.ts` |
| 45 | 70 `zenmd ask edit`, `--page`, never writes | `internal/cli/ask_test.go: TestAskEdit` |
| 46 | 72 the three modes, ⌘1–⌘3, kept per window, the reader | `kit/ui/src/selection/chat.test.ts` |
| 47 | 73 the section at the cursor: levels, top of page, fenced headings; the chip, widening and its menu | `kit/ui/src/selection/section.test.ts`, `kit/ui/src/selection/chat.test.ts` |
| 48 | 74 Insert at the cursor on lines of its own, one undo, disabled when the line changed | `kit/ui/src/selection/ask.test.ts` |
| 49 | 75 the guide: page's plugins only, the order, the 12,000 limit, names only past it, no guide for Ask | `engine/agents/guide_test.go: TestGuide`, `engine/agents/prompt_test.go: TestAssistPrompt` |
| 50 | 76 the facts: problems in the target only, the page list and its limits | `engine/session/assist_test.go: TestAssistFacts`, `engine/agents/facts_test.go` |
| 51 | 77 new problems only, problems fixed, Checking…, a failed check shows nothing | `engine/session/assist_test.go: TestAssistCheck`, `kit/ui/src/selection/ask.test.ts` |
| 52 | 78 the order, cutting the page list then the snippets, never the target; the dialog shows all | `engine/agents/prompt_test.go: TestAssistPromptLimits`, `kit/ui/src/selection/ask.test.ts` |
| 53 | 79 an empty Ask sends "Explain this page."; empty Edit and Insert keep Send disabled | `kit/ui/src/selection/chat.test.ts` |
| 54 | 80 `zenmd ask edit --section/--lines`, `zenmd ask insert --line`, `zenmd plugins guide`, bad ranges exit 2 | `internal/cli/ask_test.go: TestAskAssist`, `internal/cli/plugins_test.go: TestPluginsGuide` |
| 55 | 81 the base page once; a changed page sends only its diff; a big change or another page starts a new base | `engine/agents/prompt_test.go: TestConversationBase`, `kit/ui/src/selection/chat.test.ts` |
| 56 | 82 endpoint messages: system rule, base page first, only the newest message new | `engine/agents/endpoint_test.go: TestEndpointStablePrefix` |
| 57 | 83 markers per conversation, never one a text holds, new on New Conversation | `engine/agents/prompt_test.go: TestConversationMarkers`, `kit/ui/src/selection/chat.test.ts` |
| 58 | 84 echoed markers removed while streaming (split across pieces) and from Copy, Replace, Insert, `zenmd ask` | `engine/agents/clean_test.go: TestStripMarkers`, `engine/agents/run_test.go`, `internal/cli/ask_test.go` |
| 59 | 85 a finished Ask answer rendered (plugins, sanitiser), plain while streaming, links, Copy gives source, failure keeps text | `kit/ui/src/selection/answer.test.ts` |
| 60 | 86 the diff view: header, −/+ lines with numbers, folded unchanged lines, Preview and Source toggles | `kit/ui/src/selection/changes.test.ts`, `kit/ui/src/selection/answer.test.ts` |
| 61 | 87 the line range selects and reveals the lines; disabled when the text changed | `kit/ui/src/selection/ask.test.ts` |
| 62 | 88 `--diff` prints a unified diff that `git apply` takes | `internal/cli/ask_test.go: TestAskDiff` |
| 63 | 89 the agent button and its menu, one agent as plain text, the choice per window, falling back, `agents:changed` and focus refresh | `kit/ui/src/selection/chat.test.ts`, `apps/zenmark/agents_test.go: TestAgentsChangedEvent` |
| 64 | 90 the split at the last finished block (fences, `:::`), rendered head and plain tail, the 250 ms throttle and one render at a time, no blanking, the final render, a failed render keeps the last good one | `kit/ui/src/selection/answer.test.ts`, `kit/ui/src/selection/ask.test.ts` |
| 65 | 91 `max_tokens` sent (default 8192, the agent's value, out-of-range warns), the thinking-only failure at the limit, a partial answer at the limit kept, the Settings line, `zenmd ask` sends it | `engine/agents/endpoint_test.go`, `engine/config/agents_test.go`, `internal/cli/ask_test.go`, `apps/zenmark/frontend/src/shell/agents.test.ts` |
| 33 | 51, 52, 53 permission key, the dialog, Settings' check, `--list` | `engine/agents/allow_test.go: TestAllowedEndpoint`, `apps/zenmark/agents_test.go`, `internal/cli/ask_test.go`, `kit/ui/src/selection/ask.test.ts`, `apps/zenmark/frontend/src/shell/agents.test.ts` |

Edge cases to cover: a selection that starts in one block and ends in another;
only white space; emoji and combining accents; right-to-left text; "don't" and
"widget's"; a word that is a YAML keyword (`no`, `null`, `1.0`); a selection in a
read-only app and in a page opened alone (no folder: My Dictionary, the Clipboard group and Find only);
a term whose title has brackets; the page changing on disk while the menu is open;
an agent that prints nothing, prints to stderr only, or exits with an error; a
folder path with spaces and quotes; malformed and very long JSON-RPC lines.

## UI

**UI consistency:** one new pattern in phase 2b, the side panel: a shared component in kit/ui that the next side panel reuses, with its rule written into docs/wiki/UI.md's Principles. Everything else reuses what exists.

| View | Pattern it reuses |
|---|---|
| The menu | the sidebar's context menu (`openMenu`, `.zen-menu`): look, keyboard, placing, dismissal |
| New Term | the dialog that exists, with its field filled |
| First use of an agent | `confirmDialog`, with the text to be sent in a scrolling block |
| Answers | the side panel (phase 2b, new shared component `sidepanel.ts`), with the panel's header tools, padding and empty, loading and error styles |
| Settings › Agents | the Settings frame: items on the left, details on the right, empty text in the left column |
| "Added to dictionary", "Shared" | the status line of the sidebar menu, with one quiet button |

- **No floating toolbar.** UI.md asks for quiet chrome, where nothing moves unless the
  user moved it, so selecting text shows nothing. The Edit menu item makes the menu discoverable.
- **States.** Menu: open, item disabled, item waiting. Agent panel: no requests
  yet, no agent set up, waiting, streaming, done, cancelled, failed (the agent's message, and Try Again).
- **Keyboard.** ⇧F10, the context-menu key or ⇧⌘A to open. ↑ ↓ Home End Enter Esc as in
  ui/sidebar-menu. Replace, Copy and Cancel are buttons in tab order. ⌥⌘A opens or closes the Agent panel; opening it by
  hand puts the focus in it, opening it on a request leaves the focus at the selection; Esc in it closes it and returns the focus.
- **Accessibility.** `role="menu"` named "Selection". The answer is an
  `aria-live="polite"` region that announces the end, not each piece. Focus
  returns to the selection. The disabled Replace says why through `aria-describedby`.
- **Agent panel.** `<aside aria-label="Agent">`; its resize edge is a `role="separator"` with `aria-valuenow`, moved
  with ← → as the sidebar's. The button's icon is a plain speech bubble (`icons.ts`), not a sparkle.
- Tokens only. No colour, and no AI icon or sparkle. `prefers-reduced-motion` needs nothing, as nothing animates.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A folder makes Zenmark run a program | agents come from `config.yml` only; a folder's `agents:` is ignored | `TestFolderCannotSetAgents` |
| Shell injection through the selection | the program is started with an argument list, never a shell; the text goes on stdin | `TestPromptNotInArguments` |
| Text is sent without the user knowing | the first use shows the exact text and the command; Cancel is the default; nothing is sent unasked | `TestAllowAgent`, `ask.test.ts` |
| The page gives the agent orders (prompt injection) | the preset turns tools and MCP servers off; an empty working directory; the prompt marks the text as data; the answer is only text, and changes nothing without a click | `TestClaudePreset`, `TestEmptyWorkingDir` |
| A custom command has tools of its own | Zenmark cannot prevent that: the first-use dialog and the docs say so | `ask.test.ts` (the wording is shown) |
| The answer puts HTML or scripts into the page | `textContent` only; a replacement is source text and goes through the sanitiser when it is rendered | `ask.test.ts` |
| Secrets reach the agent through the environment | only `HOME`, `USER`, `PATH`, `TMPDIR`, `LANG` and the names listed in `env:` are passed | `TestEnvironment` |
| An agent runs on after Cancel or quit | its own process group, stopped on cancel, window close and quit | `TestCancelKillsGroup` |
| The text leaves the Mac through an endpoint | `http://` with a loopback host only; the dialed address must be loopback (a name that resolves elsewhere fails); no proxy; no redirects | `TestEndpointLoopbackOnly`, `TestEndpointNoProxy`, `TestEndpointNoRedirect` |
| Another program listens on that port | the user named the address and allowed it once; the dialog shows it; the answer is only text and changes nothing without a click | `TestAllowedEndpoint` |
| MCP reads outside the folder | every path goes through `workspace.Resolve`; markdown only; links out of the folder refused | `TestRefusesPaths` |
| MCP exposes what was not shared | no port; `selection` needs an explicit share, the same folder and less than an hour; the file is mode 0600 | `TestSelectionTool`, `TestShareSelection` |
| A dictionary edit damages the config | only the key changes, with a parse-back check, else the file is left alone; atomic write | `TestAddWordsRefuses` |
| The whole page is sent without the user meaning to | only from the box, only with the Page chip on (visible, toggled per question); the first use shows the full prompt; the path is never sent | `chat.test.ts`, `TestChatPrompt` |
| A page gives the agent orders | the page and earlier turns are inside the markers as data, as the selection is | `TestChatPrompt` |
| An edit changes more than the user meant | Replace only after a click, with the size of the change on the button; one undo step; nothing saved until ⌘S; disabled if the text changed meanwhile | `ask.test.ts`, `changes.test.ts` |
| A page tells the agent to slip something into the edit | the page is data inside the markers; the change count shows how much changes; the user reviews before saving | `TestEditPrompt` |
| An insert or a section edit lands in the wrong place | the place is captured at send and checked before the click; disabled with "The text has changed"; one undo step | `ask.test.ts` |
| The guide or the facts send what the user did not see | the first-use dialog shows the whole prompt; the page list holds paths and titles inside the open folder only, never contents; no absolute path | `TestAssistFacts`, `TestAssistPrompt` |
| An external plugin's help text gives the agent orders | the guide is inside the data markers with the page; help is capped by `CheckHelp` | `TestGuide` |
| A page or an answer forges a marker to close its block | markers stay secret per conversation and are never one any text of the conversation holds; echoed markers are removed from answers | `TestConversationMarkers`, `TestStripMarkers` |
| A rendered answer runs scripts or loads remote content | rendered by the engine with the page sanitiser, as a page is; links go through the external-link check | `answer.test.ts` |
| The conversation is kept | in memory only, per window; never written to disk or logged | `chat.test.ts`, `TestAgentNotLogged` |
| Selected text in logs | the text, prompts and answers are never logged, only sizes and outcomes | `TestSelectionNotLogged`, `TestAgentNotLogged` |

## Notes

- **Decisions (approved 2026-12-14):**
  1. *Agents are the user's own command-line tools or a model server on this Mac (phase 2c, decided 2026-12-15), not an API key in Zenmark.*
     It keeps keys and network code out of the app and works with any provider.
     The cost is that the user needs such a tool. A built-in provider (a key in the
     Keychain, as docs/wiki/ADDONS.md sketches for `assistant`) can come later as one more kind of agent.
  2. *The dictionary is ours (`dictionary:`), not Vale's vocabulary.* It works
     without a `.vale.ini` and in one format for both scopes. Someone who runs
     `vale` by hand keeps a separate list.
  3. *MCP only reads.* Letting an agent write needs a review view in the app, in its own spec.
- **To check first (phase 1):** Paste from an in-page menu. The macOS web view may show
  its own Paste button when a page reads the clipboard. If it does, leave Paste out: ⌘V and the system's menu (⇧) still have it.
- **Checked (phase 2, 2026-12-14, Claude Code 2.1.322):** the preset's command starts with
  the small environment and an empty working directory, and its `init` line lists no tools, MCP
  servers, skills or commands. With an expired sign-in it exits 1 and puts the message on
  stdout (hence the `result` line's `is_error`). Signed in, a Fix prompt with a made-up sentence
  answered in about a second, in three text deltas that join to the `result` text, and treated an order
  inside the marked text as text to correct.
- **Checked (phase 3, 2026-12-21):** `zenmd mcp` is a dual-era server: the current revision 2026-07-28
  (no handshake, `_meta` on every request, `server/discover`, `resultType` on every result, -32022 for an
  unsupported version) and the `initialize` handshake of 2025-11-25, 2025-06-18 and 2025-03-26 for clients that
  still send it. The setup command is Claude Code's `claude mcp add zenmark -- zenmd mcp '<folder>'`.
  Sharing needs the `agents` feature; the share file is `shared-selection.json` beside the global `config.yml`.
- **Out of scope:** writing through MCP; agents that edit several pages, or files without the editor; a side-by-side review of an edit (a later spec, if Replace with undo is not enough); a conversation kept
  after the window closes, or sent with Explain and Fix; Look Up, Translate and Read Aloud; spelling suggestions (the system's menu has
  them: hold ⇧); linking a word to its term in the page; a menu in exported sites;
  highlights and notes; Replace from the reader.
- **Integration (done by the lead at merge):**
  - *Phase 1:* `kit/ui/src/host.ts` the three host methods; `kit/ui/src/shell/types.ts`
    `newTerm?(folder, term?)`; `kit/ui/src/page/index.ts` and `kit/ui/src/editor/index.ts`
    mount the selection menu; `kit/ui/src/index.ts` the export and the CSS;
    `apps/zenmark/frontend/src/api/{index,wails,fake}.ts`; `apps/zenmark/frontend/src/shell/shell.ts`
    passes the term; `apps/zenmark/menu.go` Edit › Selection Actions… (⇧⌘A) and its greying in `menustate.go`;
    `engine/config/config.go` the `dictionary` key; `internal/cli/{cli,reference}.go` the command;
    the method list of `TestServiceMethodsUnchanged` and the bindings.
  - *Phase 2:* `kit/assembly/{catalog,assembly}.go` the `agents` feature (needs `reader` and
    `inspector`, left out of the App Store channel), then regenerate; `apps/zenmark/app-assembly.yml`;
    `FEATURE_IDS` in `kit/ui/src/shell/types.ts`; `engine/config/config.go` `agents` (global only, as `updates`);
    the Inspector's tab list; `apps/zenmark/frontend/src/shell/settings.ts`; `engine/agents` in
    `TestPackageLayout`; `internal/cli/{cli,reference}.go`.
  - *Phase 2b:* `kit/ui/src/index.ts` exports `createSidePanel` and the CSS; `kit/ui/src/host.ts` and the api
    files need nothing new; `docs/wiki/UI.md`: a **Side panels** line in Principles (beside the page, away from
    the sidebar, not in the view group, one at a time, `sidepanel.ts`), the Agents bullet and the top bar's
    action list; the phase 2 CHANGELOG line says the answer streams into a panel beside the page.
  - *Phase 2c:* `kit/ui/src/host.ts` `AgentInfo` (behaviour 53) and the fake api's agent list; `engine/config/config.go`
    needs nothing (the key is parsed in `agents.go`); the bindings if `AgentInfo`'s Go type changes; `docs/wiki/UI.md` Agents
    bullet: "a program or a server on this Mac".
  - *Phase 2d:* `kit/ui/src/host.ts` `AgentRequest` gains `page?` and `history?`; the Go `agents.Request` the same
    (`Page`, `History []Turn`), so the bindings are regenerated; `docs/wiki/UI.md` Agents bullet: the box and the chip.
  - *Phase 2e:* `kit/ui/src/host.ts` `AgentRequest.action` gains `"edit"` and the request `instruction?`; the Go
    `agents.Request` the same; `internal/cli/{cli,reference}.go` and the generated CLI reference; `docs/wiki/UI.md` Agents
    bullet: Edit…, the Edit toggle, "Replace Page (n lines changed)", the folded Thinking.
  - *Phase 2f:* `kit/ui/src/host.ts` `AgentRequest` gains `mode?: "ask" | "edit" | "insert"`, `from?`/`to?` (the target's
    lines) and `line?`, and the host `assistCheck(path, content)`; the Go `agents.Request` the same, so the bindings are
    regenerated; the fake api gives facts and a check; `internal/cli/{cli,reference}.go` and the generated CLI reference;
    `docs/wiki/UI.md` Agents bullet: the three modes, the section chip, Insert at Line n, the new-problem line. Issue
    zenmark-org/zenmd#63 (applying an answer) closes with this phase.
  - *Phase 2g:* `kit/ui/src/host.ts` and the Go `agents.Request` gain the conversation's `base?` page and `marker?`
    (or the frontend keeps them and the request carries them; the bindings are regenerated); `kit/ui/src/selection/index.ts`
    for selecting a line range in the editor if `editorTarget` needs a method; `internal/cli/reference.go`;
    `docs/wiki/UI.md` Agents bullet: rendered answers, the diff view, Preview and Source. A Claude Code session kept
    with `--resume` would avoid sending the page at all, but needs session persistence, which writes the page under
    `~/.claude`; it is left out, and the preset keeps `--no-session-persistence`.
  - *Phase 3:* `engine/mcp` in `TestPackageLayout`; `internal/cli/{cli,reference}.go`; the quit hook in `apps/zenmark/app.go`.
  - *Each phase:* its row in `specs/README.md`, `docs/wiki/UI.md` (Views, the selection menu),
    the generated CLI reference, and a how-to in `docs/public/zenmd/how-tos/`. Phases 2 and 3 also move the
    `mcp` and `assistant` ideas of `docs/wiki/ADDONS.md` to this spec.
- **App Store / sandbox:** phase 1 works there. A sandboxed app cannot start the
  user's programs, so the `agents` feature is left out: no Agent group, tab or settings.
  `zenmd mcp` belongs to the command-line tool, not the store build.
- **Changelog:** under Unreleased, Added:
  - *Phase 1:* "Right-click selected text in a page or the editor to add a word to the
    dictionary, make a glossary term, copy it as a quote or search for it; `dictionary:` in
    `.zenmd.yml` and `config.yml`, and `zenmd dictionary add|remove|list` (ui/selection-menu)."
  - *Phase 2:* "Explain, fix or ask about selected text with a command-line agent you
    have installed, such as Claude Code; `agents:` in `config.yml`, Settings › Agents and `zenmd ask` (ui/selection-menu)."
  - *Phase 2b:* no new line (phase 2 is not released yet); the phase 2 line becomes "…such as Claude Code: the
    answer streams into a panel beside the page, and Replace puts a fix in the editor…".
  - *Phase 2c:* "Ask a model server running on your Mac, such as mlx_lm.server, Ollama or LM Studio: `endpoint:` in
    `config.yml` agents (ui/selection-menu)."
  - *Phase 2d:* "Talk with an agent about the open page from a box in the Agent panel; follow-up questions remember the
    conversation, and `zenmd ask --page` sends a page with a question (ui/selection-menu)."
  - *Phase 2e:* "Edit… asks an agent to change the selection or the whole page with your instruction; Replace puts the
    result in the editor as one undo step, and `zenmd ask edit` does the same in a terminal (ui/selection-menu)."
  - *Phase 2f:* "The Agent panel helps with the page: Ask, Edit or Insert on the selection, the section at the cursor or
    the whole page, using the page's own Zenmark blocks; problems a change adds are shown before you accept it, and
    `zenmd ask insert` and `zenmd plugins guide` do the same in a terminal (ui/selection-menu)."
  - *Phase 2g:* "Agent answers are shown as formatted markdown, an edit shows the lines it changes before you accept
    it, a conversation sends the page once and then only what changed, and `zenmd ask edit --diff` prints a patch
    (ui/selection-menu)."
  - *Phase 3:* "`zenmd mcp` lets agents read a folder's pages, search, problems and glossary,
    and the selection you share with them (ui/selection-menu)."

## Prompt

One brief per phase. A phase starts when the one before it is merged.

> **Phase 1.** Implement behaviours 1–18 of `specs/ui/selection-menu/spec.md`
> following the rules in `specs/README.md`. Context: the menu component is
> `kit/ui/src/nav/menu.ts` (use it, do not copy it); glossary code is
> `engine/session/glossary.go` and `apps/zenmark/frontend/src/shell/newterm.ts`; spelling
> alerts come from `engine/session/lint.go`; config edits follow `engine/config/checkedit.go`.
> Edit only the phase 1 paths in *Owns* and report the Integration lines. Tests first,
> committed failing (rows 1–10, and 23). No new dependencies. Do not launch the app, start
> servers, push or touch `main`. Done when `go vet ./... && go test ./...`,
> `npx tsc --noEmit` and `npx vitest run` pass, and the items, keys and empty cases
> in the tables have tests.

> **Phase 2.** Implement behaviours 19–31 of the same spec. Context: process
> groups and limits follow `engine/scriptplugins`; the Inspector's tabs are in
> `kit/ui/src/inspector` and the Settings frame in `kit/ui/src/shell/settings.ts`;
> global-only config keys follow `updates` in `engine/config/config.go`. Test with a small
> script as the agent, never with a real one, and never send anything over the network. Edit only
> the phase 2 paths. Tests first (rows 11–18, 22 and 23). Every row of the Security table that
> names an agent has a passing test. The same rules and checks as phase 1.

> **Phase 2b.** Implement behaviours 38–45 of the same spec: move the agent's answers from the
> Inspector's Agent tab into a side panel. Build the shared side panel first
> (`kit/ui/src/shell/sidepanel.ts`, its CSS and `Layout.setSidePanel`), as a component any later side
> panel can use, with nothing agent-specific in it; then `createAgentPanel` in `ask.ts` on top of it,
> reusing the request session, Replace and Try Again of phase 2 as they are. Context: the sidebar's
> resize and width memory in `kit/ui/src/shell/layout.ts`; the view group and `setNotice` in the same
> file; the top bar's icon buttons and `icons.ts`; the Inspector's Agent tab in
> `kit/ui/src/inspector/index.ts`, which goes; the menu in `apps/zenmark/menu.go`. Read
> docs/wiki/UI.md first: tokens only, the panel's header tools and states, no animation. Edit only the
> phase 2b paths, and update the how-to and the demo page, which still describe the Agent tab. Tests first (rows 16 and 25–28). The engine, `zenmd ask` and Settings › Agents do not
> change. The same rules and checks as phase 1.

> **Phase 2c.** Implement behaviours 46–53 of the same spec: an agent that is a model server on this Mac,
> with `endpoint:` and `model:`. Context: `engine/agents` (`Agent`, `Ask`, `Key`, the limits and failure
> types of `run.go`) and `engine/config/agents.go` (`parseAgent`). Use only the standard library: `net/http`
> with `Proxy: nil`, a refusing `CheckRedirect` and a `net.Dialer` whose `Control` rejects any address that
> is not loopback. Test with `httptest` servers on 127.0.0.1 only; never contact a real model or any other
> host, and download nothing. Keep the prompt, the permission store, the limits and the failure rules of
> phase 2; a failure is never an answer. Update the how-to and the configuration reference with a
> `mlx_lm.server` example and one for Ollama. Edit only the phase 2c paths and report the Integration lines.
> Tests first (rows 29–33). The same rules and checks as phase 1.

> **Phase 2d** (same branch, after 2c). Implement behaviours 54–63: a text box at the bottom of the Agent panel
> with the Page chip, sending the page as context, and a conversation whose earlier turns are sent with
> each question. Context: the panel in `kit/ui/src/selection/ask.ts` (put the box and the thread in a new
> `chat.ts`), the side panel in `kit/ui/src/shell/sidepanel.ts`, the prompt in `engine/agents/prompt.go`
> (keep its markers and limits), and 2c's endpoint for the roles. The page's source is `host.source(path)`,
> or the editor's text when the page is being edited (drafts are shared through `page:draft`). Tests
> first (rows 34–39). The same rules and checks as phase 1.

> **Phase 2e.** Implement behaviours 64–71 of the same spec: Edit…, which is Fix… with the user's own instruction,
> on the editor's selection or the whole page, and the folded Thinking for every answer. Context: Fix and
> Replace in `kit/ui/src/selection/{entries,ask}.ts` (reuse them: Replace's range capture, its check and its
> undo step stay as they are, a whole page is the range 0..length), the box and chip in `chat.ts`, the prompt
> in `engine/agents/prompt.go`, `zenmd ask` in `internal/cli/ask.go`. The line count is a small line diff in
> a new `changes.ts` (no new dependency). Tests first (rows 40–45). The same rules and checks as phase 1.

> **Phase 2f.** Implement behaviours 72–80 of the same spec: the Ask · Edit · Insert modes in the box, the target
> that follows the cursor (selection, section, page), Insert at the cursor, the syntax guide built from each plugin's
> `Manifest.Help` (`engine/plugins`), the facts (problems in the target, the folder's pages) from one engine call
> `Session.AssistFacts`, and the new-problem check `Session.AssistCheck` on the unsaved text. Context: the box,
> chip and Edit toggle in `kit/ui/src/selection/chat.ts` (the toggle becomes the mode control), Replace and its
> capture in `ask.ts` (Insert reuses them), the prompt in `engine/agents/prompt.go`, page warnings in
> `engine/session`, Vale alerts through `Session.Lint`, the page list from the session's index, `zenmd plugins`
> in `internal/cli/plugins.go`. The engine calls come first (CLI first): build and test them with `zenmd ask` and
> `zenmd plugins guide`, then the panel. No new dependency. Tests first (rows 46–54). The same rules and checks as
> phase 1; read docs/wiki/PLUGIN-UI.md for the mode control (`.zen-choice`).

> **Phase 2g.** Implement behaviours 81–88 of the same spec: the page once per conversation with diffs after it, a
> stable prompt prefix for endpoints and programs, markers per conversation, echoed markers removed while streaming,
> rendered Ask answers, and the diff view of an Edit with the line range that selects the lines in the editor.
> Context: prompts and `Messages` in `engine/agents/prompt.go` (the marker today is made per request by `secret` and
> `boundary`), streaming in `run.go` and `endpoint.go` (strip markers where `emit` writes, holding a partial line),
> the thread in `kit/ui/src/selection/ask.ts`, the box in `chat.ts`, the line diff in `changes.ts`, and the snippet
> preview in `apps/zenmark/frontend/src/shell/pluginhelp.ts` (`api.preview` + `mountPage`) as the pattern for
> rendering. Tests first (rows 55–62). The same rules and checks as phase 1; black and white tokens only.

> **Phase 3.** Implement behaviours 32–37 of the same spec. Context: the readers are
> `engine/session`, `engine/search` and `workspace.Resolve`; the server uses only the
> standard library. The lead gives you the protocol revision to support. Test
> `Serve` with in-memory pipes. Edit only the phase 3 paths. Tests first (rows 19–21 and 24).
> The same rules and checks as phase 1.
