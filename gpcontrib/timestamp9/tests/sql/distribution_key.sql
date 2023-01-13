CREATE TABLE disttime(ts9 timestamp9) DISTRIBUTED BY (ts9);

INSERT INTO disttime VALUES (9223372036854775807::timestamp9),
                            ('2019-09-19 08:30:05.123456789 +0200'::timestamp9),
                            ('2019-09-19 08:30:05.123456789-0200'::timestamp9),
                            ('2019-09-19 08:30:05.123456789+02:00'::timestamp9),
                            ('2019-09-19 08:30:05.123456789 -02:00'::timestamp9),
                            ('2019-09-19 08:30:05'::timestamp9),
                            ('2019-09-19 08:30:05 +0800'::timestamp9);

SELECT * FROM disttime ORDER BY ts9;
