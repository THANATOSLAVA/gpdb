
REGRESS = setup listSchema listTable describeTable writeTable nofunction 

build:
	go build -o client

PGXS := $(shell pg_config --pgxs)
include $(PGXS)
