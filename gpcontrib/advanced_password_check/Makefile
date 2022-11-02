MODULE_big = advanced_password_check
OBJS = advanced_password_check.o $(WIN32RES)
PGFILEDESC = "advanced_password_check - strengthen user password checks"
EXTENSION = advanced_password_check
DATA = advanced_password_check--1.0.sql
REGRESS = config advanced_password_check valid_until
REGRESS_OPTS += --init-file=$(srcdir)/init_file

# uncomment the following two lines to enable cracklib support
# PG_CPPFLAGS = -DUSE_CRACKLIB '-DCRACKLIB_DICTPATH="/usr/lib/cracklib_dict"'
# SHLIB_LINK = -lcrack

PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)
