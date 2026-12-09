---
layout: docs
---
# Rules

These rules apply to every agent that builds a spec. They also apply to you
when you build one yourself.

## Rules for every agent

1. Work only in your own worktree, and only on the paths your spec owns.
2. Write the tests first. Commit them while they fail. Then write the code.
3. Add no new dependencies.
4. Never push and never merge. The lead does both.
5. When you are done, report what you built, the test results, and what you
   could not check.

If a change is needed outside your paths, do not make it. Write it in your
report as an integration line. The lead makes it at merge.

## The lead's steps

1. **Spec.** Write one page for each piece of work. Fill in every section.
2. **Approval.** Read the spec with the people it affects. Set its status to
   `specified` when they agree.
3. **Wave.** Put specs that can be built at the same time in one wave. Their
   owned paths must not overlap. A spec that needs another's result goes in a
   later wave.
4. **One agent for each spec.** Start them together, each in its own
   worktree, with the spec's Prompt.
5. **Review.** Read each diff. Check that only owned paths changed and that the
   tests are real. Run the checks again. Send fixes back to the same agent.
6. **Merge.** Merge in wave order. Make the integration lines. Set the status
   to `done`.
