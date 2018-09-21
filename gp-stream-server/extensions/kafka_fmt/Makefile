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
