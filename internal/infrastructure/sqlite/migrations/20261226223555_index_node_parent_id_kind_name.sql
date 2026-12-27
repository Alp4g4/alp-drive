-- +goose Up
-- listing a folder: folders first (kind DESC puts 'folder' before 'file'),
-- then by name, read straight from the index with no sort step
CREATE INDEX idx_node_parent_id_kind_name ON node (parent_id, kind DESC, name);

-- +goose Down
DROP INDEX idx_node_parent_id_kind_name;
