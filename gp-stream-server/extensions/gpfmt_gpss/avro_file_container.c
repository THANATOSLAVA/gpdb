#include "gpfmt_avro.h"
extern int avro_file_reader_memory(
    const char *buffer, int64_t len, avro_file_reader_t *reader);

static int create_reader_avro_file(
    format_avro_params *_, char *msgbuf, size_t msglen, void **reader);
static void destroy_reader_avro_file(void *reader);
static int read_avro_file(void *reader, avro_value_t *value);

const avro_accessor avro_accessor_file = {
    .create_reader = create_reader_avro_file,
    .destroy_reader = destroy_reader_avro_file,
    .read = read_avro_file,
};

static int
create_reader_avro_file(
    format_avro_params *_, char *msgbuf, size_t msglen, void **reader)
{
    avro_file_reader_t file_reader = NULL;
    /* Ignore the ret error since the reader will be null. */
    avro_file_reader_memory(msgbuf, msglen, &file_reader);
    if (file_reader) {
        *reader = file_reader;
        return ERRCODE_SUCCESSFUL_COMPLETION;
    }
    /* Always write the error to the error table for now. */
    return ERRCODE_INVALID_PARAMETER_VALUE;
}

static void
destroy_reader_avro_file(void *reader)
{
    avro_file_reader_close((avro_file_reader_t)reader);
}

static int
read_avro_file(void *reader, avro_value_t *value)
{
    avro_file_reader_t this_reader = (avro_file_reader_t)reader;
    avro_schema_t schema = avro_file_reader_get_writer_schema(this_reader);
    avro_value_iface_t *iface = avro_generic_class_from_schema(schema);
    avro_value_t data;
    int ret = 0;

    ret = avro_generic_value_new(iface, &data);
    avro_value_iface_decref(iface);
    avro_schema_decref(schema);
    if (ret) {
        return ret;
    }
    ret = avro_file_reader_read_value(this_reader, &data);
    if (ret) {
        avro_value_decref(&data);
        return ret;
    }
    *value = data;
    return ret;
}
