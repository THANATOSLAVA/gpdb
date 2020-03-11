EXTENSION = gpss
DATA = gpss--1.0.sql

# Variables

COMMONDIR = common protobuf_fmt
QUICKDIR = gpfmt_gpss
SUBDIRS = $(COMMONDIR) $(QUICKDIR)


# Targets
extensions:
	@$(foreach i,$(SUBDIRS), make -C $i || exit 1; make -C $i install;)

quick:
	@$(foreach i,$(COMMONDIR), make -C $i;)
	@$(foreach i,$(QUICKDIR), make -C $i -f Makefile.quick)

installquick:
	@$(foreach i,$(COMMONDIR), make -C $i install;)
	@$(foreach i,$(QUICKDIR), make -C $i -f Makefile.quick install)

clean:
	@$(foreach i,$(SUBDIRS), make -C $i clean;)

installcheck:
	@$(foreach i,$(SUBDIRS), make -C $i installcheck || exit 1; )

PG_CPPFLAGS = -I$(libpq_srcdir)
PG_LIBS = $(libpq_pgport)
PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)
