-- 下载日志与举报入口（规格第 3.2 / 7 节）

CREATE TABLE download_logs (
    id         BIGSERIAL PRIMARY KEY,
    photo_id   BIGINT NOT NULL REFERENCES photos (id) ON DELETE CASCADE,
    user_id    BIGINT REFERENCES users (id) ON DELETE SET NULL,
    kind       TEXT NOT NULL DEFAULT 'watermark'
               CHECK (kind IN ('watermark', 'boxes', 'original')),
    ip         TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX download_logs_photo_idx ON download_logs (photo_id, created_at DESC);
CREATE INDEX download_logs_user_idx ON download_logs (user_id, created_at DESC);

CREATE TABLE reports (
    id          BIGSERIAL PRIMARY KEY,
    target_type TEXT NOT NULL CHECK (target_type IN ('photo', 'item', 'ad')),
    target_id   BIGINT NOT NULL,
    reason      TEXT NOT NULL,
    detail      TEXT NOT NULL DEFAULT '',
    reporter_id BIGINT REFERENCES users (id) ON DELETE SET NULL,
    status      TEXT NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending', 'handled', 'dismissed')),
    handled_by  BIGINT REFERENCES users (id) ON DELETE SET NULL,
    handled_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX reports_status_idx ON reports (status, created_at DESC);
CREATE INDEX reports_target_idx ON reports (target_type, target_id);
