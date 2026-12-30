# Renders

Scripts that make realistic pictures with Blender 4 or later. See the Blender section of `CLAUDE.md`.

| File | What |
|---|---|
| `lib/studio.py` | The scene: backdrop, lights, camera, renderer |
| `lib/parts.py` | Simple models at real size, in millimetres |
| `<name>.py` | One picture; the name is the part's id (`cover-…` and `manual-…` are 2:1 page pictures) |

`make renders` makes all of them, `make renders/<name>` one, at full quality (about a minute each). `SAMPLES=16 SIZE=600` makes a quick draft for checking the model; never keep a draft. Blender is installed by you; nothing here downloads it.
