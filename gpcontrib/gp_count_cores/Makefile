MODULES = gp_count_cores
EXTENSION = gp_count_cores
DATA = gp_count_cores--1.0.0--1.1.0.sql gp_count_cores--1.1.0.sql

REGRESS = gp_count_cores
PG_CPPFLAGS = -I$(libpq_srcdir)

ifdef USE_PGXS
	PG_CONFIG = pg_config
	PGXS := $(shell $(PG_CONFIG) --pgxs)
	include $(PGXS)
else
	subdir = gpcontrib/gp_count_cores
	top_builddir = ../..
	include $(top_builddir)/src/Makefile.global
	include $(top_srcdir)/contrib/contrib-global.mk
endif
