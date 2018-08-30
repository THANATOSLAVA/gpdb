MODULE_big = gpfmt_confluent_avro
OBJS       = gpfmt_confluent_avro.o gpfmt_confluent_avro_impl.o

OS := $(shell uname)

SHLIB_LINK += -l:libserdes.a  $(shell pkg-config --libs avro-c)

PG_CPPFLAGS = -fPIC -I$(libpq_srcdir)  $(shell pkg-config --cflags avro-c)
PG_LIBS = $(libpq_pgport)

PGXS := $(shell pg_config --pgxs)
include $(PGXS)
