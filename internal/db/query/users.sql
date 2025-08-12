-- name: CreateUserPartial :one
INSERT INTO users (id, phone_number, country_dial_code, country)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateUserProfile :one
UPDATE users
SET name = COALESCE($2, name), image_url = COALESCE($3, image_url), email = COALESCE($4, email), updated_at = now()
WHERE id = $1
RETURNING 
  id,
  name,
  phone_number,
  country_dial_code,
  country,
  full_phone_number,
  image_url,
  email,
  is_phone_number_verified,
  location_enabled,
  COALESCE(ST_Y(location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(location::geometry), 0)::float8 AS longitude,
  is_suspended,
  created_at,
  updated_at;

-- name: GetUserByIdOrEmailorFullPhoneNumber :one
SELECT  
  id,
  name,
  phone_number,
  country_dial_code,
  country,
  full_phone_number,
  image_url,
  email,
  is_phone_number_verified,
  location_enabled,
  COALESCE(ST_Y(location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(location::geometry), 0)::float8 AS longitude,
  is_suspended,
  created_at,
  updated_at FROM users
WHERE id = $1 OR email = $2 OR full_phone_number = $3
LIMIT 1;

-- name: VerifyUserByPhoneNumber :one
UPDATE users
SET is_phone_number_verified = true, updated_at = now()
WHERE full_phone_number = $1
RETURNING 
  id,
  name,
  phone_number,
  country_dial_code,
  country,
  full_phone_number,
  image_url,
  email,
  is_phone_number_verified,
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
SET location = ST_MakePoint(sqlc.arg(longitude)::float8, sqlc.arg(latitude)::float8)::geography
WHERE id = sqlc.arg(id);

-- name: ToggleUserLocationEnabled :exec
UPDATE users
SET location_enabled = NOT location_enabled
WHERE id = $1;

-- name: GetNearbyUsers :many
SELECT 
  id,
  name,
  image_url,
  country
FROM users
WHERE location IS NOT NULL
AND location_enabled = true
AND ST_DWithin(location, ST_MakePoint(sqlc.arg(longitude)::float8, sqlc.arg(latitude)::float8)::geography, sqlc.arg(radius)::float8)
AND id != sqlc.arg(current_user_id)
ORDER BY ST_Distance(location, ST_MakePoint(sqlc.arg(longitude)::float8, sqlc.arg(latitude)::float8)::geography)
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
    u.image_url,
    EXISTS (
        SELECT 1
        FROM follows f
        WHERE f.follower_id = $1
          AND f.followed_id = u.id
    ) AS is_following
FROM users u
WHERE u.id = $2;