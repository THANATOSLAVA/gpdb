CREATE TABLE disttime(ts9 timestamp9) DISTRIBUTED BY (ts9);

INSERT INTO disttime VALUES (9223372036854775807::timestamp9),
                            ('2019-09-19 08:30:05.123456789 +0200'::timestamp9),
                            ('2019-09-19 08:30:05.123456789-0200'::timestamp9),
                            ('2019-09-19 08:30:05.123456789+02:00'::timestamp9),
                            ('2019-09-19 08:30:05.123456789 -02:00'::timestamp9),
                            ('2019-09-19 08:30:05'::timestamp9),
                            ('2019-09-19 08:30:05 +0800'::timestamp9);

SELECT * FROM disttime ORDER BY ts9;

-- Test timestamp9_ltz.
CREATE TABLE test_ts9_ltz(ts9ltz timestamp9_ltz) DISTRIBUTED BY (ts9ltz);

INSERT INTO test_ts9_ltz VALUES (9223372036854775807::timestamp9),
                            ('2019-09-19 08:30:05.123456789 +0200'),
                            ('2019-09-19 08:30:05.123456789-0200'),
                            ('2019-09-19 08:30:05.123456789+02:00'),
                            ('2019-09-19 08:30:05.123456789 -02:00'),
                            ('2019-09-19 08:30:05'),
                            ('2019-09-19 08:30:05 +0800');

SELECT * FROM test_ts9_ltz ORDER BY ts9ltz;

-- Cleanup.
DROP TABLE disttime;
DROP TABLE test_ts9_ltz;
