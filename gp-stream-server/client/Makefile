
REGRESS = nofunction setup listSchema listTable describeTable insertTable insertBitTable insertPartialTable insertTableErrLimit insertStatsCount invalid close encryptWriteTable encryptWrongCrt encryptSelfSigned updateTable mergeTable

REGRESS_OPTS = --init-file=init_file --dbname=contrib_regression

build:
	go build -o client

PGXS := $(shell pg_config --pgxs)
include $(PGXS)
