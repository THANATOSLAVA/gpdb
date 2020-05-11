REGRESS = setup listSchema listTable describeTable insertTable insertBitTable insertPartialTable insertTableErrLimit insertStatsCount doubleInsertTable invalid close encryptWriteTable encryptWrongCrt encryptSelfSigned updateTable mergeTable

REGRESS_OPTS = --init-file=init_file --dbname=contrib_regression

build:
	go build -o client

PGXS := $(shell pg_config --pgxs)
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

installcheck: prepare build
