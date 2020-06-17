#include <stdio.h>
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
static void add_twitter(avro_file_writer_t writer, int id)
{
    avro_datum_t twitter = avro_record(schema);

    char username[0x10];
    sprintf(username, "user%d", id);
    avro_datum_t username_datum = avro_string(username);

    char msg[0x10];
    sprintf(msg, "tweet%d", id);
    avro_datum_t msg_datum = avro_string(msg);
    avro_datum_t time_datum = avro_int64(1366150681 + id);
    avro_datum_t photo_datum = avro_bytes("A\0B\0", 4);
    if (avro_record_set(twitter, "username", username_datum) ||
        avro_record_set(twitter, "tweet", msg_datum) ||
        avro_record_set(twitter, "timestamp", time_datum) ||
        avro_record_set(twitter, "photo", photo_datum))
    {
        printf("Unable to write Twitter datum to memory buffer: %s\n", avro_strerror());
        exit(1);
    }

    if (avro_file_writer_append(writer, twitter))
    {
        printf("Unable to write Twitter datum to file: %s\n", avro_strerror());
        exit(1);
    }
    avro_datum_decref(photo_datum);
    avro_datum_decref(time_datum);
    avro_datum_decref(msg_datum);
    avro_datum_decref(username_datum);
    avro_datum_decref(twitter);
}

char* codec = "null";
int main(int argc, char **argv)
{
    if (argc < 3)
    {
        printf("Usage: %s file_name record_number\n", argv[0]);
        return 1;
    }

    if (strstr(argv[0], "deflate")) codec = "deflate";
    else if (strstr(argv[0], "lzma")) codec = "lzma";
    else if (strstr(argv[0], "snappy")) codec = "snappy";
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
    FILE* f = fopen(argv[1], "wb");
    if (f == NULL)
    {
        printf("fopen failed: %s", argv[1]);
        return 1;
    }

    int16_t magic[2] = {'AV', 0};
    fwrite(magic, 4, 1, f);
    int length = 0;
    fwrite(&length, 4, 1, f);
    avro_file_writer_t writer;
    if (avro_file_writer_create_with_codec_fp(f, argv[1], 0, schema, &writer, codec, 0))
    {
        printf("avro_file_writer_create: %s\n", avro_strerror());
        return 1;
    }
    for (int i = 0; i < record_number ; i++)
    {
        add_twitter(writer, i);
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
