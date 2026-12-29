# Let an agent read a folder

Let an AI agent that you already use, such as Claude Code, read the pages of a folder, search it, see its problems and read the text you choose to share with it. It reads only: it cannot change a page, unless you [turn adding on](add-pages-from-an-agent.md).

`zenmd mcp` does this. It is a Model Context Protocol (MCP) server for one folder. The agent starts it and talks to it on standard input and output; it opens no port and needs no window, and it runs no plugin script.

## Steps

1. Open **Settings › Agents**. Under **Let an agent read this folder** is the command for the folder you have open, with a **Copy** button.
2. Paste it into a terminal. For Claude Code it looks like this:
   ```sh
   claude mcp add zenmark -- zenmd mcp '/Users/you/Documents/my docs'
   ```
   The folder's path is in single quotes, so spaces and other characters in it are safe. Without Zenmark, use the same command with the path of any folder; `zenmd mcp` alone serves the current one.
3. Start Claude Code and ask it about the folder. It can use these tools:

   | Tool | Answer |
   |---|---|
   | `list_pages` | the path and title of each page; `glob` keeps the ones that match, such as `guides/*.md` |
   | `read_page` | the markdown of one page |
   | `search` | the matches by page with line numbers, as `zenmd search` does; `case` and `word` narrow it |
   | `check` | the structure and link problems, as `zenmd check` does; `path` limits it to one page |
   | `glossary` | the glossary terms with their definitions; `folder` names one glossary |
   | `selection` | the text you shared last, with its page and title |

Paths are relative to the folder. A path that leaves the folder, a hidden file (its name or a folder's starts with a dot) and a file that is not markdown are refused. An answer is cut at 256 KB and says when it was cut.

## Share what you select

Select text in a page or in the editor, right-click it and choose **Share with Agents**. The status line says "Shared with agents", with **Stop Sharing**. An agent can then read it with the `selection` tool: "Look at what I selected."

- Only an agent that was started for the same folder can read it, and only for an hour. After that, or when nothing is shared, `selection` answers "Nothing is shared."
- Sharing again replaces what was shared. **Stop Sharing** removes it, and so does quitting Zenmark.
- The text is kept in one file in Zenmark's settings folder that only you can read. It is never written to a log.

:::tip{title="Other agents"}
Any client that can start a command-line MCP server works: give it the command `zenmd mcp` with the folder's path as its only argument. `zenmd mcp --help` shows the usage. The server speaks the current protocol revision (2026-07-28) and the older 2025 ones, so it needs no configuration.
:::

## Troubleshooting

- **`zenmd: command not found` in the agent:** the agent starts `zenmd` without your shell's settings. Install the command-line tool (Zenmark › Install Command Line Tool…) or give the full path of `zenmd` in the setup command.
- **`selection` says "Nothing is shared.":** share again, and check that the agent was started for the folder you selected in. It answers for one folder only.
- **A page is refused:** it is outside the folder, hidden or not markdown. `list_pages` shows what the agent can read.
