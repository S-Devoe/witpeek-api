-- Structured geo codes used for state-based feed bucketing. Both the viewer
-- (users) and each post carry a normalized ISO 3166-1 country_code (e.g. "US")
-- and ISO 3166-2 state_code (e.g. "US-TX"), derived server-side from the
-- geocoder. Feed bucketing becomes exact equality instead of fragile string
-- prefix matching on location_code.

ALTER TABLE users
  ADD COLUMN country_code TEXT NOT NULL DEFAULT '',
  ADD COLUMN state_code   TEXT NOT NULL DEFAULT '';

ALTER TABLE posts
  ADD COLUMN country_code TEXT NOT NULL DEFAULT '',
  ADD COLUMN state_code   TEXT NOT NULL DEFAULT '';

-- Backfill existing posts from location_code:
--   "US-TX" -> country_code "US", state_code "US-TX"
--   "NG"    -> country_code "NG", state_code ""
UPDATE posts SET
  country_code = CASE
                   WHEN position('-' in location_code) > 0
                   THEN split_part(location_code, '-', 1)
                   ELSE location_code
                 END,
  state_code   = CASE
                   WHEN position('-' in location_code) > 0
                   THEN location_code
                   ELSE ''
                 END
WHERE country_code = '' AND state_code = '';

CREATE INDEX idx_posts_state_code   ON posts(state_code);
CREATE INDEX idx_posts_country_code ON posts(country_code);
