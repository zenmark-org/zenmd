---
layout: spec
status: specified
wave: 1
depends-on: []
owns: ["src/hello/**"]
target: 0.1.0
branch: feature/example-hello
---
# example/hello

## Purpose

A `hello` command that greets a person by name. This is an example: copy it,
rename it, and write your own.

## Behaviour

1. `hello Ana` prints `Hello, Ana!`.
2. `hello` with no name prints `Hello, world!`.
3. A name longer than 100 characters is an error and prints nothing.

## Architecture

All the code is in `src/hello/`. It imports nothing outside the standard
library, and nothing imports it.

## Interfaces

```
hello [name]
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | Greets by name | `src/hello/hello_test.go: TestGreet` |
| 2 | Greets the world when there is no name | `src/hello/hello_test.go: TestGreetNoName` |
| 3 | Refuses a long name | `src/hello/hello_test.go: TestLongName` |

## UI

None. It is a command-line tool, and it prints plain text.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A very long name floods the output | The name is limited to 100 characters | 3 |

## Notes

- **Out of scope:** other languages, and colours.
- **Integration (done by the lead at merge):** none.
- **Changelog:** Added: a `hello` command.

## Prompt

> Implement `specs/example/hello/spec.md`, following `rules.md`. Work only in
> your own worktree and only on the paths the spec owns.
>
> Write the tests first and commit them failing. Then write the code. Add no
> new dependencies, and do not push or merge.
>
> When you are done, report what you built, the test results, and anything you
> could not check.
