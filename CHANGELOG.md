# Changelog

All notable changes to Zenmark and the zenmd engine are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project
follows [Semantic Versioning](https://semver.org) (see docs/wiki/VERSIONING.md).

## [Unreleased]

### Added
- Zenmark for iPad copies only what a reader needs, pages first: pages, the files they refer to and pictures, never code, CAD files or node_modules; zenmd files lists them (app/reader-copy).
- Zenmark for iPad says what an opening folder waits for (finding it, reading its folders, copying pages) and, when a share gives no first answer for 15 seconds (or then goes silent for 2 minutes), says it can't be reached, with Try Again.
- Zenmark for iPad as a reader: one button to open a folder, the page list beside the page like the Mac, back and forward, pages that open at once from the last copy, and task ios:release for a build that works with Developer Mode off (app/ipad-reader).
- An Electronics blueprint (zenmd init --blueprint electronics): plan and specs, a parts list with picture cards, breadboards step by step, a test log that checks itself, a manual, and agent instructions that know zenmd and how to render part pictures with Blender (plugins/electronics-blueprint, #56).
- The Electronics blueprint's example parts come with full-quality Blender renders, and its agent instructions say to render, check and keep every part at full quality (#56).
- A parts list for hardware projects: :::bom shows hardware/parts.yml as a table with totals or as picture cards, and zenmd parts prints it (plugins/bom, #56).
- A pinout diagram: :::pinout draws a module's pins from a table, with what each is used for, and lights a pin's row when you point at it (plugins/pinout, #56).
- A test log that checks itself: :::measure reads Expected and Measured, works out pass or fail, sums it up and reports failures in Problems and zenmd check (plugins/measure, #56).
- Breadboard layouts from a file: :::breadboard draws the board, the controller, parts and wires one step at a time with the wiring table, and zenmd breadboard draw writes the SVG (plugins/breadboard, #56).
- Three layouts for hardware projects: project (the home with status, next step and the way through as cards), part (a component with its picture, facts and test) and manual (an owner's booklet) (plugins/electronics-layouts, #56).
- Pages find their picture by name: assets/images/<folder>/<page>.jpeg, else the folder's picture, shown on landing cards, landing heroes and recipe covers (engine/page-images).
- A cover layout: a book's first page with its cover picture behind the whole page in its own colours, the title, author and table of contents (plugins/cover-layout).
- Landing pages show their picture in its own colours behind a white title, and a card with no first paragraph shows the page's tagline.
- A technique layout for cooking techniques: a head with time and equipment, the steps as large numbered blocks, and the common mistakes set apart (plugins/technique-layout).
- Cooking timers: durations in a recipe's steps become timers that keep running while you read and ring when done, and :timer[20 min] adds one anywhere (plugins/timer).
- A shopping list: tick what you have in a recipe, add the rest to one list that adds up like items, and get a menu's list with :::shopping-list{from=page} or zenmd recipes shopping (plugins/shopping-list).
- A menu planner: tick recipes, give each a course or a day, and save a menu page with its shopping list; zenmd recipes menu does the same (plugins/menu-planner).
- Importing a recipe keeps its pictures: the agent finds them in the screenshot, and Zenmark cuts them out, trims and scales them, and saves the cover and step photos where the cookbook finds them (engine/import-images).
- Cookbook blueprint 2.0: a cover home, recipe categories as picture cards that need no links, technique pages, a glossary, timers, a shopping list and a menu planner; the DASHBook is its reference (plugins/cookbook-book).
- nav: { children: folder } also lists each subfolder's index page, so a new folder needs no link.
- zenmd mcp --allow-add lets an agent add new pages from the folder's templates, with their pictures; it never replaces or deletes a file (engine/mcp-add-page).
- The Menus page of a cookbook shows the saved menus first and the planner at full width, its form beside the cards as you scroll; the landing layout's cards-first option, and plugin blocks on a landing page get the cards' width.
- Add to menu on recipe pages: put the recipe into a menu, or start a new one, without leaving the page; zenmd recipes menu add does the same (plugins/add-to-menu).
- Import a recipe file together with its photos: the text goes to the agent, the photos become the cover and step pictures (engine/import-text-photos).
- The photos in the import window show again: the window's image policy allows the inline previews.
- The import window: one list of sources with a role each, Add files and drag and drop, fixes in place for what the agent was unsure of, and a skeleton instead of a flash while it reads; zenmd import --recipe and --json (ui/import-window).
- Selects and text fields are one height in every dialog and plugin block (the control-height token), with the select's arrow drawn in CSS.
- Pages with a layout follow Settings › Accessibility too: their text takes the reading size and spacing, and Sans changes their font, titles included; each layout keeps its own width.
- zenmd mcp adds pages only with --allow-add: a folder's .zenmd.yml can no longer turn it on, and an mcp: key there is ignored with a warning.
- The cover layout shows a list of links that only repeats its contents once, as the contents (the cookbook's home page listed them twice).
- A folder's index page that no link reaches heads its folder in the sidebar, rather than sitting in Other pages.
- Right-click a word that the spelling check marks to add it to a dictionary, without selecting it first (ui/selection-menu).
- Spelling in Romanian with `zenmd spelling install ro`, and in any other language from your own Hunspell files or word list with `zenmd spelling add`; `spelling.languages` and a page's `lang` choose the languages (engine/spelling-languages, phase 1).
- New from Photo or File… and `zenmd import` turn a photo or a text file into a page with your agent, such as a recipe in the right category, and show it for checking before anything is saved (engine/page-import).
- `make setup` installs what building Zenmark needs (the Wails CLI, Task, the frontend's packages) and says what is missing; safe to run again.
- `make ios-iphone`, `make ios-iphone-max` and `make ios-ipad` build the iPhone and iPad app and open it in a simulator; `make ios-device` signs it and opens it on a connected iPhone or iPad (kit/ios).
- A recipe layout and page template: servings, times and difficulty at the top, ingredients beside the method; layouts and page templates have a `duration` field type, and layouts can split a page into its sections (plugins/recipe-layout, #67).
- `:::ingredients` scales a recipe: pick the servings and every amount follows; the choice is kept per page (plugins/ingredients, #67).
- A Cookbook blueprint (New from Blueprint, `zenmd init --blueprint cookbook`): recipes by category, techniques and menus, with page templates for each (plugins/cookbook-blueprint, #67).
- Recipes with pictures: a larger cover, photos under the steps at one size, and a Bean soup example with pictures in new cookbooks; a blueprint's starting page can have its own `body:` (plugins/recipe-photos, #67).
- Settings › Templates shows available templates and updates, with Install, Update and Use the New Version; New from Blueprint can download a blueprint (engine/template-catalog, phase 3).
- A signed Windows installer with updates: an MSIX bundle (x64, arm64) with Open with for markdown files and `zenmd` on the PATH, kept up to date by App Installer (packaging/windows, phase 3).
- Zenmark for Windows: the app on WebView2, with the menu bar in the window, Ctrl shortcuts and labels, and one running app that opens what a second launch is given (packaging/windows, phase 2).

### Changed
- Zenmark for iPhone and iPad has the Zenmark icon, the same Icon Composer file as the Mac app's.
- The Makefile is gone: the iPhone and iPad builds are task ios:iphone, ios:iphone-max, ios:ipad and ios:device, and the build tools are refreshed with task setup (a fresh clone runs sh build/setup.sh once).
- The Electronics blueprint's part renders have no shadow, and the Spec book blueprint is now called Specbook.

### Fixed
- A zoomable figure with parts you can tab to, such as a pinout's pins, is a group for screen readers, not one image.
- A read-only app (built without the editor, and the iOS reader) no longer shows or runs the menu planner's Save and Add to menu, which wrote menu pages; plugins learn it from Context.ReadOnly.

## [0.11.0] - 2026-12-22

Websites get your look, and pages and folders get structure: theme an exported site, start a page from a template, make your own blueprints and install templates from a file. Agents can read a folder through `zenmd mcp`, and `zenmd` runs on Windows as a command line. The Zenmark app for Windows is not in this release.

### Added
- With the sidebar closed, a thin rail of lines shows the page's headings; hover a line to see its heading, rest on the rail for the whole outline, click to jump there (ui/heading-rail).
- `zenmd mcp` lets agents read a folder's pages, search, problems and glossary, and the selection you share with them: Share with Agents in the selection menu, and Settings › Agents › Let an agent read this folder (ui/selection-menu).
- `export.theme` gives an exported website its own look (built-in themes, colours, fonts, logo, favicon, footer, your own stylesheet), set in .zenmd.yml or Settings › Export; the app stays black and white (engine/export-theme).
- `zenmd catalog install|pack|index`: install a blueprint or page template from a checked archive, and publish your own (engine/template-catalog, phase 1).
- Template updates without an app update: `zenmd catalog check|update|use-new|keep-mine`, from the signed official catalog or your own sources (engine/template-catalog, phase 2).
- New Page has a Template picker (⌘N), and `zenmd new page <path> [--template id] [--title text] [--set key=value]` writes a page from a page template; new built-in page templates post, lesson, adr, meeting and readme; a path rule no longer applies to a folder's `index.md` or `README.md` (engine/templates-blueprints).
- Page Info shows which page template a page follows and why; pages with structure errors get a mark in the sidebar; the editor window has a collapsible outline of the template's sections (engine/templates-blueprints).
- `zenmd blueprint check`, `save` and `add-section`, Settings › Blueprints › New Blueprint… and Save This Folder as Blueprint… with the check result in the preview, and Add Section… in the sidebar's menu on the home page (engine/templates-blueprints).
- Settings › Blueprints shows what a blueprint is made of (sections, page templates, layouts, plugins); Settings › Templates shows each template's layout, plugins and the blueprints that use it (engine/blueprint-hierarchy).
- zenmd for Windows (x64 and arm64), command line only: `zenmd_<v>_windows_<arch>.zip` on each release; plugin processes run in a Job Object (packaging/windows, phase 1).
- Drag a folder or a markdown file onto the Zenmark window to open it, as File › Open… does: a folder opens as the workspace, a file opens alone (app/file-drop).

### Changed
- Blueprints are made of page templates all the way down: section indexes and the home come from page templates (section-index, glossary-index, releases-index, home), page templates list their plugins, and a blueprint's needs are worked out from them (`zenmd blueprint show`) (engine/blueprint-hierarchy).
- The Learning path and Planner blueprints are built from their own page templates (course, roadmap, week, decision, ideas, authoring, meeting), with a section index per folder (engine/blueprint-hierarchy).
- The techdocs blueprint puts the API reference in Reference (`reference/api.md`, `reference/openapi.yaml`) instead of its own API section; a blueprint page can name its own `template:` and the `files:` that come with it (engine/blueprint-page-template).

## [0.10.0] - 2026-12-18

Ask an agent about your pages: select text, or use the Agent panel beside the page, with a command-line agent such as Claude Code or a model running on your Mac. Answers can edit the page, and you see the changes before you accept them.

### Added
- Settings › Layouts and Settings › Templates group their lists by category, as Plugins does: General pages, Technical documentation, Reference and glossary, Specs and releases, Presentations and courses. Set your own with `category:` in `layout.yml` or a page template. `zenmd layouts` lists a folder's layouts, and `zenmd templates list` takes `--json` (ui/layout-categories).
- Right-click selected text in a page or the editor (or Edit › Selection Actions…, ⇧⌘A) to add a word to the dictionary, make a glossary term, copy it as a quote or search for it; hold ⇧ for the system's menu. `dictionary:` in `.zenmd.yml` and `config.yml`, and `zenmd dictionary add|remove|list` (ui/selection-menu).
- Explain, fix or ask about selected text with a command-line agent you have installed, such as Claude Code: the answer streams into a panel beside the page, and Replace puts a fix in the editor. `agents:` in `config.yml`, Settings › Agents and `zenmd ask` (ui/selection-menu).
- Ask a model server running on your Mac, such as mlx_lm.server, Ollama or LM Studio: `endpoint:` in `config.yml` agents (ui/selection-menu).
- Talk with an agent about the open page from a box in the Agent panel; follow-up questions remember the conversation, and `zenmd ask --page` sends a page with a question (ui/selection-menu).
- The Agent panel renders an answer as markdown while it streams: finished blocks are rendered (at most every 250 ms) and the block being written stays plain until it ends (ui/selection-menu).
- Agent answers are shown as formatted markdown, an edit shows the lines it changes before you accept it, a conversation sends the page once and then only what changed, and `zenmd ask edit --diff` prints a patch (ui/selection-menu).
- The Agent panel helps with the page: Ask, Edit or Insert on the selection, the section at the cursor or the whole page, using the page's own Zenmark blocks; problems a change adds are shown before you accept it, and `zenmd ask insert` and `zenmd plugins guide` do the same in a terminal (ui/selection-menu).
- Edit… asks an agent to change the selection or the whole page with your instruction; Replace puts the result in the editor as one undo step, and `zenmd ask edit` does the same in a terminal. A reasoning model's thinking is folded away from every answer (ui/selection-menu).
- Docs: how-tos for embedding the engine in a Go program and writing a plugin, a page for each layout, a table of plugin options, exit codes for each command, what works without the app, and a contributing guide (#44).
- MyST `toctree` now shapes the sidebar: listed pages sit under the page in the toctree's order, `:hidden:` toctrees too; it also takes `:glob:`, `:reversed:`, `:numbered:`, `:maxdepth:`, `self` and paths from the folder's root, and a ```{toctree} in a folder without MyST says how to turn it on (engine/myst-toctree).

### Changed
- New Site and `zenmd init` start Author and Owner with the full name of the account on this computer, not "the team"; a blueprint's `default:` can use `{{user}}` (core/init).
- Category headings in Settings lists are bold and full contrast, with a quiet count and their rows indented beneath (ui/plugin-categories).
- A built site reads at the app's width: 94ch of text on screen (about GitHub's column) instead of 68ch; print and PDF are unchanged.
- The editor window is less crowded: problems are listed once, in the Inspector, with a count in the toolbar that opens them; a new editor window opens with no panels, the buttons follow the main window's order, and Split stacks when the Agent panel leaves too little room (#66).
- Go API: `NativePrint` and `PrintFromContext` in `kit/desktop` take the name of the paper to print on as a last argument; pass `""` for the system's default paper.

### Fixed
- Blueprints installed by an early version of Zenmark update by themselves when you have not edited them; they stayed on the old version, so New Site missed the newer options (core/init).
- New Site shows its yes/no options (Include example pages, Add an API reference) as check boxes again, not as text boxes holding "true" and "false"; Settings › Agents shows a model server's token limit.
- `config.yml` opens in the editor with no folder open; it said "Zenmark could not start".
- Settings › Plugins lists each category once; with no folder open the categories repeated.
- A model server (`endpoint:` agent) is asked for up to 8192 tokens, or the agent's `max_tokens:` in `config.yml`, so `mlx_lm.server` no longer stops a reasoning model such as Qwen3 at 512 tokens, all spent thinking. When a model still runs out while thinking, the failure says so instead of "The server answered with nothing."
- Portable websites play step-by-step figures: `steps` loads with its helper file, and Lini figures are drawn by the lini tool even with `lini: browser`, which a page opened from disk cannot use; that note is one build warning (plugins/portable-scripts).
- The spec layout's header card lines up with the text and the rail below it: both share one column measured in the page's font (layouts/spec).
- The spec layout's header no longer stretches into tall, gappy rows on a page that has a card: it no longer uses the cards plugin's class (layouts/spec).
- The Agent panel shows the agent the next message goes to and lets you choose it per window, and it follows a new default, Allow or Forget from Settings › Agents at once (#65).
- Fix… in an editor window shows its answer again: editor windows have the Agent panel (ui/selection-menu).
- The thinking of a reasoning model on a model server (Qwen3 on mlx_lm.server; servers that send `reasoning` or `reasoning_content`) shows folded as Thinking instead of being dropped (ui/selection-menu).
- A `:::` block that is indented, such as one in a list item, is drawn instead of shown as text; blocks in a list item, MyST directives too, stay inside the item instead of splitting the list.
- A handout prints on the paper of its `paper` option, A4 or Letter, from Zenmark and from an exported site; it always asked for A4. `zenmd export pdf --page-size` sets the paper on Macs where the size was ignored and the PDF came out on the default paper.
- A Go program can import `github.com/zenmark-org/zenmd/engine/session` with `go get` alone: the built browser runtime is now part of the module, so no clone, npm build or `replace` is needed (#44).

## [0.9.0] - 2026-12-10

Zenmark updates itself, and folders grow tools for planning and checking: specs with a status board, todos, folder search and links checked. PDFs get a page size, margins, a header and a footer; blueprints start with or without example pages; release notes come from CHANGELOG.md.

### Added
- Zenmark updates itself: it checks for a new release each day, downloads it, checks its signature, Team ID and notarisation, and installs it when you quit. Settings › Updates, Zenmark › Check for Updates… and `zenmd update [--check]`; `updates.*` in config.yml. The `updates` feature is left out of the App Store build (app/updates).
- PDF export takes a page size (`--page-size`), margins (`--margins`), and a header and footer with `{title}`, `{page}`, `{pages}`, `{date}` and `{folder}` (`--header`, `--footer`), as `export.pdf.*` keys and in Settings › Export › PDF (#42).
- `zenmd release import` writes a release page for each version in CHANGELOG.md and an unreleased draft, keeps pages edited by hand, and updates the releases index between markers; `releases.changelog` and `releases.folder` set the defaults (#38).
- Start a blueprint without its example pages: `zenmd init --blueprint techdocs --no-examples` (or the "Include example pages" checkbox in New Site) makes the sections and their index pages with no example pages and no links to them. With examples on, each example page has `example: true`, and `zenmd check --severity suggestion` lists it; blueprint pages can carry `when:` and `example:` (#37).
- Blueprints include an `assets/` folder (`images/`, `diagrams/`, `files/`) with a short note in each; the overview, tutorial, how-to and explanation page templates show an example image line and turn on the `image-alt` check (#36).
- `zenmd help --markdown` and `zenmd export options [--markdown]` print the commands, flags and export options as markdown tables; the CLI and export-options reference pages are checked against them, so they no longer go stale (#39).
- A `todo` block (`:::todo`, a `todo` fence, MyST `{todo}`) marks a gap in a page; Problems and `zenmd check --severity suggestion` list every todo, and exports leave them out unless drafts are included. Plugins learn whether an export includes drafts (`Context.Export["drafts"]`) (#40).
- A Spec book blueprint (New Site, `zenmd init site --specbook`): a status board, waves, rules for agents and an example spec, and a how-to on planning work with specs (plugins/specbook-blueprint).
- A `specs` built-in: `:::spec-board` shows every spec of the folder by status or wave from their frontmatter, and Problems and `zenmd check` report owns that overlap within a wave, missing or late dependencies, cycles and missing test files (plugins/specs).
- A `spec` layout and page template: a header with the spec's status, wave, dependencies and owned paths, a Copy Prompt button for Claude Code, and a structure check for the spec's sections (plugins/spec-layout).
- Built-in plugins can list the folder's pages with their frontmatter and report problems about a page as a whole, shown in Problems and `zenmd check` with the structure problems; pages that list others are shown again when any frontmatter changes (engine/page-query).
- The sidebar groups the pages one page links to by their subfolder, under the folder's `index.md` or `README.md` when it has one, so a README that links into several folders no longer gives one flat list. `nav.folders: off` in `.zenmd.yml` turns it off, and `zenmd tree --nav-folders auto|off` compares the two (engine/nav-folders).
- `[x]` and `[ ]` now show as checks in table cells and standing alone in text, not only in task lists, and every check is drawn as one black-and-white box that follows dark mode and prints (engine/checkmarks).
- Zenmark bundles `lini` 1.1.1 in the app, built from its pinned crates.io source while packaging, so Lini figures export as images without installing the tool (packaging/lini-helper).
- Zenmark includes the Lini add-on: with the `lini` tool installed, exported sites carry Lini figures as SVG images and Problems shows Lini's errors; Settings › Add-ons shows the tool's version or how to install it.
- Zenmark includes the Vale add-on again: spelling and style alerts in Problems, the Inspector and the source, with Settings › Add-ons showing Vale's version or how to install it (roadmap step 8, #17).
- Settings › Checks turns each check on or off, for all folders or this folder: spelling and style (Vale), page structure, links and images, and Lini figures. The same switches are `check:` keys in `config.yml` and `.zenmd.yml` and `zenmd check --no-structure`, `--no-links`, `--no-spelling` and `--no-lini`; a check that is off is not run, and Problems says which are off (ui/check-settings).
- With the `lini` add-on and the `lini` tool installed, `zenmd export site` writes Lini figures as SVG images (portable sites, scripts off, print), and `zenmd check` and Problems show Lini's errors with their lines. `--lini auto|static|browser`, `export.lini` and Settings › Export › Website choose; Settings › Add-ons shows the tool's version or how to install it (plugins/lini-export, plugins/lini-export-wiring).
- `zenmd check`, the Problems panel and build warnings now report links and images whose target is missing from the folder, with their line. `zenmd check --no-links` or `check: { links: false }` in `.zenmd.yml` turns it off (#52).
- The `comment` dialect: with `markdown: dialects: [comment]`, any plugin block can be written as an HTML comment (`<!-- toc -->`, `<!-- note Heads up … -->`), so it draws in Zenmark and stays hidden on GitHub and in other viewers (engine/comment-dialect).
- Plugins have a category: Text and notes, Layout, Figures and data, Code, Links and reuse, Interactive. Settings › Plugins and the new `zenmd plugins` list them grouped, and an external plugin sets its own with `category:` in `plugin.yml` (ui/plugin-categories).
- An `openapi` built-in shows an API reference from an OpenAPI 3 file of the folder, as Swagger UI does: operations by tag with their parameters, bodies, responses, schemas and examples, a filter and links to each operation; the techdocs blueprint can add an API section (`--set api=true`, a check box in New Site) (plugins/openapi, #41).
- `{download}`, and plain Markdown links, can now link to PDFs, archives, data, audio, video and model files of the folder (a fixed list of kinds; no programs or scripts); a built site downloads them and copies them into the build, and in the app the link shows the file in Finder (#54).
- The `quiz`, `rating`, `sandbox` and `diagram` built-ins now warn about options they don't know (`option :x: is not supported and was ignored`), as the MyST built-ins do (#55).
- `include`, `literalinclude` and `csv-table` accept a path starting with `/` as the folder's root (#60).
- Zenmark › Install Command Line Tool… links `zenmd` from the app into `~/.local/bin` (or a folder you pick), says whether that folder is on the PATH, and offers Uninstall when the link is there; `task install` uses the same code (#43).
- `steps` can step through an SVG file of the folder: `:::steps{src=board.svg}` uses the file's own step groups (`<g class="step">` with a `<title>`) or a list, starts paused with the same controls, and cleans the file before it joins the page (plugins/steps-svg-files).
- A `steps` built-in shows how something is built, one part at a time: a `:::steps` block lists steps (part names and a caption) around a figure such as a Lini drawing, and the reader steps through them with controls while each step's parts animate in; print shows the finished figure and the list. Off by default: `plugins: { steps: {} }` (plugins/build-steps).
- Search in the folder: a magnifying glass in the sidebar header (⇧⌘F, Edit › Search in Folder…) finds text in every page, with results grouped by page; a result opens the page at the match in its Find bar. `zenmd search` prints the same results (ui/folder-search).
- A− and A+ buttons in the top bar, right after Find, make the reading text smaller or larger (2 px a click, 14–28 px), the same setting as Settings › Accessibility › Text size.
- A figure's picture (`figure`, `{image}`) opens over the whole window on a click, as a page image does, also inside a grid card or a tab; a figure that links somewhere still follows the link.

### Changed
- The home screen offers two buttons, Open folder (⌘O) and Create one (⇧⌘N, the New Site dialog), instead of the blueprint cards and Show all… (#61).
- Settings: group headings in a list (Plugins by category) fold and open, show how many rows they hold, start folded except the group of the selected item, and are remembered while the app runs (#62).
- Folder groups under Other pages get tidied titles: `getting-started` shows as "Getting started" (engine/nav-folders).
- Find in page ignores accents as well as case, as folder search does: `cafe` finds `Café`; Match case still ignores accents.

### Fixed
- Zenmark opened from the Finder found no `lini` installed with cargo or Homebrew, so exported sites drew Lini figures in the browser ("Drawing diagram…"); the add-on now also looks in `~/.cargo/bin`, `~/.local/bin` and the Homebrew folders.
- A page in a narrow window, and a built site on a phone, no longer scrolls sideways: the page's side padding now fits inside its width, and wide screens keep the same 68-character measure.
- `zenmd export site --scheme light|dark` now sets the website's colours; the flag was read but not passed on.
- A `steps` figure opened over the whole window keeps its step controls, under the figure.
- `literalinclude` code has syntax colours like a fenced code block, with or without line numbers (#53).
- Built-in layouts and plugins link their CSS and JS with a hash of the files instead of the app version, so a changed built-in loads fresh (#58).
- The Files panel shows a changed image at once instead of the old preview (#59).
- The course layout gives its Previous, Next and Skip step buttons room above and below, and its steps list stays in view while a long step scrolls (below the sticky top bar in a built site).
- A changed image or logo now shows at once on the open page, and editing a file a page reads (a diagram file, a CSV table, an included file) draws the page again; before, the app had to be reopened (#57).
- A page moved with `nav.parent` takes the place of the new parent's link to it in the sidebar, instead of the place where another page's link first reached it.
- Figures and other single blocks in a grid row (`:::grid` / `grid-item`) stretch to the row's height, so the frames of a row line up whatever the length of their captions.

## [0.8.0] - 2026-11-25

Diagrams grow up: Lini figures next to mermaid, diagrams from files, zoom and pan as on GitHub, and no freezes on big ones. The sidebar can show the folder as it is on disk, MyST is complete, pages are checked against their templates (`zenmd check`), and zenmd runs on Linux and in GitHub Actions.

### Added
- Diagrams and Lini figures can be zoomed and panned where they are (corner controls, pinch, drag, keys) and opened over the whole window, as on GitHub, in the app and in exported websites (plugins/diagrams).
- A `lini` built-in draws [Lini](https://lini.rs/) figures (flows, mindmaps, sequences, charts, floor plans, circuits) from a ```` ```lini ```` block, next to mermaid, also from a file of the folder as mermaid can. On by default; the compiler loads only on a page with a `lini` block. Pages and built sites now allow WebAssembly (`'wasm-unsafe-eval'`), which the compiler needs (plugins/lini).
- A mermaid diagram can come from a file of the folder: ```` ```mermaid {file=diagrams/flow.mmd} ````, ```` ```mermaid diagrams/flow.mmd ````, or a `:file:` line in the block. A path starting with `/` is from the folder's root, any other from the page's folder (plugins/diagram-files).
- The sidebar has a Pages | Files switch: Files shows the folder as it is on disk, its folders, pages and images, by file name, and marks the pages the Pages view puts under Other pages or hides (a page's title is its row's tooltip). Images open in the image view. `zenmd tree` prints either tree (`--files`, `--json`) (ui/files-view).
- A table too wide for the reading column gets an Expand button that opens it over the whole window, with the header row and row headers in view, text size and Fit, in the app and in exported websites (plugins/table).
- Markdown files get their own Finder document icon: a white page with a folded corner, the Zenmark mark and MD (`build/darwin/md-document.icns`, made by `task art` and `task icon`). Finder shows it once Zenmark is the default app for `.md` files (#51).
- zenmd for Linux (amd64 and arm64): a command-line-only build attached to every release with checksums. It exports websites and runs init and templates; the app and PDF export stay macOS only (#30).
- MyST callouts (note, tip, warning, …, admonition, versionadded, with `:class: dropdown`) as the `callout` built-in; they also work as `:::note` in plain markdown (#33).
- MyST figures and tables (`{figure}`, `{image}`, `{table}`, `{list-table}`, `{csv-table}`) as the `figure` and `table` built-ins, numbered per page; `csv-table :file:` reads a file inside the folder only (#33).
- Block and inline plugin hooks can add warnings to the page (`Context.Warn`), shown in Problems and by `zenmd export site`, and get the open folder's root (`Context.Workspace`) while a page renders (#47).
- MyST display math (the `math` directive, `$$ … $$` blocks, `:label:` numbering) as the `math` built-in, drawn with vendored KaTeX 0.19.1 (#33).
- Pages are checked against their page template and their layout's structure: what's missing shows under Problems › Structure, and `zenmd check [folder]` prints the same problems (`<page>:<line>: <severity>: <message>`) and exits 1 on errors. A path rule doesn't apply to a folder's own `index.md`, and every built-in blueprint starts clean (#34).
- A GitHub Action (`uses: zenmark-org/zenmd@v0.8.0`) that builds a docs folder into a website on Linux CI, with a checked download, an optional `zenmd check`, and warnings as annotations; releases attach this repository's docs as `zenmd-docs-<version>.zip` (#31).
- Open one markdown file on its own (File › Open…, Finder's Open With, `zenmd notes.md`) without scanning its folder; Open Enclosing Folder (⇧⌘O) opens the folder when you want it (#32).
- MyST roles and the rest of MyST's syntax: `` {name}`…` `` roles for any plugin that owns the name, `{math}`, `{eq}` and `$…$` (with `dollarmath`), `(label)=` targets, `%` comments, `+++` breaks, `{{ }}` substitutions, definition lists and field lists in Page Info; a directive no built-in owns stays as code with a page warning, and `raw` HTML is never passed through. Plugins get `Context.PageTitle` (#33).
- A new `xref` built-in: `{ref}`, `{numref}`, `{doc}`, `{download}` and `toctree` (#33).
- MyST layout blocks from sphinx-design as the `tabs` (`tab-set`, `tab-item`, with synced tabs), `dropdown` and `cards` (`card`, `grid`, `grid-item`, `grid-item-card`, `button-link`, `button-ref` and the `bdg-*` badges) built-ins (#33).
- MyST text marks, quotes, asides, includes and glossaries as the `text`, `quote`, `aside`, `include` and `terms` built-ins (`kbd`, `abbr`, `sub`, `sup`, `epigraph`, `pull-quote`, `highlights`, `sidebar`, `margin`, `topic`, `include`, `literalinclude` (confined to the folder), `glossary` and `term`) (#33).
- Every built-in plugin has a reference page in the zenmd docs, a row with its MyST names in Built-in plugins, and a demo page; a test keeps it so (#33).

### Changed
- The sidebar tree starts collapsed, in both Pages and Files: only the folders and pages above the open page are open. What you open or close is still remembered per folder.
- The reader is wider: the page column is 94ch by default (about the width of GitHub's), and Line width in Settings › Accessibility is now Narrow 68ch, Normal 94ch and Wide 110ch. Built sites, print and PDF keep 68ch.
- The settings folder is now `zenmark` instead of `zen`, which clashed with the Zen browser's folder (`~/Library/Application Support/zenmark`, `$XDG_CONFIG_HOME/zenmark`). An existing `zen` folder with Zenmark's files is moved there once at startup; a failed move prints a warning and doesn't stop the command (#45).
- Settings › Templates and `zenmd templates list` label page templates Built-in (an installed copy you haven't edited counts), Built-in · Edited, Custom (a file you added) or This folder instead of "Yours". The how-to, tutorial, reference and explanation templates drop "(Diátaxis)" from their descriptions (1.0.1, updated in place unless you edited them) (#46).
- The showcase's example plugins are renamed so they don't clash with the new built-ins: the shell plugin `note` is now `banner`, the Tengo plugin `callout` is now `remark` (#33).

### Fixed
- Big diagrams no longer freeze the window: Lini figures compile in a background worker with a 10-second limit, and diagrams draw one at a time as they come near the screen (plugins/diagram-performance).
- Diagrams (mermaid and Lini) no longer flash their source while they load: a quiet "Drawing diagram…" placeholder stands in until the figure is drawn. Sites with scripts off, print and the Settings previews still show the source.
- The Inspector's Build tab counted 0 page templates; it now lists the built-in ones, as Settings › Templates does.
- The editor's Inspector › Problems lists the page's Structure problems and page warnings, from the preview of the unsaved text; clicking a Structure row selects its line in the source (#48).
- A markdown file opened from Finder (Open With, a double-click, the Dock) or File › Open… opens alone, whatever folder it is in; closing a one-file window or a folder no longer logs "no folder is open" errors; the log says "file" for a file (#50).

## [0.7.0] - 2026-11-23

Zenmark rebuilt from a bare shell, one feature at a time: the built-in plugins and layouts, find, the editor, printing, MyST, export to a website and a PDF, and blueprints with page templates. Every option is a `zenmd` flag first.

### Added
- Troubleshooting pages: the `troubleshooting` page template (one problem per page: Symptoms, Cause, Solution, with `error`, `versions` and `fixed-in` fields) and the `troubleshooting` layout (the problem as the heading, the error message as code, the versions it affects). The Technical documentation blueprint (2.6.0) has a Troubleshooting section, and no longer writes its placeholder CONTRIBUTING.md.
- The demo guide has a Templates section, laid out like the templates folder: a Page templates reference (fields, skeleton, structure) and a Blueprints reference (every key of blueprint.yml).
- Reload button in the sidebar header (and ⌘R in the packaged app): scans the folder again, reloads plugin scripts and styles, and renders the page again in place, keeping the scroll position and any editor draft (#27).
- Settings › Templates lists the page templates (built-in, yours and this folder's) with their fields and a preview of the page they start, and `zenmd templates list|show|update|--dir` does the same; templates live in `templates/blueprints/` and `templates/pages/` of the settings folder.
- New Page starts a page from the page template of its folder's path rule (a new page in how-tos/ is a how-to); in a releases folder it suggests the next version, `v0.2.0`, and fills the version and date.
- The `release` layout: a release page's title is its version (`v{{version}}`), with the date and name under it; a layout can name the field or pattern that titles its pages.
- Glossary: New Term… (next to the filter, and in the sidebar menu) and `zenmd glossary add|list`; term pages take their title from their H1 and stay out of the sidebar.
- Blueprints (formerly site templates) are in Zenmark: File › New from Blueprint… (⇧⌘N), Settings › Blueprints, `zenmd init --blueprint <id>`, `zenmd blueprint list` and `zenmd blueprint new <id> [--from <id>]`. A `blueprint.yml` can list `sections:` that Zenmark builds into folders, index pages, links from the home and path rules in `.zenmd.yml`. The built-in Technical documentation blueprint (2.1.0) has an overview home, getting started, how-tos, explanation, reference, a glossary and releases, with seven built-in page templates. The old names (`template.yml`, `templates:` in config.yml and in the assembly, `zenmd init site --template`) still work (#20).
- The `term` and `glossary` layouts: one file per term, and a glossary index built from them A to Z, with a letter bar and a filter, rebuilt whenever a term changes.
- The sidebar honours `nav: { children: folder }` (every page of the folder under its index) and `nav.sort` (`title` or `newest-first`).
- Export is back in Zenmark: File › Export › Website… (⇧⌘B) and PDF… (⇧⌘P), Settings › Export and the Export button, with an Export page in the demo guide (#19).
- Settings › Export › PDF is a form like the website's (output file, drafts, pages, cover, open when done, Save as folder defaults), saved under export.pdf.
- An exported website has the app's fixed top bar: a button to hide the sidebar, back and forward, and the breadcrumb.
- A light (white) or dark (black) website export: export.theme.scheme, Settings › Export › Website › Theme, and --scheme.
- Every export choice in Settings is a zenmd export flag too (--no-drafts, --all, --cover, --open, --save-defaults, --dry-run, …), checked against one table of options.
- MyST markdown is back in Zenmark (Settings › Reader, or markdown.dialects in .zenmd.yml), with a MyST page in the demo guide (#22).
- Printing is back in Zenmark: File › Print Page… (⌘P) and a printer icon in the top bar; the demo guide has a Print a page page (#18).
- The editor is back in Zenmark: editor windows (⌘E), New Page (⌘N), moving, dragging and hiding pages in the sidebar, and editing the settings files; the demo guide has an Edit a page page (#15).
- Find in page is back in Zenmark (⌘F, ⌘G, ⇧⌘G, Edit › Find), with a page in the demo guide (#14).
- All built-in layouts are back in Zenmark (docs, post, landing, wide, handout, slides, course), each with a page in the demo guide (#13).
- The rating plugin: a reader gives a page or a course 1 to 5 stars (or up to 10, with labels), kept on this Mac, with a list of every rating in the folder.
- Course: a Skip step button; a skipped step shows ✗, unlocks the next one and turns into ✓ when it is finished later.
- The built-in plugins are back in Zenmark: code colours (codeblock), mermaid diagrams, checklists, quizzes and the container sandbox (#12).
- The Console shows what the built-in plugins do: the steps of a sandbox run (service check, files, container, exit, clean-up), quiz scores and diagram errors, never code, answers or user settings.
- The Console shows what the app does, at debug, info, warn and error levels (start-up, opening a folder, reloads, exports, failures), with folder-relative paths only; it starts at Info+ and remembers the level.
- Settings › Accessibility: zoom for the whole window (View › Zoom In/Out/Actual Size, ⌘+ ⌘− ⌘0), the reader's text size, font, line spacing, line width and link underlines, and Reduce motion and Increase contrast that also follow macOS.
- Intro screen: the window opens at full size with no flash (it is shown once the first screen is drawn), the logo and text fade in together, centred, over one of three random backgrounds; ⌘P does nothing until a folder is open (#23).
- Every big piece of the app (reader, nav, find, editor, inspector, print, export, new site, developer) is a feature an app assembly can leave out, with checked needs; `features: []` builds a bare shell. Zenmark restarts from a shell with the reader, sidebar, Inspector and Developer panel (#9).
- Markdown dialects: a folder can turn on MyST syntax (```` ```{note} ```` and `:::{note}` directives) in `.zen.yml`; the app suggests it for MyST projects, and Settings › Markdown switches it (#3).
- `app-assembly.yml` can leave out features; an app built without the editor is read-only and never changes the folder.
- `apps/<app>/app-assembly.yml` chooses an app's add-ons, built-in plugins, layouts, site templates and theme, with their dependencies checked at build time; Settings › This build and `zenmd version --verbose` show them. Zenmark's lists everything, so `task package` includes Vale (`ADDONS=` builds without it).
- Export: File › Export › Website… (⇧⌘B) and PDF… (⇧⌘P), Settings › Export, and `zenmd export site|pdf`; the PDF is saved directly, without the print panel, and `zenmd export pdf` works from the command line (`zenmd build` stays as an alias) (#5).
- Find in page: ⌘F (Edit › Find) opens a find bar in the reader and the editor with a match count, next/previous (⌘G, ⇧⌘G) and a match-case toggle (#4).

### Changed
- The Technical documentation blueprint (2.5.0) puts the Glossary last, after Releases.
- The Technical documentation blueprint (2.4.0) no longer makes `presentation.md` slides; the home page is the overview.
- A page's title is its first H1; frontmatter `title:` is used only when there is none, and a page with both gets a note under Problems. Layouts that draw the title themselves no longer show the page's H1 a second time.
- The blueprints folder moves from `templates/sites` to `templates/blueprints`; installed copies you have not edited follow the built-in ones by themselves.
- New Page accepts names with version dots, such as `releases/v0.2.0`.
- A folder's home page is `index.md`, with `README.md` as the fallback; blueprints write `index.md`.
- Exports go to exports/html and exports/pdf/<folder name>.pdf by default, and exports/ is never read as pages.
- The export settings in .zenmd.yml are under export: (was build:, still read, with a note under Problems).
- The top bar's icons stay at the right edge when Settings is open, and the sidebar button uses the shared sidebar icon.
- Settings › Markdown is now Settings › Reader: a Markdown heading over CommonMark and GFM (the default) and the dialects; the demo's markdown showcase is now the Markdown page under Reader.
- The demo guide groups the app's features in a Features section, one page each (reader, navigation, find, editor, inspector, print, developer), after the Intro.
- Find, Edit and the Inspector are icons in the top bar (a magnifying glass, a pencil and a panel); the sidebar footer keeps Settings and Export, and every icon comes from one set.
- Every interactive block (quiz, rating, checklists, sandbox, course) uses one set of frames, buttons, choices and text styles, documented in docs/wiki/PLUGIN-UI.md for future plugins and layouts; the course's step list lines up wrapped titles.
- `examples/demo` is the Zenmark guide for what the app has today and grows with each roadmap step; the full tour is `examples/showcase`.
- Sandbox: read-only code is coloured like a code block, and the note about a stopped container service checks again when you come back to the window or press Check again.
- Clicking a problem jumps to it in the page and marks it like a spelling mark, with its details on the right; the Inspector's Build tab is a list with details. Settings opens on Configuration, a config file that does not exist is greyed out when the build cannot create it, and the home screen fades in only when the app starts.
- The folder settings file is now `.zenmd.yml`. A `.zen.yml` is still read, shown under Problems, and renamed the first time a folder setting is saved.
- The sidebar shows the folder's name once and marks the open panel's button; Settings › Appearance lists Theme and Navigation, and Settings › Markdown lists Dialects, like the other sections.
- The Inspector's columns can be resized and have the same padding in every tab; page warnings (an unknown layout, a dialect not in the build) are listed under Problems; what the build contains is the Inspector's Build tab, and Zenmark › About is the standard macOS panel again.
- The sidebar has a header with the folder's logo (`.zen.yml` `logo:`), its title and a close button, and a footer with Settings, Export and Inspector; Settings › Appearance › Navigation puts it on the left or the right (#24).
- Settings has two columns in every section (the item on the left, its preview, help and actions on the right); Export and the Developer switch work in place; This build moved out of Settings (#26).
- Inspector: one panel with Page Info, Problems (broken links, missing images and spelling) and Console tabs in two columns that can be collapsed; the Developer panel and its button are gone, and ⌥⌘J opens the Console in the Inspector (#25).
- Vale linting is now an add-on, included only in builds made with `ADDONS=vale`; Settings › Add-ons lists what a build includes, and `zenmd version` names the add-ons.
- Menu: New Page…, Close Folder, Build Website…, Print Page… and Print Site… are greyed out while no folder is open (#6).
- The home screen has a small "↖ File menu" hint with a Settings link instead of the footer line, and the New Site dialog's "Open templates folder" button shows only in developer mode (#7).
- The Inspector button sits next to the Settings cog as an icon with a red issue-count badge, and the Inspector is a resizable bottom panel, closed at launch, with Linting (with a count), File and Page tabs that remember the last one used (#8).

### Fixed
- `zenmd export site` no longer warns on every page about a user-scoped plugin option set in the global config; it is noted once, and options set in a folder or page still warn (#28).
- `zenmd` path errors name the full path (`no such folder or file: /abs/path`), and a usage error prints one hint line (`Run zenmd help for the commands and options.`) instead of the whole help (#29).
- The Inspector's Build tab listed the blueprints as "Templates": it now has Blueprints and Page templates, in the order pages are made (blueprints, page templates, layouts, plugins), Features one per line, and CommonMark and GFM in Dialects.
- Ordered lists keep their start number, so `3.` after a code block renders as 3 instead of 1 (#2).

## [0.5.1] - 2026-11-18

### Fixed

- The app downloaded from a release could show the built-in "Sample docs" instead of opening folders: it chose its backend by looking for `window._wails`, which Wails on macOS only adds once the page has loaded. It now recognises the app by the web view's message handler (there from the start), waits until Wails is ready, and inside the app never falls back to the sample (it says what went wrong instead). ([zenmark-org/zenmd#1](https://github.com/zenmark-org/zenmd/issues/1))

## [0.5.0] - 2026-11-18

A new home screen and logo, the Inspector, a sidebar menu with reordering, a Developer tab, image zoom; the first release that is signed and notarised.

### Added

- Image zoom: click an image in a page to see it large over the window. Click it again (or press `1`) for 100%, `+` and `-` or a trackpad pinch to zoom, scroll to pan, `0` or Fit to fit, Esc or a click outside to close. It works in built websites too. Images in links and plugins, and icons, are left alone. (specs/ui/image-zoom)
- A calmer home screen: the new logo, a tagline, Open a folder with its ⌘O hint, and the template cards in a grid that is one, two or three columns wide. Built sites show disclosure arrows on the sidebar groups, as the app does, with no JavaScript. (specs/ui/home)
- Inspector: a side panel on the right of the page (the Inspector button next to Edit, or ⌥⌘I) with the page's Vale issues (the count stays on the button), its file (path, size, dates, Copy path, Reveal in Finder) and its content (words, reading time, headings, links, images, plugins, front matter). It remembers whether it is open. (specs/ui/inspector) The editor window has it too (before Split and Done, same ⌥⌘I and same remembered state): issues and statistics of the unsaved text, the file refreshed after a save.
- Developer tab: switch on **Settings › Developer › Show developer tab** (off by default) and a Developer button appears next to the settings cog (also <kbd>⌥⌘J</kbd>). It opens a resizable panel below the page with the app's log, the plugins' errors and the console (`console.*`, uncaught errors), with level and text filters, Clear and Copy all. The Go side keeps the last 2000 log lines (`log/slog`, `Zen.Logs`, `log:entry`). (specs/ui/developer-tab)
- Signed and notarised releases: `task release` makes the universal `Zenmark-<version>.dmg` (Developer ID, notarised, stapled) and its `.sha256`; `task release:publish` puts it on the GitHub release with these notes; the `release` workflow does both on a `v*` tag. Notarisation also takes an App Store Connect API key (CI). The DMG opens without the "could not verify" warning.
- Sidebar menu: right-click (or Control-click, the menu key, <kbd>⇧F10</kbd>) a page for Open, Open in Editor, New Page Here…, Move Up / Move Down, Copy Path, Copy Link, Reveal in Finder and Hide from Sidebar; a folder has New Page Here…, Copy Path and Reveal in Finder. (specs/ui/sidebar-menu)
- Reorder the sidebar: drag a page among its siblings (a line shows where it lands, Esc cancels) or press <kbd>⌥↑</kbd> / <kbd>⌥↓</kbd>. The order is saved as `nav: order` (10, 20, 30…) in the frontmatter of the pages whose place changed; nothing else in the files is touched, and a failed save puts the files back. Hide from Sidebar writes `nav: hidden: true`.
- The engine can do the same without the app: `session.ReorderNav`, `session.SetNavHidden` and `config.SetNavKey` (a careful frontmatter editor that keeps the rest of the file byte for byte).

- File › Close Folder (⇧⌘W) goes back to the home screen; editor windows close first and each asks about unsaved changes.
- Settings opens from the home screen too (⌘, or the Settings link), as a page of its own with Back.

### Changed

- The sidebar no longer has an Open… button; open a folder from the home screen, with ⌘O or File › Open Folder.
- New Zenmark logo: the yin-yang with `#` (markdown) and `</>` (code), as the app icon, in the DMG, the README and the demo.
- The author is Zenmark Studios: About Zenmark shows `© 2026 Zenmark Studios. All rights reserved.` The code is proprietary (LICENSE).
- A built page with images now loads `_zen/zen.js` (for the zoom); text-only pages still have no script.

### Fixed

- The logo on the home screen shows in the app (it was a data: URL, which the app's content security policy blocks).
- `task build` after `task release` no longer fails on the universal `bin/zenmd`; the bundle test accepts a universal bundle left in `bin/`.

## [0.4.0] - 2026-11-18

The first tagged release: the app is Zenmark, built on the zenmd engine (`github.com/zenmark-org/zenmd`).

### Fixed

- Diagrams render again (the diagram script now exports `mount`, as the plugin runtime expects).
- Reload keeps the page you were reading.

- Plugin hardening (docs/wiki/plugin-review-2026-11.md): plugins can no longer hang or exhaust zen, run code that was not approved, or reach other plugins from page scripts.
- Slides: arrow keys and Space in the sidebar no longer also move the slides.
- Page titles keep `<`, `>` and decode entities in the sidebar and breadcrumb.
- Zen.app no longer hangs when opened from Finder.

### Changed

- The app is now **Zenmark** (zenmark.org): window titles, menus, About, the welcome screen, the DMG art and Info.plist; the bundle is `Zenmark.app` with the bundle id `org.zenmark.app`; the app's code lives in `apps/zenmark`. The engine and the `zenmd` command keep their names. The repository moved to `github.com/zenmark-org/zenmd`, and the Go module path follows. After updating: delete the old `/Applications/Zen.app`, install `Zenmark.app`, and run `task install` (or `task install:cli`); the app's saved theme and panel layout reset once (new bundle id).

- Engine: `kit/desktop` (Go) and `kit/ui` (`@zenmd/kit`) hold the shared desktop shell; zen.md lives in `apps/zenmd-app`. No visible change. Run `task install` again after updating.
- README: quick start, everyday commands, the `zenmd` command, documentation links and the remaining work.

- Engine: the browser runtime (plugin and layout mounting, built sites, print, page CSS) is `runtime/` (`@zenmd/runtime`), embedded in Go as package `runtime`; the app and `zenmd build` use one build of it. Built sites are byte for byte the same. CI runs on actions v7 and Node 24.

- Engine: the Go module is `github.com/zenmark-org/zenmd` (the repository was renamed); the engine packages are public under `engine/` (documented, with an "embed zenmd" example) and the default plugins, layouts and site templates under `builtins/`. CI checks the API with apidiff. No visible change.

- The command is now `zenmd`, the zen.md engine. `zen` still works until 0.4.0 and says so on stderr. Run `task install` again for both links (`task install:cli` for /usr/local/bin needs sudo).
- Engine: the folder session (opening, rendering, plugins, layouts, build, print, templates) is a headless Go package, `engine/session`; the app is a thin layer over it. No visible change.

- zen.md-branded DMG art (generated from the icon) and file icon; no Wails template art or comments left. Info.plist gains the product name, category, copyright and export-compliance keys, and the bundle ships a privacy manifest.

- The app is now called **zen.md** (window titles, menus, About, welcome screen, README). The command line tool is still `zen`, and the settings folder and plugin APIs keep their names.

- Opening a big folder is faster: the folder is walked once, and live reload starts watching in the background (~/Developer, 945 pages: 3 s → 0.6 s).

- A slimmer menu bar: File has New Page and Open Folder; developer items (Reload, DevTools) are gone from release builds. ⌘W closes the focused window; ⌘, opens Settings from any window.

- Plugins can no longer declare layouts (`layouts:` in plugin.yml or a .tengo file is an error pointing to `.zen/layouts/`).
- The `highlight` plugin is now `codeblock`: rename `highlight:` to `codeblock:` under `plugins` in your config.
- The sandbox hides the container tool's progress lines and shows a spinner until the first output (needs `container` 1.7 or later).
- The Open… button moved to the top-right corner of the sidebar.
- Code blocks in the reader use a colour theme (shared with the editor) instead of grayscale.
- Sidebar: clearer disclosure chevrons and guide lines for nested pages.
- Edit opens the page in its own editor window (editor only, no split preview); the main window follows the unsaved text live.
- File › Open Folder (⌘O) from the menu switches the window to the new folder, also from the welcome screen.
- `zen` opens the current folder instead of a single file.
- Settings is a page in the main window (cog or ⌘,; Esc or Back returns) with Appearance, Configuration files and Plugins sections, instead of a popover.

### Added

- Two distribution channels: `task package` (Developer ID: signed, notarised `.dmg`, everything included) and `task package:appstore` (sandboxed Mac App Store `.pkg`, without program, tool and container plugins or the `zen` command). See docs/wiki/DISTRIBUTION.md; the App Store build still needs an Apple account and owner decisions.

- Site templates: `zen init site --techdocs|--learning|--planner` and File › New Site from Template… (⇧⌘N, also on the welcome screen) start a folder from editable presets kept in your templates folder (technical docs after Diátaxis, a learning path, a planner). See docs/wiki/TEMPLATES.md.
- Print Page (⌘P) and Print Site (⇧⌘P): the whole folder as one document with a cover and contents, through the print panel (Save as PDF); `zen build` writes `print.html` (`--no-print` to skip).
- File › Build Website… (⇧⌘B) and Settings › Website: build the open folder as a static website from the app, with progress, warnings by page, and Open in Browser.

- A loader while a folder opens: the folder's name, what zen is doing (reading the folder, indexing pages) with counts, and Cancel. Opening stops after `limits.openTimeout` seconds (default 30) and keeps the folder that was open. The folder given at launch now opens after the window shows.

- `zen build`: export a folder as a static website that opens from disk or any web server (`--hosted` for a web-server-only build), rendered with the same plugins and layouts as the app.
- Layouts are their own concept, separate from plugins: `.zen/layouts/<id>/layout.yml` with an HTML template (Go `html/template`), CSS and an optional script; folder defaults and path patterns in `.zen.yml`; Settings › Layouts and the New Page picker list them. New built-in layouts `docs`, `post`, `landing`, `wide`, `handout` (slides and course unchanged). Demo: a `memo` folder layout and a `blog/` folder using `layouts: "blog/**": post`. See docs/wiki/LAYOUTS.md.
- Plugin help: Settings › Plugins shows help for each plugin next to the list (summary, what it adds, snippets with a Copy button, a preview for built-ins) and an "All plugins" cheat sheet. Plugins add it with a `help:` key in `plugin.yml` or the Tengo `plugin` map; all built-in and demo plugins have it.
- Script plugins: a single `.tengo` file is a plugin (blocks, inlines, layouts, actions), with a `zen` module for HTML, nested markdown, storage and, with permission, reading the folder. Scripts run in a helper process with time, allocation and memory limits, so a broken script can never crash zen. Samples: `callout.tengo`, `wordcount/plugin.tengo`.
- File › New Page… (⌘N) asks for a name and a layout (page, slides or course) and opens the new page in the editor.
- Editor: the Problems panel has severity tabs and can be resized from its top edge.
- Slides: full page mode (F or the Full page button) that covers the window and goes full screen; Esc leaves.
- Copy and Wrap buttons inside every code block.
- `slides` and `course` page layouts (`layout:` in frontmatter), with keyboard control, printing and saved course progress.
- `quiz` plugin: single, multiple and free-text questions in markdown; answers checked in Go, attempts and best score saved.
- `sandbox` plugin: run a code block in a container image from your own allow-list, using the macOS `container` command, with live output.
- Plugin streams (live output), user-only plugin options, sidebar badges, Print (⌘P).
- External plugins: a folder with `plugin.yml` can add a backend program, an existing tool, page scripts with saved data, or a page layout. zen asks before running a plugin for the first time; Settings lists plugins with Allow / Block.
- Demo plugins `note` (shell), `calc` (`bc`) and `progress` (page script), and a how-to in `examples/demo/plugins/writing-plugins.md`.
- `examples/demo/`: a user guide that is also a demo of every feature (plugins, frontmatter, slugs, settings, Vale with a custom vocabulary). Open it with `cd examples/demo && zen`.
- Settings files open in zen's own editor (YAML colours, line numbers; checked before saving, applied right away).
- Settings cog at the bottom of the sidebar (⌘,): theme (System / Light / Dark, all windows) and buttons that open `config.yml` and the folder's `.zen.yml`, created from a commented template if missing.
- Editor: line numbers and syntax highlighting for markdown and fenced code (colour, light and dark).
- Frontmatter `slug` and `nav` (title, order, parent, hidden) to tune the sidebar.
- Vale spelling and style marks in the reader and editor as coloured wavy squiggles, plus a problems console in the editor explaining each flag (`plugins: {lint: false}` turns them off).
- Vale prose linter (3.25.1) bundled in Zen.app, fetched and checksum-verified at build time.
- `zen <file>` renders a markdown file in the window, rendered and sanitised in Go.
- `task install` links the `zen` binary into `~/.local/bin`.
- Open a folder as a workspace with safe file access (core).
- Global `config.yml`, workspace `.zen.yml` and page frontmatter settings (core).
- Plugin API v1 with fenced, container and inline directive syntax (core).
- `Zen.app` bundle with the `zen` command inside, yin-yang icon, ad-hoc signed, not sandboxed; `task package`, `task install:cli`.
- Folders with more than 2,000 markdown files or 50,000 files and folders are refused with a clear message (e.g. a home folder); `limits.files` / `limits.entries` in the global `config.yml` change them.
- Open a folder or markdown file with Zen from Finder (Open With, `open -a Zen <path>`).
- Folder workspaces in the app: folder picker, saving, live reload, confirm before opening external links, confirm before closing with unsaved edits.
- Syntax highlighting plugin (grayscale).
- Mermaid diagram plugin (mermaid 11.4.1 bundled).
- Go-side markdown rendering with plugin pipeline and sanitising.
- Navigation tree built from links between pages, sidebar and breadcrumb.
- Live reload when files change on disk (core).
- Page view with in-place link navigation and external link confirmation.
- Markdown editor with toolbar, live preview and split view.
- `zen edit [path]`.
- Application frame, welcome screen and black-and-white theme.
- SemVer versioning from a single `VERSION` file.
- Project plan, UI design, plugin system and feature specs for 0.1.0-alpha.1.
