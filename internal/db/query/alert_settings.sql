-- name: CreateAlertSettings :one
INSERT INTO alert_settings (
    id, user_id, alert_type, alert_radius, location
) VALUES (
    sqlc.arg(id),
    sqlc.arg(user_id),
    sqlc.arg(alert_type),
    sqlc.arg(alert_radius),
    ST_SetSRID(ST_MakePoint(sqlc.arg(longitude)::float8, sqlc.arg(latitude)::float8), 4326)::geography
)
RETURNING
    id,
    user_id,
    alert_type,
    alert_radius,
    COALESCE(ST_Y(location::geometry), 0)::float8 AS latitude,
    COALESCE(ST_X(location::geometry), 0)::float8 AS longitude,
    created_at,
    updated_at;

-- name: GetAlertSettingsByUserID :one
SELECT
    id,
    user_id,
    alert_type,
    alert_radius,
    COALESCE(ST_Y(location::geometry), 0)::float8 AS latitude,
    COALESCE(ST_X(location::geometry), 0)::float8 AS longitude,
    created_at,
    updated_at
FROM alert_settings
WHERE user_id = $1;

-- name: UpdateAlertSettings :one
UPDATE alert_settings
SET
    alert_type = COALESCE(sqlc.narg(alert_type)::alert_type, alert_type),
    alert_radius = COALESCE(sqlc.narg(alert_radius)::float8, alert_radius),
    location = COALESCE(
        CASE
            WHEN sqlc.narg(longitude)::float8 IS NOT NULL AND sqlc.narg(latitude)::float8 IS NOT NULL
            THEN ST_SetSRID(ST_MakePoint(sqlc.narg(longitude)::float8, sqlc.narg(latitude)::float8), 4326)::geography
            ELSE NULL
        END,
        location
    )
WHERE user_id = sqlc.arg(user_id)
RETURNING
    id,
    user_id,
    alert_type,
    alert_radius,
    COALESCE(ST_Y(location::geometry), 0)::float8 AS latitude,
    COALESCE(ST_X(location::geometry), 0)::float8 AS longitude,
    created_at,
    updated_at;

-- name: AlertSettingsExist :one
SELECT EXISTS(
    SELECT 1 FROM alert_settings
    WHERE user_id = $1
) AS exists;
