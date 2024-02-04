#ifndef GPFMT_AVRO_H
#define GPFMT_AVRO_H

#include <postgres.h>

#include "gpfmt_avro_common.h"

typedef struct {
    bool bytes_to_base64;
    char *schema_json_path;
    bool ignore_deserialize_error;
} format_avro_params;

typedef struct {
    /* Creates the avro reader. The output reader pointer will be stored in the
     * format_avro_state and passed to destroy_reader and read when they get
     * called. An sql error code should be returned.
     * Return ERRCODE_SUCCESSFUL_COMPLETION if succeed and output reader is set.
     * Return ERRCODE_INTERNAL_ERROR if the error cannot be ignored.
     * Return ERRCODE_INVALID_PARAMETER_VALUE if the error can be ignore and log
     * the error to error table.
     * The implementation should call avro_set_error() to set the error message.
     * */
    int (*create_reader)(
        format_avro_params *params, char *msgbuf, size_t msglen, void** reader);
    /* Destroys the reader. */
    void (*destroy_reader)(void *reader);
    /* The caller needs to decref the value if the call succeeds. */
    int (*read)(void *reader, avro_value_t *value);
} avro_accessor;

/* Accessor for avro file container */
extern const avro_accessor avro_accessor_file;
/* Accessor for plain avro message with standalone schema */
extern const avro_accessor avro_accessor_standalone_schema;

#endif
