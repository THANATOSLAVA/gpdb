EXTENSION = gpss gpss_avro
DATA = gpss--0.1.sql gpss_avro--0.1.sql

# Variables
SUBDIRS = delimiter_fmt json_fmt avro_fmt confluent_avro_fmt kafka_fmt protobuf_fmt binary_fmt

# Targets
extensions:
	@$(foreach i,$(SUBDIRS), make -C $i || exit 1; make -C $i install;)

clean:
	@$(foreach i,$(SUBDIRS), make -C $i clean;)

installcheck:
	@$(foreach i,$(SUBDIRS), make -C $i installcheck || exit 1; )

PG_CPPFLAGS = -I$(libpq_srcdir)
PG_LIBS = $(libpq_pgport)
PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)
