-- ARMED 初始架构（规格第 2 节）
-- 方框以 photo_item_boxes 为关系型事实来源；photos.boxes 保存只读 JSONB 快照，
-- 供前端叠加显示与 GIN 检索。业务实现时须保证两者一致。

CREATE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$;

CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    email         TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    display_name  TEXT NOT NULL DEFAULT '',
    role          TEXT NOT NULL DEFAULT 'registered'
                  CHECK (role IN ('visitor', 'registered', 'uploader', 'certified_uploader', 'reviewer', 'admin')),
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_lower_uidx ON users (lower(email));
CREATE TRIGGER users_set_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE sources (
    id          BIGSERIAL PRIMARY KEY,
    source_type TEXT NOT NULL
                CHECK (source_type IN ('original', 'public_repost', 'collection', 'replica')),
    title       TEXT NOT NULL,
    url         TEXT,
    statement   TEXT NOT NULL DEFAULT '',
    created_by  BIGINT REFERENCES users (id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX sources_type_idx ON sources (source_type);
CREATE TRIGGER sources_set_updated_at BEFORE UPDATE ON sources
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE items (
    id              BIGSERIAL PRIMARY KEY,
    name            TEXT NOT NULL,
    category        TEXT NOT NULL,
    model           TEXT NOT NULL DEFAULT '',
    manufacturer    TEXT NOT NULL DEFAULT '',
    purchaser       TEXT NOT NULL DEFAULT '',
    country         TEXT NOT NULL DEFAULT '',
    era             TEXT NOT NULL DEFAULT '',
    issue_type      TEXT NOT NULL
                    CHECK (issue_type IN ('issue', 'commercial')),
    authenticity    TEXT NOT NULL DEFAULT 'unknown'
                    CHECK (authenticity IN ('genuine', 'commercial_version', 'replica', 'prop', 'unknown')),
    research_status TEXT NOT NULL DEFAULT 'pending'
                    CHECK (research_status IN ('pending', 'confirmed')),
    metadata        JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by      BIGINT REFERENCES users (id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    search_vector   tsvector GENERATED ALWAYS AS (
        to_tsvector('simple',
            coalesce(name, '') || ' ' ||
            coalesce(model, '') || ' ' ||
            coalesce(manufacturer, '') || ' ' ||
            coalesce(purchaser, '') || ' ' ||
            coalesce(country, '')
        )
    ) STORED
);
CREATE INDEX items_category_idx ON items (category);
CREATE INDEX items_model_idx ON items (model);
CREATE INDEX items_manufacturer_idx ON items (manufacturer);
CREATE INDEX items_authenticity_idx ON items (authenticity);
CREATE INDEX items_research_status_idx ON items (research_status);
CREATE INDEX items_metadata_gin ON items USING GIN (metadata);
CREATE INDEX items_search_gin ON items USING GIN (search_vector);
CREATE TRIGGER items_set_updated_at BEFORE UPDATE ON items
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE photos (
    id              BIGSERIAL PRIMARY KEY,
    title           TEXT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    source_id       BIGINT NOT NULL REFERENCES sources (id) ON DELETE RESTRICT,
    uploader_id     BIGINT REFERENCES users (id) ON DELETE SET NULL,
    country         TEXT NOT NULL DEFAULT '',
    service_branch  TEXT NOT NULL DEFAULT '',
    era             TEXT NOT NULL DEFAULT '',
    scene           TEXT NOT NULL DEFAULT '',
    trust_level     TEXT NOT NULL DEFAULT 'unknown'
                    CHECK (trust_level IN ('official', 'verified', 'community', 'unknown')),
    review_status   TEXT NOT NULL DEFAULT 'pending'
                    CHECK (review_status IN ('pending', 'approved', 'rejected')),
    exif_stripped   BOOLEAN NOT NULL DEFAULT FALSE,
    original_path   TEXT NOT NULL DEFAULT '',
    original_width  INTEGER NOT NULL DEFAULT 0 CHECK (original_width >= 0),
    original_height INTEGER NOT NULL DEFAULT 0 CHECK (original_height >= 0),
    thumb_path      TEXT NOT NULL DEFAULT '',
    medium_path     TEXT NOT NULL DEFAULT '',
    boxes           JSONB NOT NULL DEFAULT '[]'::jsonb,
    metadata        JSONB NOT NULL DEFAULT '{}'::jsonb,
    published_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    search_vector   tsvector GENERATED ALWAYS AS (
        to_tsvector('simple',
            coalesce(title, '') || ' ' ||
            coalesce(description, '') || ' ' ||
            coalesce(country, '') || ' ' ||
            coalesce(service_branch, '') || ' ' ||
            coalesce(era, '') || ' ' ||
            coalesce(scene, '')
        )
    ) STORED
);
CREATE INDEX photos_source_id_idx ON photos (source_id);
CREATE INDEX photos_uploader_id_idx ON photos (uploader_id);
CREATE INDEX photos_country_idx ON photos (country);
CREATE INDEX photos_service_branch_idx ON photos (service_branch);
CREATE INDEX photos_era_idx ON photos (era);
CREATE INDEX photos_scene_idx ON photos (scene);
CREATE INDEX photos_trust_level_idx ON photos (trust_level);
CREATE INDEX photos_review_status_idx ON photos (review_status);
CREATE INDEX photos_published_at_idx ON photos (published_at DESC NULLS LAST);
CREATE INDEX photos_boxes_gin ON photos USING GIN (boxes);
CREATE INDEX photos_metadata_gin ON photos USING GIN (metadata);
CREATE INDEX photos_search_gin ON photos USING GIN (search_vector);
CREATE INDEX photos_approved_published_idx ON photos (published_at DESC NULLS LAST)
    WHERE review_status = 'approved';
CREATE TRIGGER photos_set_updated_at BEFORE UPDATE ON photos
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE photo_item_boxes (
    id         BIGSERIAL PRIMARY KEY,
    photo_id   BIGINT NOT NULL REFERENCES photos (id) ON DELETE CASCADE,
    item_id    BIGINT NOT NULL REFERENCES items (id) ON DELETE RESTRICT,
    x          NUMERIC(6,3) NOT NULL CHECK (x >= 0 AND x <= 100),
    y          NUMERIC(6,3) NOT NULL CHECK (y >= 0 AND y <= 100),
    w          NUMERIC(6,3) NOT NULL CHECK (w > 0 AND w <= 100),
    h          NUMERIC(6,3) NOT NULL CHECK (h > 0 AND h <= 100),
    note       TEXT NOT NULL DEFAULT '',
    status     TEXT NOT NULL DEFAULT 'pending_research'
               CHECK (status IN ('confirmed', 'pending_research')),
    meta       JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by BIGINT REFERENCES users (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (x + w <= 100.001),
    CHECK (y + h <= 100.001)
);
CREATE INDEX photo_item_boxes_photo_idx ON photo_item_boxes (photo_id);
CREATE INDEX photo_item_boxes_item_idx ON photo_item_boxes (item_id);
CREATE INDEX photo_item_boxes_status_idx ON photo_item_boxes (status);
CREATE INDEX photo_item_boxes_meta_gin ON photo_item_boxes USING GIN (meta);
CREATE TRIGGER photo_item_boxes_set_updated_at BEFORE UPDATE ON photo_item_boxes
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE revisions (
    id            BIGSERIAL PRIMARY KEY,
    object_type   TEXT NOT NULL CHECK (object_type IN ('photo', 'item', 'source', 'box')),
    object_id     BIGINT NOT NULL,
    field         TEXT NOT NULL,
    old_value     JSONB,
    new_value     JSONB,
    submitted_by  BIGINT REFERENCES users (id) ON DELETE SET NULL,
    review_status TEXT NOT NULL DEFAULT 'pending'
                  CHECK (review_status IN ('pending', 'approved', 'rejected')),
    reviewer_id   BIGINT REFERENCES users (id) ON DELETE SET NULL,
    reviewed_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX revisions_object_idx ON revisions (object_type, object_id);
CREATE INDEX revisions_status_idx ON revisions (review_status, created_at DESC);

CREATE TABLE favorites (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    target_type TEXT NOT NULL CHECK (target_type IN ('photo', 'item')),
    target_id   BIGINT NOT NULL,
    list_name   TEXT NOT NULL DEFAULT 'look_reference'
                CHECK (list_name IN ('look_reference', 'pending_research', 'comparison')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, target_type, target_id, list_name)
);
CREATE INDEX favorites_user_list_idx ON favorites (user_id, list_name);
CREATE INDEX favorites_target_idx ON favorites (target_type, target_id);

CREATE TABLE tags (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT NOT NULL,
    category   TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX tags_name_lower_uidx ON tags (lower(name));

CREATE TABLE photo_tags (
    photo_id BIGINT NOT NULL REFERENCES photos (id) ON DELETE CASCADE,
    tag_id   BIGINT NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (photo_id, tag_id)
);
CREATE INDEX photo_tags_tag_idx ON photo_tags (tag_id);

CREATE TABLE item_tags (
    item_id BIGINT NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    tag_id  BIGINT NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (item_id, tag_id)
);
CREATE INDEX item_tags_tag_idx ON item_tags (tag_id);

CREATE TABLE ads (
    id            BIGSERIAL PRIMARY KEY,
    advertiser    TEXT NOT NULL,
    qualification TEXT NOT NULL DEFAULT '',
    landing_url   TEXT NOT NULL,
    image_path    TEXT NOT NULL DEFAULT '',
    placement     TEXT NOT NULL DEFAULT 'plaza',
    starts_at     TIMESTAMPTZ,
    ends_at       TIMESTAMPTZ,
    status        TEXT NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending', 'approved', 'rejected', 'expired')),
    reviewed_by   BIGINT REFERENCES users (id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (starts_at IS NULL OR ends_at IS NULL OR ends_at > starts_at)
);
CREATE INDEX ads_status_idx ON ads (status, starts_at, ends_at);
CREATE TRIGGER ads_set_updated_at BEFORE UPDATE ON ads
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
