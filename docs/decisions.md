# Decisions

The choices made for alp-drive on top of the skills of alp-agora, and why.

## One `node` package, two entities

`Folder` and `File` both embed `Node`: they share an ID, a name, a parent and
timestamps, but not the same metadata. They live in one package,
`internal/domain/node`, and their use cases in one package,
`internal/application/usecases/node`, because they always change together.

In SQLite they share one `node` table with a `kind` column (`folder`, `file`).
The file columns are NULL for a folder: the entities stay without empty
fields, only the table has them.

## Use cases only orchestrate

Measuring the size and detecting the MIME type of an upload happens in
`localfs.ContentStore`, while the stream is written, not in the use case.

## Business checks live in the use case, not in infrastructure

The use case checks that the parent folder exists and that the name is free
before writing. The store does not translate SQL errors into application
errors. The unique index stays as the last guard: two concurrent writes of the
same name give a 500, accepted.

## Errors map to status codes in one place

`internal/delivery/httpapi/errors.go` (`errorWriter`). A new application
error needs its case there.

## Delivery: one file per resource

`<resource>_handler.go` holds the handler and its request type with a
`toInput` method. Every response uses one `nodeResponse`.

## Uploads stream

The multipart body is read part by part: the form fields come before the
`content` part, which is never buffered in memory or in a temporary file.

## Listing

Folders first, then by name. Keyset pagination on the node ID (`cursor`): the
use case asks for one node more than the limit to know if a page follows.

## SQLite

- `modernc.org/sqlite`, pure Go, no cgo.
- Foreign keys and the time format are set on every connection, in `sqlite.Open`.
- A NULL `parent_id` is the root: compare it with `IS`, and the unique index
  uses `coalesce(parent_id, '')`, because SQLite treats NULLs as distinct.
- IDs are UUID v7 from the standard library `uuid` package, stored as TEXT.

## Deleting a folder deletes its content

`DeleteNodeUC` deletes a folder with everything under it, and the store does it
in one transaction: a recursive CTE lists the subtree, then the nodes are
deleted one by one, the deepest first. The foreign key stays `ON DELETE
RESTRICT`, not `CASCADE`: deleting a non-empty folder is a decision of the use
case, never a silent side effect of the schema. SQLite checks the foreign key
row by row, so a single `DELETE ... WHERE id IN (subtree)` fails whatever the
order.

The rows go first, the contents after. A crash in between leaves orphan
contents, invisible; the reverse would leave listed files without content. A
content that fails to delete does not stop the others: the failures are
returned together, and the nodes stay deleted.

## Moving a node

A move is `POST /api/nodes/{id}/move`, not a `PATCH`: it is an action with its
own checks, not a field update, and it leaves `PATCH` free for renaming.

The checks of a move and its update are not in one transaction: two concurrent
moves could still put a folder inside its own subtree. Accepted for a drive with
a single user.

## Renaming a node

A rename is `PATCH /api/nodes/{id}`: it updates a field, unlike a move. The body
accepts `name` only, so a move cannot be hidden in it.

Renaming a node to its current name writes nothing, `updated_at` included, like
moving a node into its current folder.
