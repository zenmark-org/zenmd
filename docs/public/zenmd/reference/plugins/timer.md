# timer

Cooking timers. On a [recipe](../layouts/recipe.md) page, durations in the
Method steps ("simmer for 20 minutes") become timers by themselves. Click one to
start it; it keeps counting while you read, shows in a small tray at the bottom
of the pane, and chimes when it is done. Up to 10 run at once. Running timers
are kept for each page, on this Mac and in the reader's browser in an exported
website. On by default.

## Names

| Name | What it draws | Written as |
|---|---|---|
| `timer` | A timer button. | `:timer[20 min]`, or `:timer[1h30m]{label="First rise"}` |

## Options

| Option | Default | What it does |
|---|---|---|
| `auto` | `true` | Find durations in a recipe's Method steps. |
| `sound` | `true` | Chime when a timer is done. |

Set them for every page under `plugins: { timer: { auto: false } }` in the
config, or for one page with `timer: { auto: false }` in its frontmatter.

A duration is written `45s`, `10 min`, `1 h 30 min`, `1h30m` or `1½ hours`. A
range such as `30 to 40 minutes` starts at the low end. Times of day and
temperatures are not timers. In print, and without a script, a timer is its text.
