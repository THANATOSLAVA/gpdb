MODULE_big =gpss
OBJS       = gpfmt_version.o

VERSION := $(shell git describe --abbrev=0 --tag)
override CPPFLAGS += '-DGPFMT_VERSION="$(VERSION)"'

REGRESS = setup check_version

PG_CPPFLAGS = -I$(libpq_srcdir)
PG_LIBS = $(libpq_pgport)
PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)
