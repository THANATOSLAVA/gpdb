
REGRESS = setup listSchema listTable describeTable writeTable nofunction close

build:
	go build -o client

PGXS := $(shell pg_config --pgxs)
include $(PGXS)
