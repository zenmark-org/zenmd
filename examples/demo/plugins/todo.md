# Todo

A todo block marks a gap in a page. It shows as a quiet box with a dashed edge.
Problems and `zenmd check --severity suggestion` list every todo of the folder.

## Syntax

````markdown
:::todo
Explain how the cache is cleared.
:::
````

A fence works too:

````markdown
```todo
Add a diagram of the request flow.
```
````

The text is markdown. In a folder that uses MyST, write `:::{todo}`.

## Try it

:::todo
Explain how the cache is cleared. See [the plugin index](index.md).
:::

```todo
Add a diagram of the request flow.
```

Open Problems to see both of them as suggestions.

An exported website and a PDF leave todos out, unless you export drafts.
