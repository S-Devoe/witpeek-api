create table follows (
    id char(26) primary key not null,
    follower_id char(26) not null,
    followed_id char(26) not null,
    created_at timestamptz default now() not null,
    foreign key (follower_id) references users(id) on delete cascade,
    foreign key (followed_id) references users(id) on delete cascade,
    check (follower_id != followed_id)
);

create index idx_follower_id on follows(follower_id);
create index idx_followed_id on follows(followed_id);