create extension if not exists postgis;

alter table users
add column location geography(Point, 4326),
add column location_enabled boolean default true not null; 

create index idx_users_location on users using gist(location);