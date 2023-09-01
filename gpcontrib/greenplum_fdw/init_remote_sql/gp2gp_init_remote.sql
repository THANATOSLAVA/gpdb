-- This sql file is used by gp2gp test cross version, and it runs in
-- remote gpdb server.
CREATE TYPE user_enum AS ENUM ('foo', 'bar', 'buz');

CREATE TABLE t1 (
	c1 int NOT NULL,
	c2 int NOT NULL,
	c3 text,
	c4 timestamptz,
	c5 timestamp,
	c6 varchar(10),
	c7 char(10),
	c8 user_enum,
	CONSTRAINT t1_pkey PRIMARY KEY (c1)
);

CREATE TABLE t2 (
	c1 int NOT NULL,
	c2 text,
	CONSTRAINT t2_pkey PRIMARY KEY (c1)
) DISTRIBUTED BY (c1);

CREATE TABLE t22 (
        c1 int NOT NULL,
        c2 text,
        CONSTRAINT t22_pkey PRIMARY KEY (c1)
) DISTRIBUTED BY (c1);

INSERT INTO t1
	SELECT id,
	       id % 10,
	       to_char(id, 'FM00000'),
	       '1970-01-01'::timestamptz + ((id % 100) || ' days')::interval,
	       '1970-01-01'::timestamp + ((id % 100) || ' days')::interval,
	       id % 10,
	       id % 10,
	       'foo'::user_enum
	FROM generate_series(1, 1000) id;
INSERT INTO t2
	SELECT id,
	       'AAA' || to_char(id, 'FM000')
	FROM generate_series(1, 100) id;
INSERT INTO t22
	SELECT id,
	       'AA2' || to_char(id, 'FM000')
	FROM generate_series(1, 10000) id;

create table t3(
	c1 int NOT NULL,
	c2 int NOT NULL,
	c3 text,
	c4 timestamptz,
	c5 timestamp,
	c6 varchar(10),
	c7 char(10),
	c8 user_enum,
	CONSTRAINT t3_pkey PRIMARY KEY (c1)
) distributed by (c1);

INSERT INTO t3
	SELECT id,
	       id % 10,
	       to_char(id, 'FM00000'),
	       '1970-01-01'::timestamptz + ((id % 100) || ' days')::interval,
	       '1970-01-01'::timestamp + ((id % 100) || ' days')::interval,
	       id % 10,
	       id % 10,
	       'foo'::user_enum
	FROM generate_series(1, 1000) id;

ANALYZE t1;
ANALYZE t2;
ANALYZE t22;
