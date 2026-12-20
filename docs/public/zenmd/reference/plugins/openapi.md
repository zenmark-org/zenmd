# openapi

An `openapi` block shows an API from an OpenAPI 3 file of the folder, the way
Swagger UI does: every operation grouped by tag, with its parameters, request
body, responses, schemas and examples. The reference is plain HTML written when
the page is rendered, so it reads in the app, in a built site, in print and with
scripts off. With scripts on, the block gets a filter, Expand all and Collapse
all, Copy buttons and links to each operation.

## Names

| Name | What it draws |
|---|---|
| `openapi` | An API reference from the file named by `file`. The body is an intro. |

## Written as

````markdown
:::openapi{file=/reference/openapi.yaml}
:::
````

The MyST form, with the file after the name and options as lines:

````markdown
```{openapi} /reference/openapi.yaml
:tag: pets
```
````

The path is relative to the page, or from the folder's root with a leading `/`.
The file may be JSON or YAML, OpenAPI 3.0 or 3.1.

## Options

| Option | Meaning | Default |
|---|---|---|
| `file` | The OpenAPI file (the argument in the MyST form). | required |
| `tag` | Only the operations with this tag; comma-separated for several. | all |
| `operation` | One operation, by `operationId` or `METHOD /path`. | all |
| `schemas` | The Schemas section: `true`, `false`, or names such as `Pet,Error`. | `true` for the whole file |
| `info` | The title, version, description, contact, licence and servers. | `true` for the whole file |
| `expand` | Operations open at first: `none`, `all`, or `list` (the first only). | `none` |

A block with `tag` or `operation` shows only those operations, so one page can
hold the whole API, a page can hold one tag, and a how-to can show one
operation. Any other option is ignored and shown as a warning in Problems.

## What it shows

- **Operations by tag**, in the order of the file's `tags` list, then other tags
  as they first appear, then Other. Each row has the method, the path with its
  `{params}` emphasised, the summary and a Deprecated mark. Opened, it shows the
  description, parameters (path, query, header, cookie), the request body, the
  responses with their headers, and the security it needs.
- **Schemas as a tree**: name, type with format, enum, `nullable` and array item
  type, required, description, default and limits. `allOf` is merged,
  `oneOf` and `anyOf` list their choices, and a schema that refers to itself
  shows its name and "(recursive)". A reference to a component is a link to the
  Schemas section and opens inline.
- **Examples** as written in the file, as highlighted JSON or YAML. When the
  file gives none, one is generated from the schema and labelled "Generated
  example".
- **Anchors**: every operation is `#op-<operationId>` (or a slug of the method
  and path) and every schema `#schema-<name>`.

## An example file

[openapi-example.yaml](openapi-example.yaml) is a small to-do API with comments
on each part: tags, parameters, a request body with an example, shared
responses, `allOf`, an enum, a deprecated operation and a schema that refers to
itself. Copy it into your folder as a start. This is how it looks:

:::openapi{file=openapi-example.yaml}
:::

One tag, open at first:

:::openapi{file=openapi-example.yaml tag=lists expand=all info=false schemas=false}
:::

## References

`$ref` inside the file and to other files of the folder
(`schemas/pet.yaml#/Pet`) are followed. Files are read like every other file a
page names: inside the folder, up to 1 MB. A `$ref` to a URL is never fetched;
it shows its target as text with a warning.

## Checking

`zenmd check` and Problems report a file that is missing, unreadable or not
OpenAPI 3, a `$ref` that leads nowhere, an `operation` or `tag` option that
matches nothing, and operations that share an `operationId`. Swagger 2.0 files
warn: "Swagger 2.0 is not supported; convert the file to OpenAPI 3". The file is
not validated against the whole OpenAPI schema; other tools do that.

## Limits

At most 2,000 operations are shown. The page never calls your API: there is no
"Try it out".

## In a blueprint

The techdocs blueprint can add an API reference to its Reference section (`reference/api.md`), with an example file to replace (`reference/openapi.yaml`):

````sh
zenmd init --blueprint techdocs --set api=true
````
