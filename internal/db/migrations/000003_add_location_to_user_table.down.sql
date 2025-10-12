drop extension if exists postgis cascade;

alter table users drop column if exists location cascade;
alter table users drop column if exists location_enabled cascade;
