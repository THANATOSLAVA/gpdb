REGRESS = setup json_with_newline json_no_newline json_empty_row json_incomplete_with_newline json_invalid_magic json_multi_line json_multi_line_error_limit json_empty_row_err_limit json_6_empty_1_row json_bad_rows json_wrong_operator_scalar json_wrong_operator_array json_unicode_row json_valid_escapes json_invalid_escapes

# jsonb column gets supported from gpdb6
ifeq ($(GPDB_MAJOR_VERSION), gpdb6)
REGRESS += jsonb_with_newline jsonb_no_newline jsonb_empty_row jsonb_incomplete_with_newline jsonb_invalid_magic jsonb_multi_line jsonb_multi_line_error_limit jsonb_empty_row_err_limit jsonb_6_empty_1_row jsonb_bad_rows jsonb_wrong_operator_scalar jsonb_wrong_operator_array jsonb_unicode_row jsonb_valid_escapes jsonb_invalid_escapes jsonb_wrong_column_type
endif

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
