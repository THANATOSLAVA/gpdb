MODULE_big = timestamp9
OBJS = timestamp9.o timestamp9_gp.o
EXTENSION = timestamp9
DATA = timestamp9--1.1.0--1.2.0.sql timestamp9--1.2.0--1.3.0.sql timestamp9--1.3.0--1.4.0.sql timestamp9--1.4.0--1.5.0.sql timestamp9--1.4.0.sql timestamp9--1.5.0.sql

REGRESS = dummy
REGRESS_OPTS += --init-file=init_file --schedule=schedule --load-extension=timestamp9

ifdef USE_PGXS
PGXS := $(shell pg_config --pgxs)
include $(PGXS)
else
subdir = gpcontrib/timestamp9
top_builddir = ../..
include $(top_builddir)/src/Makefile.global
include $(top_srcdir)/contrib/contrib-global.mk
endif
