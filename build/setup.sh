#!/bin/sh
# Sets up a clone to build Zenmark on macOS or Linux: checks for Go, Node and a C
# toolchain, then installs the Wails CLI, Task and the frontend's packages.
# Safe to run again: what is already there is kept. It never uses sudo and never
# edits a shell profile; it prints the command instead.
# Usage: sh build/setup.sh on a fresh clone, then task setup
set -eu
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

os="$(uname -s)"
case "$os" in
  Darwin|Linux) ;;
  *) echo "setup supports macOS and Linux, not $os." >&2; exit 1 ;;
esac

# 1. What this script does not install. Everything missing is listed at once.
missing=""
need() { missing="$missing
  - $1"; }

if [ "$os" = Darwin ]; then
  xcode-select -p >/dev/null 2>&1 || need "Xcode command line tools: xcode-select --install"
  go_hint="brew install go, or https://go.dev/dl/"
  node_hint="brew install node, or https://nodejs.org"
else
  command -v cc >/dev/null 2>&1 || need "a C compiler: sudo apt-get install build-essential"
  pkg-config --exists gtk4 webkitgtk-6.0 2>/dev/null ||
    need "GTK 4 and WebKitGTK 6: sudo apt-get update && sudo apt-get install pkg-config libgtk-4-dev libwebkitgtk-6.0-dev"
  go_hint="https://go.dev/dl/"
  node_hint="https://nodejs.org"
fi

go_min="$(awk '$1 == "go" {print $2; exit}' go.mod)"
if ! command -v go >/dev/null 2>&1; then
  need "Go $go_min or newer: $go_hint"
# In this folder go reads go.mod: a Go too old for it downloads the right one, or fails here.
elif ! go list -m >/dev/null 2>&1; then
  need "Go $go_min or newer (this is $(cd / && go env GOVERSION)): $go_hint"
fi

if ! command -v node >/dev/null 2>&1 || ! command -v npm >/dev/null 2>&1; then
  need "Node 22.12 or newer, with npm: $node_hint"
elif ! node -e 'const [a, b] = process.versions.node.split(".").map(Number); process.exit(a > 22 || (a === 22 && b >= 12) ? 0 : 1)'; then
  need "Node 22.12 or newer (this is $(node --version)): $node_hint"
fi

if [ -n "$missing" ]; then
  echo "Install these first, then run sh build/setup.sh again:$missing" >&2
  exit 1
fi

# 2. The Go tools.
bin="$(go env GOBIN)"
if [ -z "$bin" ]; then
  gopath="$(go env GOPATH)"
  bin="${gopath%%:*}/bin"
fi

# module_version <binary> <module>: the version of the module it was built from, or nothing.
module_version() {
  [ -x "$1" ] || return 0
  go version -m "$1" 2>/dev/null | awk -v m="$2" '$1 == "mod" && $2 == m {print $3; exit}'
}

# The Wails CLI must match the library in go.mod.
wails_mod=github.com/wailsapp/wails/v3
wails_version="$(go list -m -f '{{.Version}}' "$wails_mod")"
if [ "$(module_version "$bin/wails3" "$wails_mod")" = "$wails_version" ]; then
  echo "✓ wails3 $wails_version"
else
  echo "Installing wails3 $wails_version (the first time takes a few minutes)"
  go install "$wails_mod/cmd/wails3@$wails_version"
  echo "✓ wails3 $wails_version"
fi

# Any Task 3 will do, such as Homebrew's. Taskwarrior is also called `task`, so look inside.
task_mod=github.com/go-task/task/v3
task_path="$(command -v task || true)"
if [ -n "$(module_version "$task_path" "$task_mod")" ]; then
  echo "✓ task ($task_path)"
elif [ -n "$(module_version "$bin/task" "$task_mod")" ]; then
  echo "✓ task ($bin/task)"
else
  echo "Installing task"
  go install "$task_mod/cmd/task@latest"
  echo "✓ task ($bin/task)"
fi

# 3. The frontend's packages (runtime/ and kit/ui use the same node_modules).
frontend=apps/zenmark/frontend
installed="$frontend/node_modules/.package-lock.json"
if [ -f "$installed" ] && [ -z "$(find "$frontend/package.json" "$frontend/package-lock.json" -newer "$installed")" ]; then
  echo "✓ frontend packages"
else
  echo "Installing the frontend packages"
  (cd "$frontend" && npm ci --no-audit --no-fund)
  echo "✓ frontend packages"
fi

# 4. The Taskfile calls wails3 by name, so both must be the ones a terminal finds.
if [ "$(module_version "$(command -v wails3 || true)" "$wails_mod")" != "$wails_version" ] ||
  [ -z "$(module_version "$(command -v task || true)" "$task_mod")" ]; then
  echo
  echo "One step left: your terminal does not find these tools yet. Run:"
  echo
  case "${SHELL:-}" in
    */fish) echo "  fish_add_path --move \"$bin\"" ;;
    *)
      case "${SHELL:-}" in
        */zsh) profile="~/.zshrc" ;;
        */bash) if [ "$os" = Darwin ]; then profile="~/.bash_profile"; else profile="~/.bashrc"; fi ;;
        *) profile="~/.profile" ;;
      esac
      echo "  echo 'export PATH=\"$bin:\$PATH\"' >> $profile && . $profile"
      ;;
  esac
  echo
  echo "Then: task build (bin/zenmd) or task package (bin/Zenmark.app, macOS)."
else
  echo
  echo "Ready. Next: task build (bin/zenmd) or task package (bin/Zenmark.app, macOS)."
fi
