# Act on selected text

Select text in a page or in the editor, and a menu offers what you can do with it: copy it as a quote, add a word to the dictionary, turn it into a glossary term, or find it elsewhere.

## Steps

1. Select the text, then right-click it. The keyboard works too: press Shift+F10 or the context-menu key, or choose **Edit › Selection Actions…** (Shift+Cmd+A). A word that the spelling check marks needs no selecting: right-click it.
2. Choose an item:
   - **Cut** (in the editor), **Copy** and **Copy as Quote**. A quote starts each line with `>` and ends with a link to the page it came from.
   - **Add "word" to This Folder's Dictionary** and **Add "word" to My Dictionary**, for one word that the spelling check marks. A note at the bottom of the window says what was added and has an **Undo** button.
   - **Open Term "text"**, when the text is a term of a glossary, or **New Glossary Term…**, when it is not. The dialog starts with the text you selected. With more than one glossary, pick where the page goes.
   - **Find on This Page**, and in the reader **Search in Folder**.
   - **Explain**, **Fix…** and **Ask…**, which hand the text to a command-line agent you have set up. See [Ask an agent about selected text](ask-an-agent.md).
   - **Share with Agents**, which lets an agent that reads the folder through `zenmd mcp` see the text. See [Let an agent read a folder](let-an-agent-read-a-folder.md).
3. To see the system's own menu, with Look Up and the spelling suggestions, hold Shift while you right-click. With nothing selected, the system's menu opens as usual, except on a word that the spelling check marks.

The menu has no Paste. Use Cmd+V.

## Keep the dictionary from the command line

The same words are in the `dictionary:` key of `.zenmd.yml` (this folder) and of the global `config.yml` (every folder):

```sh
zenmd dictionary add Zenmark kubectl
zenmd dictionary remove kubectl
zenmd dictionary list
zenmd dictionary add --global Zenmark
```

Each command keeps the comments of the file. `list` prints one word per line, and `list --json` gives the words as JSON. A file that is not valid YAML is left alone, and the command says so. See [Configuration](../reference/configuration.md) for the key and the [command-line reference](../reference/cli.md) for the flags.

While Zenmark is open, a word added or removed on the command line takes effect like this:

- In the folder's `.zenmd.yml`: Zenmark watches the file, reads it again and checks the page you are on again, so the marks follow on their own.
- In the global `config.yml`: Zenmark does not watch this file. The change is read when you open the folder again, when you press the sidebar's Reload button, or when any setting is saved in Zenmark.

Words added from the selection menu always take effect at once, in every window. The words of Vale's own vocabulary files are never changed.
