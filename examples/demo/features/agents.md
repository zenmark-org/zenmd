# Agents

Zenmark can hand the text you select to a command-line agent that you have
installed, such as Claude Code, and show the answer in a panel beside the page. It
does not talk to a model itself and keeps no key.

Select some text, right-click it, and choose **Explain**, **Fix…** or **Ask…**.
The **Agent panel** opens beside the page and shows each request, newest first,
with the answer as it arrives. Its button is the speech bubble in the top bar, and
**View › Agent Panel** (<kbd>⌥⌘A</kbd>) opens and closes it; closing it stops
nothing. In the editor, **Replace** puts a fix in place of the selection;
**Undo** takes it back.

- **Settings** (<kbd>⌘,</kbd>) › **Agents** lists the agents of `config.yml`, tells
  you whether each program was found, and has **Use as Default**, **Test** and
  **Forget Permission**.
- The first time you use an agent, Zenmark shows the exact text it will send and
  asks. A custom command may have tools of its own, and the agent may pass the
  text to its provider.
- At most 8,000 characters are sent, and nothing is changed until you press
  **Replace**.
- The box at the bottom of the panel has three modes: **Ask**, **Edit** and
  **Insert** (<kbd>⌘1</kbd>, <kbd>⌘2</kbd>, <kbd>⌘3</kbd>). The chip above it
  names what the agent works on, the selection, the section at the cursor or the
  page, and a click widens it. The agent is given the syntax of the blocks the
  page can use, and under an answer Zenmark shows the problems it would add.

From a terminal, `cat draft.txt | zenmd ask fix` does the same with the same
permission.
From a terminal, `zenmd ask edit --section` and `zenmd ask insert --line` do the same
for one part of a page, and `zenmd plugins guide` prints the syntax guide.
