# Roadmap

What happens when, as a chart and as a table. The dates start on DATE.
Change the chart and the table together, so they never disagree.

```mermaid
gantt
  title My Docs
  dateFormat YYYY-MM-DD
  axisFormat %d %b
  section Plan
  Define the goal       :done, goal, DATE, 7d
  Agree the scope       :active, scope, after goal, 7d
  section Build
  First version         :first, after scope, 21d
  Review                :review, after first, 7d
  section Launch
  Prepare the release   :prep, after review, 10d
  Release               :milestone, rel, after prep, 0d
```

## Milestones

| Milestone | Target | Owner | Status |
|---|---|---|---|
| Goal defined | DATE plus 1 week | Ana | done |
| Scope agreed | DATE plus 2 weeks | Ana | in progress |
| First version | DATE plus 5 weeks | | not started |
| Release | DATE plus 8 weeks | | not started |

## How to read this page

The status column holds one of: not started, in progress, blocked or done. When
something is blocked, add a line below the table that says why.
