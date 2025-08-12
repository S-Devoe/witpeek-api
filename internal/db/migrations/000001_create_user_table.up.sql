create extension if not exists citext;
create table users (
    id char(26) primary key not null,
    name varchar(255),
    phone_number varchar(15) not null,
    country_dial_code varchar(5) not null,
    country varchar(255) not null,
    is_phone_number_verified boolean not null default false,
    is_suspended boolean not null default false,
    image_url text,
    full_phone_number varchar(20) not null generated always as (
        country_dial_code || phone_number
    ) stored,
    email citext,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create unique index users_phone_number_country_dial_code_key on users (phone_number, country_dial_code);
create index idx_full_phone_number_key on users (full_phone_number);
create index idx_users_name on users (name);
create unique index idx_users_email_not_null on users (email) where email is not null;