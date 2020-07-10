REGRESS = setup listSchema listTable describeTable insertTable insertTableNoClose insertBitTable insertPartialTable insertTableErrLimit insertStatsCount parallelInsertTable doubleInsertTable invalid close encryptWriteTable encryptWrongCrt encryptSelfSigned updateTable mergeTable

REGRESS_OPTS = --init-file=init_file --dbname=contrib_regression

build:
	go build -o client

PGXS := $(shell pg_config --pgxs)
include $(PGXS)

GP_MAJORVERSION = $(shell sed -n -e 's/\#define GP_MAJORVERSION.*\([0-9]\).*/\1/p' $(GPDB_PREFIX)/include/pg_config.h)

ifeq ($(GP_MAJORVERSION), 6)
prepare:
	@echo "prepare case for gpdb6"
	-[ -L output ] && unlink output
	ln -s output6 output
else ifeq ($(GP_MAJORVERSION), 5)
prepare:
	@echo "prepare case for gpdb5"
	-[ -L output ] && unlink output
	ln -s output5 output
else
prepare:
	@echo "Unknown GPDB major version $(GP_MAJORVERSION)"
	exit 1
endif

installcheck: prepare build
