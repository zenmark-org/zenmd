# How it works

This page explains how zenmd, the kit and Zenmark fit together, and why the
engine has no windows.

## The idea

zenmd is three layers, and imports only point down:

```mermaid
flowchart TD
  A[apps: Zenmark] --> K[kit: desktop shell, Go and TypeScript]
  K --> E[engine: format, render, plugins, layouts, export, blueprints]
  E --> R[runtime: the browser part, shared by the app and exported sites]
```

- **The engine** (`engine/`, `builtins/`, `runtime/`, the `zenmd` command) turns a folder into pages. It has no windows, menus or dialogs.
- **The kit** (`kit/desktop`, `kit/ui`) holds what every desktop app needs: windows, the sidebar, Settings, the editor.
- **The app** (`apps/zenmark`) is a main, a menu and its own features. Its `app-assembly.yml` lists which features, plugins, layouts, blueprints and dialects it includes.

## Why it is this way

- **One engine, many apps.** Everything that turns a folder into pages lives in zenmd, so a second app gets it for free.
- **CLI first.** Every option is a `zenmd` flag and a config key before it is a button, so scripts, CI and the app produce the same output.
- **The same output everywhere.** The app and `zenmd export site` use one build of the browser runtime, so an exported site looks like the app.

## Embedding the engine

A Go program can use the engine without Zenmark. The module is `github.com/zenmark-org/zenmd`, and the front door is the package `engine/session`: a headless folder session that opens a folder, renders pages, saves, builds the site and makes the print document. Zenmark is a thin layer over the same session.

The other packages under `engine/` (`render`, `plugins`, `site`, `workspace` and the rest) are public too, for programs that need only a part. A session never runs a folder's own plugins until a `Prompter` you supply says yes; a program that calls the lower packages directly must keep that rule itself.

Before 1.0 the Go API can change between minor versions: a breaking change to an exported name raises the minor version, and a CI check (`apidiff`) flags one that is not declared. [Embed the engine in a Go program](../how-tos/embed-the-engine.md) has a complete program and says what does not work yet.
