#include <sys/stat.h>

#include "gpfmt_avro.h"

typedef struct {
    avro_schema_t schema;
    avro_reader_t avro_reader;
} avro_standalone_schema_reader;

static int create_reader_avro_standalone_schema(
    format_avro_params *params, char *msgbuf, size_t msglen, void** reader);
static void destroy_reader_avro_standalone_schema(void *reader);
static int read_avro_standalone_schema(void *reader, avro_value_t *value);

const avro_accessor avro_accessor_standalone_schema = {
    .create_reader = create_reader_avro_standalone_schema,
    .destroy_reader = destroy_reader_avro_standalone_schema,
    .read = read_avro_standalone_schema,
};

static int
create_reader_avro_standalone_schema(
    format_avro_params *params, char *msgbuf, size_t msglen, void** reader)
{
    FILE *fp;
    char *json_buf;
    size_t json_size;
    size_t read_size;
    struct stat stat_buf;
    avro_schema_t schema;
    avro_standalone_schema_reader *this_reader;
    int failure_code = params->ignore_deserialize_error ?
        ERRCODE_INVALID_PARAMETER_VALUE : ERRCODE_INTERNAL_ERROR;

    if (!params->schema_json_path) {
        avro_set_error("'schema_json_path' is empty");
        return failure_code;
    }

    fp = fopen(params->schema_json_path, "rb");
    if (!fp) {
        avro_set_error("fopen failed on '%s': %s", params->schema_json_path,
            strerror(errno));
        return failure_code;
    }

    if (fstat(fileno(fp), &stat_buf)) {
        avro_set_error("fstat failed on '%s': %s", params->schema_json_path,
            strerror(errno));
        fclose(fp);
        return failure_code;
    }

    json_size = stat_buf.st_size;
    json_buf = palloc(json_size);
    read_size = fread(json_buf, 1, json_size, fp);
    if (read_size != json_size) {
        avro_set_error(
            "fread failed on '%s'. expected %d, but got %d. error: %d",
            params->schema_json_path, json_size, read_size, ferror(fp));
        fclose(fp);
        return failure_code;
    }

    if (avro_schema_from_json_length(json_buf, json_size, &schema)) {
        /* avro error has been set */
        fclose(fp);
        return failure_code;
    }

    fclose(fp);

    this_reader = palloc(sizeof(avro_standalone_schema_reader));
    this_reader->schema = schema;
    this_reader->avro_reader = avro_reader_memory(msgbuf, msglen);
    *reader = this_reader;
    return ERRCODE_SUCCESSFUL_COMPLETION;
}

static void
destroy_reader_avro_standalone_schema(void *reader)
{
    avro_standalone_schema_reader *this_reader =
        (avro_standalone_schema_reader *)reader;
    avro_schema_decref(this_reader->schema);
    avro_reader_free(this_reader->avro_reader);
    pfree(reader);
}

static int
read_avro_standalone_schema(void *reader, avro_value_t *value)
{
    avro_standalone_schema_reader *this_reader =
        (avro_standalone_schema_reader *)reader;
    avro_schema_t schema = this_reader->schema;
    avro_value_iface_t *iface = avro_generic_class_from_schema(schema);
    avro_value_t data;
    int ret = 0;

    ret = avro_generic_value_new(iface, &data);
    avro_value_iface_decref(iface);
    if (ret) {
        return ret;
    }
    ret = avro_value_read(this_reader->avro_reader, &data);
    if (ret) {
        /* error has been set. */
        avro_value_decref(&data);
        return ret;
    }
    *value = data;
    return ret;
}
