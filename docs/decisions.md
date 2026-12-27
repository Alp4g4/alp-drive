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
