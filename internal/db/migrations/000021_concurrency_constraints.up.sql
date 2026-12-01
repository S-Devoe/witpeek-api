-- 1. Follows: one row per (follower, followed). FollowUser used
--    ON CONFLICT DO NOTHING but the only unique key was the random id, so a
--    double tap created duplicate follows. Keep the oldest row of each pair.
DELETE FROM follows f
USING follows older
WHERE f.follower_id = older.follower_id
  AND f.followed_id = older.followed_id
  AND (older.created_at, older.id) < (f.created_at, f.id);

CREATE UNIQUE INDEX ux_follows_pair ON follows(follower_id, followed_id);

-- 2. Personal chats: one chat per pair of users, enforced by a key so two
--    concurrent "start chat" requests can't create two chats.
ALTER TABLE chats ADD COLUMN personal_key TEXT;

-- Backfill from the two participants. If a pair already has several personal
-- chats, only the oldest gets the key (the others stay readable as before).
WITH pairs AS (
    SELECT c.id,
           c.created_at,
           MIN(cp.user_id) || ':' || MAX(cp.user_id) AS pkey,
           COUNT(DISTINCT cp.user_id) AS n
    FROM chats c
    JOIN chat_participants cp ON cp.chat_id = c.id
    WHERE c.type = 'personal'
    GROUP BY c.id, c.created_at
), ranked AS (
    SELECT id, pkey,
           ROW_NUMBER() OVER (PARTITION BY pkey ORDER BY created_at, id) AS rn
    FROM pairs
    WHERE n = 2
)
UPDATE chats c
SET personal_key = r.pkey
FROM ranked r
WHERE c.id = r.id AND r.rn = 1;

CREATE UNIQUE INDEX ux_chats_personal_key ON chats(personal_key) WHERE personal_key IS NOT NULL;
