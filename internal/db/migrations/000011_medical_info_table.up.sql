create table if not exists medical_info (
    id varchar(26) primary key,
    user_id varchar(26) not null references users(id) on delete cascade unique,
    blood_type varchar(3),
    allergies text[],
    medications text[],
    medical_conditions text[],
    emergency_notes text,
    organ_donor boolean default false,
    clinic_name text,
    clinic_phone text,
    share_info boolean default false,
    created_at timestamp with time zone default now(),
    updated_at timestamp with time zone default now()
);

create index idx_medical_info_blood_type on medical_info(blood_type);
create index idx_medical_info_share_info on medical_info(share_info);

create index idx_medical_info_allergies on medical_info using gin(allergies);
create index idx_medical_info_medications on medical_info using gin(medications);
create index idx_medical_info_medical_conditions on medical_info using gin(medical_conditions);