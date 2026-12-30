---
nav: { order: 2 }
layout: docs
---
# Rules

For every agent that builds a spec, and for you when you build one yourself.

## Build a spec

1. Work in your own worktree, and change only the paths the spec owns.
2. Write the tests first. A test is a command, a bench test or a measurement.
3. Add no new parts or libraries.
4. Never push and never merge. The lead does both.
5. Report what you built, the results, and what you could not check. Only a person can see a real LED.

Need a change outside your paths, such as a pin? Don't make it. Write it in your report, and the lead makes it at merge.

## Lead the work

1. **Spec.** One page for each piece of work, with every section filled in.
2. **Approve.** Set the status to `specified`.
3. **Wave.** Put specs that can be built at the same time in one wave. One that needs another's result goes in a later wave.
4. **Build.** Give each agent its own worktree and the spec's Prompt. Soldering and cutting are yours.
5. **Review.** Read the diff and run the checks again.
6. **Merge.** In wave order. Write the measurements in the test log, then set the status to `done`.
