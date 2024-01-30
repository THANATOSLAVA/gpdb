REGRESS = dummy

PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)

ifeq ($(GP_MAJORVERSION),)
REGRESS_OPTS += --schedule=./schedule
else
REGRESS_OPTS += --init-file=../init_file --schedule=./schedule
endif

ifdef UPGRADE_TEST
REGRESS_OPTS += --use-existing
else
REGRESS_OPTS += --load-extension=advanced_password_check
endif
