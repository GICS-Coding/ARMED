DROP TABLE IF EXISTS collection_photos;
DROP TABLE IF EXISTS collections;
DROP INDEX IF EXISTS photos_featured_idx;
ALTER TABLE photos DROP COLUMN IF EXISTS featured;
