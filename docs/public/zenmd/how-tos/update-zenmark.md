# Update Zenmark

Zenmark checks for a new release, downloads it, checks that it is really ours and installs it when you quit.

## Steps

1. Do nothing. Thirty seconds after it starts, and then once a day, Zenmark looks for a newer version. With the default settings it downloads the update in the background.
2. When the update is ready, **Zenmark › Restart to Update…** appears in the menu, and a small dot appears on the Settings button. In **Settings › Updates** you see the notes of the release.
3. Choose **Restart now**, or just quit Zenmark as usual. Pages with unsaved changes are asked about first, and cancelling the quit cancels the update.
4. The new version opens. **Settings › Updates** shows "Updated to …" once.

To look right now, choose **Zenmark › Check for Updates…** or **Settings › Updates › Check now**.

## Choose how it works

In **Settings › Updates › Automatic updates**:

- **Check:** Daily, Weekly or Off. With Off, Zenmark never contacts the update server unless you choose Check now.
- **Download:** Automatically, or Ask (the menu then says "Download Zenmark …").
- **Install:** When I quit, or Ask (only Restart now installs).

These are settings of your Mac, kept in `config.yml`:

```yaml
updates:
  check: daily
  download: auto
  install: on-quit
```

A `.zenmd.yml` in a folder cannot change them, and shows a warning if it tries.

## From the command line

```sh
zenmd update --check
```

prints `Zenmark 0.9.0 — up to date`, or says which version is available with its notes. It exits 0 when you are up to date, 10 when an update is available and 1 on an error.

```sh
zenmd update
```

checks, downloads and checks the download, then installs it. If Zenmark is open, it tells the app and prints "Zenmark will update when you quit it". Add `--yes` to skip the question.

## What Zenmark checks

An update is installed only when all of these hold:

- the release information is signed with Zenmark's update key, and is not older than one Zenmark has already seen;
- the download has the size and SHA-256 the signed information gives;
- the app inside is signed by the same developer team as the app you run, has the same bundle id, is the announced version and is notarised by Apple.

Zenmark never asks for an administrator password.

## Troubleshooting

- **It says it can't install the update:** a development build, a copy that is not signed or one that runs from a disk image cannot update itself. Move Zenmark to Applications and open it from there, or choose **Download…** to get the release page.
- **"Drag Zenmark to Applications to finish the update":** the folder that holds Zenmark can't be written to by your account. Zenmark opened the checked disk image in the Finder; drag the app over the old one.
- **"The update could not be checked":** the update server could not be reached, or what it sent did not pass the checks. Try again later; nothing was changed.
- **`zenmd update` says it is part of the Zenmark app:** the command-line-only `zenmd` has no updates. Download a new release from the releases page.
