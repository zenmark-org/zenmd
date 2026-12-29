# Why the sidebar follows your links

This page explains why zenmd builds the sidebar from links between pages,
not from a list in a config file.

## The idea

zenmd starts at the folder's home page (`index.md`, or `README.md` when there
is no `index.md`) and follows its links. A page appears under the first page
that links to it, in the order of the links. A page nobody links to goes under
**Other pages**.

A toctree counts as links. The pages listed in a MyST ```` ```{toctree} ```` (or
`:::toctree`) block count as links of the page, in the order of the list and
together with its other links, so they sit under it. A `:hidden:` toctree shows
nothing in the page but still shapes the sidebar. `:glob:` and `:reversed:` count
as they do in the page. See the [`xref` reference](../reference/plugins/xref.md).

Frontmatter can still steer it: `nav: { title: … }` renames an entry,
`nav: { order: 2 }` moves it, `nav: { hidden: true }` hides it, and
`nav: { children: folder, sort: title }` lists a whole folder under its index.
It also takes the index page of each subfolder that no link places.

## How the sidebar is built

zenmd builds the tree in these steps, in this order. Each step works on the result of the one before.

1. **Links from the home page.** Starting at the home page, each page goes under the first page that links to it, in the order of the links (a toctree's entries are links too). A page that is linked from two places stays under the first.
2. **`nav.parent`.** A page with `nav: { parent: … }` moves under that page, to the place where that page links to it. A wrong parent is a warning on the page, and the page stays where the links put it.
3. **`nav.order` and `nav.sort`.** Pages with a `nav.order` come first among their siblings, lowest first; the rest keep the order of the links. `nav: { sort: title }` on a page sorts its children by title instead.
4. **Folder groups.** Pages that a page links to and that sit in the same subfolder are put in a group named after the folder:
   - A folder needs 2 or more pages to make a group. One page on its own stays in the list.
   - Only pages in a subfolder of the linking page's own folder are grouped. A page in the same folder, or outside it, is never grouped.
   - The group sits where its first page was, and its pages keep their order. `nav.order` and `nav.sort` order the pages inside it.
   - Folders inside folders make groups inside groups, by the same rule.
   - If the folder has an `index.md` (or a `README.md` when there is no `index.md`) among the pages, no group is made. That page takes the group's place, and the other pages go under it, after its own links. They then show it in their breadcrumbs. A plain group adds no breadcrumb.
   - The folder's index page counts even when no link reaches it: rather than wait in Other pages, it takes the group's place in the same way. A home page that links to `docs/plan/index.md` and `docs/wiki/index.md` shows `docs/index.md` with those two under it.
   - The title is the folder's name with a number prefix removed, `-` and `_` turned into spaces and the first letter capitalised: `01-getting-started` becomes "Getting started". Write an `index.md` with a title when you want another name.
5. **Hidden pages.** A page with `nav: { hidden: true }`, and the pages under it, are left out. They do not count towards the 2 pages of a group. They keep their breadcrumbs and can still be opened.
6. **Other pages.** The pages nobody links to go in the **Other pages** group, in folders named the same way.

For example, a `README.md` that links to pages in two folders:

```
Without folder groups         With folder groups (the default)
README                        README
  guides/install.md             Guides
  guides/setup.md                 install
  guides/advanced/tuning.md       setup
  api/users.md                    tuning
  api/orders.md                 Api
                                  users
                                  orders
```

Folder groups are on by default. To turn them off for one folder, put this in its `.zenmd.yml` (or in `config.yml` for every folder):

```yaml
nav:
  folders: off
```

To compare, run `zenmd tree --nav-folders off` and `zenmd tree` on the same folder. The [command reference](../reference/cli.md#zenmd-tree) lists the option.

## Why it is this way

- **One source of truth.** The links you write for readers are the structure. There is no second list to keep in step.
- **Any folder works.** A folder written for GitHub, or for another tool, gets a sensible sidebar with no setup.
- **The rejected option** was a `nav:` list in config, as many site generators have. It goes stale as pages are added, and it is one more file to learn.
