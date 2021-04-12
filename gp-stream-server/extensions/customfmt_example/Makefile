MODULE_big = customfmt_example
OBJS       = customfmt.o

OS := $(shell uname)

PG_LIBS = $(libpq_pgport)

PGXS := $(shell pg_config --pgxs)
include $(PGXS)

.PHONY: install-data
install-data:
	$(INSTALL_DATA) customfmt_example.sql '$(DESTDIR)$(datadir)/customfmt_example.sql'

install: install-data

.PHONY: uninstall-data
uninstall-data:
	rm -f '$(DESTDIR)$(datadir)/cdb_init.d/customfmt_example.sql'

uninstall: uninstall-data

