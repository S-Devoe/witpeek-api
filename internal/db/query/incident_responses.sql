-- name: CreateIncidentResponseSettings :one
INSERT INTO incident_response_settings (
    id, source_type, source_id, author_id, is_response_active
) VALUES (
    $1, $2, $3, $4, TRUE
) RETURNING *;

-- name: GetIncidentResponseSettings :one
SELECT * FROM incident_response_settings
WHERE source_type = $1 AND source_id = $2;

-- name: IncidentExists :one
SELECT EXISTS (
  SELECT 1 FROM incident_response_settings
  WHERE source_type= $1 AND source_id = $2
);

-- name: GetIncidentResponseSettingsById :one
SELECT * FROM incident_response_settings
WHERE id = $1;

-- name: GetIncidentResponseSettingsByAuthor :many
SELECT * FROM incident_response_settings
WHERE author_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: UpdateIncidentResponseActive :one
UPDATE incident_response_settings
SET 
    is_response_active = $2,
    deactivated_at = CASE WHEN $2 = FALSE THEN NOW() ELSE NULL END,
    deactivation_reason = $3
WHERE id = $1
RETURNING *;

-- name: DeactivateIncidentResponse :one
UPDATE incident_response_settings
SET 
    is_response_active = FALSE,
    deactivated_at = NOW(),
    deactivation_reason = $2
WHERE id = $1 AND author_id = $3
RETURNING *;

-- name: ReactivateIncidentResponse :one
UPDATE incident_response_settings
SET 
    is_response_active = TRUE,
    deactivated_at = NULL,
    deactivation_reason = NULL
WHERE id = $1 AND author_id = $2
RETURNING *;

-- name: IsIncidentResponseActive :one
SELECT is_response_active FROM incident_response_settings
WHERE source_type = $1 AND source_id = $2;

-- name: CreateIncidentResponder :one
INSERT INTO incident_responders (
    id, incident_id, responder_id, response_message
) VALUES (
    $1, $2, $3, $4
) RETURNING *;

-- name: GetIncidentResponder :one
SELECT * FROM incident_responders
WHERE incident_id = $1 AND responder_id = $2;

-- name: GetIncidentResponderById :one
SELECT * FROM incident_responders
WHERE id = $1;

-- name: GetIncidentResponders :many
SELECT 
    ir.*,
    u.id as user_id,
    u.first_name,
    u.last_name,
    u.username,
    u.image_url
FROM incident_responders ir
JOIN users u ON ir.responder_id = u.id
WHERE ir.incident_id = $1
ORDER BY ir.responded_at DESC
LIMIT $2 OFFSET $3;

-- name: GetIncidentRespondersCount :one
SELECT COUNT(*) FROM incident_responders
WHERE incident_id = $1;

-- name: GetActiveIncidentResponders :many
SELECT 
    ir.*,
    u.id as user_id,
    u.first_name,
    u.last_name,
    u.username,
    u.image_url
FROM incident_responders ir
JOIN users u ON ir.responder_id = u.id
WHERE ir.incident_id = $1 AND ir.status = 'active'
ORDER BY ir.responded_at DESC
LIMIT $2 OFFSET $3;

-- name: UpdateResponderStatus :one
UPDATE incident_responders
SET 
    status = $2,
    completed_at = CASE WHEN $2 = 'completed' THEN NOW() ELSE completed_at END,
    cancelled_at = CASE WHEN $2 = 'cancelled' THEN NOW() ELSE cancelled_at END
WHERE id = $1
RETURNING *;

-- name: CancelResponderByUser :one
UPDATE incident_responders
SET 
    status = 'cancelled',
    cancelled_at = NOW()
-- Only an active response can be cancelled/completed (no completing a
-- cancelled one, or flipping a finished one).
WHERE id = $1 AND responder_id = $2 AND status = 'active'
RETURNING *;

-- name: CompleteResponderByUser :one
UPDATE incident_responders
SET 
    status = 'completed',
    completed_at = NOW()
-- Only an active response can be cancelled/completed (no completing a
-- cancelled one, or flipping a finished one).
WHERE id = $1 AND responder_id = $2 AND status = 'active'
RETURNING *;

-- name: DeleteIncidentResponder :exec
DELETE FROM incident_responders
WHERE id = $1 AND responder_id = $2;

-- name: HasUserRespondedToIncident :one
SELECT EXISTS(
    SELECT 1 FROM incident_responders
    WHERE incident_id = $1 AND responder_id = $2
) as has_responded;

-- name: GetUserIncidentResponses :many
SELECT 
    ir.*,
    irs.source_type,
    irs.source_id,
    irs.is_response_active
FROM incident_responders ir
JOIN incident_response_settings irs ON ir.incident_id = irs.id
WHERE ir.responder_id = $1
ORDER BY ir.responded_at DESC
LIMIT $2 OFFSET $3;

-- name: GetIncidentWithResponderCount :one
SELECT 
    irs.*,
    COUNT(ir.id) as responder_count,
    COUNT(ir.id) FILTER (WHERE ir.status = 'active') as active_responder_count
FROM incident_response_settings irs
LEFT JOIN incident_responders ir ON irs.id = ir.incident_id
WHERE irs.id = $1
GROUP BY irs.id;

-- name: GetIncidentBySourceWithResponderCount :one
SELECT 
    irs.*,
    COUNT(ir.id) as responder_count,
    COUNT(ir.id) FILTER (WHERE ir.status = 'active') as active_responder_count
FROM incident_response_settings irs
LEFT JOIN incident_responders ir ON irs.id = ir.incident_id
WHERE irs.source_type = $1 AND irs.source_id = $2
GROUP BY irs.id;
