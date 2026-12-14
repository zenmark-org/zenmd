# Write a plugin

Make a plugin that draws a block of your own, put it in a folder, turn it on and try it.

A plugin is a part of a page: a block (`:::tipbox{title="..."}` or a fenced block) or an inline directive that zenmd turns into HTML. You write it as a folder with a `plugin.yml` and a small program, or as one script file. This page builds a working `tipbox` plugin both ways.

**Read this first: a plugin from a folder never runs until you allow it.** Zenmark asks the first time a folder with plugins is opened, and again whenever a file of the plugin changes. `zenmd export site`, `zenmd check` and `zenmd plugins` never ask and never run it: the plugin is listed as `undecided`, its blocks stay plain markdown, and the export warns `plugin "tipbox" is not allowed for this folder; allow it in the zen app first`. Plan on trying your plugin in Zenmark. See [Why plugins ask first](../explanation/plugin-trust.md).

## Where a plugin goes

| Where | For |
|---|---|
| `<folder>/.zen/plugins/<id>/plugin.yml` | A plugin that travels with one folder of documents. |
| `<folder>/.zen/plugins/<id>.tengo`, or `<id>/plugin.tengo` | A script plugin of one folder. |
| `<settings folder>/plugins/` | Your own plugins, for every folder. On macOS the settings folder is `~/Library/Application Support/zenmark`; on Linux it is `$XDG_CONFIG_HOME/zenmark`, or `~/.config/zenmark`. |

The id is the folder name (or the `.tengo` file name): lower-case letters, digits and `-`, starting with a letter. A plugin of the folder wins over one of yours with the same id, and the id of a built-in plugin cannot be reused.

## Steps

1. Make the folder for the plugin:
   ```sh
   mkdir -p docs/.zen/plugins/tipbox
   ```
2. Write the manifest, `docs/.zen/plugins/tipbox/plugin.yml`:
   ```yaml
   id: tipbox
   version: 0.1.0
   apiVersion: 1
   description: A framed tip with a title
   category: text
   blocks: [tipbox]

   options:
     label:
       type: string
       default: Tip
       description: The title when a block gives none

   help:
     summary: A framed tip with a title.
     snippets:
       - title: A tip
         markdown: |
           :::tipbox{title="Save often"}
           Press the save shortcut before you close the window.
           :::

   backend:
     command: ["./tipbox.sh"]
     hooks: [block]
   ```
3. Write the program, `docs/.zen/plugins/tipbox/tipbox.sh`, and make it executable:
   ```sh
   #!/bin/sh
   # Called once per :::tipbox block. The block's text is on stdin; the title is
   # in ZEN_ATTR_TITLE and the option "label" in ZEN_CONFIG_LABEL.
   title="${ZEN_ATTR_TITLE:-$ZEN_CONFIG_LABEL}"
   esc() { sed -e 's/&/\&amp;/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g'; }
   printf '<div class="zen-block"><div class="zen-block-head">%s</div>' "$(printf '%s' "$title" | esc)"
   printf '<div class="zen-block-body">'
   esc
   printf '</div></div>'
   ```
   ```sh
   chmod +x docs/.zen/plugins/tipbox/tipbox.sh
   ```
4. Use it in a page, `docs/index.md`:
   ```markdown
   # Tip demo

   :::tipbox{title="Save often"}
   Press ⌘S before you close the window.
   :::

   :::tipbox
   No title here, so the label option is used.
   :::
   ```
5. Set its option in `docs/.zenmd.yml`:
   ```yaml
   version: 1
   plugins:
     tipbox: { label: Hint }
   ```
6. Check that zenmd found it:
   ```sh
   zenmd plugins docs
   ```
   The list has the line `tipbox       undecided folder    A framed tip with a title`, under Text and notes. `undecided` means: valid, and waiting for your answer.
7. Open the folder in Zenmark: `zenmd docs`. Read the dialog, which names what will run (`runs: ./tipbox.sh`), and choose **Allow**. The first block shows the title "Save often", the second shows "Hint".

## The manifest, field by field

