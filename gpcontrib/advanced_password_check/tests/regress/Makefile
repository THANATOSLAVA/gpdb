REGRESS = dummy
REGRESS_OPTS += --init-file=../init_file --schedule=./schedule

PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)
