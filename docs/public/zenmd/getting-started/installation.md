# Installation

In this tutorial you will install Zenmark and the `zenmd` command, and check
that both work. It takes about ten minutes. You need a Mac with macOS 13 or
later.

## Before you start

- A Mac with macOS 13 (Ventura) or later.
- To build from source instead: Go 1.26 or later, Node 22 or later, and a terminal.

## Step 1: Install the app

Download `Zenmark-<version>.dmg` from the
[releases page](https://github.com/zenmark-org/zenmd/releases), open it and
drag Zenmark to Applications. Releases are signed and notarised, so the app
opens without a warning.

## Step 2: Put `zenmd` on your path

The `zenmd` command lives inside the app. In Zenmark, choose **Zenmark ›
Install Command Line Tool…**. Zenmark links `zenmd` into `~/.local/bin` (or into
a folder you choose with **Choose Folder…**) and tells you whether that folder
is on your path. If it is not, the message shows the line to add to your shell
profile, such as:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

The link points into the app, so it keeps working when you update Zenmark. Once
it is there, the same menu item reads **Uninstall Command Line Tool…** and
removes it. Zenmark only replaces or removes links that point into Zenmark.app;
a different file called `zenmd` is left alone, and the message says so. The item
is not in the Mac App Store build, which cannot write outside its own folder.

You can also make the link by hand:

```sh
mkdir -p ~/.local/bin
ln -sf /Applications/Zenmark.app/Contents/MacOS/zenmd ~/.local/bin/zenmd
```

## Step 3: Check that it works

```sh
zenmd version
```

You should see `zenmd` and a version number, such as `zenmd 0.9.0`.

## Install zenmd on Linux

Linux has `zenmd` only: no app and no PDF export. It exports websites and runs
`init` and `templates`. It needs no other software. Releases carry builds for
x86-64 (`amd64`) and 64-bit ARM (`arm64`).

1. Download `zenmd_<version>_linux_amd64.tar.gz` (or `_arm64`) and `SHA256SUMS`
   from the [releases page](https://github.com/zenmark-org/zenmd/releases).
2. Check the download. It prints `OK` for the file you have:

   ```sh
   sha256sum --ignore-missing -c SHA256SUMS
   ```

3. Unpack it and put `zenmd` on your path:

   ```sh
   tar -xzf zenmd_<version>_linux_amd64.tar.gz
   mkdir -p ~/.local/bin
   install zenmd_<version>_linux_amd64/zenmd ~/.local/bin/zenmd
   ```

4. Check it. You should see `zenmd 0.8.0 (command line)`, with your version:

   ```sh
   zenmd version
   ```

What isn't there: the Zenmark app and `zenmd export pdf`. `zenmd` or
`zenmd <folder>` print a line saying so, and `zenmd export site <folder>` makes
a website. The settings folder is `~/.config/zenmark`. See
[the command reference](../reference/cli.md#the-command-line-build).

## Install zenmd on Windows

Windows has `zenmd` only, like Linux: no app and no PDF export. It exports
websites, checks folders and runs `init` and `templates`. It needs no other
software. It runs on Windows 10 (22H2) and Windows 11, on x64 (`amd64`) and
ARM (`arm64`).

1. Download `zenmd_<version>_windows_amd64.zip` (or `_arm64`) and `SHA256SUMS`
   from the [releases page](https://github.com/zenmark-org/zenmd/releases),
   into one folder, and open PowerShell there.
2. Check the download. The two hashes must be the same:

   ```powershell
   $zip = "zenmd_<version>_windows_amd64.zip"
   (Get-FileHash $zip -Algorithm SHA256).Hash
   Select-String -Path SHA256SUMS -Pattern ([regex]::Escape($zip))
   ```

3. Unpack it and put `zenmd.exe` in a folder on your path. This keeps it in
   `%LOCALAPPDATA%\Programs\zenmd` and adds that folder to your own `PATH`
   (no administrator needed):

   ```powershell
   $dir = "$env:LOCALAPPDATA\Programs\zenmd"
   New-Item -ItemType Directory -Force $dir | Out-Null
   Expand-Archive $zip -DestinationPath $env:TEMP\zenmd-unpack -Force
   Copy-Item "$env:TEMP\zenmd-unpack\*\zenmd.exe" $dir -Force
   $path = [Environment]::GetEnvironmentVariable("Path", "User")
   if (($path -split ";") -notcontains $dir) {
     [Environment]::SetEnvironmentVariable("Path", "$path;$dir", "User")
   }
   ```

4. Open a new PowerShell window and check it. You should see
   `zenmd <version> (command line)`:

   ```powershell
   zenmd version
   ```

The settings folder is `%AppData%\zenmark`, so the global file is
`%AppData%\zenmark\config.yml`, and the templates folder is next to it. A
folder's `.zenmd.yml` and a `.git` folder mark a project the same way as on
other systems; `zenmd` looks for them upwards from the page and stops at your
user folder.

:::tip{title="Line endings and paths"}
Pages written on Windows, with CRLF line endings, give the same website as
the same pages with LF. Links in pages always use `/`; the engine turns them
into `\` only when it reads a file.
:::

What isn't there: the Zenmark app and `zenmd export pdf`. `zenmd` or
`zenmd <folder>` print a line saying so, and `zenmd export site <folder>` makes
a website. See [the command reference](../reference/cli.md#the-command-line-build).

## Build from source

If you work on zenmd itself, install Go 1.26 or newer, Node 22.12 or newer and, on
a Mac, the Xcode command line tools. `sh build/setup.sh` installs the rest: the Wails
CLI, Task and the frontend's packages. When your terminal can't find them yet, it
prints the command that fixes that.

```sh
git clone https://github.com/zenmark-org/zenmd && cd zenmd
sh build/setup.sh # once; later, task setup refreshes the tools
task build        # the frontend, the runtime and bin/zenmd
task install      # links zenmd into ~/.local/bin
task package      # bin/Zenmark.app, for this Mac
```

## What you installed

You have Zenmark in Applications and `zenmd` on your path. Next,
[open your first folder](first-steps.md).
