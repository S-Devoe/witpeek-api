-- name: CreateUserPartial :one
INSERT INTO users (id, phone_number, country_dial_code, country, email)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateUserProfile :one
UPDATE users
SET first_name = COALESCE($2, first_name), last_name = COALESCE($3,last_name), image_url = COALESCE($4, image_url), email = COALESCE($5, email), username = COALESCE($6, username), profile_type = COALESCE(sqlc.narg(profile_type)::user_profile_type, profile_type), updated_at = now()
WHERE id = $1
RETURNING
  id,
  first_name,
  last_name,
  name,
  username,
  profile_type,
  phone_number,
  country_dial_code,
  country,
  full_phone_number,
  image_url,
  email,
  is_account_verified,
  location_enabled,
  COALESCE(ST_Y(location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(location::geometry), 0)::float8 AS longitude,
  is_suspended,
  response_count,
  trusted_contact_count,
  post_count,
  likes_count,
  created_at,
  updated_at;

-- name: GetUserByIdOrEmailorFullPhoneNumber :one
SELECT
  id,
  first_name,
  last_name,
  name,
  username,
  profile_type,
  phone_number,
  country_dial_code,
  country,
  full_phone_number,
  image_url,
  email,
  is_account_verified,
  location_enabled,
  COALESCE(ST_Y(location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(location::geometry), 0)::float8 AS longitude,
  is_suspended,
  response_count,
  trusted_contact_count,
  post_count,
  likes_count,
  created_at,
  updated_at FROM users
WHERE id = $1 OR email = $2 OR full_phone_number = $3
LIMIT 1;

-- name: GetLoggedInUserWithMedicalInfo :one
SELECT
  u.id,
  u.first_name,
  u.last_name,
  u.name,
  u.username,
  u.profile_type,
  u.phone_number,
  u.country_dial_code,
  u.country,
  u.full_phone_number,
  u.image_url,
  u.email,
  u.is_account_verified,
  u.location_enabled,
  COALESCE(ST_Y(u.location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(u.location::geometry), 0)::float8 AS longitude,
  u.is_suspended,
  u.response_count,
  u.trusted_contact_count,
  u.post_count,
  u.likes_count,
  u.created_at,
  u.updated_at,
  m.id AS medical_info_id,
  m.blood_type,
  m.allergies,
  m.medications,
  m.medical_conditions,
  m.emergency_notes,
  m.organ_donor,
  m.clinic_name,
  m.clinic_phone,
  m.share_info,
  m.created_at AS medical_created_at,
  m.updated_at AS medical_updated_at
FROM users u
LEFT JOIN medical_info m ON m.user_id = u.id
WHERE u.id = $1
LIMIT 1;

-- name: GetUserByEmail :one
SELECT
  id,
  first_name,
  last_name,
  name,
  username,
  profile_type,
  phone_number,
  country_dial_code,
  country,
  full_phone_number,
  image_url,
  email,
  is_account_verified,
  location_enabled,
  COALESCE(ST_Y(location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(location::geometry), 0)::float8 AS longitude,
  is_suspended,
  response_count,
  trusted_contact_count,
  post_count,
  likes_count,
  created_at,
  updated_at FROM users
WHERE email = $1
LIMIT 1;

-- name: VerifyUserByEmail :one
UPDATE users
SET is_account_verified = true, updated_at = now()
WHERE email = $1
RETURNING 
  id,
  first_name,
  last_name,
  name,
  username,
  profile_type,
  phone_number,
  country_dial_code,
  country,
  full_phone_number,
  image_url,
  email,
  is_account_verified,
  is_suspended,
  created_at,
  updated_at
;

-- name: VerifyUserByID :one
UPDATE users
SET is_account_verified = true, updated_at = now()
WHERE id = $1
RETURNING 
  id,
  first_name,
  last_name,
  name,
  username,
  profile_type,
  phone_number,
  country_dial_code,
  country,
  full_phone_number,
  image_url,
  email,
  is_account_verified,
  is_suspended,
  created_at,
  updated_at
;

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = $1
LIMIT 1;

-- name: UpdateUserLocation :exec
UPDATE users
SET location = ST_MakePoint(sqlc.arg(longitude)::float8, sqlc.arg(latitude)::float8)::geography,
    country_code = sqlc.arg(country_code),
    state_code = sqlc.arg(state_code),
    updated_at = now()
WHERE id = sqlc.arg(id);

-- name: UpdateUserGeoCodes :exec
UPDATE users
SET country_code = sqlc.arg(country_code),
    state_code = sqlc.arg(state_code),
    updated_at = now()
WHERE id = sqlc.arg(id);

-- name: GetUserFeedLocation :one
SELECT
  country_code,
  state_code,
  COALESCE(ST_Y(location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(location::geometry), 0)::float8 AS longitude,
  (location IS NOT NULL)::boolean AS has_location
FROM users
WHERE id = $1;

-- name: ToggleUserLocationEnabled :exec
UPDATE users
SET location_enabled = NOT location_enabled
WHERE id = $1;

-- name: GetNearbyUsers :many
SELECT 
  u.id,
  u.first_name,
  u.last_name,
  u.username,
  u.name,
  u.profile_type,
  u.image_url,
  u.country,
  COALESCE(ST_Y(location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(location::geometry), 0)::float8 AS longitude,
  EXISTS (
    SELECT 1 FROM follows f
    WHERE f.follower_id = sqlc.arg(current_user_id)
    AND f.followed_id = u.id
  ) AS is_following
FROM users u
WHERE u.location IS NOT NULL
AND u.location_enabled = true
AND ST_DWithin(u.location, ST_MakePoint(sqlc.arg(longitude)::float8, sqlc.arg(latitude)::float8)::geography, sqlc.arg(radius)::float8)
AND u.id != sqlc.arg(current_user_id)
ORDER BY ST_Distance(u.location, ST_MakePoint(sqlc.arg(longitude)::float8, sqlc.arg(latitude)::float8)::geography)
LIMIT $1 OFFSET $2;

-- name: GetNearbyUsersCount :one
SELECT COUNT(*) FROM users
WHERE location IS NOT NULL
AND location_enabled = true
AND ST_DWithin(location, ST_MakePoint(sqlc.arg(longitude)::float8, sqlc.arg(latitude)::float8)::geography, sqlc.arg(radius)::float8)
AND id != sqlc.arg(current_user_id);

-- name: GetAnotherUserProfile :one
SELECT
    u.id,
    u.name,
    u.first_name,
    u.last_name,
    u.username,
    u.profile_type,
    u.image_url,
    u.response_count,
    u.trusted_contact_count,
    u.post_count,
    u.likes_count,
    u.created_at,
    u.updated_at,
    EXISTS (
        SELECT 1
        FROM follows f
        WHERE f.follower_id = $1
          AND f.followed_id = u.id
    ) AS is_following,
    EXISTS (
        SELECT 1
        FROM trusted_contacts tc
        WHERE tc.user_id = $1
          AND tc.contact_id = u.id
    ) AS is_trusted_contact
FROM users u
WHERE u.id = $2;

-- name: UserNameTaken :one
SELECT EXISTS (
    SELECT 1
    FROM users
    WHERE username = $1 AND $1 IS NOT NULL
) AS is_taken;


-- name: GetNearbyUserIDsNotification :many
SELECT DISTINCT u.id
FROM users u
WHERE u.id != sqlc.arg('host_id')
  AND u.location IS NOT NULL
  AND ST_DWithin(
      u.location,
      ST_SetSRID(ST_MakePoint(sqlc.arg('longitude'), sqlc.arg('latitude')), 4326)::geography,
      sqlc.arg('radius')::float8
  )
  AND (
      sqlc.arg('cursor')::text IS NULL
      OR sqlc.arg('cursor')::text = ''
      OR u.id < sqlc.arg('cursor')::text
  )
ORDER BY u.id DESC
LIMIT $1;

-- name: CountNearbyUsersForNotification :one
SELECT COUNT(DISTINCT u.id) as count
FROM users u
WHERE u.id != $1
  AND u.location IS NOT NULL
  AND ST_DWithin(
      u.location,
      ST_SetSRID(ST_MakePoint($2, $3), 4326)::geography,
      $4::float8
  );

-- name: IncrementUserResponseCount :exec
UPDATE users
SET response_count = response_count + 1
WHERE id = $1;

-- name: IncrementUserTrustedContactCount :exec
UPDATE users
SET trusted_contact_count = trusted_contact_count + 1
WHERE id = $1;

-- name: DecrementUserTrustedContactCount :exec
UPDATE users
SET trusted_contact_count = GREATEST(trusted_contact_count - 1, 0)
WHERE id = $1;

-- name: IncrementUserPostCount :exec
UPDATE users
SET post_count = post_count + 1
WHERE id = $1;

-- name: DecrementUserPostCount :exec
UPDATE users
SET post_count = GREATEST(post_count - 1, 0)
WHERE id = $1;

-- name: RecalculateUserLikesCount :exec
UPDATE users u
SET likes_count = (
    SELECT COUNT(*)
    FROM post_likes pl
    JOIN posts p ON pl.post_id = p.id
    WHERE p.author_id = u.id
      AND p.deleted_at IS NULL
)
WHERE u.id = $1;

-- name: RecalculateAllUsersLikesCounts :exec
UPDATE users u
SET likes_count = COALESCE(sub.total_likes, 0)
FROM (
    SELECT p.author_id, COUNT(pl.post_id) AS total_likes
    FROM posts p
    JOIN post_likes pl ON pl.post_id = p.id
    WHERE p.deleted_at IS NULL
    GROUP BY p.author_id
) sub
WHERE u.id = sub.author_id
  AND u.likes_count != sub.total_likes;

-- name: SearchUsers :many
SELECT
    u.id,
    u.name,
    u.first_name,
    u.last_name,
    u.username,
    u.profile_type,
    u.image_url,
    u.country,
    EXISTS (
        SELECT 1
        FROM follows f
        WHERE f.follower_id = sqlc.arg(current_user_id)
          AND f.followed_id = u.id
    ) AS is_following
FROM users u
WHERE u.id != sqlc.arg(current_user_id)
  AND u.is_suspended = false
  AND (
      u.username ILIKE sqlc.arg(query) || '%'
      OR u.name ILIKE '%' || sqlc.arg(query) || '%'
      OR u.first_name ILIKE sqlc.arg(query) || '%'
      OR u.last_name ILIKE sqlc.arg(query) || '%'
  )
ORDER BY
    -- Exact/prefix username matches first, then everyone else, then alphabetical.
    (u.username ILIKE sqlc.arg(query) || '%') DESC,
    u.username ASC NULLS LAST,
    u.id ASC
LIMIT $1 OFFSET $2;

-- name: SearchUsersCount :one
SELECT COUNT(*)
FROM users u
WHERE u.id != sqlc.arg(current_user_id)
  AND u.is_suspended = false
  AND (
      u.username ILIKE sqlc.arg(query) || '%'
      OR u.name ILIKE '%' || sqlc.arg(query) || '%'
      OR u.first_name ILIKE sqlc.arg(query) || '%'
      OR u.last_name ILIKE sqlc.arg(query) || '%'
  );
