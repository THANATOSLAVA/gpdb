MODULE_big = advanced_password_check
OBJS = advanced_password_check.o common.o model.o allowlist.o \
	history.o expire.o lock.o udf.o $(WIN32RES) yyjson.o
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

PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)

clean_expected:
	rm -rf tests/regress/expected
	rm -rf tests/regress/schedule
	rm -rf tests/regress/*.bak
	rm -rf tests/isolation2/sql_isolation_testcase.py

clean: clean_expected

.PHONY: installcheck
installcheck:
	$(MAKE) -C tests create_expected
	$(MAKE) -C tests installcheck-regress
	$(MAKE) -C tests password_tap_test
    ifneq ($(GP_MAJORVERSION),)
# for greenplum
	$(MAKE) -C tests installcheck-isolation2
    endif
	./tests/upgrade/upgrade_test.sh
