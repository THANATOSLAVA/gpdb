MODULE_big =gpfmt_gpss
OBJS       = gpfmt_gpss.o gpfmt_delimiter_impl.o gpfmt_text_impl.o gpfmt_json_impl.o \
gpfmt_avro_impl.o gpfmt_binary_impl.o gpfmt_confluent_avro_impl.o gpfmt_multi_container.o \
kv_json.o kv_delimited.o kv_binary.o kv_custom.o base64.o

all: $(OBJS)

REGRESS_DIRS = avro_fmt binary_fmt delimiter_fmt json_fmt kafka_fmt text_fmt

installcheck:
	@$(foreach i,$(REGRESS_DIRS), make -C regress/$i installcheck || exit 1; )

OS := $(shell uname)

SHLIB_LINK += -l:libserdes.a  $(shell pkg-config --libs avro-c)
PG_CPPFLAGS = -fPIC -I$(libpq_srcdir) $(shell pkg-config --cflags avro-c)
PG_LIBS = $(libpq_pgport)

PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)

