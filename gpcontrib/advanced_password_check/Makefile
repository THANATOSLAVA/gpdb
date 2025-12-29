MODULE_big = advanced_password_check
OBJS = advanced_password_check.o common.o model.o allowlist.o \
	history.o expire.o lock.o udf.o yyjson.o
PGFILEDESC = "advanced_password_check - strengthen user password checks"
EXTENSION = advanced_password_check
DATA = advanced_password_check--1.0.sql advanced_password_check--1.1.sql advanced_password_check--1.2.sql \
		advanced_password_check--1.3.sql advanced_password_check--1.0--1.2.sql advanced_password_check--1.1--1.2.sql \
		advanced_password_check--1.2--1.3.sql advanced_password_check--1.4.sql advanced_password_check--1.3--1.4.sql
PG_CFLAGS = -Wno-declaration-after-statement
CUR_ROOT_DIR := $(dir $(realpath $(lastword $(MAKEFILE_LIST))))

# Disable jit
override with_llvm=no

# uncomment the following two lines to enable cracklib support
# PG_CPPFLAGS = -DUSE_CRACKLIB '-DCRACKLIB_DICTPATH="/usr/lib/cracklib_dict"'
# SHLIB_LINK = -lcrack

REGRESS = dummy
REGRESS_OPTS += --init-file=./init_file --schedule=./schedule --load-extension=advanced_password_check

ifdef USE_PGXS
	PG_CONFIG = pg_config
	PGXS := $(shell $(PG_CONFIG) --pgxs)
	include $(PGXS)
else
	subdir = gpcontrib/advanced_password_check
	top_builddir = ../..
	include $(top_builddir)/src/Makefile.global
	include $(top_srcdir)/contrib/contrib-global.mk
endif

# Custome installcheck-rule
## Build pg_isolation2_regress and install auxiliary scripts to the correct locations.
.PHONY: pg_isolation2_regress
pg_isolation2_regress:
	$(MAKE) -C $(abs_top_srcdir)/src/test/isolation2 install
ifeq (,$(wildcard ./sql_isolation_testcase.py))
# only copy the file if not exists
# On CI, we copy this file in entry.sh using root permission, doing this copy using normal user will be permission
# denied. On dev machine, we use this makefile target to get this file.
	cp $(abs_top_srcdir)/src/test/isolation2/sql_isolation_testcase.py ./
endif

.PHONY: installcheck-isolation2 installcheck-upgrade
installcheck-isolation2: pg_isolation2_regress
	$(abs_top_srcdir)/src/test/isolation2/pg_isolation2_regress --init-file=./init_file --schedule=./isolation2_schedule --load-extension=gp_inject_fault

installcheck-upgrade:
	./scripts/upgrade_test.sh
	./scripts/cleanup.sh
