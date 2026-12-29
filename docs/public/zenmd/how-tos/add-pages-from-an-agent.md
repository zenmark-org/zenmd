# Add pages from an agent

Tell the agent you already talk to, such as Claude, to add a recipe to your cookbook: paste its text or a screenshot and say "add this to the DASHBook". The agent reads it, asks `zenmd` for the recipe template and the categories, and adds the page. `zenmd` checks what the agent writes as **File › New from Photo or File…** does.

`zenmd mcp` is read only until you turn adding on. Even then an agent can only make new pages and their pictures. It cannot change or delete a file.

## Before you start

- The folder's `.zenmd.yml` has a path rule under `templates:`, such as `"recipes/**": recipe`.
- Each category is a folder with an `index.md`, such as `recipes/soups/index.md`.
- The `zenmd` command is installed (**Zenmark › Install Command Line Tool…**). `which zenmd` prints its full path.

## Claude Code

```sh
claude mcp add dashbook -- zenmd mcp '/Users/you/Documents/DASHBook' --allow-add
```

## Claude Desktop

Open **Settings › Developer › Edit Config** and add the server to `claude_desktop_config.json`, with your own paths. Give the full path of `zenmd`, because Claude Desktop does not read your shell's settings. Then quit Claude Desktop and open it again.

```json
{
  "mcpServers": {
    "dashbook": {
      "command": "/usr/local/bin/zenmd",
      "args": ["mcp", "/Users/you/Documents/DASHBook", "--allow-add"]
    }
  }
}
```

Instead of `--allow-add` you can turn adding on in the folder's `.zenmd.yml`. It then holds for every agent that serves this folder, so check this key in a folder you got from someone else.

```yaml
mcp:
  add: true
```

## Add a recipe

Paste the recipe and ask: "Add this to the DASHBook." The agent uses two tools:

| Tool | What it does |
|---|---|
| `page_templates` | lists the templates of the folder's path rules, with their fields, headings and categories |
| `add_page` | adds one page, and its pictures, to a category |

The answer names the new page, the pictures written, what to check (such as "Servings: not given, set to 4") and the problems `zenmd check` finds on it. With Zenmark open on the folder, the page shows in its category.

## Pictures

`add_page` takes at most 4 pictures (JPEG, PNG or, on a Mac, WebP), 10 MB in all. The agent says which part of each one is the dish or a step, and `zenmd` cuts it out, trims it and saves it with the page.

The agent has to send the picture itself to `zenmd`. Some agents can read a pasted screenshot but cannot pass the picture on. The page is then added without pictures. To keep them, save the screenshot and use **File › New from Photo or File…** in Zenmark.

## Troubleshooting

- **The agent has no `add_page` tool:** adding is off. Check `--allow-add` or `mcp.add`, then start the agent again.
- **"This folder has no path rule that gives a page template":** add a `templates:` rule to `.zenmd.yml`, and serve the folder that holds that file, not one inside it.
- **A category is refused:** it needs an `index.md`. The answer lists the folders that work.
