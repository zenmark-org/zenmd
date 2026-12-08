# Markdown

CommonMark and GitHub Flavored Markdown (GFM) are the default: they are always on
in every folder, and everything on this page is written in them. Other syntaxes,
such as [MyST](myst.md), are dialects you can add on top.

Everything Zenmark renders as Markdown, in one page.

## Text

Plain, **bold**, *italic*, ~~struck~~, `inline code`, and a footnote.[^1]
Angle brackets stay visible in titles and text: `List<T>`, 3 &lt; 4.

> A quote can hold **markdown** too.

## Lists

- A bullet
  - nested
1. First
2. Second
- [x] A done task
- [ ] An open task

## Table

| Left | Center | Right |
|:---|:---:|---:|
| a | b | 1 |
| longer cell | c | 22 |

## Checks

A `[x]` or `[ ]` is a check wherever it stands: in a task list, in a table
cell, or alone in a sentence, like this one: [x] done, [ ] to do.

- [x] Write the page
- [ ] Read it again

| Feature | Ready |
|:---|:---:|
| Reader | [x] |
| Editor | [ ] |

## Images

![The zen mark](../images/zen-mark.svg)

## Links

An autolink: https://commonmark.org, an [inline link](../README.md) and
[a reference link][guide].

[guide]: ../README.md

---

[^1]: Footnotes collect at the bottom.
