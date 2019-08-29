MODULE_big =gpfmt_json
OBJS       = gpfmt_json.o gpfmt_json_impl.o

REGRESS = setup json_with_newline json_no_newline json_empty_row json_incomplete_with_newline json_invalid_magic json_multi_line json_multi_line_error_limit json_empty_row_err_limit json_6_empty_1_row json_bad_rows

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
