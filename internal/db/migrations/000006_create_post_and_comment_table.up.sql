
CREATE TYPE post_location_type AS ENUM ('local','national','international');

CREATE TABLE posts (
  id           CHAR(26) PRIMARY KEY NOT NULL,
  author_id    CHAR(26) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  content      TEXT, -- may be NULL for non-text messages
  post_type    post_location_type NOT NULL DEFAULT 'local',
  media_data   JSONB, -- details for non-text messages
  location geography(Point, 4326),
  location_code TEXT NOT NULL, -- e.g. country code, city code
  likes_count  INT NOT NULL DEFAULT 0,
  comments_count INT NOT NULL DEFAULT 0,
  views_count INT NOT NULL DEFAULT 0,
  is_pinned    BOOLEAN NOT NULL DEFAULT FALSE,
  is_edited    BOOLEAN NOT NULL DEFAULT FALSE,
  edited_at    TIMESTAMPTZ,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at   TIMESTAMPTZ 
);

CREATE INDEX idx_posts_author_created ON posts(author_id, created_at DESC);
CREATE INDEX idx_posts_deleted_at       ON posts(deleted_at);
CREATE INDEX idx_posts_is_pinned         ON posts(is_pinned);
CREATE INDEX idx_posts_post_type        ON posts(post_type);
CREATE INDEX idx_posts_location         ON posts USING GIST(location);
CREATE INDEX idx_posts_location_code  ON posts(location_code);
CREATE INDEX idx_posts_media_data       ON posts USING GIN (media_data jsonb_path_ops);


CREATE TABLE comments (
  id           CHAR(26) PRIMARY KEY NOT NULL,
  post_id      CHAR(26) NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
  author_id    CHAR(26) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  content      TEXT NOT NULL,
  media_data   JSONB,
  parent_comment_id CHAR(26) REFERENCES comments(id) ON DELETE CASCADE,
  likes_count  INT NOT NULL DEFAULT 0,
  is_edited    BOOLEAN NOT NULL DEFAULT FALSE,
  edited_at    TIMESTAMPTZ,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at   TIMESTAMPTZ
);

CREATE INDEX idx_comments_post_created ON comments(post_id, created_at DESC);
CREATE INDEX idx_comments_deleted_at  ON comments(deleted_at);
CREATE INDEX idx_comments_post_id     ON comments(post_id);


CREATE TABLE post_likes (
  post_id      CHAR(26) NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
  user_id      CHAR(26) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  liked_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (post_id, user_id)
);

CREATE INDEX idx_post_likes_post_id ON post_likes(post_id);
CREATE INDEX idx_post_likes_user_id ON post_likes(user_id);

CREATE TABLE comment_likes (
  comment_id   CHAR(26) NOT NULL REFERENCES comments(id) ON DELETE CASCADE,
  user_id      CHAR(26) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  liked_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (comment_id, user_id)
);

CREATE INDEX idx_comment_likes_comment_id ON comment_likes(comment_id);
CREATE INDEX idx_comment_likes_user_id ON comment_likes(user_id);

CREATE TABLE IF NOT EXISTS post_metrics_audit (
    id BIGSERIAL PRIMARY KEY,
    post_id CHAR(26) NOT NULL,
    metric_type TEXT CHECK (metric_type IN ('like', 'unlike', 'view', 'comment')),
    delta INT NOT NULL,
    created_at TIMESTAMPTZ DEFAULT now()
);