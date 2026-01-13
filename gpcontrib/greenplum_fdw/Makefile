# contrib/greenplum_fdw/Makefile

# Disable greenplum_fdw on MacOS because --exclude-libs, -Bstatic, and
# -Bdynamic are not supported.
OS := $(shell uname -s)
ifeq ($(OS),Darwin)
$(error "greenplum_fdw cannot be built on MacOS")
endif

MODULE_big = greenplum_fdw
OBJS = greenplum_fdw.o option.o deparse.o connection.o

PG_CPPFLAGS = -I$(libpq_srcdir)
# Link with libpq.a statically and don't export symbols from libpq.a and
# link with other libraries dynamically.
SHLIB_LINK_INTERNAL = -Wl,--exclude-libs=libpq.a -Wl,-Bstatic $(libpq) -Wl,-Bdynamic

EXTENSION = greenplum_fdw
DATA = greenplum_fdw--1.0.sql greenplum_fdw--1.1.sql greenplum_fdw--1.0--1.1.sql

REGRESS = postgres_fdw gp_postgres_fdw gp2gp
REGRESS_OPTS = --init-file=init_file
USE_MODULE_DB = 1

# the db name is hard-coded in the tests
ifdef USE_PGXS
PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)
else
subdir = gpcontrib/greenplum_fdw
top_builddir = ../..
include $(top_builddir)/src/Makefile.global
include $(top_srcdir)/contrib/contrib-global.mk
endif
