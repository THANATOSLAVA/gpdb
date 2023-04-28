#include <stdio.h>
#include <stdbool.h>
#include <avro.h>



const char  twitter_schema[] =
"{\"type\":\"record\",\
  \"name\":\"twitter\",\
  \"fields\":[\
     {\"name\": \"username\", \"type\": \"string\"},\
     {\"name\": \"tweet\", \"type\": \"string\"},\
     {\"name\": \"timestamp\", \"type\": \"long\"},\
     {\"name\": \"photo\", \"type\": \"bytes\"}]}";

avro_schema_t schema;

static avro_value_t create_twitter(int id)
{
    avro_value_iface_t *twitter_class =
        avro_generic_class_from_schema(schema);
    avro_value_t twitter_val;
    avro_value_t username_val;
    avro_value_t msg_val;
    avro_value_t time_val;
    avro_value_t photo_val;

    avro_generic_value_new(twitter_class, &twitter_val);
    avro_value_get_by_name(&twitter_val, "username", &username_val, NULL);
    avro_value_get_by_name(&twitter_val, "tweet", &msg_val, NULL);
    avro_value_get_by_name(&twitter_val, "timestamp", &time_val, NULL);
    avro_value_get_by_name(&twitter_val, "photo", &photo_val, NULL);

    static char username[0x10];
    sprintf(username, "user%d", id);

    static char msg[0x10];
    sprintf(msg, "tweet%d", id);
    if (avro_value_set_string(&username_val, username) ||
        avro_value_set_string(&msg_val, msg) ||
        avro_value_set_long(&time_val, 1366150681 + id) ||
        avro_value_set_bytes(&photo_val, "A\0B\0", 4))
    {
        printf("Unable to write Twitter datum to memory buffer: %s\n", avro_strerror());
        exit(1);
    }

    avro_value_iface_decref(twitter_class);
    return twitter_val;
}

static int
create_avro_container_file(const char* file_name, const char* codec, int record_number)
{
    if (avro_schema_from_json_literal(twitter_schema, &schema))
    {
        printf("Unable to parse person schema: %s\n", avro_strerror());
        return 1;
    }
    FILE* f = fopen(file_name, "wb");
    if (f == NULL)
    {
        printf("fopen failed: %s", file_name);
        return 1;
    }

    int16_t magic[2] = {('A' << 8) | 'V', 0};
    fwrite(magic, 4, 1, f);
    int length = 0;
    fwrite(&length, 4, 1, f);
    avro_file_writer_t writer;
    if (avro_file_writer_create_with_codec_fp(f, file_name, 0, schema, &writer, codec, 128*1024))
    {
        printf("avro_file_writer_create: %s\n", avro_strerror());
        return 1;
    }
    for (int i = 0; i < record_number ; i++)
    {
        avro_value_t val = create_twitter(i);
        if (avro_file_writer_append_value(writer, &val))
        {
            printf("Unable to write Twitter value to file: %s\n", avro_strerror());
            return 1;
        }
        avro_value_decref(&val);
    }
    avro_file_writer_flush(writer);
    avro_file_writer_close(writer);

    fseek(f, 0, SEEK_END);
    length = ftell(f) - 8;
    fseek(f, 4, SEEK_SET);
    fwrite(&length, 4, 1, f);
    fflush(f);
    fclose(f);
    return 0;
}

static int create_avro_standalone_schema(const char* file_name, int record_number)
{
    if (avro_schema_from_json_literal(twitter_schema, &schema))
    {
        printf("Unable to parse person schema: %s\n", avro_strerror());
        return 1;
    }
    FILE* f = fopen(file_name, "wb");
    if (f == NULL)
    {
        printf("fopen failed: %s", file_name);
        return 1;
    }

    int16_t magic[2] = {('A' << 8) | 'S', 0};
    fwrite(magic, 4, 1, f);
    int length = 0;
    fwrite(&length, 4, 1, f);

    avro_writer_t writer = avro_writer_file_fp(f, 0);
    if (!writer)
    {
        printf("avro_file_writer_create: %s\n", avro_strerror());
        return 1;
    }
    for (int i = 0; i < record_number ; i++)
    {
        avro_value_t val = create_twitter(i);
        if (avro_value_write(writer, &val))
        {
            printf("Unable to write Twitter value to file: %s\n", avro_strerror());
            return 1;
        }
        avro_value_decref(&val);
    }
    avro_writer_flush(writer);
    avro_writer_free(writer);

    fseek(f, 0, SEEK_END);
    length = ftell(f) - 8;
    fseek(f, 4, SEEK_SET);
    fwrite(&length, 4, 1, f);
    fflush(f);
    fclose(f);

    char schema_file_name[100];
    snprintf(schema_file_name, 100, "%s.avsc", file_name);
    f = fopen(schema_file_name, "wb");
    if (f == NULL)
    {
        printf("fopen failed: %s", schema_file_name);
        return 1;
    }
    fwrite(twitter_schema, strlen(twitter_schema), 1, f);
    fflush(f);
    fclose(f);
    return 0;
}

int main(int argc, char **argv)
{
    const char* usage_str =
        "Usage: %s file_name record_number <output-type>\n"
        "output-type: --container-defalte, --container-lzma, --container--snappy, --container-normal, --standalone-schema";
    bool standalone_schema = false;
    char* codec;
    if (argc < 4)
    {
        printf(usage_str, argv[0]);
        return 1;
    }

    if (strstr(argv[3], "--container-deflate")) codec = "deflate";
    else if (strstr(argv[3], "--container-lzma")) codec = "lzma";
    else if (strstr(argv[3], "--container-snappy")) codec = "snappy";
    else if (strstr(argv[3], "--container-normal")) codec = "null";
    else if (strstr(argv[3], "--standalone-schema")) standalone_schema = true;
    else
    {
        printf(usage_str, argv[0]);
        return 1;
    }
    int record_number;
    if (sscanf(argv[2], "%d", &record_number) != 1)
    {
        printf("Usage: %s record_number\n", argv[0]);
        return 1;
    }
    if (avro_schema_from_json_literal(twitter_schema, &schema))
    {
        printf("Unable to parse person schema: %s\n", avro_strerror());
        return 1;
    }
    if (standalone_schema)
    {
        return create_avro_standalone_schema(argv[1], record_number);
    }
    return create_avro_container_file(argv[1], codec, record_number);
}
