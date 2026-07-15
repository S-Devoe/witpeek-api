DROP INDEX IF EXISTS idx_posts_country_code;
DROP INDEX IF EXISTS idx_posts_state_code;

ALTER TABLE posts
  DROP COLUMN IF EXISTS state_code,
  DROP COLUMN IF EXISTS country_code;

ALTER TABLE users
  DROP COLUMN IF EXISTS state_code,
  DROP COLUMN IF EXISTS country_code;
