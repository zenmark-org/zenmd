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

From a terminal, `cat draft.txt | zenmd ask fix` does the same with the same
permission.
