-- 编辑精选与专题策展（规格第 3.6 节）

ALTER TABLE photos ADD COLUMN featured BOOLEAN NOT NULL DEFAULT FALSE;
CREATE INDEX photos_featured_idx ON photos (published_at DESC NULLS LAST)
    WHERE featured AND review_status = 'approved';

CREATE TABLE collections (
    id             BIGSERIAL PRIMARY KEY,
    title          TEXT NOT NULL,
    description    TEXT NOT NULL DEFAULT '',
    cover_photo_id BIGINT REFERENCES photos (id) ON DELETE SET NULL,
    created_by     BIGINT REFERENCES users (id) ON DELETE SET NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TRIGGER collections_set_updated_at BEFORE UPDATE ON collections
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE collection_photos (
    collection_id BIGINT NOT NULL REFERENCES collections (id) ON DELETE CASCADE,
    photo_id      BIGINT NOT NULL REFERENCES photos (id) ON DELETE CASCADE,
    position      INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (collection_id, photo_id)
);
CREATE INDEX collection_photos_photo_idx ON collection_photos (photo_id);
