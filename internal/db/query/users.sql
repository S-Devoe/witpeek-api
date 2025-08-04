-- name: CreateUserPartial :one
INSERT INTO users (id, phone_number, country_dial_code, country)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateUserProfile :one
UPDATE users
SET name = $2, image_url = $3, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: GetUserByFullPhoneNumber :one
SELECT * FROM users
WHERE full_phone_number = $1
LIMIT 1;

-- name: VerifyUserByPhoneNumber :one
UPDATE users
SET is_phone_number_verified = true, updated_at = now()
WHERE full_phone_number = $1
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = $1
LIMIT 1;