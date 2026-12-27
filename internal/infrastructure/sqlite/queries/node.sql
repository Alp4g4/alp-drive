-- name: CreateNode :exec
INSERT INTO node (id, kind, name, parent_id, size_bytes, mime_type, created_at, updated_at)
VALUES (@id, @kind, @name, sqlc.narg(parent_id), sqlc.narg(size_bytes), sqlc.narg(mime_type), @created_at, @updated_at);

-- name: ExistsNodeOfKind :one
-- pk_node is the index
SELECT EXISTS (
    SELECT 1 FROM node WHERE id = @id AND kind = @kind
);

-- name: ExistsNodeByParentAndName :one
-- IS instead of =: it also matches a NULL parent_id, the root of the drive
-- idx_node_parent_id_name is the index
SELECT EXISTS (
    SELECT 1 FROM node WHERE parent_id IS sqlc.narg(parent_id) AND name = @name
);

-- name: ListNodesByParent :many
-- the first page of a folder: folders first, then by name
-- idx_node_parent_id_kind_name is the index
SELECT id, kind, name, parent_id, size_bytes, mime_type, created_at, updated_at
FROM node
WHERE parent_id IS sqlc.narg(parent_id)
ORDER BY kind DESC, name
LIMIT @limit_count;

-- name: ListNodesByParentAfter :many
-- the next pages: the keyset is the (kind, name) of the last node of the previous
-- page, unique in a folder, read from its id
-- idx_node_parent_id_kind_name is the index
SELECT n.id, n.kind, n.name, n.parent_id, n.size_bytes, n.mime_type, n.created_at, n.updated_at
FROM node n
WHERE n.parent_id IS sqlc.narg(parent_id)
  AND (n.kind < (SELECT prev.kind FROM node prev WHERE prev.id = @after_id)
       OR (n.kind = (SELECT prev.kind FROM node prev WHERE prev.id = @after_id)
           AND n.name > (SELECT prev.name FROM node prev WHERE prev.id = @after_id)))
ORDER BY n.kind DESC, n.name
LIMIT @limit_count;

-- name: ExistsNode :one
-- pk_node is the index
SELECT EXISTS (
    SELECT 1 FROM node WHERE id = @id
);

-- name: ListSubtree :many
-- the node and everything under it, the deepest first, so a node comes after its descendants
-- pk_node and idx_node_parent_id_name are the indexes
WITH RECURSIVE subtree AS (
    SELECT root.id, root.kind, 0 AS depth FROM node root WHERE root.id = @id
    UNION ALL
    SELECT child.id, child.kind, subtree.depth + 1 AS depth
    FROM node child
    JOIN subtree ON child.parent_id = subtree.id
)
SELECT subtree.id, subtree.kind, subtree.depth FROM subtree ORDER BY subtree.depth DESC;

-- name: DeleteNode :exec
-- pk_node is the index
DELETE FROM node WHERE id = @id;

-- name: GetNode :one
-- the columns of node.Node, in its order, so the store casts the row
-- pk_node is the index
SELECT id, name, parent_id, created_at, updated_at
FROM node
WHERE id = @id;

-- name: IsNodeInSubtree :one
-- pk_node and idx_node_parent_id_name are the indexes
WITH RECURSIVE subtree AS (
    SELECT root.id FROM node root WHERE root.id = @root_id
    UNION ALL
    SELECT child.id
    FROM node child
    JOIN subtree ON child.parent_id = subtree.id
)
SELECT EXISTS (
    SELECT 1 FROM node n JOIN subtree ON subtree.id = n.id WHERE n.id = @id
);

-- name: UpdateNode :execrows
-- pk_node is the index
UPDATE node
SET name = @name, parent_id = sqlc.narg(parent_id), updated_at = @updated_at
WHERE id = @id;
