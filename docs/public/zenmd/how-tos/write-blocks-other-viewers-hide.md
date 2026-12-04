# Write blocks other viewers hide

Write a plugin block as an HTML comment, so Zenmark draws it and GitHub, VS Code's preview and other markdown viewers show nothing instead of a broken block.

## Steps

1. Turn the `comment` dialect on for the folder in `.zenmd.yml`:
   ```yaml
   markdown:
     dialects: [comment]
   ```
   With MyST too: `[myst, comment]`. In Zenmark: **Settings › Reader › HTML comments**.
2. Write a block as a comment that starts a line, with a space after `<!--` and a block name:
   ```markdown
   <!-- toc -->

   <!-- mermaid /diagrams/flow.mmd -->

   <!-- note Heads up
   This only shows in Zenmark.
   -->
   ```
3. Words after the name are the block's argument, and its title when none is set. Use braces for attributes: `<!-- note {title="Heads up"} -->`. Lines at the top of the body written `:key: value` are options.
4. End a several-line block with `-->` alone on its line.

## Good to know

- Only comments that start a line and begin with a name a plugin owns are blocks. `<!-- TODO fix this -->` stays a comment.
- A block is hidden from readers on other viewers. Use it for folders read in both places, and never put content in one that readers must see.
- Turning the dialect on lets any comment naming a block run that plugin. Leave it off for folders where comments are private notes.
- A `-->` in the middle of a body line ends the comment, as HTML does. The block then stays a comment and the page gets a warning.

## Troubleshooting

- **The comment stays hidden in Zenmark:** check the dialect is on in `.zenmd.yml`, there is a space after `<!--`, and the name is a block (`zenmd plugins` lists them).
- **"a block must end with --> on its own line":** move the closing `-->` to its own line.
