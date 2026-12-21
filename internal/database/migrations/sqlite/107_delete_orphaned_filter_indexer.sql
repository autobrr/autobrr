-- SQLite runs without foreign key enforcement, so deleting an indexer left its filter links behind.
-- A new indexer that reused the freed id was then attached to those filters.
DELETE FROM filter_indexer
WHERE NOT EXISTS (
    SELECT 1 FROM indexer WHERE indexer.id = filter_indexer.indexer_id
);
