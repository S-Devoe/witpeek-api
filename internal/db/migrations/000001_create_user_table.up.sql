create extension if not exists citext;
create type user_profile_type AS ENUM ('civilian','responder');
create table users (
    id char(26) primary key not null,
    first_name citext,
    last_name citext,
    name citext generated always as (
        case 
            when first_name is not null and last_name is not null 
            then first_name || ' ' || last_name 
            else null 
        end
    ) stored,
    username citext,
    phone_number varchar(15) not null,
    country_dial_code varchar(5) not null,
    country varchar(255) not null,
    is_account_verified boolean not null default false,
    is_suspended boolean not null default false,
    image_url text,
    full_phone_number varchar(20) not null generated always as (
        country_dial_code || phone_number
    ) stored,
    email citext,
    profile_type user_profile_type not null default 'civilian',
    response_count int not null default 0,
    trusted_contact_count int not null default 0,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create unique index users_phone_number_country_dial_code_key on users (phone_number, country_dial_code);
create index idx_full_phone_number_key on users (full_phone_number);
create index idx_users_name on users (name) where name is not null;
create unique index idx_users_email_not_null on users (email) where email is not null;
create unique index idx_usernames ON users (username) where username is not null;