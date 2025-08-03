create table tokens (
    id char(26) not null primary key,
    scope text not null default 'activation',
    expiration_date timestamptz not null,
    hash bytea not null,
    user_id char(26) not null,
    created_at timestamptz not null default now(),
    constraint fk_tokens_user foreign key (user_id) references users(id) on delete cascade
);