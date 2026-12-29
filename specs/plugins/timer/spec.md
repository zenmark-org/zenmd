---
layout: spec
status: draft
wave: 106
depends-on: [plugins/recipe-layout, ui/plugin-kit, core/plugin-extras]
owns:
  - "builtins/plugins/timer/**"
target: 0.12.0
branch: feature/plugins-timer
---
# plugins/timer

## Purpose

Cooking timers in a recipe. "Simmer for 20 minutes" in a Method step becomes a button; one click starts a countdown that
keeps running while you read on, and rings when it is done. Several can run at once.

## Behaviour

### Where timers come from

1. **Written:** `:timer[20 min]` anywhere in a page, with an optional label: `:timer[20 min]{label="Lentils"}`. The text
   in brackets is a duration: `45s`, `10 min`, `1 h 30 min`, `1h30m`, `1½ hours`. A duration that can't be read, or over
   24 hours, is shown as written with a page warning.
2. **Found:** on a page with the `recipe` layout, durations in the Method steps become timers by themselves:
   `10 minutes`, `1 minute`, `30 min`, `2 hours`, `1½ hours`, `an hour`. A range (`30 to 40 minutes`, `15–20 min`)
   starts at the low end and says the range. `for 8 to 12 hours` (soaking) becomes a timer too. Times of day and
   temperatures (`at 6 pm`, `180 °C`) are not durations.
3. The option `auto` (default true; `plugins.timer.auto` in config, or `timer: { auto: false }` on a page) turns rule 2 off.
4. **The label** of a found timer is the step's number and its first words ("Step 3: Add the lentils"), cut at 40
   characters.

### Running

5. **Click** a timer to start it. It shows the time left (`19:58`), and pause, resume and reset. Another click on a
   running timer pauses it.
6. **The tray.** Every running or finished timer is also in a small tray at the bottom right of the pane, with its label
   and time, so it stays in sight when the step scrolls away. The tray closes when no timer is left.
7. **Several at once**, up to 10. They count from the clock, not by ticks, so a busy page or a sleeping tab does not
   make them slow.
8. **Done:** the timer and its tray entry say "Done", a short chime plays three times (made in the page, no sound file;
   `plugins.timer.sound: false` turns it off), and a screen reader hears "Lentils: done". In the app, a system
   notification is shown when the window is not in front, if the runtime offers notifications. Dismiss stops the chime.
9. **Kept:** running timers are kept (their end time and label) per page, on this Mac or in the browser of an exported
   site. Going to another page and back shows them still running, or done if their time passed. Timers over 24 hours old are dropped.
10. **Keyboard:** each timer is a button; Space or Enter starts and pauses; the tray's entries have their own buttons;
    Escape dismisses a ringing timer.
11. **Print and without a script**, a timer is its text ("20 min"), with no button.

## Architecture

`builtins/plugins/timer/`: a Go part that registers the inline `timer` role, reads the duration (`duration.go`, shared
by the role and the tests) and gives the page warning; and `assets/timer.js` and `timer.css` for the buttons, the tray,
the chime (Web Audio, a short sine tone) and storage (`ctx.storage`, a key per page). Rule 2 is done by the script on
pages whose article has the `zl-recipe` class: it walks the text of `.zl-recipe-method li` and wraps durations in the
same button the role makes. The builder confirms how a plugin's script is loaded on a page with no `:timer` in it: if it
is loaded only where its syntax appears, the plugin adds a page hook for pages with the recipe layout (no change outside
Owns), and says so in the report. The notification uses the runtime's notification call if one exists; there is no new
bridge.

## Interfaces

```markdown
:timer[20 min]
:timer[1h30m]{label="Bread, first rise"}
```

```yaml
plugins:
  timer:
    auto: true     # find durations in recipe Method steps
    sound: true
```

```go
// builtins/plugins/timer
func ParseDuration(s string) (time.Duration, error)   // 45s, 10 min, 1 h 30 min, 1½ hours, ranges give the low end
func FindDurations(text string) []Span                // for tests of rule 2, mirrored in timer.js
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | the role, labels, bad and too long durations | `builtins/plugins/timer/timer_test.go: TestTimerRole` |
| 2, 4 | found durations, ranges, not times of day or temperatures | `builtins/plugins/timer/timer_test.go: TestFindDurations` (Go), `assets/timer.test.ts: finds durations` (the script, same cases) |
| 3 | `auto: false` | `builtins/plugins/timer/timer_test.go: TestTimerAutoOff` |
| 5–7 | start, pause, reset, tray, ten at once, clock-based | `assets/timer.test.ts` (fake timers) |
| 8 | done: text, live region, sound off | `assets/timer.test.ts: done` |
| 9 | kept per page, dropped after 24 h | `assets/timer.test.ts: storage` |
| 10 | keys | `assets/timer.test.ts: keyboard` |
| 11 | print and no script | `builtins/plugins/timer/timer_test.go: TestTimerStatic` |

The script tests run with the runtime's vitest project (as other built-in plugin scripts do). If built-in plugin
scripts have no test project, the builder adds the test under `builtins/plugins/timer/assets/` and says how it runs.

Edge cases: `1 1/2 hours`, `90 seconds`, `0 min` (no timer), "a few minutes" (no timer), two durations in one step (two
timers), a duration inside a link or code (left alone).

## UI

Timer buttons are the plugin kit's quiet button (`.zen-btn-quiet`) inline with the text, with a small clock icon drawn in
SVG with `currentColor`. A running timer uses the primary button look (`.zen-btn-primary`). The tray is a `.zen-block`
floating at the pane's bottom right, above the page and below menus; it never covers the Inspector. Done is shown by
text and a thicker border, not by colour. With `prefers-reduced-motion`, nothing blinks. UI font at 14px.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Label text with markup | labels are set as text, never HTML | `timer.test.ts: label is text` |
| Storage grows | at most 10 timers per page, entries over 24 h dropped | `timer.test.ts: storage` |
| Sound plays unasked | only after a user's click started a timer; off by config | `timer.test.ts: done` |

## Notes

- **Out of scope:** timers that ring while another page is shown (needs an app-wide tray; later), timers in the
  technique layout, a timer list page.
- **Integration:** register `timer` in `builtins/builtins.go` and the plugin list; add `timer` to
  `apps/zenmark/app-assembly.yml` and `apps/ios/cookbook/app-assembly.yml`; the `recipe` page template lists
  `plugins: [ingredients, timer]` (in plugins/cookbook-book); a docs page under the plugin reference.
- **App Store / sandbox:** none; notifications only through the existing runtime.
- **Changelog:** `Cooking timers: durations in a recipe's steps become timers that keep running while you read and ring when done, and :timer[20 min] adds one anywhere (plugins/timer).`

## Prompt

> Implement `specs/plugins/timer/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/plugins-timer` on `feature/plugins-timer`. Only the Owns paths. Tests first, committed failing. No
> new dependencies. Model the plugin on `builtins/plugins/ingredients/` and `builtins/plugins/rating/`; use the plugin
> kit (docs/wiki/PLUGIN-UI.md) and its review list. Done when the tests pass, with `go vet ./...`, `go test ./...` and
> the frontend checks of CLAUDE.md. Do not start a preview or the app.
