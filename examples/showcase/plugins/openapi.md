# API reference

An `openapi` block shows an API from the OpenAPI 3 file you already have, the
way Swagger UI does: every endpoint grouped by tag, with its parameters,
request body, responses, schemas and examples. It reads in the app, in a built
site and in print, and a page without scripts reads the same.

## The whole API

The file is `plugins/petstore.yaml`, written by hand in the shape of the
Swagger Petstore. Use the filter to find an endpoint, Expand all to open them,
and a path in the address (`#op-listPets`) to link to one.

:::openapi{file=/plugins/petstore.yaml}
:::

## One tag, open at first

Put `tag=pets` on a block to show only the operations with that tag, and
`expand=all` to open them. Without `info` and `schemas` it shows only the
operations.

:::openapi{file=petstore.yaml tag=store expand=all}
The store endpoints, written into a how-to or a guide.
:::

## One operation

````markdown
:::openapi{file=/plugins/petstore.yaml operation=showPetById}
:::
````

:::openapi{file=/plugins/petstore.yaml operation=showPetById expand=all}
:::

## Options

| Option | What it does | Default |
|---|---|---|
| `file` | The OpenAPI 3.0 or 3.1 file, JSON or YAML: relative to the page, or from the folder's root with `/` | required |
| `tag` | Only the operations with this tag (comma-separated for several) | all |
| `operation` | Only one operation, by `operationId` or `METHOD /path` | all |
| `schemas` | The Schemas section: `true`, `false` or names | `true` for the whole file |
| `info` | The title, version, description and servers | `true` for the whole file |
| `expand` | Operations open at first: `none`, `all` or `list` | `none` |

The body of the block is an intro, shown above the reference. In MyST:

````markdown
```{openapi} /plugins/petstore.yaml
:tag: pets
```
````

## What it does not do

- There is no "Try it out": the page never sends a request to your API.
- A `$ref` to a URL is not fetched; `$ref`s to other files of the folder are
  followed.
- Swagger 2.0 files are not converted. Convert the file to OpenAPI 3.

`zenmd check` reports a file that is missing or not OpenAPI 3, a `$ref` that
leads nowhere, an operation option that matches nothing and duplicate
`operationId`s. See [plugins](index.md).
