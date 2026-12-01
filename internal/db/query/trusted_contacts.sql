-- name: AddTrustedContact :one
INSERT INTO trusted_contacts (id, user_id, contact_id)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, contact_id) DO NOTHING
RETURNING *;

-- name: RemoveTrustedContact :execrows
DELETE FROM trusted_contacts
WHERE user_id = $1 AND contact_id = $2;

-- name: GetTrustedContacts :many
SELECT
    tc.id,
    tc.contact_id,
    u.name AS contact_name,
    u.username AS contact_username,
    u.image_url AS contact_image_url,
    u.profile_type AS contact_profile_type,
    tc.created_at
FROM trusted_contacts tc
JOIN users u ON tc.contact_id = u.id
WHERE tc.user_id = sqlc.arg(user_id)
  AND (sqlc.arg(cursor)::text IS NULL OR sqlc.arg(cursor)::text = '' OR tc.id < sqlc.arg(cursor))
ORDER BY tc.created_at DESC
LIMIT $1;

-- name: GetTrustedContactCount :one
SELECT COUNT(*) AS count
FROM trusted_contacts
WHERE user_id = $1;

-- name: GetTrustedContactIDs :many
SELECT tc.contact_id
FROM trusted_contacts tc
JOIN users u ON tc.contact_id = u.id
WHERE tc.user_id = sqlc.arg(user_id)
  AND u.is_suspended = false
  AND (sqlc.arg(cursor)::text IS NULL OR sqlc.arg(cursor)::text = '' OR tc.contact_id < sqlc.arg(cursor))
ORDER BY tc.contact_id DESC
LIMIT $1;

-- name: IsTrustedContact :one
SELECT EXISTS(
    SELECT 1 FROM trusted_contacts
    WHERE user_id = $1 AND contact_id = $2
) AS is_trusted;
