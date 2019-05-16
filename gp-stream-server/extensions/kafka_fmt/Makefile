MODULE_big = gpfmt_kafka
OBJS       = gpfmt_kafka.o kv_json.o kv_confluent_avro.o kv_delimited.o ../confluent_avro_fmt/gpfmt_confluent_avro_impl.o ../json_fmt/gpfmt_json_impl.o ../delimiter_fmt/gpfmt_delimiter_impl.o \
			 kv_binary.o ../binary_fmt/gpfmt_binary_impl.o

REGRESS = dummy 
REGRESS_OPTS = --init-file=init_file --schedule=regress_schedule

SHLIB_LINK += -l:libserdes.a  $(shell pkg-config --libs avro-c)

PG_CPPFLAGS = -I$(libpq_srcdir) $(shell pkg-config --cflags avro-c)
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
