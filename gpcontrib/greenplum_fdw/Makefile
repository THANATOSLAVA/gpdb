# contrib/greenplum_fdw/Makefile

MODULE_big = greenplum_fdw
OBJS = greenplum_fdw.o option.o deparse.o connection.o

PG_CPPFLAGS = -I$(libpq_srcdir)
SHLIB_LINK_INTERNAL = $(libpq)

EXTENSION = greenplum_fdw
DATA = greenplum_fdw--1.0.sql

REGRESS =
REGRESS += postgres_fdw gp_postgres_fdw gp2gp
REGRESS_OPTS = --load-extension=$(EXTENSION)



# the db name is hard-coded in the tests
override USE_MODULE_DB =

PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)
