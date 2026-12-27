-- +goose Up
CREATE TABLE node (
    id         TEXT      NOT NULL,
    kind       TEXT      NOT NULL, -- folder or file, written by the store
    name       TEXT      NOT NULL,
    parent_id  TEXT,               -- NULL at the root of the drive
    size_bytes INTEGER,            -- NULL for a folder
    mime_type  TEXT,               -- NULL for a folder
    created_at TIMESTAMP NOT NULL,
    updated_at TIMESTAMP NOT NULL,

    CONSTRAINT pk_node PRIMARY KEY (id),
    CONSTRAINT fk_node_parent_id
        -- deleting a non-empty folder is the use case's decision, never a silent cascade
        FOREIGN KEY (parent_id) REFERENCES node (id) ON DELETE RESTRICT
);

-- SQLite treats NULLs as distinct in a UNIQUE constraint, so two root nodes
-- with the same name would not collide: coalesce gives the root one value.
CREATE UNIQUE INDEX uq_node_parent_id_name ON node (coalesce(parent_id, ''), name);

-- the name checks of the use cases, and the foreign key
CREATE INDEX idx_node_parent_id_name ON node (parent_id, name);

-- +goose Down
DROP TABLE node;
