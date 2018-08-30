MODULE_big =gpfmt_json
OBJS       = gpfmt_json.o gpfmt_json_impl.o

REGRESS = setup json_with_newline json_no_newline json_empty_row json_incomplete_with_newline json_invalid_magic json_multi_line json_multi_line_error_limit 

REGRESS_OPTS = --init-file=init_file

PG_CPPFLAGS = -I$(libpq_srcdir)
PG_LIBS = $(libpq_pgport)
PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)
