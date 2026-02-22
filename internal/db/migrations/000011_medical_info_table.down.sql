-- Drop GIN indexes
drop index if exists idx_medical_info_allergies;
drop index if exists idx_medical_info_medications;
drop index if exists idx_medical_info_medical_conditions;

-- Drop regular indexes
drop index if exists idx_medical_info_blood_type;
drop index if exists idx_medical_info_share_info;

-- Drop the table
drop table if exists medical_info;