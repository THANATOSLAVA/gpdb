MODULE_big = gpfmt_avro
OBJS       = gpfmt_avro.o gpfmt_avro_impl.o

REGRESS = avro_setup avro_two_records avro_two_records_deflate avro_two_records_lzma avro_two_records_snappy avro_two_batches avro_invalid_magic avro_invalid_data avro_error_limit avro_error_limit_data avro_bad_rows avro_huge_data
REGRESS_OPTS = --init-file=init_file

OS := $(shell uname)

SHLIB_LINK += $(shell pkg-config --libs avro-c)

PG_CPPFLAGS = -fPIC -I$(libpq_srcdir) $(shell pkg-config --cflags avro-c)
PG_LIBS = $(libpq_pgport)

PGXS := $(shell pg_config --pgxs)
include $(PGXS)

avro_dataconv: avro_dataconv.c
	$(COMPILER) -o avro_dataconv avro_dataconv.c $(shell pkg-config --cflags avro-c) $(shell pkg-config --libs avro-c)
avro_datagen: avro_datagen.c
	$(COMPILER) -o avro_datagen avro_datagen.c $(shell pkg-config --cflags avro-c) $(shell pkg-config --libs avro-c)
	ln -s avro_datagen avro_datagen_deflate
	ln -s avro_datagen avro_datagen_lzma
	ln -s avro_datagen avro_datagen_snappy

BIN_DIR = $(shell pg_config --bindir)
avro_datagen_install: avro_datagen
	cp avro_datagen $(BIN_DIR)
	cp avro_datagen_deflate $(BIN_DIR)
	cp avro_datagen_lzma $(BIN_DIR)
	cp avro_datagen_snappy $(BIN_DIR)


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
