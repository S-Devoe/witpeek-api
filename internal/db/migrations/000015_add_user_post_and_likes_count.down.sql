ALTER TABLE users
    DROP COLUMN IF EXISTS post_count,
    DROP COLUMN IF EXISTS likes_count;
