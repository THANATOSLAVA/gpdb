MODULE_big = gpfmt_protobuf
OBJS       = gpfmt_protobuf.o protobuf_read.o data.pb.o

REGRESS = setup correct_oneline incorrect_magic_number correct_3int incorrect_3int_overflow correct_bool huge_rows huge_column array_type bytea_type float_type double_type money_type correct_numeric incorrect_numeric_overflow uuid_type correct_string incorrect_string xml_type point_type lseg_type box_type path_type polygon_type circle_type correct_bit incorrect_bit correct_json incorrect_json interval_type time_type timetz_type timestamp_tz_type timestamp_boundary timestamp_without_tz_type correct_cidr incorrect_cidr correct_inet incorrect_inet correct_macaddr incorrect_macaddr correct_null error_limit incorrect_illegal_type_int incorrect_illegal_type_float incorrect_illegal_type_bytea incorrect_illegal_type_timestamp incorrect_column_count_mismatch

REGRESS_OPTS = --init-file=init_file

OS := $(shell uname)

ifeq ($(OS), Darwin)
SHLIB_LINK += -lstdc++ $(shell pkg-config --libs protobuf)
else
SHLIB_LINK += -lstdc++ -Wl,-Bstatic $(shell pkg-config --libs-only-L protobuf) -lprotobuf -Wl,-Bdynamic -lpthread
endif

PG_CPPFLAGS = -std=c++11 -fPIC -I$(libpq_srcdir) $(shell pkg-config --cflags protobuf)
PG_LIBS = $(libpq_pgport)

PGXS := $(shell pg_config --pgxs)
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
