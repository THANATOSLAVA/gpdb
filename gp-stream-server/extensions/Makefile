EXTENSION = gpss
DATA = gpss--1.0.sql

# Variables
SUBDIRS = common gpfmt_gpss protobuf_fmt

# Targets
extensions:
	@$(foreach i,$(SUBDIRS), make -C $i || exit 1; make -C $i install;)

clean:
	@$(foreach i,$(SUBDIRS), make -C $i clean;)

installcheck:
	@$(foreach i,$(SUBDIRS), make -C $i installcheck || exit 1; )

PG_CPPFLAGS = -I$(libpq_srcdir)
PG_LIBS = $(libpq_pgport)
PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)
