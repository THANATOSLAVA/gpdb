EXTENSION  = gp_internal_tools
MODULES    = gp_ao_co_diagnostics gp_backend_info gp_workfile_mgr gp_session_state_memory_stats gp_instrument_shmem gp_resource_group
DATA       = gp_internal_tools--1.1.sql gp_internal_tools--1.0.0--1.1.sql

PG_CPPFLAGS = -I$(libpq_srcdir)

REGRESS = setup gp_backend_info gp_session_state_memory

ifdef USE_PGXS
PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)
else
subdir = contrib/gp_diagnostic_libraries
top_builddir = ../..
include $(top_builddir)/src/Makefile.global
include $(top_srcdir)/contrib/contrib-global.mk
endif
