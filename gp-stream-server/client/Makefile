REGRESS = nofunction setup listSchema listTable describeTable writeTable writeBitTable writePartialTable writeTableErrLimit close encryptWriteTable encryptWrongCrt
REGRESS_OPTS = --init-file=init_file --dbname=contrib_regression

build:
	go build -o client

PGXS := $(shell pg_config --pgxs)
include $(PGXS)
