MODULE_big =gpfmt_delimiter
OBJS       = gpfmt_delimiter.o gpfmt_delimiter_impl.o

REGRESS = setup delimiter_config error_header zero_column column_mismatch data_without_delimiter null_columns delimiter error_limit data_type large_column huge_data

REGRESS_OPTS = --init-file=init_file

PG_CPPFLAGS = -I$(libpq_srcdir)
PG_LIBS = $(libpq_pgport)
PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)
