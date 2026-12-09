# todo

The `todo` plugin marks a gap in a page. The reader shows a quiet box with a
dashed edge. Problems and `zenmd check` list every todo of the folder, so a
writer can find them all.

## What it owns

| Name | Draws | zen form | MyST form |
|---|---|---|---|
| `todo` | a marked box with the text of the todo | `:::todo` and `` ```todo `` | `:::{todo}` and `` ```{todo} `` |

## todo

Write what is still to do inside the block. The text is markdown: it may have
links, lists and code.

The MyST form is the `{todo}` directive of Sphinx. Its text is kept as the body.
An option line such as `:class: x` is read as an option, not as text.

## Export

A todo is shown in the app. It is left out of an exported website and of a PDF,
so a reader of the result never sees an unfinished page. The export option
`drafts` (`--drafts`) keeps the todos in.

## Checks

Every todo is one suggestion, at the line where the todo starts, with the first
line of its text: `todo: Explain how the cache is cleared.` Problems lists them
under the structure check. `zenmd check` shows errors and warnings by default;
`zenmd check --severity suggestion` prints the todos too. A todo inside a code
block is only code and is not counted.

## Example

```markdown
:::todo
Explain how the cache is cleared.
:::
```

With a fence:

````markdown
```todo
Add a diagram of the request flow.
```
````

The same in the MyST form:

````markdown
:::{todo}
Explain how the cache is cleared.
:::
````
