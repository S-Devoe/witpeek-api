DROP TABLE IF EXISTS comment_likes;
DROP TABLE IF EXISTS post_likes;
DROP TABLE IF EXISTS comments;
DROP TABLE IF EXISTS posts;
DROP TABLE IF EXISTS post_metrics_audit;
DROP TYPE IF EXISTS post_location_type;


DROP INDEX IF EXISTS idx_posts_author_created;
DROP INDEX IF EXISTS idx_posts_deleted_at;
DROP INDEX IF EXISTS idx_posts_is_pinned;
DROP INDEX IF EXISTS idx_posts_post_type;
DROP INDEX IF EXISTS idx_posts_location;
DROP INDEX IF EXISTS idx_posts_location_code;
DROP INDEX IF EXISTS idx_posts_media_data;

DROP INDEX IF EXISTS idx_comments_post_created;
DROP INDEX IF EXISTS idx_comments_deleted_at;
DROP INDEX IF EXISTS idx_comments_post_id;

DROP INDEX IF EXISTS idx_post_likes_post_id;
DROP INDEX IF EXISTS idx_post_likes_user_id;

DROP INDEX IF EXISTS idx_comment_likes_comment_id;
DROP INDEX IF EXISTS idx_comment_likes_user_id;