| Field | Meaning |
|---|---|
| `id` | Required. Must equal the folder name. |
| `version` | Required, [SemVer](https://semver.org), such as `0.1.0`. |
| `apiVersion` | Required, and must be `1`. |
| `description` | A line for Settings and the allow dialog. |
| `category` | Its group in Settings › Plugins and `zenmd plugins`: `text`, `layout`, `figures`, `code`, `links`, `interactive` or `other`. Case is ignored; an unknown value is kept as `other`, with a note. |
| `default` | `false` to start switched off. Otherwise it is on. |
| `blocks`, `inlines` | The names it owns. Each matches `[a-z][a-z0-9-]*`. `blocks` serve both `:::name` containers and fenced blocks; `inlines` serve `:name[text]{attrs}`. |
| `options` | Settings the plugin reads. Each has a `type` (`string`, `bool`, `int`, `map` or `list`), a `default` of that type and a `description`. `scope: user` makes an option the user's global `config.yml` can set and a folder cannot. |
| `allow` | Extra HTML the sanitiser keeps for this plugin: a list of `{ element: div, attrs: [class] }`. Never `script`, `style`, `iframe`, `form` and the like, and never `on*` attributes. |
| `help` | A `summary` (500 characters at most) and up to 8 `snippets`, each with a `title` and some `markdown` (4 KB at most). Settings › Plugins shows them with a Copy button. |
| `backend` | The program, below. |
| `frontend` | Page scripts and style sheets, below. |

An unknown key rejects the plugin. `zenmd plugins --json` shows the reason in the `problem` field, and `zenmd plugins` lists the plugin as `invalid`. A `layouts:` key is refused: a layout is not a plugin.

## The backend: a program

zenmd starts `backend.command` once per call, in the plugin folder.

- `command` is a program on `PATH`, or a file inside the plugin folder that starts with `./` and is executable. An absolute path, or an argument that names a file outside the folder, rejects the plugin.
- `hooks` lists what it handles: `source`, `block`, `inline`, `html`, `action` and `stream`.
- The input is on stdin and the result on stdout. For a block, stdin is the block's body as raw text and stdout is HTML. Exit code 0 is success; anything else puts stderr in an error box in place of the block, and the page still renders.
- `output: text` shows stdout as escaped text in a `<pre>`, so a tool needs no wrapper. This plugin evaluates `calc` blocks with `bc`:
  ```yaml
  id: calc
  version: 0.1.0
  apiVersion: 1
  blocks: [calc]
  backend: { command: ["bc", "-l"], hooks: [block], output: text }
  ```
- `timeout` is `5s` unless set, and at most `60s`.

What the program is told, in environment variables (the environment is otherwise only `PATH`, `HOME`, `TMPDIR` and `LANG`):

| Variable | Value |
|---|---|
| `ZEN_HOOK`, `ZEN_PLUGIN` | The hook, and the plugin's id. |
| `ZEN_NAME` | The block or inline name, `tipbox`. |
| `ZEN_FENCED` | `1` for a fenced block, `0` for a `:::` container. |
| `ZEN_PAGE` | The page's path in the folder. |
| `ZEN_ATTR_<KEY>` | Each `{key=value}` attribute, the key in upper case (`title` is `ZEN_ATTR_TITLE`). `ZEN_ATTRS_JSON` has all of them. |
| `ZEN_CONFIG_<KEY>` | Each option for this page; `ZEN_CONFIG_JSON` has all of them. |
| `ZEN_WORKSPACE`, `ZEN_PLUGIN_DIR`, `ZEN_DATA_DIR` | The folder's root, the plugin's folder, and a folder the plugin may write to. |

Whatever the program prints is sanitised like all HTML, and cut at 2 MB. Escape the text you were given, as `tipbox.sh` does.

A plugin that only changes pages in the browser needs no backend: leave `backend:` out and list `frontend:` files.

## A script plugin: one file, no process

For turning a block into HTML, one file in the small language [Tengo](https://github.com/d5/tengo) is enough. zenmd runs it itself, with a time and memory limit, and it cannot read files, start programs or use the network. Save this as `docs/.zen/plugins/tipbox.tengo` (instead of the folder; an id may not be defined both ways):

```go
plugin := {
    version: "0.1.0",
    description: "A framed tip with a title",
    blocks: ["tipbox"],
    options: {
        label: { type: "string", default: "Tip", description: "The title when a block gives none" }
    }
}

if hook == "block" {
    title := attrs.title || config.label
    out = zen.html("div", {class: "zen-block"},
        zen.html("div", {class: "zen-block-head"}, title),
        zen.html("div", {class: "zen-block-body"}, zen.markdown(body)))
}
```

The script runs once with `hook == ""` to read the top-level `plugin` map (an unknown key is an error), then again for each call. `attrs`, `config`, `body` and `name` are the same as the program's variables; `zen.html` builds escaped elements, and `zen.markdown(body)` renders the block's text as markdown, so unlike the shell program this tip may contain **bold** text. The limits are 200 ms a call (`timeout` up to `"2s"`) and 2 MB of output. A script plugin is also asked about, and its dialog says what it cannot do. `zenmd plugins docs` lists it as `undecided`, and a script that does not compile or has a bad key as `invalid`.

## Options

Options come from the plugin's defaults, then your global `config.yml`, then the folder's `.zenmd.yml`, then a page's frontmatter; the last one wins:

```yaml
# .zenmd.yml
plugins:
  tipbox: { label: Hint }     # on, with options
```

```markdown
---
plugins:
  tipbox: false               # off for this page only
---
```

An option the manifest does not declare gives the page a warning, `plugin "tipbox": unknown option "..."`. The [configuration reference](../reference/configuration.md) lists the keys around it.

## Style it with the plugin kit

Every page carries one stylesheet, the plugin kit. Put its classes on your HTML and style only what is yours, so your block looks like every other one. Use the UI font at 14px, only black-and-white tokens, `textContent` for text from data, and keep every control reachable with the keyboard.

| Class | Is |
|---|---|
| `.zen-block` | The frame of a block. |
| `.zen-block-head` | Its title row; `.zen-block-status` is a muted status on the right. |
| `.zen-block-body` | Its content. |
| `.zen-block-bar` | The row of actions. |
| `.zen-btn`, `.zen-btn-primary`, `.zen-btn-quiet` | A button, the one main action, a secondary text action. |
| `.zen-choice` | An option row with a radio or a checkbox. |
| `.zen-field` | A text input or textarea. |

The full list and the rules are in [PLUGIN-UI.md](https://github.com/zenmark-org/zenmd/blob/main/docs/wiki/PLUGIN-UI.md).

## When the block needs to react: a page script

List ES modules in `frontend.js` and style sheets in `frontend.css`. A script's default export has a `mount(el, ctx)` function, called for each block of the plugin on a page. A script runs in the page only after you allow the plugin.

```js
// .zen/plugins/counter/counter.js
export default {
  async mount(el, ctx) {
    let n = (await ctx.storage.get("count")) ?? 0;
    const b = document.createElement("button");
    b.className = "zen-btn";
    const draw = () => (b.textContent = `Clicked ${n} times`);
    b.onclick = async () => { n++; draw(); await ctx.storage.set("count", n); };
    draw();
    el.replaceChildren(b);
  },
};
```

`ctx` also has `ctx.invoke(payload)`, which runs the backend with `ZEN_HOOK=action` and gives back the JSON it prints, and `ctx.stream`, for output that arrives over time. [PLUGINS.md](https://github.com/zenmark-org/zenmd/blob/main/docs/wiki/PLUGINS.md) lists all of `ctx`. This example script has not been run for this page.

## Trust, in short

- Allowing a plugin lets its program run **as you, with your files and network**. zenmd does not sandbox it. Read what it will run, and allow only what you wrote or read.
- The answer is kept for the exact files of the plugin folder in one workspace. A changed file stops the plugin at once, until you allow it again. A plugin must not write into its own folder; it has `ZEN_DATA_DIR`.
- Only zenmd's own dialog can allow a plugin. A page cannot.
- A plugin limit: a folder has at most 500 files and 20 MB, and `plugin.yml` at most 256 KB.

## Troubleshooting

- **The plugin is `undecided`, and `zenmd export site` skips it:** expected outside Zenmark. Open the folder in Zenmark and allow it.
- **The block shows as plain markdown:** the plugin is undecided or blocked, or off in the config. See `zenmd plugins`.
- **`invalid` in `zenmd plugins`:** run `zenmd plugins --json` and read `problem`. Usual causes: `id` is not the folder name, `apiVersion` is missing, a key is misspelled, or the `command` file is not executable (`chmod +x`).
- **"plugin changed; allow it again":** a file of the plugin changed after you allowed it. See [A plugin stopped working after a change](../troubleshooting/plugin-changed.md).
- **An error box in place of the block:** the program exited with an error or ran out of time. The box shows what it printed on stderr.
- **A tool is not found:** an app started from the Finder has a short `PATH`. zenmd adds `/opt/homebrew/bin`, `/usr/local/bin`, `/opt/local/bin`, `~/.local/bin` and `~/.cargo/bin`. For a tool elsewhere, call it by its full path in your script.
