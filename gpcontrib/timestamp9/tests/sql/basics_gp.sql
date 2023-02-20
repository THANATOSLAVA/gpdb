--
-- 1. Test timestamp9_ltz data type.
--

-- Set timezone to UTC-2 so that timestamp9_ltz can have consistent timezone configuration
-- on machines in different timezones.
set timezone to 'UTC-2';

-- Test that we are able to convert nanoseconds to timestamp9_ltz.
select 0::bigint::timestamp9_ltz;
select 9223372036854775807::timestamp9_ltz;

-- Test that we are able to convert various formats of timestamps to timestamp9_ltz type.
select '2019-09-19 08:30:05.123456789 +0200'::timestamp9_ltz;
select '2019-09-19 08:30:05.123456789-0200'::timestamp9_ltz;
select '2019-09-19 08:30:05.123456789+02:00'::timestamp9_ltz;
select '2019-09-19 08:30:05.123456789 -02:00'::timestamp9_ltz;
select '2019-09-19 08:30:05'::timestamp9_ltz;

-- Test that we are able to control the timezone of timestamp9_ltz via the 'timezone' GUC.
set timezone to 'UTC-8';
select '2019-09-19 08:30:05 +0800'::timestamp9_ltz;
set timezone to 'Europe/London';
select '2019-09-19 08:30:05 +0100'::timestamp9_ltz;
-- NOTE: If we don't specify the timezone when parsing the time, it follows the timezone
-- of the current session by default.
select '2019-09-19 08:30:05'::timestamp9_ltz;
select '2019-09-19 08:30:05.123456789'::timestamp9_ltz;
-- Test that we can use various timezones.
select '2019-09-19 08:30:05.123456789 Europe/London'::timestamp9_ltz;
select '2019-09-19 08:30:05.123456789 utc-2'::timestamp9_ltz;
set timezone to 'UTC-2';

-- Test that we are able to reject bad inputs.
select '2022-01-25 00:00:00.123456789 +'::timestamp9_ltz;
select '2022-01-25 00:00:00.123456789 abcd'::timestamp9_ltz;

-- Test that we are able to compare timestamp9_ltz values.
select '2019-09-19'::timestamp9_ltz < '2019-09-20'::timestamp9_ltz, greatest('2020-06-06'::timestamp9_ltz, '2019-01-01'::timestamp9_ltz);
select '2019-09-19'::timestamp9_ltz > '2019-09-20'::timestamp9_ltz, least('2020-06-06'::timestamp9_ltz, '2019-01-01'::timestamp9_ltz);
select '2019-09-19'::timestamp9_ltz >= '2019-09-20'::timestamp9_ltz;
select '2019-09-20'::timestamp9_ltz >= '2019-09-20'::timestamp9_ltz;
select '2019-09-19'::timestamp9_ltz <= '2019-09-20'::timestamp9_ltz;
select '2019-09-20'::timestamp9_ltz <= '2019-09-20'::timestamp9_ltz;
select '2019-09-19'::timestamp9_ltz = '2019-09-20'::timestamp9_ltz;
select '2019-09-20'::timestamp9_ltz = '2019-09-20'::timestamp9_ltz;

-- Test that we can do arith calculations with timestamp9_ltz.
select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz + interval '1 year';
select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz - interval '2 years';

select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz + interval '1 mon';
select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz - interval '2 mons';

select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz + interval '1 day';
select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz - interval '2 days';

select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz + interval '1 hour';
select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz - interval '2 hours';

select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz + interval '1 min';
select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz - interval '2 mins';

select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz + interval '1 sec';
select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz - interval '2 secs';

select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz + interval '1 millisecond';
select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz - interval '2 milliseconds';

select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz + interval '1 microsecond';
select '2019-09-19 23:00:00.123456789 +0200'::timestamp9_ltz - interval '2 microseconds';

-- FIXME: How to do arith calculations with nanoseconds?
