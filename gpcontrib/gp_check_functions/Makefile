EXTENSION = gp_check_functions
DATA = gp_check_functions--1.6.sql gp_check_functions--1.0.0--1.1.sql \
       gp_check_functions--1.1--1.2.sql gp_check_functions--1.2--1.3.sql \
       gp_check_functions--1.3--1.4.sql  gp_check_functions--1.4--1.5.sql \
       gp_check_functions--1.5--1.6.sql
MODULES = gp_check_functions

# Some test is covered under the main suite test 'gp_check_files' as we need the custom tablespace directory support
REGRESS = gp_check_functions_ao_funcs bloat_diag
EXTRA_REGRESS_OPTS = --init-file=$(top_builddir)/src/test/regress/init_file

ifdef USE_PGXS
PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)
else
subdir = gpcontrib/gp_check_functions
top_builddir = ../..
include $(top_builddir)/src/Makefile.global
include $(top_srcdir)/contrib/contrib-global.mk
endif
