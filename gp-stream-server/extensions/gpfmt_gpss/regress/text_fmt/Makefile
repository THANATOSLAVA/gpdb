REGRESS = setup text_one_column_normal gpdb5_missing_field1 gpdb5_missing_field2 gpdb5_mpp12839 gpdb5_nation gpdb5_region test_bad_200 multi_escape_test multi_integer_error with_null_string without_null_string with_options_test large_row_data longlong_column test_slash_point test_000_case test_doff_eoff

REGRESS_OPTS = --init-file=init_file

PG_CPPFLAGS = -I$(libpq_srcdir)
PG_LIBS = $(libpq_pgport)
PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)

ifeq ($(GPDB_MAJOR_VERSION), gpdb6)
prepare: 
	@echo "prepare case for gpdb6"
	-[ -L output ] && unlink output
	ln -s output6 output
else ifeq ($(GPDB_MAJOR_VERSION), gpdb5)
prepare:
	@echo "prepare case for gpdb5"
	-[ -L output ] && unlink output
	ln -s output5 output
else
prepare:
	@echo "GPDB_MAJOR_VERSION not set"
	exit 1
endif

installcheck: prepare
