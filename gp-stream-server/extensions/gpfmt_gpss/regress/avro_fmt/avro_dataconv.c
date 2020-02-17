#include <stdio.h>
#include <avro.h>

char schema_json[] = "{ \"type\": \"record\", \"name\": \"testvalue\", \"fields\": [ { \"name\": \"x\", \"type\": \"int\" }, { \"name\": \"y\", \"type\": \"string\" }, { \"name\": \"z\", \"type\": \"int\" } ] }";

avro_schema_t schema;
static void add_value(avro_file_writer_t writer, int x, const char* y, int z)
{
    avro_datum_t value = avro_record(schema);

    avro_datum_t x_datum = avro_int32(x);
    avro_datum_t y_datum = avro_string(y);
    avro_datum_t z_datum = avro_int32(z);

    if (avro_record_set(value, "x", x_datum) ||
        avro_record_set(value, "y", y_datum) ||
        avro_record_set(value, "z", z_datum))
    {
        printf("Unable to write test datum to memory buffer: %s\n", avro_strerror());
        exit(1);
    }

    if (avro_file_writer_append(writer, value))
    {
        printf("Unable to write test datum to file: %s\n", avro_strerror());
        exit(1);
    }
    avro_datum_decref(x_datum);
    avro_datum_decref(y_datum);
    avro_datum_decref(z_datum);
    avro_datum_decref(value);
}

int main(int argc, char** argv)
{
    if (avro_schema_from_json_literal(schema_json, &schema))
    {
        printf("Unable to parse test schema: %s\n", avro_strerror());
        return 1;
    }

    FILE* f = fopen(argv[1], "wb");
    if (f == NULL)
    {
        printf("fopen failed: %s", argv[1]);
        return 1;
    }
    avro_file_writer_t writer;
    if (avro_file_writer_create_fp(f, argv[1], 0, schema, &writer))
    {
        printf("avro_file_writer_create: %s\n", avro_strerror());
        return 1;
    }
    add_value(writer, 1, "aa", 4);
    add_value(writer, 1, "bb", 3);
    add_value(writer, 10, "bb", 20);
    add_value(writer, 2, "aa", 5);

    avro_file_writer_flush(writer);
    avro_file_writer_close(writer);
    fclose(f);
    return 0;
}
