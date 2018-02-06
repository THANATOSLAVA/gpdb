
REGRESS = nofunction setup listSchema listTable describeTable writeTable writeBitTable writePartialTable writeTableErrLimit close

build:
	go build -o client

PGXS := $(shell pg_config --pgxs)
include $(PGXS)
