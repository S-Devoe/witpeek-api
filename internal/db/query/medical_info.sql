-- name: UpsertMedicalInfo :one
INSERT INTO medical_info (
    id,
    user_id,
    blood_type,
    allergies,
    medications,
    medical_conditions,
    emergency_notes,
    organ_donor,
    clinic_name,
    clinic_phone,
    share_info
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (user_id) DO UPDATE SET
    blood_type = EXCLUDED.blood_type,
    allergies = EXCLUDED.allergies,
    medications = EXCLUDED.medications,
    medical_conditions = EXCLUDED.medical_conditions,
    emergency_notes = EXCLUDED.emergency_notes,
    organ_donor = EXCLUDED.organ_donor,
    clinic_name = EXCLUDED.clinic_name,
    clinic_phone = EXCLUDED.clinic_phone,
    share_info = EXCLUDED.share_info,
    updated_at = now()
RETURNING *;

-- name: GetMedicalInfoByUserID :one
SELECT * FROM medical_info
WHERE user_id = $1;

-- name: DeleteMedicalInfoByUserID :exec
DELETE FROM medical_info
WHERE user_id = $1;