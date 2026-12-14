# Embed the engine in a Go program

Write a small Go program that opens a folder of markdown, renders one page and builds the website, with the same engine `zenmd` and Zenmark use.

The engine has no windows, menus or dialogs. Its front door is the Go package `engine/session`; everything below uses only that. For what the engine is made of, see [How it works](../explanation/architecture.md).

## Before you start

- **Go 1.26 or newer** (the `go` line of the module's `go.mod`).
- **zenmd newer than 0.9.0.** Version 0.9.0 and earlier do not compile from `go get`: the browser runtime that `engine/session` embeds was missing from the module.

The module path is `github.com/zenmark-org/zenmd`. The browser runtime is part of it, so you need neither Node nor a clone.

## Steps

1. Make a module for your program:
   ```sh
   mkdir render && cd render
   go mod init example.com/render
   ```
2. Fetch the engine. Until a version after 0.9.0 is released, take the `main` branch; after that, use `@latest`:
   ```sh
   go get github.com/zenmark-org/zenmd@main
   ```
3. Save this as `main.go`:
   ```go
   package main

   import (
   	"context"
   	"fmt"
   	"log"
   	"os"

   	"github.com/zenmark-org/zenmd/engine/scriptplugins"
   	"github.com/zenmark-org/zenmd/engine/session"
   )

   func main() {
   	if len(os.Args) > 1 && os.Args[1] == scriptplugins.HostArg {
   		os.Exit(scriptplugins.HostMain(os.Stdin, os.Stdout, os.Stderr))
   	}
   	defer scriptplugins.Shutdown()
   	if len(os.Args) != 3 {
   		log.Fatal("usage: render <folder> <output folder>")
   	}
   	if err := run(os.Args[1], os.Args[2]); err != nil {
   		log.Fatal(err)
   	}
   }

   func run(folder, out string) error {
   	s := session.New(session.Options{})
   	defer s.Close()
   	if err := s.Open(folder); err != nil {
   		return err
   	}
   	ws := s.Workspace()
   	fmt.Println(ws.Name, ws.Home)
   	page, err := s.Page(ws.Home)
   	if err != nil {
   		return err
   	}
   	fmt.Println(page.Title, len(page.HTML) > 0)
   	res, err := s.Build(context.Background(), session.BuildOptions{Out: out, Portable: true}, nil)
   	if err != nil {
   		return err
   	}
   	fmt.Println(res.Pages > 0)
   	for _, w := range res.Warnings {
   		fmt.Fprintln(os.Stderr, "warning:", w.Path, w.Message)
   	}
   	return nil
   }
   ```
4. Fetch what it needs and run it on a folder of markdown:
   ```sh
   go mod tidy
   go run . ../my-docs "$PWD/site"
   ```
   It prints the folder's name and home page, the home page's title, and `true` when the site was built. `site/index.html` is the website. Give the output folder as a full path: `Build` reads a relative one from the docs folder, not from where you run the program.

The function `run` is the same code as the compiled example `Example_program` in [engine/session/example_test.go](https://github.com/zenmark-org/zenmd/blob/main/engine/session/example_test.go), which `go test ./engine/session/` runs on every change.

## What the program does

- `session.New(session.Options{})` makes a session with the built-in plugins, layouts and site templates. `Options` also takes the settings folder (`ConfigDir`), a `Prompter`, an `Events` sink and your own browser runtime (`Runtime`).
- `Open` reads and indexes the folder. `Workspace` gives its name, home page and sidebar tree. `Page` renders one page to HTML, with its warnings.
- `Build` writes the website, as `zenmd export site` does. `Portable` makes it open from the file system.
- The first lines of `main` let your program be its own script helper. zenmd runs script plugins (`.tengo` files) in a second copy of the running program, started as `<program> __script-host`. Without these lines, a folder's script plugins are listed as invalid.

## Plugins of the folder do not run

A session without a `Prompter` never asks and never allows. A folder's own plugins and layouts (`.zen/plugins`, `.zen/layouts`) stay undecided and are not run; `Build` reports each one, for instance `plugin "banner" is not allowed for this folder`. Built-in plugins always run. To let a folder's plugins run, pass a `Prompter` whose `Confirm` asks your user, and only then say yes. See [Why plugins ask first](../explanation/plugin-trust.md).

## What is promised

- The module follows [Semantic Versioning](https://semver.org). Before 1.0, a breaking change to an exported name raises the minor version. The latest release is 0.9.0, so this is not 1.0: expect such changes between minor versions.
- A CI job (`apidiff`) compares the public packages (`engine/...`, `builtins/...`) with the latest tag and fails a break that the commit or pull request does not declare with `api-break:`. It runs on release branches and by hand, not on every push to `main`.
- The JSON types of `session` (`Workspace`, `Page`, `BuildOptions` and the others) and its event names are the contract with the Zenmark frontend; they do not change without a frontend change.
- Each package under `engine/` is public, with a documented purpose. Only `session` is described here, because most programs need nothing else.

Not promised: any API outside `engine/` and `builtins/`.

## Troubleshooting

- **`pattern dist: no matching files found`**: your module uses zenmd 0.9.0 or earlier. Fetch a newer one, as in step 2.
- **`plugin "<id>": the script plugin crashed`, or script plugins listed as invalid**: the first lines of `main` are missing, so the program cannot serve as the script helper.
- **`... is not allowed for this folder`**: expected for a folder's own plugins, as explained above.
