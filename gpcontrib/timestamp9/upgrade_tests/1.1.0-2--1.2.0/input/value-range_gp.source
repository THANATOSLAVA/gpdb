-- This file consists of tests for checking overflows and validating timestamp9_ltz value range.
set timezone to 'UTC+0';

-- The maximum and minimum values of nanoseconds.
-- 1700-01-01 00:00:00.000000000 UTC+0.
select '-8520336000000000000'::timestamp9_ltz;
-- 2261-12-31 23:59:59.999999999 UTC+0.
select '9214646399999999999'::timestamp9_ltz;

-- Input out-of-range nanoseconds.
-- 1699-12-31 23:59:59.999999999 UTC+0.
select '-8520336000000000001'::timestamp9_ltz;
select '-8520336000000000001'::bigint::timestamp9_ltz;
-- 2262-01-01 00:00:00.000000000 UTC+0.
select '9214646400000000000'::timestamp9_ltz;
select 9214646400000000000::bigint::timestamp9_ltz;

-- The maximum and minimum values of timestamp9_ltz values.
select '1700-01-01 00:00:00.000000000 UTC+0'::timestamp9_ltz;
select '2261-12-31 23:59:59.999999999 UTC+0'::timestamp9_ltz;

-- Input out-of-range timestamp9_ltz values.
select '1699-12-31 23:59:59.999999999 UTC+0'::timestamp9_ltz;
select '2262-01-01 00:00:00.000000000 UTC+0'::timestamp9_ltz;
select '1699-12-31 23:59:59.999999999 UTC+8'::timestamp9_ltz;
select '2262-01-01 00:00:00.000000000 UTC+8'::timestamp9_ltz;

-- Convert out-of-range TimestampTz values to timestamp9_ltz.
select '1699-12-30 23:59:59.999999999 UTC+0'::timestamptz::timestamp9_ltz;
select '2262-01-01 00:00:00.000000000 UTC+0'::timestamptz::timestamp9_ltz;

-- Convert out-of-range Timestamp values to timestamp9_ltz.
select '1699-12-30 23:59:59.999999999'::timestamp::timestamp9_ltz;
select '2262-01-01 00:00:00.000000000'::timestamp::timestamp9_ltz;

-- Convert out-of-range date values to timestamp9_ltz.
select '1699-12-30'::date::timestamp9_ltz;
select '2262-01-01'::date::timestamp9_ltz;

-- Test various overflows caused by arithmetic calculations on timestamp9_ntz values.
select '1700-01-01 00:00:00.000000000 UTC+0'::timestamp9_ltz - interval '1us';
select '2261-12-31 23:59:59.999999999 UTC+0'::timestamp9_ltz + interval '1us';
select interval '1us' + '2261-12-31 23:59:59.999999999 UTC+0'::timestamp9_ltz;

-- This file consists of tests for checking overflows and validating timestamp9_ntz value range.
set timezone to 'UTC+0';

-- The maximum and minimum values of nanoseconds.
-- 1700-01-01 00:00:00.000000000 UTC+0.
select '-8520336000000000000'::timestamp9_ntz;
-- 2261-12-31 23:59:59.999999999 UTC+0.
select '9214646399999999999'::timestamp9_ntz;

-- Input out-of-range nanoseconds.
-- 1699-12-31 23:59:59.999999999 UTC+0.
select '-8520336000000000001'::timestamp9_ntz;
select '-8520336000000000001'::bigint::timestamp9_ntz;
-- 2262-01-01 00:00:00.000000000 UTC+0.
select '9214646400000000000'::timestamp9_ntz;
select '9214646400000000000'::bigint::timestamp9_ntz;

-- The maximum and minimum values of timestamp9_ntz values.
select '1700-01-01 00:00:00.000000000 UTC+0'::timestamp9_ntz;
select '2261-12-31 23:59:59.999999999 UTC+0'::timestamp9_ntz;

-- Input out-of-range timestamp9_ntz values.
select '1699-12-31 23:59:59.999999999 UTC+0'::timestamp9_ntz;
select '2262-01-01 00:00:00.000000000 UTC+0'::timestamp9_ntz;

-- Convert out-of-range TimestampTz values to timestamp9_ntz.
select '1699-12-30 23:59:59.999999999 UTC+0'::timestamptz::timestamp9_ntz;
select '2262-01-01 00:00:00.000000000 UTC+0'::timestamptz::timestamp9_ntz;

-- Convert out-of-range Timestamp values to timestamp9_ntz.
select '1699-12-30 23:59:59.999999999'::timestamp::timestamp9_ntz;
select '2262-01-01 00:00:00.000000000'::timestamp::timestamp9_ntz;

-- Convert out-of-range date values to timestamp9_ntz.
select '1699-12-30'::date::timestamp9_ntz;
select '2262-01-01'::date::timestamp9_ntz;

-- Test various overflows caused by arithmetic calculations on timestamp9_ntz values.
select '1700-01-01 00:00:00.000000000 UTC+0'::timestamp9_ntz - interval '1us';
select '2261-12-31 23:59:59.999999999 UTC+0'::timestamp9_ntz + interval '1us';
select interval '1us' + '2261-12-31 23:59:59.999999999 UTC+0'::timestamp9_ntz;
select '-8520335000000000100'::timestamp9_ntz - '1000s'::interval;
