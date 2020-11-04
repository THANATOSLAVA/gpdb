# passwordcheck_extra/Makefile

MODULE_big = advanced_password_check
OBJS = passwordcheck_extra.o $(WIN32RES)
PGFILEDESC = "advanced_password_check - strengthen user password checks"
EXTENSION = advanced_password_check
DATA = advanced_password_check--1.0.sql
REGRESS = advanced_password_check

# uncomment the following two lines to enable cracklib support
# PG_CPPFLAGS = -DUSE_CRACKLIB '-DCRACKLIB_DICTPATH="/usr/lib/cracklib_dict"'
# SHLIB_LINK = -lcrack

PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)
