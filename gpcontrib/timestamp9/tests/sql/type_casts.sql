-- This file tests the behavior when casting timestamp9 values to builtin timestamp values.
-- By default, we don't allow casting timestamp9 values to builtin timestamp values implicitly.
-- The behavior can be controlled by 2 GUCs,
-- timestamp9.enable_implicit_cast_timestamp9_ntz_to_timestamp
-- timestamp9.enable_implicit_cast_timestamp9_ltz_to_timestamptz

-- Test that we don't allow timestamp9 values being used with functions that accepts
-- builtin timestamp values.
SELECT date('2022-01-01'::timestamp9_ltz);
SELECT date('2022-01-01'::timestamp9_ntz);
-- Test that after altering the GUC parameters, they can be used with these functions.
SET timestamp9.enable_implicit_cast_timestamp9_ltz_to_timestamptz TO 'ON';
SELECT date('2022-01-01'::timestamp9_ltz);
SELECT date('2022-01-01'::timestamp9_ntz);
SET timestamp9.enable_implicit_cast_timestamp9_ltz_to_timestamptz TO 'OFF';
SET timestamp9.enable_implicit_cast_timestamp9_ntz_to_timestamp TO 'ON';
SELECT date('2022-01-01'::timestamp9_ltz);
SELECT date('2022-01-01'::timestamp9_ntz);

-- Test that no matter these parameters are set, we can always cast timestamp9 values
-- to builtin timestamp values explicitly.
RESET timestamp9.enable_implicit_cast_timestamp9_ltz_to_timestamptz;
RESET timestamp9.enable_implicit_cast_timestamp9_ntz_to_timestamp;
SELECT '2022-01-01'::timestamp9_ltz::timestamptz;
SELECT '2022-01-01'::timestamp9_ntz::timestamp;
SET timestamp9.enable_implicit_cast_timestamp9_ltz_to_timestamptz TO 'ON';
SET timestamp9.enable_implicit_cast_timestamp9_ntz_to_timestamp TO 'ON';
SELECT '2022-01-01'::timestamp9_ltz::timestamptz;
SELECT '2022-01-01'::timestamp9_ntz::timestamp;

-- Test more builtin timestamp functions.
SET timestamp9.enable_implicit_cast_timestamp9_ltz_to_timestamptz TO 'ON';
SET timestamp9.enable_implicit_cast_timestamp9_ntz_to_timestamp TO 'ON';

SELECT extract(year FROM '2023-07-12 23:12:15.1234567'::timestamp9_ltz);
SELECT extract(year FROM '2023-07-12 23:12:15.1234567'::timestamp9_ntz);

SELECT date_part('year', '2021-05-04 04:23:14.1234567'::timestamp9_ltz);
SELECT date_part('year', '2021-05-04 04:23:14.1234567'::timestamp9_ntz);

-- After enabling the implicit cast GUCs. One of the side effect is that there're multiple
-- casting path from timestamp9 types and builtin timestamp types. Greenplum will complain
-- about it.
select '2019-09-19'::timestamp9_ltz <= '2019-09-20'::timestamptz;
select '2019-09-19'::timestamp9_ntz <= '2019-09-20'::timestamptz;
select '2019-09-19'::timestamp9_ntz <= '2019-09-20'::timestamp;
select '2019-09-19'::timestamp9_ltz <= '2019-09-20'::timestamp;
