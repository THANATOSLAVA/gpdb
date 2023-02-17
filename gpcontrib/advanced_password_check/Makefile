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

MAJOR_VERSION = $(shell grep GP_MAJORVERSION $(shell $(PG_CONFIG) --includedir-server)/pg_config.h | grep -Eo '[0-9]+')

create_expected:
	rm -rf expected
	ifeq ($(MAJOR_VERSION), 7)
		ln -s expected7 expected
	else
		ln -s expected6 expected
	endif

installcheck: create_expected

EXTRA_CLEAN = expected

clean_expected:
	rm -rf $(EXTRA_CLEAN)

clean: clean_expected

