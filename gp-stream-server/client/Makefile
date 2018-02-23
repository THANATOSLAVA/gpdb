
REGRESS = nofunction setup listSchema listTable describeTable writeTable writeBitTable writePartialTable writeTableErrLimit writeStatsCount invalid close encryptWriteTable encryptWrongCrt encryptSelfSigned

REGRESS_OPTS = --init-file=init_file --dbname=contrib_regression

build:
	go build -o client

PGXS := $(shell pg_config --pgxs)
include $(PGXS)
