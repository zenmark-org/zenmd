# Open one file

Read, edit or print a single markdown file without opening its folder.

## Steps

1. Open the file:
   ```sh
   zenmd ~/Downloads/notes.md
   ```
   In Zenmark: **File › Open…** (⌘O), or **Open With › Zenmark** in Finder.
   A file opened in Zenmark always opens alone, whatever folder it is in.
2. Read it. The sidebar shows the page's outline, not a tree of the folder.
3. To work on the folder it is in, choose **File › Open Enclosing Folder**
   (⇧⌘O), or run `zenmd ~/Downloads/notes.md --folder`.

Nothing else in the folder is scanned, so this is the quick way to look at a
file in a large folder such as Downloads.

## When the command line opens the folder instead

In a terminal, a file inside a project, with a `.zenmd.yml` or a `.git` in a
folder above it (below your home folder), opens that folder at the page. To
open the file alone anyway: `zenmd notes.md --file`. Zenmark itself (File ›
Open…, Open With, a double-click, the Dock, a drop on the window) has no
such rule: a file opens alone, and **Open Enclosing Folder** (⇧⌘O) opens its project.

:::tip{title="Drag and drop"}
Drag a markdown file from Finder onto the Zenmark window to open it alone, or
drag a folder to open it as the workspace. If you drop several items, the first
folder or markdown file opens. Anything else shows *Could not open*.
:::

## What is not there

- **New Page, New from Blueprint, Export › Website and the folder's settings** need a folder and are greyed out. Export › PDF works.
- **Only `config.yml` applies.** A `.zenmd.yml` next to the file is ignored; the page's frontmatter still applies.
- A link to another `.md` file in the same folder or below opens it in the same window. A link to a file above the folder does nothing.
- **No Save As….** The File menu has no such item. A page is saved where it is.
- **No new untitled file.** **New Page…** (⌘N) creates a page inside an open folder, so it is greyed out for a file opened on its own. In a terminal, `zenmd edit new.md` opens an editor for a file that does not exist yet and creates it when you save; that needs Zenmark.
- **One file or folder per window.** Zenmark has one main window. **File › Open…** replaces what it shows, a folder or a file, instead of adding a second one. Pages you edit open in their own editor windows.
