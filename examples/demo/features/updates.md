# Updates

Zenmark keeps itself up to date. Thirty seconds after it starts, and then once a
day, it looks for a newer version, downloads it in the background and checks that
it is really ours. It installs it when you quit, so nothing changes under you
while you work.

- **Zenmark › Check for Updates…** looks right now and opens **Settings** on
  **Updates**.
- When an update is ready, the menu item says **Restart to Update…** and a small
  dot sits on the Settings button.
- **Settings** (<kbd>⌘,</kbd>) › **Updates** shows the version you run, the
  notes of the new one, and how it works: **Check** (daily, weekly or off),
  **Download** (automatically or ask) and **Install** (when you quit, or ask).

With **Check** off, Zenmark never contacts the update server unless you press
**Check now**. Only the version number of your Zenmark and your macOS leave your
Mac, never your pages. From a terminal, `zenmd update --check` tells you the same.
