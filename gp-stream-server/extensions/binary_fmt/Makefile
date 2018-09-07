MODULE_big = gpfmt_binary
OBJS       = gpfmt_binary.o gpfmt_binary_impl.o

REGRESS = setup valid_data invalid_magic not_bytea_column zero_length_data

REGRESS_OPTS = --init-file=init_file

PG_CPPFLAGS = -I$(libpq_srcdir)
PG_LIBS = $(libpq_pgport)
PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)
