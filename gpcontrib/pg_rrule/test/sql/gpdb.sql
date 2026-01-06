CREATE EXTENSION pg_rrule;

-- expect failed. rrule does not have hash function
CREATE TABLE test_rrule(r rrule) DISTRIBUTED BY (r);

CREATE TABLE test_rrule(r rrule);
-- expect failed. rrule does not have compare function
SELECT * from test_rrule order by (r);

DROP TABLE test_rrule;
DROP EXTENSION pg_rrule;
